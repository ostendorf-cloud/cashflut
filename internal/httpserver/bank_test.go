// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
)

// booked is every booked entry of the stub: both pages of both accounts.
func booked(t *testing.T, p *person) []gen.Transaction {
	t.Helper()
	all := p.transactions("")
	if len(all) == 0 {
		t.Fatalf("no transactions, log: %s", p.f.log)
	}
	return all
}

func syncNow(p *person, id string) {
	p.t.Helper()
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
	p.f.run(p.t)
}

func TestSyncReadsEveryBookedEntryOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	if c.State != "active" || c.LastRun == nil || c.LastRun.State != "succeeded" {
		t.Fatalf("connection %+v, log: %s", c, f.log)
	}
	first := booked(t, p)
	if c.LastRun.Inserted != len(first) {
		t.Errorf("inserted %d, listed %d", c.LastRun.Inserted, len(first))
	}
	for _, x := range first {
		if strings.TrimRight(x.Amount, "0") == bankstub.PendingAmount {
			t.Error("a pending entry is stored")
		}
	}
	// The duplicate reference of the stub stands for two entries, and one entry has no reference.
	if n := f.count(t, "SELECT count(*) FROM (SELECT account_id, booking_date, amount FROM transactions GROUP BY 1, 2, 3 HAVING count(*) > 1) d"); n == 0 {
		t.Error("the two entries with one reference are one")
	}
	// The stub gives every entry a new transaction id on every call.
	syncNow(p, c.Id.String())
	if again := booked(t, p); len(again) != len(first) || p.connection().LastRun.Inserted != 0 {
		t.Errorf("a second sync gives %d entries, first %d", len(again), len(first))
	}

	// A renewal gives the accounts new uids and keeps their rows.
	before := p.accounts()
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	f.run(t)
	after := p.accounts()
	if len(before) != 2 || len(after) != 2 || before[0].Id != after[0].Id || before[1].Id != after[1].Id {
		t.Errorf("accounts %v, then %v", before, after)
	}
	if len(booked(t, p)) != len(first) {
		t.Error("the renewal added entries")
	}
	if f.bank.EndedSessions() != 1 {
		t.Errorf("ended sessions: %d, want the replaced one", f.bank.EndedSessions())
	}

	// A new entry at the bank arrives with the next sync.
	if err := f.bank.AddTransaction(bankstub.CurrentAccount, bankstub.Entry{Reference: "new", Amount: "-1.00", Purpose: "new"}); err != nil {
		t.Fatal(err)
	}
	f.exec(t, "UPDATE sync_runs SET created_at = created_at - interval '2 days'")
	syncNow(p, c.Id.String())
	if len(booked(t, p)) != len(first)+1 {
		t.Error("the new entry is missing")
	}
}

func TestSyncStartsAgainAfterACrash(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &c)
	p.callback(p.authorize(c.Id.String()))

	// The second page fails: the run fails and the window is not moved.
	f.bank.FailPage(2)
	f.run(t)
	if run := p.connection().LastRun; run.State != "failed" || *run.ErrorCode != "bank_unavailable" {
		t.Fatalf("run %+v", run)
	}
	partial := len(p.transactions(""))
	if n := f.count(t, "SELECT count(*) FROM account_links WHERE synced_until IS NOT NULL"); n != 0 {
		t.Error("a failed read moved the window")
	}
	f.bank.FailPage(0)

	// A process that died holds its run until the lease ends.
	f.exec(t, "UPDATE sync_runs SET state = 'running', finished_at = NULL, error_code = NULL, lease_expires_at = now() + interval '1 hour'")
	f.run(t)
	if len(p.transactions("")) != partial {
		t.Error("a run with a lease was taken")
	}
	f.exec(t, "UPDATE sync_runs SET lease_expires_at = now() - interval '1 second'")
	f.run(t)
	if run := p.connection().LastRun; run.State != "succeeded" {
		t.Fatalf("run %+v, log: %s", run, f.log)
	}
	complete := len(booked(t, p))
	if complete <= partial {
		t.Errorf("%d entries, %d before", complete, partial)
	}
	syncNow(p, c.Id.String())
	if len(booked(t, p)) != complete {
		t.Error("the window read twice doubles entries")
	}
}

func TestSyncLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	for range 3 {
		if p.callback(p.authorize(id)) != "connected" {
			t.Fatal("renewal")
		}
		f.run(t)
	}
	for range 6 {
		syncNow(p, id)
	}
	c := p.connection()
	if c.NextSyncPossibleAt != nil || !near(c.NextScheduledSyncAt, 24*time.Hour) || c.LastRun.State != "succeeded" {
		t.Fatal("manual reads changed the unattended limit", c.LastRun)
	}
	f.hoursPass(t, 24)
	if queueDue(t, f, f.connections) != 1 {
		t.Error("rolling limit did not expire")
	}
}

func TestSyncErrorsOfTheBank(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		breaks func(*bankstub.Server)
		code   string
		state  gen.ConnectionState
	}{
		"expired":    {(*bankstub.Server).ExpireSessions, "consent_expired", "expired"},
		"revoked":    {(*bankstub.Server).RevokeSessions, "consent_revoked", "revoked"},
		"rate limit": {func(s *bankstub.Server) { s.SetRateLimited(true) }, "bank_rate_limited", "active"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			id := p.connect().Id.String()
			tc.breaks(f.bank)
			syncNow(p, id)
			c := p.connection()
			if c.State != tc.state || c.LastRun.ErrorCode == nil || *c.LastRun.ErrorCode != tc.code {
				t.Fatalf("state %s, run %+v, log: %s", c.State, c.LastRun, f.log)
			}
			if tc.state == "active" {
				return
			}
			p.refused(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusConflict, "connection_not_active")
			if got := p.callback(p.authorize(id)); got != "connected" {
				t.Fatal(got)
			}
			f.run(t)
			if c := p.connection(); c.State != "active" || c.LastRun.State != "succeeded" {
				t.Errorf("after the renewal: %s %+v", c.State, c.LastRun)
			}
		})
	}
}

// A renewal ends the session that a running sync reads with.
func TestRenewalDuringASync(t *testing.T) {
	t.Parallel()
	for name, first := range map[string]bool{"the first sync": true, "a later sync": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			p.addApplication()
			var c gen.BankConnection
			p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &c)
			id := c.Id.String()
			if got := p.callback(p.authorize(id)); got != "connected" {
				t.Fatal(got)
			}
			if !first {
				f.run(t)
				p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
			}

			f.duringSync(t, func() {
				if got := p.callback(p.authorize(id)); got != "connected" {
					t.Fatal(got)
				}
			})
			if f.count(t, "SELECT count(*) FROM sync_runs WHERE state='failed' AND (request_data IS NOT NULL OR request_key_id IS NOT NULL)") != 0 {
				t.Error("canceled request retained")
			}
			if c := p.connection(); c.State != "active" || c.LastRun.State != "queued" {
				t.Fatalf("after the old sync: %s %+v, log: %s", c.State, c.LastRun, f.log)
			}
			f.run(t)
			if c := p.connection(); c.State != "active" || c.LastRun.State != "succeeded" {
				t.Fatalf("after the new sync: %s %+v, log: %s", c.State, c.LastRun, f.log)
			}
			complete := len(booked(t, p))
			f.exec(t, "UPDATE sync_runs SET created_at = created_at - interval '2 days'")
			f.exec(t, "UPDATE account_links SET synced_until = NULL")
			syncNow(p, id)
			if got := len(booked(t, p)); got != complete {
				t.Errorf("%d entries, the whole history has %d", complete, got)
			}
		})
	}
}

// A sync that is claimed while a renewal stores its session waits for it and reads with the new one.
func TestASyncClaimedDuringARenewalReadsTheNewSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)

	// The renewal stops at its last statement, before it commits.
	open := f.holdInserts(t, "sync_runs")
	ctx := context.WithoutCancel(t.Context())
	back := p.authorize(id)
	renewed := make(chan string, 1)
	go func() { renewed <- p.send(http.MethodGet, back.RequestURI(), nil).Header().Get("Location") }()
	until(t, f.waitingForLocks(t, 1))

	// The sync does not reach the bank before the renewal is done.
	reached, release := make(chan struct{}, 100), make(chan struct{})
	hold := func(r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/accounts/") {
			reached <- struct{}{}
			<-release
		}
	}
	f.hold.Store(&hold)
	synced := make(chan error, 1)
	go func() {
		_, err := f.worker.Once(ctx)
		synced <- err
	}()
	until(t, func() bool { return len(reached) > 0 || f.waitingForLocks(t, 2)() })
	open()
	if to := <-renewed; !strings.HasSuffix(to, "result=connected") {
		t.Errorf("the renewal leads to %s", to)
	}
	close(release)
	if err := <-synced; err != nil {
		t.Fatal(err)
	}
	if c := p.connection(); c.State != "active" || c.LastRun.State != "succeeded" {
		t.Errorf("connection %s, run %+v, log: %s", c.State, c.LastRun, f.log)
	}
}

func until(t *testing.T, done func() bool) {
	t.Helper()
	for range 1000 {
		if done() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the wait has no end")
}

// The old session can still answer, when the bank did not end it. The old sync stores nothing more.
func TestAReplacedSyncWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	p.do(http.MethodPost, "/v1/bank-connections/"+id+"/sync", nil, http.StatusAccepted, nil)
	f.exec(t, "DELETE FROM transactions")
	f.exec(t, "UPDATE account_links SET synced_until = NULL, unreadable_entries = 3")
	var stored int
	f.duringSync(t, func() {
		stored = len(p.transactions(""))
		f.exec(t, "UPDATE sync_runs SET state = 'succeeded' WHERE state = 'running'")
	})
	if got := len(p.transactions("")); got != stored {
		t.Errorf("%d entries, %d before the sync was replaced", got, stored)
	}
	if n := f.count(t, "SELECT count(*) FROM account_links WHERE synced_until IS NOT NULL OR unreadable_entries <> 3"); n != 0 {
		t.Error("a replaced sync moved the window")
	}
	if n := f.count(t, "SELECT count(*) FROM sync_runs WHERE state = 'succeeded'"); n != 2 {
		t.Errorf("%d succeeded runs, the replaced one has its result", n)
	}
}

func TestRenewalAtTheSyncLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	for range 2 {
		if p.callback(p.authorize(id)) != "connected" {
			t.Fatal("renewal")
		}
		f.run(t)
	}
	if p.callback(p.authorize(id)) != "connected" {
		t.Fatal("renewal")
	}
	f.duringSync(t, func() {
		if got := p.callback(p.authorize(id)); got != "connected" {
			t.Fatal(got)
		}
	})
	f.run(t)
	c := p.connection()
	if c.State != "active" || c.LastRun.State != "failed" || *c.LastRun.ErrorCode != "consent_renewed" || c.NextSyncPossibleAt != nil {
		t.Errorf("connection %s %+v", c.State, c.LastRun)
	}
	if n := f.count(t, "SELECT count(*) FROM sync_runs"); n != 4 {
		t.Errorf("%d runs, the limit is 4", n)
	}
}

func TestBankCallbackNeedsTheOwnOpenState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	p.addApplication()
	other.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &c)

	back := p.authorize(c.Id.String())
	rec := f.send(t, call{method: http.MethodGet, path: back.RequestURI()})
	if got := rec.Header().Get("Location"); got != appURL+"/de-DE/sign-in" {
		t.Errorf("without a session: %d to %s", rec.Code, got)
	}
	if got := other.callback(back); got != "failed" {
		t.Errorf("a foreign state: %s", got)
	}
	if got := p.callback(back); got != "connected" {
		t.Errorf("the own state: %s", got)
	}
	if got := p.callback(back); got != "failed" {
		t.Errorf("a used state: %s", got)
	}
	late := p.authorize(c.Id.String())
	f.clock.Advance(11 * time.Minute)
	if got := p.callback(late); got != "failed" {
		t.Errorf("an expired state: %s", got)
	}
	refused := p.authorize(c.Id.String())
	q := refused.Query()
	q.Del("code")
	q.Set("error", "access_denied")
	refused.RawQuery = q.Encode()
	if got := p.callback(refused); got != "refused" {
		t.Errorf("a refusal: %s", got)
	}
}

func TestBankApplicationsAndRemoval(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.refused(http.MethodGet, "/v1/banks?country=DE", nil, http.StatusConflict, "application_missing")
	p.refused(http.MethodPost, "/v1/bank-applications", map[string]any{"application_id": "a", "private_key": "not a key"}, 422, "application_rejected")
	f.bank.SetRejectApplications(true)
	p.refused(http.MethodPost, "/v1/bank-applications", map[string]any{"application_id": "a", "private_key": f.key}, 422, "application_rejected")
	f.bank.SetRejectApplications(false)
	c := p.connect()
	p.refused(http.MethodPost, "/v1/bank-applications", map[string]any{"application_id": "app-" + p.me.Name, "private_key": f.key}, 409, "application_exists")

	var applications gen.BankApplicationList
	p.get("/v1/bank-applications", &applications)
	if applications.RedirectUrl != appURL+"/v1/bank-callback" || len(applications.Items) != 1 {
		t.Fatalf("%+v", applications)
	}
	app := applications.Items[0].Id.String()
	p.refused(http.MethodDelete, "/v1/bank-applications/"+app, nil, 409, "application_in_use")
	account := p.account(bankstub.CurrentIBAN)
	p.refused(http.MethodDelete, "/v1/accounts/"+account.Id.String(), nil, 409, "account_connected")

	entries := len(booked(t, p))
	p.do(http.MethodDelete, "/v1/bank-connections/"+c.Id.String(), nil, http.StatusNoContent, nil)
	if f.bank.EndedSessions() != 1 || f.count(t, "SELECT count(*) FROM bank_connections WHERE session_id IS NOT NULL") != 0 {
		t.Error("the consent or the session stays")
	}
	if len(booked(t, p)) != entries || p.account(bankstub.CurrentIBAN).Connected {
		t.Error("accounts and transactions stay, without a connection")
	}
	p.do(http.MethodDelete, "/v1/accounts/"+account.Id.String(), nil, http.StatusNoContent, nil)
	if len(booked(t, p)) >= entries {
		t.Error("the transactions of the deleted account stay")
	}
	p.do(http.MethodDelete, "/v1/bank-applications/"+app, nil, http.StatusNoContent, nil)
}

func TestSecretsAndPersonalDataStayInside(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	syncNow(p, c.Id.String())
	// An import, a broken file and an export put nothing into the log or into another answer.
	current := p.account(bankstub.CurrentIBAN).Id.String()
	p.importFile(current, upload{file: "Date,Amount,Payee,Purpose\n2020-01-15,-7.77,Secret Payee,secret purpose\n"})
	for _, broken := range []string{"Date,Amount\n\"Secret Payee\n", "<Secret Payee></x>", "Secret Payee\x00"} {
		p.refused(http.MethodPost, "/v1/accounts/"+current+"/import-preview", upload{file: broken}, 422, "import_unreadable")
	}
	// A date that the database would refuse and quote never reaches it.
	early := camtFile("1.00", [2]string{"0000-01-12", "-1.00"})
	p.refused(http.MethodPost, "/v1/accounts/"+current+"/import-preview", early, 422, "import_unreadable")
	for _, path := range []string{"/v1/exports/accounts", "/v1/exports/transactions", "/v1/exports/data"} {
		if rec := p.send(http.MethodGet, path, nil); rec.Code != http.StatusOK {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	// What a person writes into a category or a rule stays out of the log too.
	own := []string{"Zebra enclosure", "zebra feed", "Zebra Supplies Ltd", "DE75512108001245126199", "7777.77"}
	category := p.addCategory(map[string]any{"space_id": p.me.PersonalSpaceId, "kind": "spending", "name": own[0]}).Id
	conditions := map[string]any{"purpose": own[1], "counterparty": own[2], "counterparty_iban": own[3], "amount_max": own[4]}
	p.addRule(category, 1, conditions)
	p.previewRule(ruleBody(category, 1, conditions))
	p.setCategory(p.transactions("")[0], &category)
	p.refused(http.MethodPost, "/v1/categories", map[string]any{"space_id": uuid.New(), "kind": "spending", "name": own[0]}, 404, "not_found")

	var sessionIDs []string
	rows, err := f.owner.Query(t.Context(), `
		SELECT private_key FROM bank_applications UNION ALL SELECT session_id FROM bank_connections
		UNION ALL SELECT raw_payload FROM transactions`)
	if err != nil {
		t.Fatal(err)
	}
	keyLine := strings.Split(f.key, "\n")[1]
	for rows.Next() {
		var sealed []byte
		if err := rows.Scan(&sealed); err != nil {
			t.Fatal(err)
		}
		for _, plain := range append(bankstub.Sensitive(), keyLine, "entry_reference") {
			if strings.Contains(string(sealed), plain) {
				t.Errorf("a sealed column holds %q", plain)
			}
		}
	}
	// The session id of the stub, opened with the key of the installation.
	var sealed []byte
	var keyID, id string
	if err := f.owner.QueryRow(context.WithoutCancel(t.Context()), "SELECT session_id, key_id, id::text FROM bank_connections").Scan(&sealed, &keyID, &id); err != nil {
		t.Fatal(err)
	}
	session, err := f.cipher.Open(sealed, keyID, "bank_connection:"+id)
	if err != nil {
		t.Fatal(err)
	}
	sessionIDs = append(sessionIDs, session.Reveal())

	for _, path := range []string{"/v1/bank-applications", "/v1/bank-connections", "/v1/accounts", "/v1/transactions", "/v1/pending-transactions", "/v1/me", "/v1/exports/data"} {
		body := p.send(http.MethodGet, path, nil).Body.String()
		for _, secret := range append(slices.Clone(sessionIDs), keyLine, "PRIVATE KEY") {
			if strings.Contains(body, secret) {
				t.Errorf("%s answers a secret", path)
			}
		}
	}
	log := searchable(t, f.log.String())
	for _, secret := range append(append(append(bankstub.Sensitive(), sessionIDs...), own...), keyLine, "PRIVATE KEY", "Secret Payee", "secret purpose", "7.77", "0000-01-12") {
		if strings.Contains(log, secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}

// searchable is the log without the time and the duration of each line. Both are digits that change
// from run to run and can hold a short amount such as 3.95 by chance.
func searchable(t *testing.T, log string) string {
	t.Helper()
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	dec := json.NewDecoder(strings.NewReader(log))
	dec.UseNumber()
	for dec.More() {
		var line map[string]any
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		delete(line, slog.TimeKey)
		delete(line, "duration_ms")
		if err := enc.Encode(line); err != nil {
			t.Fatal(err)
		}
	}
	return out.String()
}

func TestSearchableLogKeepsAllButTimeAndDuration(t *testing.T) {
	t.Parallel()
	got := searchable(t, `{"time":"2026-01-02T03:04:13.954Z","msg":"a <b>","duration_ms":3.954}
{"time":"2026-01-02T03:04:12.345Z","amount":"12.34","sum":-3.95}
`)
	want := `{"msg":"a <b>"}
{"amount":"12.34","sum":-3.95}
`
	if got != want {
		t.Errorf("got %s", got)
	}
}

func TestRenewalWithDuplicateBankLabels(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	current := p.account(bankstub.CurrentIBAN)
	p.do(http.MethodPatch, "/v1/accounts/"+current.Id.String(), map[string]any{"name": "Everyday"}, 200, nil)

	f.bank.SetSavingsProduct("Girokonto")
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	current = p.account(bankstub.CurrentIBAN)
	savings := p.account(bankstub.SavingsIBAN)
	for _, a := range []gen.Account{current, savings} {
		if a.BankName == nil || *a.BankName != "Stub Bank, Girokonto "+(*a.Iban)[len(*a.Iban)-4:] {
			t.Fatal("renewal did not save the bank label for its account")
		}
	}
	if current.Name != "Everyday" || !*current.NameOverridden || savings.Name != *savings.BankName || *savings.NameOverridden {
		t.Fatal("renewal must change only the unpinned name")
	}
}

func TestBankDefaults(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	manual := p.currentAccount()
	path := "/v1/accounts/" + manual.Id.String()
	p.refused(http.MethodPatch, path, map[string]any{"reset_kind": true, "name": "Ignored"}, 400, "invalid_request")
	p.do(http.MethodPatch, path, map[string]any{"kind": "fixed_term"}, 200, nil)
	c := p.connectExisting(manual.Id.String())
	attached := p.account(bankstub.CurrentIBAN)
	if attached.Id != manual.Id || attached.Name != manual.Name || attached.Kind != "fixed_term" || attached.BankKind == nil || *attached.BankKind != "current" || !*attached.KindOverridden || !*attached.NameOverridden {
		t.Fatal("manual choices lost on attachment")
	}
	a := p.account(bankstub.SavingsIBAN)
	if a.Kind != "savings" || a.Name != "Stub Bank, Tagesgeld" || a.KindOverridden == nil || *a.KindOverridden || *a.NameOverridden {
		t.Fatal("missing initial defaults")
	}
	path = "/v1/accounts/" + a.Id.String()
	edit := func(body map[string]any) gen.Account {
		t.Helper()
		var out gen.Account
		p.do(http.MethodPatch, path, body, 200, &out)
		return out
	}
	for _, bad := range []map[string]any{
		{},
		{"reset_name": false},
		{"name": " "},
		{"name": "a\x00b"},
		{"name": strings.Repeat("ü", 101)},
		{"name": nil, "kind": "loan"},
		{"name": "x", "kind": nil},
		{"name": "x", "reset_kind": nil},
		{"name": "x", "reset_name": true},
		{"kind": "loan", "reset_kind": true},
		{"name": "x", "kind": "cash"},
		{"name": "x", "kind": "depot"},
		{"name": "x", "kind": "bad"},
	} {
		p.refused(http.MethodPatch, path, bad, 400, "invalid_request")
	}
	if got := p.account(bankstub.SavingsIBAN); got.Name != a.Name || got.Kind != a.Kind || *got.NameOverridden || *got.KindOverridden {
		t.Fatal("invalid edits changed account")
	}
	if got := edit(map[string]any{"name": " Travel "}); got.Name != "Travel" || *got.KindOverridden {
		t.Fatal("name-only edit")
	}
	edit(map[string]any{"kind": "savings"})
	f.bank.SetSavingsProduct("Festgeld")
	syncNow(p, c.Id.String())
	if got := p.account(bankstub.SavingsIBAN); *got.BankKind != "savings" {
		t.Fatal("ordinary sync changed defaults")
	}
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	f.run(t)
	got := p.account(bankstub.SavingsIBAN)
	if got.Id != a.Id || got.Kind != "savings" || got.Name != "Travel" || *got.BankKind != "fixed_term" || *got.BankName != "Stub Bank, Tagesgeld" {
		t.Fatal("renewal lost overrides or failed to update defaults")
	}
	if got := edit(map[string]any{"reset_kind": true}); got.Name != "Travel" || got.Kind != "fixed_term" || *got.KindOverridden {
		t.Fatal("kind reset")
	}
	if got := edit(map[string]any{"reset_name": true, "kind": "loan"}); got.Name != "Stub Bank, Kredit" || got.Kind != "loan" || *got.NameOverridden {
		t.Fatal("name reset")
	}
	csv := p.send(http.MethodGet, "/v1/exports/accounts", nil)
	if !strings.Contains(csv.Body.String(), `"Stub Bank, Kredit",loan`) {
		t.Error("export missed effective values")
	}

	// Whichever writer gets the account lock first, the manager's choice wins.
	f.bank.SetSavingsProduct("Sparkonto")
	back := p.authorize(c.Id.String())
	var wg sync.WaitGroup
	wg.Go(func() {
		if response := p.send(http.MethodPatch, path, map[string]any{"name": "Private reserve", "kind": "card"}); response.Code != http.StatusOK {
			t.Errorf("edit during renewal returned %d", response.Code)
		}
	})
	if result := p.callback(back); result != "connected" {
		t.Error(result)
	}
	wg.Wait()
	got = p.account(bankstub.SavingsIBAN)
	if got.Name != "Private reserve" || got.Kind != "card" || *got.BankName != "Stub Bank, Karte" || *got.BankKind != "savings" {
		t.Error("concurrent renewal lost a choice or default")
	}
	edit(map[string]any{"reset_name": true, "reset_kind": true})
	f.bank.SetSavingsProduct("Festgeld")
	if result := p.callback(p.authorize(c.Id.String())); result != "connected" {
		t.Fatal(result)
	}
	got = p.account(bankstub.SavingsIBAN)
	// The current account is a fixed term deposit by choice, so the digits tell the two apart.
	if got.Name != "Stub Bank, Festgeld "+bankstub.SavingsIBAN[len(bankstub.SavingsIBAN)-4:] || got.Kind != "fixed_term" {
		t.Errorf("defaults stopped following the bank: %s, %s", got.Name, got.Kind)
	}
}

func TestLegacyKindOnSync(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	a := p.account(bankstub.SavingsIBAN)
	f.exec(t, "UPDATE accounts SET name='Reserve', name_overridden=true, bank_name=NULL, kind='current', bank_kind=NULL, kind_overridden=false WHERE id=$1", a.Id)
	syncNow(p, c.Id.String())
	got := p.account(bankstub.SavingsIBAN)
	if got.Kind != "savings" || got.BankKind == nil || *got.BankKind != "savings" || got.Name != "Reserve" || got.BankName != nil {
		t.Fatal("first sync did not correct only the legacy kind")
	}
}

func TestRenewalWithNewIBAN(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"cash", "depot"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			f.bank.OmitSavingsIBAN(true)
			c := p.connect()
			var path string
			for _, a := range p.accounts() {
				if a.Kind == "savings" && a.Iban == nil {
					path = "/v1/accounts/" + a.Id.String()
				}
			}
			if path == "" {
				t.Fatal("missing savings account without an IBAN")
			}
			p.do(http.MethodPatch, path, map[string]any{"kind": kind}, 200, nil)
			f.bank.OmitSavingsIBAN(false)
			f.bank.SetSavingsProduct("Festgeld")
			if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
				t.Fatal(got)
			}
			f.run(t)
			var got gen.Account
			p.do(http.MethodPatch, path, map[string]any{"name": "Travel"}, 200, &got)
			if got.Name != "Travel" || string(got.Kind) != kind || got.Iban != nil || got.BankKind == nil || *got.BankKind != "fixed_term" {
				t.Fatal("renewal did not preserve the chosen kind without an IBAN")
			}
		})
	}
}

func TestBankCountries(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const path = "/v1/bank-countries"
	if f.send(t, call{method: http.MethodGet, path: path, origin: appURL}).Code != http.StatusUnauthorized {
		t.Fatal("missing session accepted")
	}
	p := f.signIn(t, ada)
	p.refused(http.MethodGet, path, nil, http.StatusConflict, "application_missing")
	p.addApplication()
	other := f.signIn(t, grace)
	other.addApplication()
	var first, last gen.BankCountryList
	p.get(path+"?limit=1", &first)
	if !slices.Equal(first.Items, []string{"AT"}) || first.NextCursor == nil {
		t.Fatal("wrong first page")
	}
	f.bank.SetRejectApplications(true)
	p.get(path+"?limit=1&cursor="+*first.NextCursor, &last)
	if !slices.Equal(last.Items, []string{"DE"}) || last.NextCursor != nil {
		t.Fatal("wrong cached page")
	}
	other.refused(http.MethodGet, path, nil, 422, "application_rejected")
	f.bank.SetRejectApplications(false)
	other.get(path, &last)
	if len(last.Items) != 2 {
		t.Fatal("failed discovery was cached")
	}

	var banks gen.BankList
	p.get("/v1/banks?country=DE", &banks)
	if len(banks.Items) != 3 || banks.Items[0].Bic == nil || *banks.Items[0].Bic != "STUBDEFF" {
		t.Fatal("missing BIC")
	}
	var austrian gen.BankList
	p.get("/v1/banks?country=AT", &austrian)
	if len(austrian.Items) != 1 || austrian.Items[0].Bic != nil {
		t.Fatal("unexpected BIC")
	}

	var applications gen.BankApplicationList
	p.get("/v1/bank-applications", &applications)
	p.do(http.MethodDelete, "/v1/bank-applications/"+applications.Items[0].Id.String(), nil, http.StatusNoContent, nil)
	p.refused(http.MethodGet, path, nil, http.StatusConflict, "application_missing")
	p.addApplication()
	f.bank.SetRejectApplications(true)
	p.refused(http.MethodGet, path, nil, 422, "application_rejected")

	// The browser session also lasts a day, so check the boundary at the service.
	f.clock.Advance(23 * time.Hour)
	if _, err := f.connections.Countries(t.Context(), other.me.Id, nil); err != nil {
		t.Fatal("coverage expired before a day")
	}
	f.clock.Advance(time.Hour)
	if _, err := f.connections.Countries(t.Context(), other.me.Id, nil); err == nil {
		t.Fatal("expired coverage still in use")
	}
}

func TestSyncRetriesUnreadableEntries(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.currentAccount()
	id := a.Id.String()
	p.importFile(id, csvFile([3]string{today(), "7.00", "from file"}))
	// The preexisting current account comes first in link order.
	var current string
	var mu sync.Mutex
	row := func(status, amount string) string {
		return `{"status":"` + status + `","booking_date":"` + today() + `","credit_debit_indicator":"CRDT","transaction_amount":{"amount":` + amount + `}}`
	}
	legacy := row("BOOK", `"0007.00"`)
	bad := `{"status":"BOOK","booking_date":"` + today() + `","entry_reference":"private-ref","remittance_information":["private-text"],"transaction_amount":{"amount":-876543.12345}}`
	serve := func(from, first, last string) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			if current == "" {
				current = r.URL.Path
			}
			if current != r.URL.Path {
				f.bank.ServeHTTP(w, r)
				return
			}
			q := r.URL.Query()
			if q.Get("date_from") != from || (from == "" && q.Get("strategy") != "longest") {
				t.Error("wrong retry window")
			}
			if q.Get("continuation_key") == "" {
				_, _ = io.WriteString(w, `{"transactions":[`+first+`],"continuation_key":"next"}`)
			} else {
				_, _ = io.WriteString(w, last)
			}
		})
		f.transactionPage.Store(&handler)
	}
	page := func(rows ...string) string { return `{"transactions":[` + strings.Join(rows, ",") + `]}` }
	first := legacy + "," + bad + "," + legacy + "," + row("HOLD", "8")
	serve("", first, page(row("PDNG", "false")))
	c := p.connectExisting(id)
	if c.LastRun.State != "succeeded" || c.LastRun.Inserted != len(booked(t, p))-1 || c.LastRun.Inserted < 2 {
		t.Fatal("missing bookings on either account")
	}
	check := func(count, pending, bookings int, cursor string) {
		t.Helper()
		if f.count(t, "SELECT count(*) FROM account_links WHERE account_id=$1 AND unreadable_entries=$2 AND coalesce(synced_until::text,'')=$3", a.Id, count, cursor) != 1 ||
			f.count(t, "SELECT count(*) FROM pending_transactions WHERE account_id=$1", a.Id) != pending ||
			f.count(t, "SELECT count(*) FROM transactions WHERE account_id=$1", a.Id) != bookings ||
			f.count(t, "SELECT count(*) FROM transactions WHERE account_id=$1 AND matched_key IS NOT NULL", a.Id) != 1 {
			t.Fatal("unexpected link, pending or booked state")
		}
	}
	check(2, 1, 2, "")
	hMember := f.signIn(t, grace)
	h := makeHousehold(t, p, hMember)
	p.share(a.Id, h.Id, nil)
	for _, viewer := range []*person{p, hMember} {
		var detail gen.Account
		viewer.get("/v1/accounts/"+id, &detail)
		for _, account := range []gen.Account{viewer.account(bankstub.CurrentIBAN), detail} {
			n := account.UnreadableEntries
			if viewer == p && (n == nil || *n != 2) || viewer != p && n != nil {
				t.Fatal("incorrect owner visibility")
			}
		}
	}
	logs := f.log.String()
	for _, field := range []string{`"json_type":"number"`, `"sign":"negative"`, `"whole_digits":6`, `"fraction_digits":5`, `"currency_empty":true`} {
		if !strings.Contains(logs, field) {
			t.Error("missing shape field", field)
		}
	}
	for _, secret := range []string{"private-ref", "private-text", "876543.12345"} {
		if strings.Contains(logs+p.send(http.MethodGet, "/v1/accounts/"+id, nil).Body.String()+p.send(http.MethodGet, "/v1/transactions", nil).Body.String(), secret) {
			t.Error("refused row disclosed")
		}
	}
	retry := func() {
		f.exec(t, "UPDATE sync_runs SET created_at=created_at-interval '2 days'")
		syncNow(p, c.Id.String())
	}
	serve("", row("PDNG", "9"), "null")
	retry()
	if run := p.connection().LastRun; run.ErrorCode == nil || *run.ErrorCode != "bank_response_unreadable" {
		t.Fatal("wrong failure reason")
	}
	check(2, 1, 2, "")
	if f.count(t, "SELECT count(*) FROM pending_transactions WHERE account_id=$1 AND amount=8", a.Id) != 1 {
		t.Error("interrupted snapshot replaced pending")
	}
	serve("", bad, page(legacy, legacy))
	retry()
	check(1, 0, 2, "")
	serve("", legacy, page(legacy, row("BOOK", "12")))
	retry()
	check(0, 0, 3, today())
	if p.connection().LastRun.Inserted != 1 || p.account(bankstub.CurrentIBAN).UnreadableEntries != nil {
		t.Fatal("recovery did not clear the warning or replay exactly once")
	}
	f.exec(t, "UPDATE account_links SET synced_until=$1 WHERE account_id=$2", ago(2), a.Id)
	serve(ago(9), bad, page())
	retry()
	check(1, 0, 3, ago(2))
	serve(ago(9), legacy, page(legacy, row("BOOK", "12")))
	retry()
	check(0, 0, 3, today())
}

func TestSyncRejectsRepeatedPageBeforeBooking(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	rows := `{"transactions":[{"status":"BOOK","booking_date":"` + today() + `","credit_debit_indicator":"CRDT","transaction_amount":{"amount":"7.00","currency":"EUR"}}]`
	var first sync.Once
	var path string
	serve := func(page string) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			first.Do(func() { path = r.URL.Path })
			if r.URL.Path != path {
				_, _ = io.WriteString(w, `{"transactions":[]}`)
				return
			}
			_, _ = io.WriteString(w, page)
		})
		f.transactionPage.Store(&handler)
	}

	serve(rows + `,"continuation_key":"next"}`)
	c := p.connect()
	if run := c.LastRun; run.State != "failed" || run.ErrorCode == nil || *run.ErrorCode != "bank_response_unreadable" {
		t.Fatal("expected an unreadable page failure")
	}
	if n := len(booked(t, p)); n != 1 {
		t.Errorf("after repeated page got %d bookings, want 1", n)
	}

	serve(rows + "}")
	syncNow(p, c.Id.String())
	if run := p.connection().LastRun; run.State != "succeeded" || run.Inserted != 0 {
		t.Error("clean retry should succeed without inserting another booking")
	}
	if n := len(booked(t, p)); n != 1 {
		t.Errorf("after clean retry got %d bookings, want 1", n)
	}
}

func TestManualRequestLifetime(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	path := "/v1/bank-connections/" + id + "/sync"
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			if p.send(http.MethodPost, path, nil).Code != http.StatusAccepted {
				t.Error("click refused")
			}
		})
	}
	wg.Wait()
	if f.count(t, "SELECT count(*) FROM sync_runs WHERE attended AND request_key_id IS NOT NULL AND position('CashflutTestBrowser'::bytea in request_data)=0") != 1 {
		t.Fatal("expected one sealed request")
	}
	f.exec(t, "UPDATE sync_runs SET state='running',lease_expires_at=now()-interval '1 second' WHERE attended")
	var pages, balances atomic.Int32
	inspect := func(r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/accounts/") {
			return
		}
		if r.Header.Get("Psu-Ip-Address") != "192.0.2.1" || r.Header.Get("Psu-User-Agent") != "CashflutTestBrowser" {
			t.Error("wrong browser or address")
		}
		if r.URL.Query().Get("continuation_key") != "" {
			pages.Add(1)
		}
		if strings.HasSuffix(r.URL.Path, "/balances") {
			balances.Add(1)
		}
	}
	f.hold.Store(&inspect)
	f.run(t)
	if pages.Load() == 0 || balances.Load() == 0 || p.connection().LastRun.State != "succeeded" {
		t.Fatal("reclaimed request did not read every page")
	}
	background := func(r *http.Request) {
		for k := range r.Header {
			if strings.HasPrefix(k, "Psu-") {
				t.Error("background received a browser header")
			}
		}
	}
	f.hold.Store(&background)
	f.hoursPass(t, 9)
	if queueDue(t, f, f.connections) != 1 {
		t.Fatal("not scheduled")
	}
	p.do(http.MethodPost, path, nil, http.StatusAccepted, nil)
	f.run(t)
	p.do(http.MethodPost, path, nil, http.StatusAccepted, nil)
	f.exec(t, "UPDATE sync_runs SET request_data='broken' WHERE state='queued'")
	f.run(t)
	if code := p.connection().LastRun.ErrorCode; code == nil || *code != "bank_request_data_missing" {
		t.Error("wrong failure for unreadable data")
	}
	if f.count(t, "SELECT count(*) FROM sync_runs WHERE request_data IS NOT NULL OR request_key_id IS NOT NULL") != 0 {
		t.Error("terminal data retained")
	}
}

func TestMixedAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.MixCurrencies()
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	c := p.connect()
	a := p.account(bankstub.CurrentIBAN)
	h := makeHousehold(t, p, other)
	p.share(a.Id, h.Id, map[uuid.UUID]string{p.me.Id: "25", other.me.Id: "75"})
	check := func() {
		t.Helper()
		got := p.account(bankstub.CurrentIBAN)
		if got.Id != a.Id || got.Currency != "XXX" || got.Balance != nil || got.MyBalance != nil || len(got.Balances) != 2 || len(other.accounts()) != 1 {
			t.Fatal("mixed account identity or scalar fields")
		}
		for i, b := range got.Balances {
			if b.Currency != []string{"EUR", "USD"}[i] || b.Balance == nil || b.Balance.Amount != []string{"100.0000", "40.0000"}[i] || b.MyBalance == nil || *b.MyBalance != []string{"25.00", "10.00"}[i] {
				t.Fatal("wrong balance or share")
			}
		}
		if f.count(t, "SELECT count(*) FROM additional_bank_balances") != 1 {
			t.Fatal("unexpected history size")
		}
		if len(p.forecast("household")) != 2 {
			t.Fatal("forecast missing currency")
		}
	}
	worth := p.netWorth("household", thisMonth())
	forecast := p.forecast("household")
	if len(worth) != 2 || len(forecast) != 2 {
		t.Fatal("missing currency")
	}
	for i, want := range []string{"100.00", "40.00"} {
		if len(worth[i].Months) == 0 || fixed(t, worth[i].Months[len(worth[i].Months)-1].Amount) != want || text(forecast[i].Balance) != want {
			t.Fatal("incorrect household totals")
		}
	}
	body := goalBody(p.me.PersonalSpaceId, "Travel", "500", &a.Id, "")
	body["currency"] = "USD"
	if saved := p.addGoal(body).Saved; text(saved) != "10.0000" {
		t.Fatal("wrong goal currency")
	}
	var data gen.DataExport
	p.get("/v1/exports/data", &data)
	if len(data.Accounts) != 2 {
		t.Fatal("duplicate account export")
	}
	for _, item := range data.Accounts {
		if item.Id == a.Id && (len(item.Balances) != 2 || item.Balances[0].Currency != "EUR" || item.Balances[1].Currency != "USD") {
			t.Fatal("missing history currency")
		}
	}
	csv := p.send(http.MethodGet, "/v1/exports/accounts", nil).Body.String()
	if strings.Count(csv, a.Name) != 2 || strings.Contains(csv, "XXX") {
		t.Fatal("expected one CSV row per currency")
	}
	file := camtFile("20", [2]string{ago(4), "2"})
	file.file = strings.ReplaceAll(file.file, "EUR", "USD")
	imported := p.importFile(a.Id.String(), file)
	p.undo(a.Id.String(), imported)
	check()
	syncNow(p, c.Id.String())
	check()
	if p.callback(p.authorize(c.Id.String())) != "connected" {
		t.Fatal("renewal failed")
	}
	f.run(t)
	check()
}

func TestCurrencyFallback(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	a := p.account(bankstub.CurrentIBAN)
	f.exec(t, "UPDATE accounts SET currency='XXX' WHERE id=$1", a.Id)
	got := p.get1(a.Id)
	if got.Currency != "EUR" || len(got.Balances) != 1 || got.Balance == nil || got.Balances[0].Balance == nil || !cmp.Equal(got.Balance, got.Balances[0].Balance) {
		t.Fatal("single balance did not mirror")
	}
	f.exec(t, "DELETE FROM balances WHERE account_id=$1", a.Id)
	f.exec(t, "UPDATE transactions SET currency='CAD' WHERE account_id=$1", a.Id)
	got = p.get1(a.Id)
	if got.CurrencyDefaulted != nil || got.Currency != "CAD" || got.Balance != nil || got.MyBalance != nil {
		t.Fatal("bookings cannot set a balance")
	}
	f.exec(t, "UPDATE transactions SET currency='USD' WHERE id=(SELECT id FROM transactions WHERE account_id=$1 LIMIT 1)", a.Id)
	got = p.get1(a.Id)
	if len(got.Balances) != 2 || got.Balances[0].Currency != "CAD" || got.Balances[1].Currency != "USD" || got.Balances[1].Balance != nil {
		t.Fatal("expected separate booking currencies")
	}
	f.exec(t, "DELETE FROM transactions WHERE account_id=$1", a.Id)
	got = p.get1(a.Id)
	if got.CurrencyDefaulted == nil || !*got.CurrencyDefaulted || got.Currency != "EUR" || got.Balance != nil || len(got.Balances) != 1 {
		t.Fatal("wrong empty account fallback")
	}
}

func TestMixedAccountAtListLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.MixCurrencies()
	p := f.signIn(t, ada)
	p.connect()
	a := p.account(bankstub.CurrentIBAN)
	f.exec(t, "UPDATE accounts SET name = CASE WHEN id=$1 THEN 'B' ELSE 'C' END", a.Id)
	f.exec(t, `INSERT INTO accounts (id, space_id, managed_by, name, kind, currency)
 SELECT uuidv7(), $1, $2, 'A', 'current', 'EUR' FROM generate_series(1,499)`, p.me.PersonalSpaceId, p.me.Id)
	const path = "/v1/accounts?limit=100"
	next := path
	var got []gen.Account
	for len(got) < 501 {
		var page gen.AccountList
		p.get(next, &page)
		got = append(got, page.Items...)
		if page.NextCursor == nil {
			break
		}
		if len(page.Items) != 100 || len(got) >= 501 {
			t.Fatal("unexpected account cursor")
		}
		next = path + "&cursor=" + *page.NextCursor
	}
	if len(got) != 501 || got[500].Name != "C" || got[499].Id != a.Id || len(got[499].Balances) != 2 {
		t.Fatal("mixed account was split or the following account was omitted")
	}
}

func TestMixedBalanceRollback(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.MixCurrencies()
	p := f.signIn(t, ada)
	f.exec(t, "ALTER TABLE additional_bank_balances ADD CONSTRAINT refuse_second CHECK (currency <> 'USD')")
	c := p.connect()
	if run := c.LastRun; run.State != "failed" || run.ErrorCode == nil || *run.ErrorCode != "internal" {
		t.Fatal("expected second write to fail")
	}
	a := p.account(bankstub.CurrentIBAN)
	if f.count(t, "SELECT count(*) FROM balance_history WHERE account_id=$1", a.Id) != 0 {
		t.Fatal("first balance survived a failed group")
	}
	f.exec(t, "ALTER TABLE additional_bank_balances DROP CONSTRAINT refuse_second")
	syncNow(p, c.Id.String())
	if p.connection().LastRun.State != "succeeded" || len(p.get1(a.Id).Balances) != 2 {
		t.Fatal("retry did not restore both balances")
	}
}

func TestMixedContractForecast(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.MixCurrencies()
	p := f.signIn(t, ada)
	p.connect()
	a := p.account(bankstub.CurrentIBAN)
	for _, unit := range []string{"EUR", "USD"} {
		file := camtFile("10", [2]string{monthStart(-5), "17"}, [2]string{monthStart(-4), "17"}, [2]string{monthStart(-3), "17"}, [2]string{monthStart(-2), "17"}, [2]string{monthStart(-1), "17"})
		file.file = strings.ReplaceAll(file.file, "EUR", unit)
		p.importFile(a.Id.String(), file)
		if unit == "EUR" {
			file.file = strings.ReplaceAll(file.file, bankstub.CurrentIBAN, bankstub.SavingsIBAN)
			p.importFile(p.account(bankstub.SavingsIBAN).Id.String(), file)
		}
	}
	body := contractBody(a.Id, "Paper", "7", "monthly", monthStart(1))
	body["currency"] = "USD"
	p.do(http.MethodPost, "/v1/contracts", body, http.StatusCreated, nil)
	got := p.forecast("person")
	if len(got) != 2 || got[0].Currency != "EUR" || got[1].Currency != "USD" || len(got[0].Months) < 2 || len(got[1].Months) < 2 {
		t.Fatal("missing projections")
	}
	if got[0].Months[1].Contracts != "0.00" || got[1].Months[1].Contracts != "7.00" {
		t.Fatal("contract projected in the wrong currency or more than once")
	}
}

func TestSyncSkipsUntypedBalance(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{"only untyped": "", "alongside euros": "100.0000"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.bank.UntypedBalance(want != "")
			p := f.signIn(t, ada)
			run := p.connect().LastRun
			if run == nil || run.State != "succeeded" || run.Inserted != 10 || len(booked(t, p)) != 10 {
				t.Fatal("expected a successful sync with all bookings")
			}
			a := p.account(bankstub.CurrentIBAN)
			if f.count(t, "SELECT count(*) FROM transactions WHERE account_id=$1", a.Id) != 7 {
				t.Fatal("missing bookings on the current account")
			}
			if a.Currency != "EUR" || len(a.Balances) != 1 || p.balance(a.Id) != want {
				t.Fatal("unexpected balance after skipping an untyped amount")
			}
		})
	}
}

func refuseEnd(r *http.Request) {
	if r.Method == http.MethodDelete {
		panic(http.ErrAbortHandler)
	}
}

func failActivation(t *testing.T, f *fixture) {
	t.Helper()
	f.exec(t, `CREATE FUNCTION refuse_activation() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN RAISE EXCEPTION 'activation refused'; END $$;
 CREATE TRIGGER refuse_activation BEFORE UPDATE OF session_id ON bank_connections FOR EACH ROW EXECUTE FUNCTION refuse_activation()`)
}

func TestSessionCleanupAfterRestart(t *testing.T) {
	for _, result := range []string{"connected", "failed"} {
		t.Run(result, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			c := p.connect()
			f.exec(t, "CREATE TABLE original AS SELECT session_id FROM bank_connections")
			if result == "failed" {
				failActivation(t, f)
			}
			down := refuseEnd
			f.hold.Store(&down)
			if got := p.callback(p.authorize(c.Id.String())); got != result {
				t.Fatal(got)
			}
			unchanged := f.count(t, "SELECT count(*) FROM bank_connections JOIN original USING(session_id)") == 1
			if unchanged != (result == "failed") || f.bank.OpenSessions() != 2 || f.count(t, "SELECT count(*) FROM pending_bank_sessions WHERE session_id IS NOT NULL") != 1 {
				t.Fatal("renewal lost a consent")
			}
			f.restartWorker()
			retried := make(chan struct{})
			var calls atomic.Int32
			retry := func(r *http.Request) {
				if r.Method != http.MethodDelete {
					return
				}
				switch calls.Add(1) {
				case 2:
					close(retried)
				case 1:
					f.clock.Advance(time.Minute)
					refuseEnd(r)
				}
			}
			f.hold.Store(&retry)
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			done := make(chan struct{})
			go func() { defer close(done); f.worker.Run(ctx) }()
			select {
			case <-retried:
			case <-ctx.Done():
				t.Fatal("worker never retried")
			}
			for f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 0 {
				if ctx.Err() != nil {
					t.Fatal("retry not acknowledged")
				}
			}
			cancel()
			<-done
			if calls.Load() < 2 || f.bank.OpenSessions() != 1 || f.bank.EndedSessions() != 1 || f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 0 {
				t.Fatal("startup and periodic cleanup did not converge")
			}
			f.run(t)
			syncNow(p, c.Id.String())
			if got := p.connection(); got.State != "active" || got.LastRun.State != "succeeded" {
				t.Fatal("surviving consent cannot sync")
			}
		})
	}
}

func TestPendingConsentKeepsApplication(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	down := refuseEnd
	f.hold.Store(&down)
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	f.hold.Store(nil)
	p.do(http.MethodDelete, "/v1/bank-connections/"+c.Id.String(), nil, 204, nil)
	var apps gen.BankApplicationList
	p.get("/v1/bank-applications", &apps)
	path := "/v1/bank-applications/" + apps.Items[0].Id.String()
	p.refused(http.MethodDelete, path, nil, 409, "application_in_use")
	if err := f.connections.CleanupSessions(t.Context()); err != nil || f.bank.OpenSessions() != 0 {
		t.Fatal("cleanup after removal", err)
	}
	p.do(http.MethodDelete, path, nil, 204, nil)
}

type callbackProvider struct {
	bank.Provider
	create func(context.Context, bank.Client, string) (bank.Session, error)
}

func (p callbackProvider) Client(c bank.Credentials) (bank.Client, error) {
	client, err := p.Provider.Client(c)
	return callbackClient{client, p.create}, err
}

type callbackClient struct {
	bank.Client
	create func(context.Context, bank.Client, string) (bank.Session, error)
}

func (c callbackClient) CreateSession(ctx context.Context, code string) (bank.Session, error) {
	return c.create(ctx, c.Client, code)
}

func TestCallbackReturnsSameSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	provider := returningActiveSession(t, f, c.Id, func() {})
	service := connection.New(connection.Options{Provider: provider, Pool: f.pool, Cipher: f.cipher, Now: f.clock.Now})
	for _, want := range []string{"connected", "failed"} {
		if want == "failed" {
			failActivation(t, f)
		}
		q := p.authorize(c.Id.String()).Query()
		got, err := service.Finish(t.Context(), p.me.Id, q.Get("state"), q.Get("code"))
		if got != want || (err != nil) != (want == "failed") || f.bank.EndedSessions() != 0 || f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 0 {
			t.Fatalf("same session: %s, %v", got, err)
		}
	}
}

func returningActiveSession(t *testing.T, f *fixture, id uuid.UUID, pause func()) callbackProvider {
	t.Helper()
	var sealed []byte
	var key string
	if err := f.owner.QueryRow(t.Context(), "SELECT session_id,key_id FROM bank_connections WHERE id=$1", id).Scan(&sealed, &key); err != nil {
		t.Fatal(err)
	}
	active, err := f.cipher.Open(sealed, key, connection.SessionContext(id))
	if err != nil {
		t.Fatal(err)
	}
	return callbackProvider{f.provider, func(context.Context, bank.Client, string) (bank.Session, error) {
		pause()
		return bank.Session{ID: active}, nil
	}}
}

func TestOverlappingConsentCallbacks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	started, respond := make(chan struct{}), make(chan struct{})
	provider := returningActiveSession(t, f, c.Id, func() {
		close(started)
		<-respond
	})
	service := connection.New(connection.Options{Provider: provider, Pool: f.pool, Cipher: f.cipher, Now: f.clock.Now})
	first := p.authorize(c.Id.String()).Query()
	late := make(chan error, 1)
	go func() {
		_, err := service.Finish(t.Context(), p.me.Id, first.Get("state"), first.Get("code"))
		late <- err
	}()
	select {
	case <-started:
	case err := <-late:
		t.Fatal("first exchange never started", err)
	}

	deleting, release := make(chan struct{}), make(chan struct{})
	var paused atomic.Bool
	hold := func(r *http.Request) {
		if r.Method == http.MethodDelete && paused.CompareAndSwap(false, true) {
			close(deleting)
			<-release
		}
	}
	f.hold.Store(&hold)
	second := p.authorize(c.Id.String()).Query()
	renewed := make(chan error, 1)
	go func() {
		_, err := f.connections.Finish(t.Context(), p.me.Id, second.Get("state"), second.Get("code"))
		renewed <- err
	}()
	select {
	case <-deleting:
	case err := <-renewed:
		close(respond)
		t.Fatal("renewal never retired the first session", err)
	}
	third := p.authorize(c.Id.String()).Query()
	_, blocked := f.connections.Finish(t.Context(), p.me.Id, third.Get("state"), third.Get("code"))
	close(respond)
	err := <-late
	close(release)
	if !errors.Is(blocked, connection.ErrRevocation) {
		t.Error("exchange started during retirement", blocked)
	}
	if renewalErr := <-renewed; renewalErr != nil || err == nil {
		t.Fatal("only the newer consent should activate", renewalErr, err)
	}
	if f.bank.OpenSessions() != 1 || f.bank.EndedSessions() != 1 || f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 0 {
		t.Fatal("overlapping callbacks lost a retirement")
	}
	f.run(t)
	syncNow(p, c.Id.String())
	if got := p.connection(); got.State != "active" || got.LastRun.State != "succeeded" {
		t.Fatal("renewed consent cannot sync")
	}
}

func TestCanceledCallbackStagesConsent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	respond := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Commit at the bank, then cancel the browser before sending any bytes.
		response := httptest.NewRecorder()
		f.bank.ServeHTTP(response, r)
		cancel()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(response.Code)
		_, _ = w.Write(response.Body.Bytes())
	})
	f.sessionResponse.Store(&respond)
	down := refuseEnd
	f.hold.Store(&down)
	q := p.authorize(c.Id.String()).Query()
	got, err := f.connections.Finish(ctx, p.me.Id, q.Get("state"), q.Get("code"))
	if err == nil || got != "failed" || f.bank.OpenSessions() != 2 || f.count(t, "SELECT count(*) FROM pending_bank_sessions WHERE session_id IS NOT NULL") != 1 {
		t.Fatal("cancellation lost consent")
	}
	f.hold.Store(nil)
	if err := f.connections.CleanupSessions(t.Context()); err != nil || f.bank.OpenSessions() != 1 || f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 0 {
		t.Fatal("cancellation cleanup", err)
	}
}

func TestAbandonedSessionStaging(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	q := p.authorize(c.Id.String()).Query()
	client, app, err := f.connections.Client(t.Context(), p.me.Id, nil)
	if err != nil {
		t.Fatal(err)
	}
	session, err := client.CreateSession(t.Context(), q.Get("code"))
	if err != nil {
		t.Fatal(err)
	}
	sealed, key, err := f.cipher.Seal(session.ID, connection.SessionContext(c.Id))
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, `INSERT INTO pending_bank_sessions(user_id,bank_application_id,bank_connection_id,session_id,key_id,due_at)
 VALUES ($1,$2,$3,$4,$5,now()), ($1,$2,$3,NULL,NULL,now()), ($1,$2,$3,NULL,NULL,now()+interval '1 hour'),
 ($1,$2,$3,'unreadable','old',now())`, p.me.Id, app, c.Id, sealed, key)
	if err := f.connections.CleanupSessions(t.Context()); !errors.Is(err, connection.ErrConsentUnreadable) {
		t.Fatal("expected unreadable consent", err)
	}
	if f.bank.OpenSessions() != 1 || f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 2 || f.count(t, "SELECT count(*) FROM pending_bank_sessions WHERE session_id IS NULL AND due_at>now()") != 1 {
		t.Fatal("wrong sessions retained")
	}
	syncNow(p, c.Id.String())
	if p.connection().LastRun.State != "succeeded" {
		t.Fatal("active consent was ended")
	}
}

func TestBookingDetailsStayOffTheList(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	var incoming, outgoing bool
	for _, row := range booked(t, p) {
		if row.BankDetails != nil {
			t.Fatal("list returned bank details")
		}
		if row.CounterpartyName == "" {
			continue
		}
		var detail gen.Transaction
		p.get("/v1/transactions/"+row.Id.String(), &detail)
		if detail.BankDetails == nil {
			t.Fatal("missing bank details")
		}
		party := detail.BankDetails.DebtorName
		if strings.HasPrefix(row.Amount, "-") {
			party = detail.BankDetails.CreditorName
			outgoing = true
		} else {
			incoming = true
		}
		if party == nil || *party != row.CounterpartyName {
			t.Fatal("wrong party on booking")
		}
	}
	if !incoming || !outgoing {
		t.Fatal("need both booking directions")
	}
	id := booked(t, p)[0].Id
	sealed, key, err := f.cipher.SealBytes([]byte(`{"original_amount":{"amount":"45.00","currency":"USD"},"note":"private"}`), "transaction:"+id.String())
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, "UPDATE transactions SET amount=-34,currency='EUR',raw_payload=$2,key_id=$3,purpose='foreignpurchase' WHERE id=$1", id, sealed, key)
	var list gen.TransactionList
	p.get("/v1/transactions?q=foreignpurchase&reporting=EUR", &list)
	if len(list.Items) != 1 || list.Items[0].BankDetails != nil {
		t.Fatal("unexpected list details")
	}
	var detail gen.Transaction
	p.get("/v1/transactions/"+id.String()+"?reporting=EUR", &detail)
	for _, entry := range []gen.Transaction{list.Items[0], detail} {
		if entry.AmountEur == nil || *entry.AmountEur != "-34.00" || entry.OriginalAmount == nil || *entry.OriginalAmount != "45.00" || entry.OriginalCurrency == nil || *entry.OriginalCurrency != "USD" {
			t.Fatal("booked valuation or original pair differs")
		}
	}
}

func TestSeparateBankAccesses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	first := p.connect()
	var app gen.BankApplication
	p.do(http.MethodPost, "/v1/bank-applications", map[string]any{"name": "Second", "application_id": "second", "private_key": f.key}, 201, &app)
	other := f.signIn(t, grace)
	for _, id := range []uuid.UUID{app.Id, uuid.New()} {
		other.refused(http.MethodGet, "/v1/banks?country=DE&bank_application_id="+id.String(), nil, 404, "not_found")
		other.refused(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": bankstub.BankCountry, "bank_application_id": id}, 404, "not_found")
	}
	p.refused(http.MethodGet, "/v1/banks?country=DE", nil, 409, "application_missing")
	p.do(http.MethodPatch, "/v1/bank-applications/"+app.Id.String(), map[string]any{"name": "Joint"}, 204, nil)
	var second gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": bankstub.BankCountry, "bank_application_id": app.Id}, 201, &second)
	var expected atomic.Pointer[string]
	var calls, revoked atomic.Int32
	var reject atomic.Bool
	observe := func(r *http.Request) {
		if r.URL.Path == "/authorize" {
			return
		}
		header := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
		raw, err := base64.RawURLEncoding.DecodeString(header[0])
		var key struct {
			Kid string `json:"kid"`
		}
		if err != nil || json.Unmarshal(raw, &key) != nil || key.Kid != *expected.Load() {
			t.Error("wrong credentials for bank request")
		}
		calls.Add(1)
		if r.Method == http.MethodDelete {
			revoked.Add(1)
			if reject.Load() {
				refuseEnd(r)
			}
		}
	}
	f.hold.Store(&observe)
	for _, c := range []gen.BankConnection{second, first} {
		key := "app-" + p.me.Name
		if c.Id == second.Id {
			key = "second"
		}
		expected.Store(&key)
		calls.Store(0)

		if p.callback(p.authorize(c.Id.String())) != "connected" {
			t.Fatal("consent failed")
		}
		f.run(t)
		if calls.Load() == 0 {
			t.Fatal("no bank requests")
		}
	}
	var apps gen.BankApplicationList
	p.get("/v1/bank-applications", &apps)
	if len(apps.Items) != 2 || apps.Items[1].Name != "Joint" || apps.Items[0].ConnectionCount != 1 || apps.Items[1].ConnectionCount != 1 {
		t.Fatal("wrong access labels or counts")
	}
	if f.count(t, "SELECT count(DISTINCT bank_connection_id) FROM account_links") != 2 || f.count(t, "SELECT count(*) FROM (SELECT external_id FROM accounts WHERE external_id IS NOT NULL GROUP BY external_id HAVING count(*)=2) repeated") == 0 {
		t.Fatal("renewing one access must keep the other accounts separate")
	}
	for i, c := range []gen.BankConnection{first, second} {
		expected.Store(&apps.Items[i].ApplicationId)
		revoked.Store(0)
		reject.Store(true)
		if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
			t.Fatal(got)
		}
		if revoked.Load() == 0 || f.count(t, "SELECT count(*) FROM pending_bank_sessions WHERE bank_application_id=$1 AND session_id IS NOT NULL", apps.Items[i].Id) != 1 {
			t.Fatal("wrong deferred cleanup")
		}
		reject.Store(false)
		f.exec(t, "UPDATE pending_bank_sessions SET due_at=now()-interval '1 minute'")
		if err := f.connections.CleanupSessions(t.Context()); err != nil {
			t.Fatal(err)
		}
		if f.count(t, "SELECT count(*) FROM pending_bank_sessions WHERE session_id IS NOT NULL") != 0 {
			t.Fatal("pending cleanup remains")
		}
		f.run(t)
		revoked.Store(0)
		p.do(http.MethodDelete, "/v1/bank-connections/"+c.Id.String(), nil, 204, nil)
		if revoked.Load() == 0 || f.bank.OpenSessions() != 1-i {
			t.Fatal("wrong access revoked")
		}
		p.do(http.MethodDelete, "/v1/bank-applications/"+apps.Items[i].Id.String(), nil, 204, nil)
	}
}

func TestAccountSwitchIsPrivate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	c := p.connect()
	a := p.account(bankstub.CurrentIBAN)
	h := makeHousehold(t, p, other)
	p.share(a.Id, h.Id, nil)
	path := "/v1/accounts/" + a.Id.String() + "/enabled"
	body := map[string]any{"enabled": false, "connection_id": uuid.New()}
	p.refused(http.MethodPut, path, body, 404, "not_found")
	body["connection_id"] = c.Id
	if got := f.send(t, call{method: http.MethodPut, path: path, body: body, cookie: p.cookies, origin: appURL}); got.Code != 403 {
		t.Fatal("missing CSRF accepted", got.Code)
	}
	other.refused(http.MethodPut, path, body, 404, "not_found")
	for range 2 {
		p.do(http.MethodPut, path, body, 204, nil)
	}
	syncNow(p, c.Id.String())
	for _, viewer := range []*person{p, other} {
		var rows gen.AccountList
		viewer.get("/v1/accounts?connections=true", &rows)
		found := slices.ContainsFunc(rows.Items, func(item gen.Account) bool { return item.Id == a.Id && item.Enabled != nil && !*item.Enabled })
		if found != (viewer == p) {
			t.Fatal("wrong management visibility")
		}
		viewer.refused(http.MethodGet, "/v1/accounts/"+a.Id.String(), nil, 404, "not_found")
	}
	body["enabled"] = true
	p.do(http.MethodPut, path, body, 204, nil)
	if !p.get1(a.Id).Connected {
		t.Fatal("lost the account link")
	}
}

func (p *person) switchAccount(id, parent uuid.UUID, enabled bool) {
	p.t.Helper()
	p.do(http.MethodPut, "/v1/accounts/"+id.String()+"/enabled", map[string]any{"connection_id": parent, "enabled": enabled}, 204, nil)
}

func TestDisabledConnectionsDoNotStarveScheduling(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	active := p.account(bankstub.CurrentIBAN).Id
	for _, a := range p.accounts() {
		p.switchAccount(a.Id, c.Id, false)
	}
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	if f.count(t, "SELECT count(*) FROM sync_runs WHERE state='queued'") != 0 {
		t.Fatal("renewal queued a disabled connection")
	}
	f.exec(t, `WITH connections AS (
		INSERT INTO bank_connections(id,user_id,bank_application_id,bank_name,bank_country,state,session_id,key_id)
		SELECT uuidv7(),user_id,bank_application_id,bank_name,bank_country,'active',session_id,key_id
		FROM bank_connections CROSS JOIN generate_series(1,100) WHERE id=$1 RETURNING id,user_id
	), accounts_added AS (
		INSERT INTO accounts(id,space_id,managed_by,name,kind,currency,enabled)
		SELECT c.id,a.space_id,c.user_id,'Hidden','current','EUR',false FROM connections c
		CROSS JOIN (SELECT space_id FROM accounts LIMIT 1) a RETURNING id,managed_by
	)
	INSERT INTO account_links(id,user_id,bank_connection_id,account_id,provider_uid)
	SELECT uuidv7(),managed_by,id,id,'hidden' FROM accounts_added`, c.Id)
	p.switchAccount(active, c.Id, true)
	f.exec(t, "UPDATE sync_runs SET created_at=now()-interval '2 days'")
	if err := f.connections.QueueDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "SELECT count(*) FROM sync_runs WHERE state='queued' AND bank_connection_id=$1", c.Id) != 1 {
		t.Fatal("active connection starved")
	}
}

func TestDisableDuringBankRead(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, 201, &c)
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	a, b := p.account(bankstub.CurrentIBAN), p.account(bankstub.SavingsIBAN)
	f.pauseBankRead(t, func(r *http.Request) bool { return strings.HasSuffix(r.URL.Path, "/transactions") }, func() {
		p.switchAccount(a.Id, c.Id, false)
	})
	if f.count(t, "SELECT count(*) FROM account_links WHERE account_id=$1 AND synced_until IS NULL", a.Id) != 1 ||
		f.count(t, "SELECT count(*) FROM balances WHERE account_id=$1", a.Id) != 0 ||
		f.count(t, "SELECT count(*) FROM transactions WHERE account_id=$1", a.Id) != 0 {
		t.Fatal("disabled account changed")
	}
	if f.count(t, "SELECT count(*) FROM transactions WHERE account_id=$1", b.Id) == 0 {
		t.Fatal("sibling did not sync")
	}
}

func (p *person) bankBooking(connection uuid.UUID, account int, name, amount string) gen.Transaction {
	p.t.Helper()
	if err := p.f.bank.AddTransaction(account, bankstub.Entry{Reference: name, Amount: amount, Counterparty: name}); err != nil {
		p.t.Fatal(err)
	}
	syncNow(p, connection.String())
	for _, row := range p.transactions("") {
		if row.CounterpartyName == name {
			return row
		}
	}
	p.t.Fatal("missing bank booking")
	return gen.Transaction{}
}

func TestAccessAndAccountPages(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	f.exec(t, `INSERT INTO bank_applications(id,user_id,provider,application_id,private_key,key_id)
		SELECT uuidv7(),user_id,provider,n::text,private_key,key_id FROM bank_applications CROSS JOIN generate_series(1,201) n`)
	f.exec(t, `INSERT INTO accounts(id,space_id,managed_by,name,kind,currency)
		SELECT uuidv7(),space_id,managed_by,'Same','current','EUR' FROM accounts CROSS JOIN generate_series(1,201) n WHERE iban=$1`, bankstub.CurrentIBAN)
	for path, want := range map[string]int{"/v1/bank-applications": 202, "/v1/accounts": 203} {
		seen := map[uuid.UUID]bool{}
		url := path + "?limit=50"
		for {
			var page struct {
				Items []struct{ ID uuid.UUID }
				Next  *string `json:"next_cursor"`
			}
			p.get(url, &page)
			if len(page.Items) > 50 {
				t.Fatal("oversized page")
			}
			for _, row := range page.Items {
				if seen[row.ID] {
					t.Fatal("duplicate page entry")
				}
				seen[row.ID] = true
			}
			if page.Next == nil {
				break
			}
			url = path + "?limit=50&cursor=" + *page.Next
		}
		if len(seen) != want {
			t.Fatalf("missing items from %s: %d", path, len(seen))
		}
	}
	var exported gen.DataExport
	p.get("/v1/exports/data", &exported)
	if len(exported.BankApplications) != 202 || len(exported.Accounts) != 203 {
		t.Fatal("incomplete export", len(exported.BankApplications), len(exported.Accounts))
	}
}
