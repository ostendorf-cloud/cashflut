// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/depot"
	"github.com/ostendorf-cloud/cashflut/internal/parqetstub"
)

// addDepot adds a depot connection without a consent.
func (p *person) addDepot(client string) string {
	p.t.Helper()
	var c gen.DepotConnection
	p.do(http.MethodPost, "/v1/depot-connections", map[string]any{"client_id": client}, http.StatusCreated, &c)
	if c.State != gen.DepotPending || c.ClientId != client || len(c.Links) != 0 {
		p.t.Fatalf("%+v", c)
	}
	return c.Id.String()
}

// authorizeDepot starts the consent and follows the stub to its redirect.
func (p *person) authorizeDepot(id string) *url.URL {
	p.t.Helper()
	var a gen.Authorization
	p.do(http.MethodPost, "/v1/depot-connections/"+id+"/authorize", map[string]any{"locale": "de-DE"}, http.StatusOK, &a)
	return redirect(p.t, a.AuthorizationUrl)
}

func (p *person) depotCallback(back *url.URL) string {
	p.t.Helper()
	rec := p.f.send(p.t, call{method: http.MethodGet, path: back.RequestURI(), cookie: p.cookies})
	to, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || to.Path != "/de-DE/connections" {
		p.t.Fatalf("callback = %d to %s", rec.Code, rec.Header().Get("Location"))
	}
	if q := to.Query(); len(q) != 1 || !q.Has("depot") {
		p.t.Errorf("the page gets %v", q)
	}
	return to.Query().Get("depot")
}

// connectDepot adds a depot connection with a consent, and returns its ID and path.
func (p *person) connectDepot(client string, portfolios ...parqetstub.Portfolio) (id, path string) {
	p.t.Helper()
	p.f.parqet.Set(client, portfolios...)
	id = p.addDepot(client)
	if got := p.depotCallback(p.authorizeDepot(id)); got != depot.Connected {
		p.t.Fatalf("result = %s, log: %s", got, p.f.log)
	}
	return id, "/v1/depot-connections/" + id
}

func (p *person) depot(path string) gen.DepotConnection {
	p.t.Helper()
	var c gen.DepotConnection
	p.get(path, &c)
	return c
}

func partOf(portfolio, part, kind string) map[string]any {
	return map[string]any{"portfolio_id": portfolio, "part_id": part, "kind": kind}
}

// readDepots runs every depot read that is due.
func (f *fixture) readDepots(t *testing.T) {
	t.Helper()
	for {
		worked, err := f.depots.Once(context.WithoutCancel(t.Context()))
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			return
		}
	}
}

// refresh asks for a read and runs it.
func (p *person) refresh(path string) {
	p.t.Helper()
	p.do(http.MethodPost, path+"/sync", nil, http.StatusAccepted, nil)
	p.f.readDepots(p.t)
}

// pass moves the clock. The sessions of the people go with it.
func (f *fixture) pass(t *testing.T, d time.Duration) {
	t.Helper()
	f.clock.Advance(d)
	f.exec(t, "UPDATE accounts_go.sessions SET expires_at = expires_at + make_interval(secs => $1)", d.Seconds())
}

func stock(id, value, quotedAt string) parqetstub.Holding {
	return parqetstub.Holding{
		ID: id, Type: "security", Name: "Stock " + id, ISIN: "US0000000002", Shares: "1.2345678", PurchasePrice: "80.5",
		Price: "81.0001", Value: value, Gain: "-0.5", QuotedAt: quotedAt,
	}
}

func cash(id, name, value string) parqetstub.Holding {
	return parqetstub.Holding{ID: id, Type: "cash", Name: name, Value: value, Shares: value}
}

func (c *clock) quote() string { return c.Now().Add(-time.Hour).Format(time.RFC3339) }

func (p *person) total(view string) (string, gen.NetWorthMonth) {
	p.t.Helper()
	got := p.netWorth(view, p.f.clock.Now().Format("2006-01"))
	if len(got) != 1 {
		p.t.Fatalf("%+v", got)
	}
	last := got[0].Months[len(got[0].Months)-1]
	return fixed(p.t, last.Amount), last
}

func (p *person) valuation(id uuid.UUID) (string, gen.Valuation) {
	p.t.Helper()
	a := p.get1(id)
	if a.Valuation == nil {
		p.t.Fatal("no valuation")
	}
	if a.Balance == nil {
		return "null", *a.Valuation
	}
	return fixed(p.t, a.Balance.Amount), *a.Valuation
}

func (p *person) worthOf(id uuid.UUID, amount string, availability gen.ValuationAvailability, reasons ...gen.StaleReason) {
	p.t.Helper()
	got, v := p.valuation(id)
	if got != amount || v.Availability != availability || !slices.Equal(v.StaleReasons, reasons) {
		p.t.Errorf("value %s, %+v, want %s %s %v", got, v, amount, availability, reasons)
	}
}

// The case of the plan: two connections, the bank cash of Trade Republic once, and what a refresh, a
// new day, a failure and an unlink change.
func TestDepotsReconcile(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC))
	p := f.signIn(t, ada)
	p.manualAccount("Trade Republic", "current", "50")
	previousMonth := f.clock.Now().AddDate(0, -1, 0).Format("2006-01")
	before := p.netWorth("person", previousMonth)
	tr := parqetstub.Portfolio{ID: "tr", Name: "TR", Currency: "EUR", Broker: "traderepublic", Holdings: []parqetstub.Holding{
		stock("a", "60.25", f.clock.quote()), stock("b", "39.75", f.clock.quote()), cash("c", "Reference account", "50"),
		{ID: "sold", Type: "security", Name: "Sold", Value: "999", Sold: true},
	}}
	sc := parqetstub.Portfolio{
		ID: "sc", Name: "SC", Currency: "EUR", Broker: "scalablecapital", SubAccounts: map[string]string{"sc::other": "Other Positions"},
		Holdings: []parqetstub.Holding{stock("d", "200", f.clock.quote()), cash("e", "", "40"), cash("f", "Tagesgeld", "30")},
	}
	sc.Holdings[2].SubAccount = "sc::other"
	_, first := p.connectDepot("client-tr", tr)
	_, second := p.connectDepot("client-sc", sc)

	var found gen.DepotPortfolioList
	p.get(first+"/portfolios", &found)
	if len(found.Items) != 1 || len(found.Items[0].Parts) != 2 {
		t.Fatalf("%+v", found)
	}
	if parts := found.Items[0].Parts; *parts[0].Amount != "100.0000" || parts[0].Positions != 2 || parts[0].ExcludedByDefault || parts[1].ExcludedByDefault || parts[1].Id != "cash:c" {
		t.Errorf("parts of Trade Republic: %+v", parts)
	}
	p.get(second+"/portfolios", &found)
	if parts := found.Items[0].Parts; len(parts) != 3 || parts[1].ExcludedByDefault || parts[2].Name != "Tagesgeld" || parts[2].SubAccount != "Other Positions" {
		t.Errorf("parts of Scalable Capital: %+v", parts)
	}
	c := p.depot(second)
	if len(c.Links) != 3 || len(p.depot(first).Links) != 2 {
		t.Fatal("missing automatic links")
	}
	scDepot := p.get1(c.Links[0].AccountId)
	savings := p.get1(c.Links[2].AccountId)
	if savings.Kind != "current" {
		t.Fatal("cash kind was inferred from a label")
	}
	want := func(amount string) {
		t.Helper()
		if got, _ := p.total("person"); got != amount {
			t.Errorf("total %s, want %s", got, amount)
		}
		// The past stays, and so do the accounts.
		if diff := cmp.Diff(before, p.netWorth("person", previousMonth)); diff != "" {
			t.Errorf("the month before the link changed:\n%s", diff)
		}
		if len(p.accounts()) != 6 {
			t.Errorf("%d accounts", len(p.accounts()))
		}
	}
	want("470.00")
	f.exec(t, "UPDATE accounts SET institution_name=NULL,institution_country=NULL WHERE id=$1", savings.Id)
	f.exec(t, "UPDATE accounts SET institution_name='Example Bank' WHERE id=$1", scDepot.Id)
	for _, kind := range []string{"fixed_term", "savings"} {
		p.do(http.MethodPatch, "/v1/accounts/"+savings.Id.String(), map[string]any{"kind": kind}, 200, nil)
	}
	p.refresh(first)
	p.refresh(second)
	p.refresh(second)
	if got := p.get1(savings.Id); got.Kind != "savings" || got.Valuation == nil || !got.Valuation.Linked || got.Institution == nil || got.Institution.Name != "Scalable Capital" || got.Institution.Country != "DE" {
		t.Fatal("cash classification or broker missing after refresh")
	}
	if got := p.get1(scDepot.Id); got.Institution == nil || got.Institution.Name != "Example Bank" {
		t.Fatal("existing institution changed")
	}
	want("470.00")
	if n := f.count(t, "SELECT count(*) FROM depot_valuations"); n > 8 {
		t.Errorf("%d snapshots", n)
	}

	// Another day adds a snapshot, and the one before stays.
	f.pass(t, 24*time.Hour)
	sc.Holdings[0] = stock("d", "210.5", f.clock.quote())
	f.parqet.Set("client-sc", sc)
	f.readDepots(t)
	if n := f.count(t, "SELECT count(DISTINCT as_of) FROM depot_valuations WHERE account_id = $1", scDepot.Id); n < 2 {
		t.Errorf("%d days", n)
	}
	want("480.50")

	// A holding without a value publishes no sum: the last complete one stays and is old.
	f.pass(t, 24*time.Hour)
	broken := sc
	broken.Holdings = append(slices.Clone(sc.Holdings), stock("g", "", f.clock.quote()))
	f.parqet.Set("client-sc", broken)
	f.readDepots(t)
	want("480.50")
	p.worthOf(scDepot.Id, "210.50", gen.ValueStale, gen.StaleReadFailed)
	p.worthOf(savings.Id, "30.00", gen.ValueAvailable)
	if _, last := p.total("person"); *last.AccountsStale != 1 || last.AccountsMissing != 0 {
		t.Errorf("%+v", last)
	}
	if c := p.depot(second); c.State != gen.DepotActive || len(c.Links) != 3 || c.LastSuccessAt == nil || !c.LastSuccessAt.Before(*c.LastAttemptAt) {
		t.Errorf("%+v", c)
	}

	// After the link ended, the last value stands until a new balance replaces it.
	p.refused(http.MethodPut, "/v1/accounts/"+scDepot.Id.String()+"/balance", map[string]any{"amount": "1", "date": f.clock.Now().Format("2006-01-02")}, 409, "account_depot_linked")
	p.do(http.MethodDelete, second, nil, 204, nil)
	want("480.50")
	if got, v := p.valuation(scDepot.Id); got != "210.50" || v.Linked || v.Source != gen.ValueSourceDepot || v.Availability != gen.ValueAvailable {
		t.Errorf("after the end: %s %+v", got, v)
	}
	p.do(http.MethodPut, "/v1/accounts/"+scDepot.Id.String()+"/balance", map[string]any{"amount": "300", "date": f.clock.Now().Format("2006-01-02")}, 200, nil)
	p.worthOf(scDepot.Id, "300.00", gen.ValueAvailable)
	want("570.00")
	f.pass(t, 24*time.Hour)
	f.readDepots(t)
	p.worthOf(scDepot.Id, "300.00", gen.ValueAvailable)
}

func TestDepotPositions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)

	odd := stock("odd", "1e2", "")
	odd.Shares, odd.Gain, odd.PurchasePrice = "1.5e-7", "", ""
	foreign := stock("us", "200.10", f.clock.quote())
	foreign.OriginalCurrency = "USD"
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{odd, foreign}})
	a := p.get1(p.depot(path).Links[0].AccountId)
	var got gen.DepotPositionList
	p.get("/v1/accounts/"+a.Id.String()+"/positions", &got)
	if len(got.Items) != 2 {
		t.Fatalf("%+v", got)
	}
	us, small := got.Items[0], got.Items[1]
	if us.Name != "Stock us" || *us.Isin != "US0000000002" || *us.Shares != "1.2345678" || *us.CurrentPrice != "81.0001" || us.Value != "200.1" ||
		*us.Gain != "-0.5" || *us.QuoteCurrency != "USD" || us.QuotedAt == nil {
		t.Errorf("%+v", us)
	}
	if *small.Shares != "0.00000015" || small.Value != "100" || small.Gain != nil || small.PurchasePrice != nil || small.QuotedAt != nil {
		t.Errorf("%+v", small)
	}
	// One unknown price time makes the oldest one unknown, and Parqet never says when it read the broker.
	if v := got.Valuation; v.QuotedAt != nil || v.BrokerReadAt != nil || v.FetchedAt == nil || !v.Linked {
		t.Errorf("%+v", v)
	}
	p.get("/v1/accounts/"+a.Id.String()+"/positions?limit=1", &got)
	if len(got.Items) != 1 || got.NextCursor == nil {
		t.Fatalf("%+v", got)
	}
	p.get("/v1/accounts/"+a.Id.String()+"/positions?limit=1&cursor="+*got.NextCursor, &got)
	if len(got.Items) != 1 || got.NextCursor != nil {
		t.Errorf("%+v", got)
	}

	// Sold out is worth zero for sure, which is not the same as unknown.
	f.parqet.Set("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{{ID: "us", Type: "security", Value: "0", Sold: true}}})
	p.refresh(path)
	p.worthOf(a.Id, "0.00", gen.ValueAvailable)
	p.get("/v1/accounts/"+a.Id.String()+"/positions", &got)
	if len(got.Items) != 0 {
		t.Errorf("%+v", got.Items)
	}
}

func TestOldDepotValues(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)

	quote := f.clock.quote()
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", quote)}})
	a := p.get1(p.depot(path).Links[0].AccountId)
	p.worthOf(a.Id, "10.00", gen.ValueAvailable)
	// Five days without a read, then a read with the same old price.
	f.pass(t, 5*24*time.Hour)
	p.worthOf(a.Id, "10.00", gen.ValueStale, gen.StaleReadMissed, gen.StaleQuoteOld)
	f.readDepots(t)
	p.worthOf(a.Id, "10.00", gen.ValueStale, gen.StaleQuoteOld)
	got := p.netWorth("person", f.clock.Now().Format("2006-01"))[0]
	if *got.AccountsStale != 1 || got.Accounts[0].Valuation.Availability != gen.ValueStale {
		t.Errorf("%+v", got)
	}
}

func TestDepotLinkRules(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, p, other)
	second := p.manualAccount("Two", "depot", "2")
	current := p.manualAccount("Current", "current", "3")
	portfolio := parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{
		stock("a", "10", ""), cash("c", "", "5"), {ID: "usd", Type: "cash", Value: "7", Currency: "USD"}, {ID: "locked", Type: "cash", Value: "1", Locked: true},
	}}
	_, path := p.connectDepot("client", portfolio)
	put := path + "/links/"
	securities := partOf("p", "securities", "securities")
	first := p.get1(p.depot(path).Links[0].AccountId)
	links := func() int { return f.count(t, "SELECT count(*) FROM depot_links") }
	// The same again asks nobody and changes nothing.
	asked := len(f.parqet.Requests())
	p.do(http.MethodPut, put+first.Id.String(), securities, 200, nil)
	if len(f.parqet.Requests()) != asked || links() != 4 {
		t.Error("the same link again is not free")
	}
	p.refused(http.MethodPut, put+second.Id.String(), securities, 404, "not_found")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:usd", "clearing"), 404, "not_found")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:locked", "clearing"), 404, "not_found")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:none", "clearing"), 404, "not_found")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("none", "securities", "securities"), 404, "not_found")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:c", "savings"), 404, "not_found")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:c", "securities"), 400, "invalid_request")
	p.refused(http.MethodPut, put+uuid.NewString(), securities, 404, "not_found")
	if links() != 4 {
		t.Errorf("%d links after refusals", links())
	}
	// Securities still require a depot.
	one := "/v1/accounts/" + first.Id.String()
	problem := p.refused(http.MethodPatch, one, map[string]any{"kind": "savings"}, 409, "depot_kind_mismatch")
	if problem.Detail == nil || !strings.Contains(*problem.Detail, "Securities require a depot") {
		t.Fatal("missing kind restriction")
	}
	p.do(http.MethodPatch, one, map[string]any{"name": "Renamed"}, 200, nil)
	p.refused(http.MethodDelete, one, nil, 409, "account_depot_linked")
	p.refused(http.MethodPost, "/v1/transactions", entry(first.Id, "-1", "x"), 409, "account_depot_linked")

	// A household counts one part once, also over two people, and a member changes no link.
	p.share(first.Id, h.Id, nil)
	_, theirs := other.connectDepot("client-2", portfolio)
	own := other.manualAccount("Own", "depot", "0")
	other.refused(http.MethodPut, theirs+"/links/"+own.Id.String(), securities, 404, "not_found")
	other.refused(http.MethodPut, theirs+"/links/"+first.Id.String(), securities, 404, "not_found")
	if len(other.depot(theirs).Links) != 0 {
		t.Fatal("foreign mapping claimed")
	}
	if got, _ := other.total("household"); got != "10.00" {
		t.Errorf("household: %s", got)
	}
	var shared gen.DepotPositionList
	other.get("/v1/accounts/"+first.Id.String()+"/positions", &shared)
	if len(shared.Items) != 1 {
		t.Errorf("a member sees %d positions", len(shared.Items))
	}

	// A later portfolio creates its own account.
	portfolio.ID = "p2"
	portfolio.Holdings = []parqetstub.Holding{stock("b", "20", "")}
	f.parqet.Set("client", portfolio)
	p.refresh(path)
	if len(p.depot(path).Links) != 5 {
		t.Fatal("missing later portfolio")
	}
	p.refused(http.MethodPut, put+first.Id.String(), partOf("p2", "securities", "securities"), 404, "not_found")
	// Without the connection the accounts stay and take values by hand again.
	p.do(http.MethodDelete, path, nil, http.StatusNoContent, nil)
	p.refused(http.MethodGet, path, nil, 404, "not_found")
	p.worthOf(first.Id, "10.00", gen.ValueAvailable)
	if n := f.count(t, `SELECT count(*) FROM depot_connections WHERE state = 'disconnected' AND tokens IS NULL AND verifier IS NULL AND next_due_at IS NULL`); n != 1 {
		t.Error("a secret or work stays")
	}
	p.do(http.MethodDelete, one, nil, http.StatusNoContent, nil)
	if n := f.count(t, "SELECT count(*) FROM depot_valuations WHERE account_id = $1", first.Id); n != 0 {
		t.Errorf("%d snapshots of a deleted account", n)
	}
}

func TestBankAndDepotDoNotShareAnAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	a := p.account(bankstub.CurrentIBAN)
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: a.Currency, Holdings: []parqetstub.Holding{cash("c", "", "5")}})
	put := path + "/links/" + a.Id.String()
	p.refused(http.MethodPut, put, partOf("p", "cash:c", "clearing"), 404, "not_found")
	p.do(http.MethodDelete, "/v1/bank-connections/"+c.Id.String(), nil, 204, nil)
	p.refused(http.MethodPut, put, partOf("p", "cash:c", "clearing"), 404, "not_found")
	if len(p.depot(path).Links) != 2 {
		t.Fatal("expected cash and securities")
	}
}

func TestDepotCallbackNeedsTheOwnOpenState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	id := p.addDepot("client")
	var list gen.DepotConnectionList
	p.get("/v1/depot-connections", &list)
	if list.RedirectUrl != appURL+"/v1/depot-callback" || len(list.Items) != 1 {
		t.Errorf("%+v", list)
	}
	path := "/v1/depot-connections/" + id
	p.refused(http.MethodPost, path+"/sync", nil, 409, "connection_not_active")
	p.refused(http.MethodGet, path+"/portfolios", nil, 409, "connection_not_active")
	for _, bad := range []string{"", " ", "a b", strings.Repeat("x", 201)} {
		p.refused(http.MethodPost, "/v1/depot-connections", map[string]any{"client_id": bad}, 400, "invalid_request")
	}

	back := p.authorizeDepot(id)
	rec := f.send(t, call{method: http.MethodGet, path: back.RequestURI()})
	if got := rec.Header().Get("Location"); got != appURL+"/de-DE/sign-in" {
		t.Errorf("without a session: %d to %s", rec.Code, got)
	}
	if got := other.depotCallback(back); got != depot.Failed {
		t.Errorf("a foreign state: %s", got)
	}
	if got := p.depotCallback(back); got != depot.Connected {
		t.Errorf("the own state: %s", got)
	}
	if got := p.depotCallback(back); got != depot.Failed {
		t.Errorf("a used state: %s", got)
	}
	late := p.authorizeDepot(id)
	f.pass(t, 11*time.Minute)
	if got := p.depotCallback(late); got != depot.Failed {
		t.Errorf("an expired state: %s", got)
	}
	old := p.authorizeDepot(id)
	p.authorizeDepot(id)
	if got := p.depotCallback(old); got != depot.Failed {
		t.Errorf("a replaced state: %s", got)
	}
	refused := p.authorizeDepot(id)
	refused.RawQuery = url.Values{"state": {refused.Query().Get("state")}, "error": {"access_denied"}}.Encode()
	if got := p.depotCallback(refused); got != depot.Refused {
		t.Errorf("a refusal: %s", got)
	}
	for range 9 {
		p.addDepot("client")
	}
	p.refused(http.MethodPost, "/v1/depot-connections", map[string]any{"client_id": "client"}, 409, "limit_reached")
}

func TestDepotReadWithoutLinks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	before := len(f.parqet.Requests())
	_, path := p.connectDepot("client")
	f.readDepots(t)
	first := p.depot(path)
	if first.LastSuccessAt == nil ||
		!slices.Contains(f.parqet.Requests()[before:], "GET /portfolios") {
		t.Error("expected a successful portfolio read after consent")
	}

	f.parqet.Fail(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/portfolios" {
			return false
		}
		parqetstub.Status(w, http.StatusForbidden, "account_unavailable")
		return true
	})
	previous := first.LastAttemptAt
	paused := func() {
		t.Helper()
		c := p.depot(path)
		if c.State != gen.DepotPaused || c.ErrorCode == nil || *c.ErrorCode != "account_unavailable" {
			t.Errorf("state = %s, want paused with account_unavailable", c.State)
		}
		if previous == nil || c.LastAttemptAt == nil || !c.LastAttemptAt.After(*previous) || !cmp.Equal(c.LastSuccessAt, first.LastSuccessAt) {
			t.Error("a refused read must update only the attempt time")
		}
		previous = c.LastAttemptAt
	}
	f.pass(t, time.Minute)
	p.refresh(path)
	paused()
	p.refused(http.MethodGet, path+"/portfolios", nil, http.StatusConflict, "depot_account_unavailable")
	f.pass(t, 24*time.Hour+time.Second)
	f.readDepots(t)
	paused()
}

func TestDepotReadFailures(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)

	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}})
	a := p.get1(p.depot(path).Links[0].AccountId)
	f.readDepots(t)
	fail := func(status int, code string) {
		f.parqet.Fail(func(w http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path != "/performance" {
				return false
			}
			w.Header().Set("Retry-After", "7200")
			parqetstub.Status(w, status, code)
			return true
		})
	}
	state := func(want gen.DepotConnectionState, code string, next time.Duration) gen.DepotConnection {
		t.Helper()
		c := p.depot(path)
		got := ""
		if c.ErrorCode != nil {
			got = string(*c.ErrorCode)
		}
		if c.State != want || got != code || c.Reading {
			t.Errorf("%s %s, want %s %s", c.State, got, want, code)
		}
		if next == 0 != (c.NextReadAt == nil) || next != 0 && c.NextReadAt.Sub(f.clock.Now().Add(next)).Abs() > time.Minute {
			t.Errorf("next read %v, want in %s", c.NextReadAt, next)
		}
		return c
	}
	state(gen.DepotActive, "", 24*time.Hour)

	// The waits grow and end at a day.
	fail(http.StatusInternalServerError, "")
	p.refresh(path)
	for _, wait := range []time.Duration{15 * time.Minute, time.Hour, 4 * time.Hour, 24 * time.Hour} {
		state(gen.DepotActive, "provider_unavailable", wait)
		f.pass(t, wait+time.Second)
		f.readDepots(t)
	}
	f.parqet.Fail(nil)
	p.refresh(path)
	state(gen.DepotActive, "", 24*time.Hour)
	p.worthOf(a.Id, "10.00", gen.ValueAvailable)

	// A limit holds for the person too.
	fail(http.StatusTooManyRequests, "")
	p.refresh(path)
	if c := state(gen.DepotActive, "provider_rate_limited", 2*time.Hour); c.RetryAt == nil {
		t.Error("no time to try again")
	}
	for _, method := range []string{http.MethodPost + path + "/sync", http.MethodGet + path + "/portfolios"} {
		verb, rest, _ := strings.Cut(method, "/")
		if problem := p.refused(verb, "/"+rest, nil, 429, "depot_rate_limited"); problem.RetryAt == nil {
			t.Error("no time to try again")
		}
	}
	f.pass(t, 2*time.Hour+time.Second)

	// A suspended account keeps its access, and the daily read goes on.
	fail(http.StatusForbidden, "account_unavailable")
	f.readDepots(t)
	state(gen.DepotPaused, "account_unavailable", 24*time.Hour)
	p.refused(http.MethodGet, path+"/portfolios", nil, 409, "depot_account_unavailable")
	f.parqet.Fail(nil)
	f.pass(t, 24*time.Hour+time.Second)
	f.readDepots(t)
	state(gen.DepotActive, "", 24*time.Hour)

	// A refused refresh needs the person, clears the access and stops the reads.
	f.parqet.Forget(true)
	p.refresh(path)
	state(gen.DepotReconnect, "reconnect_required", 0)
	p.worthOf(a.Id, "10.00", gen.ValueStale, gen.StaleReadFailed)
	if f.count(t, "SELECT count(*) FROM depot_connections WHERE tokens IS NOT NULL") != 0 {
		t.Error("dead tokens stay")
	}
	p.refused(http.MethodPost, path+"/sync", nil, 409, "connection_not_active")
	if got := p.depotCallback(p.authorizeDepot(strings.TrimPrefix(path, "/v1/depot-connections/"))); got != depot.Connected {
		t.Fatal(got)
	}
	f.readDepots(t)
	if c := state(gen.DepotActive, "", 24*time.Hour); len(c.Links) != 1 {
		t.Error("the link is gone")
	}
	p.worthOf(a.Id, "10.00", gen.ValueAvailable)

	// So does a missing right.
	fail(http.StatusForbidden, "insufficient_permissions")
	p.refused(http.MethodGet, path+"/portfolios", nil, 409, "connection_not_active")
	state(gen.DepotReconnect, "reconnect_required", 0)
}

func TestDepotTokensRotate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)

	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}})

	// The access token ends after an hour. Each refresh token works once.
	for i := 1; i <= 3; i++ {
		f.pass(t, 2*time.Hour)
		p.refresh(path)
		if f.parqet.Refreshed() != i {
			t.Fatalf("%d refreshes, want %d, log: %s", f.parqet.Refreshed(), i, f.log)
		}
	}
	// A token that ends early is renewed once within the read.
	f.parqet.Forget(false)
	p.refresh(path)
	if c := p.depot(path); f.parqet.Refreshed() != 4 || c.State != gen.DepotActive || c.ErrorCode != nil {
		t.Errorf("%+v", c)
	}
	// The new tokens are stored before the next request, even when that one fails.
	f.pass(t, 2*time.Hour)
	f.parqet.Fail(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/performance" {
			return false
		}
		parqetstub.Status(w, http.StatusBadGateway, "")
		return true
	})
	p.refresh(path)
	f.parqet.Fail(nil)
	p.refresh(path)
	if c := p.depot(path); f.parqet.Refreshed() != 5 || c.ErrorCode != nil {
		t.Errorf("%d refreshes, %+v", f.parqet.Refreshed(), c)
	}
}

// duringDepotRead holds the next read before Parqet answers, calls meanwhile and lets it go on.
func (f *fixture) duringDepotRead(t *testing.T, meanwhile func()) {
	t.Helper()
	reached, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	f.parqet.Fail(func(_ http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/performance" && held.CompareAndSwap(false, true) {
			close(reached)
			<-release
		}
		return false
	})
	defer f.parqet.Fail(nil)
	done := make(chan error, 1)
	ctx := context.WithoutCancel(t.Context())
	go func() {
		_, err := f.depots.Once(ctx)
		done <- err
	}()
	select {
	case <-reached:
	case err := <-done:
		t.Fatalf("the read ended early: %v, log: %s", err, f.log)
	}
	free := sync.OnceFunc(func() { close(release) })
	defer free()
	meanwhile()
	free()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestALateDepotReadChangesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)

	portfolio := parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}}
	id, path := p.connectDepot("client", portfolio)
	a := p.get1(p.depot(path).Links[0].AccountId)
	switchAccount := func(on bool) {
		p.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/enabled", map[string]any{"connection_id": id, "enabled": on}, 204, nil)
	}
	portfolio.Holdings[0] = stock("a", "99", "")
	due := func() {
		t.Helper()
		f.parqet.Set("client", portfolio)
		p.do(http.MethodPost, path+"/sync", nil, http.StatusAccepted, nil)
	}

	// One read at a time: a second worker finds nothing, and a request of the person is told to wait.
	due()
	f.duringDepotRead(t, func() {
		if worked, err := f.depots.Once(context.WithoutCancel(t.Context())); worked || err != nil {
			t.Errorf("a second read began: %v", err)
		}
		p.refused(http.MethodGet, path+"/portfolios", nil, 409, "depot_busy")
		p.do(http.MethodPost, path+"/sync", nil, http.StatusAccepted, nil)
		if !p.depot(path).Reading {
			t.Error("the page does not say that a read runs")
		}
		switchAccount(false)
	})
	before := len(f.parqet.Requests())
	p.refresh(path)
	if len(f.parqet.Requests()) != before || len(p.depot(path).Links) != 1 {
		t.Fatal("disabled part read or rediscovered")
	}
	switchAccount(true)
	p.worthOf(a.Id, "10.00", gen.ValueAvailable)

	// A lease that ended belongs to the next read, and the first one stores nothing.
	p.refresh(path)
	p.worthOf(a.Id, "99.00", gen.ValueAvailable)
	portfolio.Holdings[0] = stock("a", "50", "")
	due()
	f.duringDepotRead(t, func() {
		f.pass(t, 3*time.Minute)
		if worked, err := f.depots.Once(context.WithoutCancel(t.Context())); !worked || err != nil {
			t.Errorf("the lease did not end: %v", err)
		}
		f.exec(t, "UPDATE depot_valuations SET amount = 51 WHERE as_of = (SELECT max(as_of) FROM depot_valuations)")
	})
	p.worthOf(a.Id, "51.00", gen.ValueAvailable)

	// A new consent and a removal end a running read as well.
	due()
	f.duringDepotRead(t, func() {
		if got := p.depotCallback(p.authorizeDepot(id)); got != depot.Connected {
			t.Error(got)
		}
	})
	p.worthOf(a.Id, "50.00", gen.ValueAvailable)
	due()
	f.duringDepotRead(t, func() { p.do(http.MethodDelete, path, nil, http.StatusNoContent, nil) })
	p.worthOf(a.Id, "50.00", gen.ValueAvailable)
	if n := f.count(t, "SELECT count(*) FROM depot_connections WHERE tokens IS NOT NULL OR lease_id IS NOT NULL"); n != 0 {
		t.Error("a removed connection has work or a secret")
	}
}

func TestAnUnknownDepotValueIsNotZero(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "USD", Holdings: []parqetstub.Holding{stock("a", "10", "")}})
	a := p.get1(p.depot(path).Links[0].AccountId)
	// No request leaves this state behind, but a restored or repaired database can.
	f.exec(t, "DELETE FROM balances")
	f.exec(t, "DELETE FROM depot_valuations")
	got, v := p.valuation(a.Id)
	if got != "null" || v.Availability != gen.ValueUnavailable || v.AsOf != nil {
		t.Errorf("%s %+v", got, v)
	}
	var worth gen.NetWorth
	p.get("/v1/net-worth?view=person&month="+f.clock.Now().Format("2006-01"), &worth)
	if len(worth.Currencies) != 0 || len(*worth.MissingCurrencies) != 1 {
		t.Fatalf("%+v", worth)
	}
	if m := (*worth.MissingCurrencies)[0]; m.Currency != "USD" || m.AccountsMissing != 1 || len(m.Accounts) != 1 || m.Accounts[0].Amount != nil {
		t.Errorf("%+v", m)
	}
}

func TestDepotReadsStopWithTheAdmission(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)

	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}})
	p.do(http.MethodPost, path+"/sync", nil, 202, nil)
	asked := len(f.parqet.Requests())
	closed := depot.New(depot.Options{Pool: f.pool, Cipher: f.cipher, Logger: f.logger, Now: f.clock.Now, Allowed: func(string) bool { return false }})
	if worked, err := closed.Once(t.Context()); !worked || err != nil {
		t.Fatal(worked, err)
	}
	if worked, _ := closed.Once(t.Context()); worked || len(f.parqet.Requests()) != asked {
		t.Error("Parqet is read for a person who may no longer sign in")
	}
}

func TestDepotSecretsStayInside(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)

	id, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Name: "Secret Portfolio", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "1234.56", f.clock.quote())}})

	for _, status := range []int{http.StatusBadGateway, http.StatusForbidden, http.StatusTeapot} {
		f.parqet.Fail(func(w http.ResponseWriter, _ *http.Request) bool {
			parqetstub.Status(w, status, "secret-body")
			return true
		})
		p.refresh(path)
		p.refused(http.MethodGet, path+"/portfolios", nil, http.StatusBadGateway, "depot_unavailable")
	}
	if got := p.depotCallback(&url.URL{Path: depot.CallbackPath, RawQuery: "state=de-DE.x&code=secret-code"}); got != depot.Failed {
		t.Error(got)
	}
	f.parqet.Fail(nil)
	back := p.authorizeDepot(id)
	f.parqet.Fail(func(w http.ResponseWriter, _ *http.Request) bool {
		_, _ = w.Write([]byte("secret-body"))
		return true
	})
	if got := p.depotCallback(back); got != depot.Failed {
		t.Error(got)
	}
	secrets := []string{"secret-access", "secret-refresh", "secret-code", "secret-body", back.Query().Get("state")}
	for _, path := range []string{"/v1/depot-connections", "/v1/exports/data", "/v1/accounts"} {
		body := p.send(http.MethodGet, path, nil).Body.String()
		for _, s := range secrets {
			if strings.Contains(body, s) {
				t.Errorf("%s holds %s", path, s)
			}
		}
	}
	for _, s := range append(secrets, "Secret Portfolio", "1234.56", "Stock a", "US0000000002") {
		if strings.Contains(f.log.String(), s) {
			t.Errorf("the log holds %s", s)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM depot_connections WHERE position('secret' IN encode(tokens, 'escape')) > 0`); n != 0 {
		t.Error("the tokens are not sealed")
	}

	var data gen.DataExport
	p.get("/v1/exports/data", &data)
	if len(*data.DepotConnections) != 1 || len((*data.DepotConnections)[0].Links) != 1 {
		t.Errorf("%+v", data.DepotConnections)
	}
	if v := *data.Accounts[0].DepotValuations; len(v) != 1 || len(v[0].Positions) != 1 || fixed(t, v[0].Amount) != "1234.56" {
		t.Errorf("%+v", v)
	}
	p.deleteAccount()
	for _, table := range []string{"depot_connections", "depot_links", "depot_mappings", "depot_valuations", "depot_positions"} {
		if n := f.count(t, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%d rows in %s after the person left", n, table)
		}
	}
}

func TestDiscoveryRetriesWithoutNewConsent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	f.parqet.Set("client", parqetstub.Portfolio{ID: "first", Currency: "EUR"}, parqetstub.Portfolio{ID: "second", Currency: "EUR", Holdings: []parqetstub.Holding{cash("one", "", "100")}})
	id := p.addDepot("client")
	path := "/v1/depot-connections/" + id
	calls := 0
	f.parqet.Fail(func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/performance" {
			calls++
			if calls == 2 {
				parqetstub.Status(w, 502, "unavailable")
				return true
			}
		}
		return false
	})
	if got := p.depotCallback(p.authorizeDepot(id)); got != depot.Failed {
		t.Fatal("partial discovery reported success")
	}
	if len(p.accounts()) != 0 || len(p.depot(path).Links) != 0 {
		t.Fatal("partial discovery published accounts")
	}
	f.parqet.Fail(nil)
	f.pass(t, 16*time.Minute)
	f.readDepots(t)
	if len(p.accounts()) != 3 || len(p.depot(path).Links) != 3 {
		t.Fatal("retry did not discover every part")
	}
	p.refresh(path)
	if len(p.accounts()) != 3 {
		t.Fatal("retry duplicated accounts")
	}
}

func TestUnknownCashStaysMapped(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	foreign := cash("c", "Cash", "10")
	foreign.Currency = "USD"
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{foreign}})
	var found gen.DepotPortfolioList
	p.get(path+"/portfolios", &found)
	part := found.Items[0].Parts[1]
	if part.Amount != nil || part.LinkedAccountId == nil || part.ExcludedByDefault {
		t.Fatal("unknown cash must have a mapping without an amount")
	}
}

func TestSwitchBetweenPortfolioReads(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := parqetstub.Portfolio{ID: "a", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}}
	b := parqetstub.Portfolio{ID: "b", Currency: "EUR", Holdings: []parqetstub.Holding{stock("b", "20", "")}}
	id, path := p.connectDepot("client", a, b)
	links := p.depot(path).Links
	second := links[0].AccountId
	if links[0].PortfolioId != "b" {
		second = links[1].AccountId
	}
	b.Holdings[0] = stock("b", "99", "")
	f.parqet.Set("client", a, b)
	p.do(http.MethodPost, path+"/sync", nil, 202, nil)
	var requests atomic.Int32
	f.duringDepotRead(t, func() {
		p.switchAccount(second, uuid.MustParse(id), false)
		f.parqet.Fail(func(_ http.ResponseWriter, r *http.Request) bool {
			if r.URL.Path == "/performance" {
				requests.Add(1)
			}
			return false
		})
	})
	p.switchAccount(second, uuid.MustParse(id), true)
	if value, _ := p.valuation(second); requests.Load() != 0 || fixed(t, value) != "20.00" {
		t.Fatal("read the disabled portfolio", requests.Load(), value)
	}
}

func TestLinkedCashForecast(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	current := p.manualAccount("Current", "current", "1000")
	p.history(current.Id, 4, map[string]string{"Income": "100"})
	p.do(http.MethodPut, "/v1/accounts/"+current.Id.String()+"/balance", map[string]string{"amount": "1000", "date": today()}, 200, nil)
	_, connection := p.connectDepot("client-sc", parqetstub.Portfolio{
		ID: "sc", Name: "SC", Currency: "EUR", Broker: "scalablecapital",
		Holdings: []parqetstub.Holding{cash("c", "Cash", "10000")},
	})
	id := p.depot(connection).Links[1].AccountId
	path := "/v1/accounts/" + id.String()
	terms := path + "/interest-terms"
	p.do(http.MethodPatch, path, map[string]string{"kind": "savings"}, 200, nil)
	var interest gen.AccountInterest
	p.do(http.MethodPost, terms, map[string]string{"valid_from": today(), "rate": "3", "payout": "monthly"}, 201, &interest)
	p.refresh(connection)
	savings := p.euros("person")
	if text(savings.Balance) != "11000.00" || len(savings.Months) != 13 || savings.Months[1].Interest == "0.00" {
		t.Fatalf("unexpected savings forecast: %+v", savings)
	}
	p.do(http.MethodDelete, terms+"/"+interest.Terms[0].Id.String(), nil, 204, nil)
	p.do(http.MethodPatch, path, map[string]string{"kind": "fixed_term"}, 200, nil)
	p.do(http.MethodPost, terms, map[string]string{"valid_from": today(), "rate": "3", "payout": "at_end", "ends_on": monthStart(3)}, 201, nil)
	p.refresh(connection)
	fixed := p.euros("person")
	if text(fixed.Balance) != "1000.00" || len(fixed.Months) != 13 {
		t.Fatalf("unexpected deposit forecast: %+v", fixed)
	}
	for i, month := range fixed.Months {
		want := "0.00"
		if i == 3 {
			want = "10000.00"
		}
		if month.Deposits != want {
			t.Errorf("month %d deposits = %s, want %s", i, month.Deposits, want)
		}
	}
}
