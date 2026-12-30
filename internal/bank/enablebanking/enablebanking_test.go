// SPDX-License-Identifier: Elastic-2.0

package enablebanking_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

var testKey = sync.OnceValue(func() secret.String {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	return secret.String(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
})

var today = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

func newClient(t *testing.T, baseURL string, h *http.Client) bank.Client {
	t.Helper()

	c, err := enablebanking.New(baseURL, h).Client(bank.Credentials{ApplicationID: "app", PrivateKey: testKey()})
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func serve(t *testing.T, h http.Handler) string {
	t.Helper()

	server := httptest.NewServer(h)
	t.Cleanup(server.Close)

	return server.URL
}

func setup(t *testing.T) (*bankstub.Server, bank.Client) {
	t.Helper()

	stub := bankstub.New(bankstub.Options{Now: func() time.Time { return today }})

	return stub, newClient(t, serve(t, stub), nil)
}

var request = bank.ConsentRequest{
	Bank:        bank.Bank{Name: bankstub.BankName, Country: bankstub.BankCountry},
	State:       "the-state",
	RedirectURL: "http://app.test/callback",
}

func connect(t *testing.T, c bank.Client, consent bank.ConsentRequest) bank.Session {
	t.Helper()

	address, err := c.Authorize(t.Context(), consent)
	if err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	back, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil || back.Query().Get("state") != consent.State {
		t.Fatal("invalid consent redirect")
	}

	session, err := c.CreateSession(t.Context(), back.Query().Get("code"))
	if err != nil {
		t.Fatal(err)
	}

	return session
}

func read(ctx context.Context, c bank.Client, uid, from string) (pages [][]bank.Transaction, err error) {
	err = c.Transactions(ctx, uid, from, "EUR", func(p bank.Page) error {
		pages = append(pages, p.Entries)

		return nil
	})

	return pages, err
}

func checkClean(t *testing.T, err error, more ...string) {
	t.Helper()

	for _, s := range append(bankstub.Sensitive(), more...) {
		if s != "" && strings.Contains(err.Error(), s) {
			t.Errorf("error %q holds %q", err, s)
		}
	}
}

func TestConsentForEveryStubBank(t *testing.T) {
	t.Parallel()

	stub, catalog := setup(t)
	countries, err := catalog.Countries(t.Context())
	if err != nil || len(countries) == 0 {
		t.Fatalf("country discovery returned no usable catalog: %v", err)
	}
	for _, country := range countries {
		banks, err := catalog.Banks(t.Context(), country)
		if err != nil || len(banks) == 0 {
			t.Fatalf("bank discovery returned no usable catalog: %v", err)
		}
		for _, b := range banks {
			t.Run(country, func(t *testing.T) {
				t.Parallel()

				// The adapter drops the bank identity from the session response.
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/sessions" {
						stub.ServeHTTP(w, r)
						return
					}
					rec := httptest.NewRecorder()
					stub.ServeHTTP(rec, r)
					var out struct {
						ASPSP bank.Bank `json:"aspsp"`
					}
					if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil ||
						out.ASPSP.Name != b.Name || out.ASPSP.Country != country {
						t.Error("session did not identify the selected bank")
					}
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(rec.Code)
					_, _ = w.Write(rec.Body.Bytes())
				})
				consent := request
				consent.Bank = b
				session := connect(t, newClient(t, serve(t, handler), nil), consent)
				if len(session.Accounts) == 0 {
					t.Error("no accounts in session")
				}
			})
		}
	}
}

func TestConnectAndRead(t *testing.T) {
	t.Parallel()

	base := serve(t, bankstub.New(bankstub.Options{Now: func() time.Time { return today }}))
	c := newClient(t, base, nil)

	banks, err := c.Banks(t.Context(), "DE")
	if err != nil {
		t.Fatal(err)
	}
	wantBank := request.Bank
	wantBank.BIC = "STUBDEFF"
	wantBank.LogoURL = base + "/brands/DE/Stub%20Bank/"
	if diff := cmp.Diff([]bank.Bank{
		wantBank,
		{Name: bankstub.PlainBankName, Country: "DE"},
		{Name: bankstub.BrokenBankName, Country: "DE", LogoURL: base + "/brands/DE/Stub%20Bank%20with%20a%20broken%20logo/"},
	}, banks); diff != "" {
		t.Error(diff)
	}

	session := connect(t, c, request)
	if left := time.Until(session.ValidUntil); left <= 0 {
		t.Error("no end of the consent")
	}
	if len(session.Accounts) != 2 {
		t.Fatalf("accounts: %d", len(session.Accounts))
	}
	current := session.Accounts[0]
	want := bank.Account{
		UID: current.UID, IdentificationHash: "stub-hash-current", IBAN: bankstub.CurrentIBAN,
		Currency: "EUR", Kind: bank.KindCurrent,
	}
	if diff := cmp.Diff(want, current); diff != "" {
		t.Error(diff)
	}

	again := connect(t, c, request).Accounts[0]
	if again.UID == current.UID || again.IdentificationHash != current.IdentificationHash {
		t.Error("a new session needs a new uid and the same hash")
	}

	balances, _, err := c.Balances(t.Context(), current.UID, "EUR")
	if err != nil || len(balances) != 1 {
		t.Fatal("missing balance", err)
	}
	balance := balances[0]
	if balance.Currency != "EUR" || balance.Date != "2026-12-25" || balance.Amount == "" {
		t.Errorf("balance: %+v", balance)
	}

	pages, err := read(t.Context(), c, current.UID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatalf("pages: %d", len(pages))
	}

	var booked, pending, duplicates, unreferenced int
	for _, p := range pages {
		for _, tx := range p {
			if !tx.Booked {
				pending++

				continue
			}
			booked++
			switch tx.Reference {
			case bankstub.DuplicateReference:
				duplicates++
			case "":
				unreferenced++
				if tx.Amount != bankstub.ShopAmount || tx.CounterpartyName != bankstub.ShopName ||
					tx.CounterpartyIBAN != bankstub.ShopIBAN || tx.Purpose != bankstub.ShopPurpose ||
					tx.BookingDate != "2026-12-20" || len(tx.Raw) == 0 {
					t.Errorf("debit: %+v", tx)
				}
			case "STUB-C-2":
				if tx.Amount != bankstub.SalaryAmount || tx.CounterpartyName != bankstub.EmployerName {
					t.Errorf("credit: %+v", tx)
				}
			}
		}
	}
	if booked != 7 || pending != 1 || duplicates != 2 || unreferenced != 1 {
		t.Errorf("booked %d, pending %d, duplicates %d, unreferenced %d", booked, pending, duplicates, unreferenced)
	}

	pages, err = read(t.Context(), c, current.UID, "2026-12-13")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		for _, tx := range p {
			if tx.BookingDate < "2026-12-13" {
				t.Errorf("row before the start: %s", tx.BookingDate)
			}
		}
	}

	if err := c.EndSession(t.Context(), session.ID); err != nil {
		t.Fatal(err)
	}
	_, _, err = c.Balances(t.Context(), current.UID, "EUR")
	if !errors.Is(err, bank.ErrConsentRevoked) {
		t.Errorf("after the end: %v", err)
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		breakIt func(*bankstub.Server)
		want    error
	}{
		"expired":      {(*bankstub.Server).ExpireSessions, bank.ErrConsentExpired},
		"revoked":      {(*bankstub.Server).RevokeSessions, bank.ErrConsentRevoked},
		"rate limited": {func(s *bankstub.Server) { s.SetRateLimited(true) }, bank.ErrRateLimited},
		"rejected":     {func(s *bankstub.Server) { s.SetRejectApplications(true) }, bank.ErrRejected},
		"failed page":  {func(s *bankstub.Server) { s.FailPage(2) }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			stub, c := setup(t)
			session := connect(t, c, request)
			uid := session.Accounts[0].UID
			tc.breakIt(stub)

			_, err := read(t.Context(), c, uid, "")
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("got %v", err)
			}
			checkClean(t, err, uid, session.ID.Reveal())
		})
	}
}

func TestUnknownBankAndBadKey(t *testing.T) {
	t.Parallel()

	_, c := setup(t)
	r := request
	r.Bank.Name = "Other Bank"
	if _, err := c.Authorize(t.Context(), r); !errors.Is(err, bank.ErrUnknownBank) {
		t.Errorf("got %v", err)
	}

	_, err := enablebanking.New("", nil).Client(bank.Credentials{ApplicationID: "app", PrivateKey: "not a key"})
	if !errors.Is(err, bank.ErrRejected) {
		t.Errorf("got %v", err)
	}
}

func TestYieldErrorEndsRead(t *testing.T) {
	t.Parallel()

	_, c := setup(t)
	uid := connect(t, c, request).Accounts[0].UID
	stop := errors.New("stop")
	calls := 0
	err := c.Transactions(t.Context(), uid, "", "EUR", func(bank.Page) error {
		calls++

		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("calls %d, %v", calls, err)
	}
}

func answer(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
}

func TestMapping(t *testing.T) {
	t.Parallel()

	const rest = `"transaction_amount":{"currency":"EUR","amount":"7.77"},"credit_debit_indicator":"DBIT"`

	for name, tc := range map[string]struct {
		entry   string
		want    []string // booking date and amount
		invalid bool
	}{
		"value date":           {`{"status":"BOOK",` + rest + `,"value_date":"2026-12-01"}`, []string{"2026-12-01 -7.77"}, false},
		"transaction date":     {`{"status":"BOOK",` + rest + `,"transaction_date":"2026-12-02"}`, []string{"2026-12-02 -7.77"}, false},
		"no date":              {`{"status":"BOOK",` + rest + `}`, nil, true},
		"bad amount":           {`{"status":"BOOK","booking_date":"2026-12-01","transaction_amount":{"currency":"EUR","amount":"7,77"},"credit_debit_indicator":"DBIT"}`, nil, true},
		"no direction":         {`{"status":"BOOK","booking_date":"2026-12-01","transaction_amount":{"currency":"EUR","amount":"7.77"}}`, nil, true},
		"pending without date": {`{"status":"PDNG",` + rest + `}`, nil, true},
		"canceled":             {`{"status":"CNCL","booking_date":"2026-12-01",` + rest + `}`, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c := newClient(t, serve(t, answer(`{"transactions":[`+tc.entry+`]}`)), nil)
			var got []string
			err := c.Transactions(t.Context(), "uid", "", "EUR", func(page bank.Page) error {
				rows, refused := page.Entries, page.Refused
				if (len(refused) == 1) != tc.invalid {
					t.Errorf("refusals: %v", refused)
				}
				for _, tx := range rows {
					got = append(got, tx.BookingDate+" "+tx.Amount)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestBalanceOrder(t *testing.T) {
	t.Parallel()

	balance := func(kind, amount string) string {
		return `{"balance_type":"` + kind + `","balance_amount":{"currency":"EUR","amount":"` + amount + `"}}`
	}
	c := newClient(t, serve(t, answer(`{"balances":[`+balance("ITAV", "1")+`,`+balance("CLBD", "2")+`,`+balance("ITBD", "3")+`]}`)), nil)

	got, _, err := c.Balances(t.Context(), "uid", "XXX")
	if err != nil || len(got) != 1 || got[0].Amount != "3" {
		t.Error("wrong balance priority")
	}

	c = newClient(t, serve(t, answer(`{"balances":[]}`)), nil)
	if empty, _, err := c.Balances(t.Context(), "uid", "XXX"); len(empty) > 0 || err != nil {
		t.Error("unexpected balance result")
	}
}

func TestNoRedirect(t *testing.T) {
	t.Parallel()

	followed := false
	target := serve(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	c := newClient(t, serve(t, http.RedirectHandler(target, http.StatusTemporaryRedirect)), &http.Client{})

	err := c.EndSession(t.Context(), "session-secret")
	if err == nil || followed {
		t.Fatalf("followed %v, %v", followed, err)
	}
	checkClean(t, err, "session-secret")
}

func TestServiceNameOverHTTP(t *testing.T) {
	t.Parallel()

	address := strings.TrimPrefix(serve(t, bankstub.New(bankstub.Options{})), "http://")
	h := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}}

	if _, err := newClient(t, "http://bank-stub:8091", h).Banks(t.Context(), "DE"); err != nil {
		t.Fatal(err)
	}

	_, err := enablebanking.New("http://bank.example.com", nil).Client(bank.Credentials{ApplicationID: "app", PrivateKey: testKey()})
	if err == nil {
		t.Error("plain http to a public host passed")
	}
}

// unreachable fails every request without a network. Its error names the address, as a proxy may.
type unreachable struct{}

func (unreachable) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, &net.OpError{Op: "dial", Net: "tcp", Err: fmt.Errorf("no route to %s", r.URL)}
}

// The text of a transport error names the address, which holds the id of a session or an account.
func TestNetworkErrorsHoldNoIdentifier(t *testing.T) {
	t.Parallel()
	c := newClient(t, "https://bank.example.com", &http.Client{Transport: unreachable{}})
	_, _, balance := c.Balances(t.Context(), "account-uid-1", "EUR")
	for name, err := range map[string]error{
		"end session": c.EndSession(t.Context(), "session-id-1"),
		"balance":     balance,
		"transactions": c.Transactions(t.Context(), "account-uid-1", "", "EUR", func(bank.Page) error {
			return nil
		}),
	} {
		if err == nil || strings.Contains(err.Error(), "session-id-1") || strings.Contains(err.Error(), "account-uid-1") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAccountProducts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		code, details, product, kind string
		uncertain                    bool
	}{
		{"CACC", " Tagesgeldkonto ", "", "savings", false},
		{"CACC", "Reserve", "TAGESGELD", "savings", false},
		{"", "Sparkonto", "", "savings", false},
		{"CACC", " ", " Sparkonto ", "savings", false},
		{"SVGS", "Festgeldkonto", "", "fixed_term", false},
		{"CACC", "Reserve", "Festgeld", "fixed_term", false},
		{"CACC", "Kreditkarte", "", "card", false},
		{"", "Gold", "Kreditkarte", "card", false},
		{"CACC", "", "Girokonto", "current", false},
		{"CACC", "Holder", "", "current", true},
		{"CACC", "Festgeld", "Tagesgeld", "current", true},
		{"CARD", "", "Kreditkarte", "card", false},
		{"CARD", "Sparkonto", "", "card", true},
		{"LOAN", "", "", "loan", false},
		{"LOAN", "", "Festgeld", "loan", true},
		{"SVGS", "", "", "savings", false},
		{"SVGS", "Sparkonto", "", "savings", false},
		{"SVGS", "Girokonto", "", "savings", true},
		{"OTHR", "", "", "other", true},
		{"NEW1", "", "", "other", true},
	} {
		account := `{"uid":"stub","name":"Holder","details":"` + tc.details + `","product":"` + tc.product + `","cash_account_type":"` + tc.code + `"}`
		c := newClient(t, serve(t, answer(`{"session_id":"stub","accounts":[`+account+`]}`)), http.DefaultClient)
		session, err := c.CreateSession(t.Context(), "stub")
		if err != nil || len(session.Accounts) != 1 || session.Accounts[0].Kind != tc.kind || session.Accounts[0].KindUncertain != tc.uncertain {
			t.Errorf("wrong account mapping for %s / %s / %s: %v", tc.code, tc.details, tc.product, err)
		}
		c = newClient(t, serve(t, answer(account)), http.DefaultClient)
		if kind, uncertain, err := c.AccountKind(t.Context(), "stub"); err != nil || kind != tc.kind || uncertain != tc.uncertain {
			t.Errorf("wrong kind for %s / %s / %s: %v", tc.code, tc.details, tc.product, err)
		}
	}
}

func TestUnlistedBalances(t *testing.T) {
	t.Parallel()
	balance := func(kind, day, amount string) string {
		return `{"balance_type":"` + kind + `","reference_date":"` + day + `","balance_amount":{"currency":"EUR","amount":"` + amount + `"}}`
	}
	for name, tc := range map[string]struct {
		balances []string
		want     string
		types    map[string]int
	}{
		"newest":            {[]string{balance("OTHR", "2026-02-01", "1"), balance("Private text", "2026-02-02", "-2.5")}, "-2.5 2026-02-02", map[string]int{"OTHR": 1, "unknown": 1}},
		"listed wins":       {[]string{balance("INFO", "2026-02-03", "1"), balance("XPCD", "2026-02-01", "2")}, "2 2026-02-01", map[string]int{"INFO": 1, "XPCD": 1}},
		"listed unreadable": {[]string{balance("INFO", "2026-02-03", "1"), balance("ITBD", "2026-02-04", "x")}, "1 2026-02-03", map[string]int{"INFO": 1, "ITBD": 1}},
		"without a type":    {[]string{balance(" ", "2026-02-03", "1"), balance("", "2026-02-03", "1")}, "", map[string]int{"missing": 2}},
		"tie":               {[]string{balance("VALU", "2026-02-03", "1"), balance("INFO", "2026-02-03", "2"), balance("INFO", "2026-02-03", "3")}, "2 2026-02-03", map[string]int{"VALU": 1, "INFO": 2}},
	} {
		for range 2 {
			c := newClient(t, serve(t, answer(`{"balances":[`+strings.Join(tc.balances, ",")+`]}`)), nil)
			got, shape, err := c.Balances(t.Context(), "uid", "EUR")
			if err != nil {
				t.Fatal(err)
			}
			text := ""
			if len(got) == 1 {
				text = got[0].Amount + " " + got[0].Date
			}
			if len(got) > 1 || text != tc.want {
				t.Errorf("%s: %+v", name, got)
			}
			if diff := cmp.Diff(bank.BalanceShape{Count: len(tc.balances), Types: tc.types}, shape); diff != "" {
				t.Errorf("%s: %s", name, diff)
			}
			slices.Reverse(tc.balances)
		}
	}
}

func TestTitles(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ direction, fields, text, kind string }{
		"spent only":               {"DBIT", ``, "", "expense"},
		"received only":            {"CRDT", ``, "", "income"},
		"note first":               {"DBIT", `,"note":" Own note ","bank_transaction_code":{"description":"Booking text"}`, "Own note", "expense"},
		"description":              {"DBIT", `,"note":" ","bank_transaction_code":{"description":" Booking text ","code":"CCRD","sub_code":"POSD"}`, "Booking text", "card_payment"},
		"unknown family":           {"CRDT", `,"bank_transaction_code":{"code":"ZZZZ","sub_code":"INTR"}`, "", "income"},
		"conflicting family":       {"DBIT", `,"bank_transaction_code":{"code":"RCDT-INTR"}`, "", "expense"},
		"unknown domain":           {"CRDT", `,"bank_transaction_code":{"code":"ZZZZ-LDAS-INTR"}`, "", "income"},
		"interest received":        {"CRDT", `,"bank_transaction_code":{"code":"MCOP","sub_code":"INTR"}`, "", "interest"},
		"interest paid":            {"DBIT", `,"bank_transaction_code":{"code":"MDOP","sub_code":"INTR"}`, "", "interest"},
		"interest of a deposit":    {"CRDT", `,"bank_transaction_code":{"code":"FTDP","sub_code":"INTR"}`, "", "interest"},
		"ACMT-MCOP-INTR":           {"CRDT", `,"bank_transaction_code":{"code":"ACMT-MCOP-INTR"}`, "", "interest"},
		"ACMT-MDOP-INTR":           {"DBIT", `,"bank_transaction_code":{"code":"ACMT-MDOP","sub_code":"INTR"}`, "", "interest"},
		"LDAS-FTDP-INTR":           {"CRDT", `,"bank_transaction_code":{"code":"LDAS","sub_code":"FTDP-INTR"}`, "", "interest"},
		"domain without family":    {"CRDT", `,"bank_transaction_code":{"code":"LDAS","sub_code":"INTR"}`, "", "income"},
		"interest, unknown domain": {"CRDT", `,"bank_transaction_code":{"code":"ZZZZ-MCOP-INTR"}`, "", "income"},
		"interest, other domain":   {"CRDT", `,"bank_transaction_code":{"code":"ACMT-FTDP-INTR"}`, "", "income"},
		"interest family alone":    {"CRDT", `,"bank_transaction_code":{"code":"MCOP"}`, "", "income"},
		"card":                     {"DBIT", `,"bank_transaction_code":{"code":"PMNT-CCRD-POSC"}`, "", "card_payment"},
		"transfer":                 {"CRDT", `,"bank_transaction_code":{"code":"RCDT","sub_code":"ESCT"}`, "", "transfer"},
		"buy":                      {"DBIT", `,"bank_transaction_code":{"code":"SETT","sub_code":"TRAD"}`, "", "buy"},
		"sell":                     {"CRDT", `,"bank_transaction_code":{"code":"SECU","sub_code":"SETT-TRAD"}`, "", "sell"},
		"cash at a card":           {"DBIT", `,"bank_transaction_code":{"code":"CCRD","sub_code":"CWDL"}`, "", "expense"},
		"family alone":             {"DBIT", `,"bank_transaction_code":{"code":"PMNT"}`, "", "expense"},
		"conflicting":              {"DBIT", `,"bank_transaction_code":{"code":"CCRD-RCDT","sub_code":"INTR-POSD"}`, "", "expense"},
		"own numbers":              {"DBIT", `,"bank_transaction_code":{"code":"166","sub_code":"8501"}`, "", "expense"},
		"identifiers only":         {"CRDT", `,"entry_reference":"R-1","reference_number":"RF07","debtor_agent":{"name":"Agent"},"transaction_id":"T"`, "", "income"},
	} {
		entry := `{"status":"BOOK","booking_date":"2026-01-02","credit_debit_indicator":"` + tc.direction + `","transaction_amount":{"currency":"EUR","amount":"1"}` + tc.fields + `}`
		pages, err := read(t.Context(), newClient(t, serve(t, answer(`{"transactions":[`+entry+`]}`)), nil), "uid", "")
		if err != nil || len(pages) != 1 || len(pages[0]) != 1 {
			t.Fatal(name, err)
		}
		got := pages[0][0]
		if got.TitleText != tc.text || got.TitleKind != tc.kind || got.CounterpartyName != "" || got.Purpose != "" {
			t.Errorf("%s: %q, %q", name, got.TitleText, got.TitleKind)
		}
		// A stored entry gets the same title as a new one.
		text, kind, err := enablebanking.New("", nil).StoredTitle(got.Raw)
		if err != nil || text != tc.text || kind != tc.kind {
			t.Errorf("%s stored: %q, %q, %v", name, text, kind, err)
		}
	}
	for _, raw := range []string{"", "null", "[]", `{"note":`, `"secret"`} {
		if _, _, err := enablebanking.New("", nil).StoredTitle(json.RawMessage(raw)); !errors.Is(err, bank.ErrUnreadable) {
			t.Errorf("%q: %v", raw, err)
		}
	}
	if text, kind, err := enablebanking.New("", nil).StoredTitle(json.RawMessage("{}")); text+kind != "" || err != nil {
		t.Errorf("empty entry: %q, %q, %v", text, kind, err)
	}
}

func TestBalanceAfterAndShape(t *testing.T) {
	t.Parallel()
	entry := func(date, after string) string {
		return `{"status":"BOOK","booking_date":"` + date + `","credit_debit_indicator":"DBIT","transaction_amount":{"currency":"EUR","amount":"1"}` + after + `}`
	}
	list := []string{
		entry("2026-01-02", `,"balance_after_transaction":{"currency":"EUR","amount":"-12.3400"}`),
		entry("2026-01-02T08:30:00+01:00", `,"balance_after_transaction":{"currency":"USD","amount":7}`),
		entry("2026-01-02", `,"balance_after_transaction":{"amount":"5"}`),
		entry("2026-01-02", `,"balance_after_transaction":{"currency":"EUR","amount":"1,5"}`),
		entry("2026-01-02", `,"note":"Private note","creditor":{"name":"Private name"},"remittance_information":["", "Private purpose"]`),
		// Left out of the rows and still counted.
		entry("2020-01-02", ""), `{"status":"RJCT","private_key_name":"Private"}`,
	}
	c := newClient(t, serve(t, answer(`{"transactions":[`+strings.Join(list, ",")+`]}`)), nil)
	err := c.Transactions(t.Context(), "uid", "2026-01-01", "EUR", func(p bank.Page) error {
		if len(p.Entries) != 5 {
			t.Fatalf("%d entries", len(p.Entries))
		}
		var after []string
		for i, e := range p.Entries {
			if e.BalanceAfter != nil {
				after = append(after, e.BalanceAfter.Amount+" "+e.BalanceAfter.Currency)
			}
			if e.BookedAt.IsZero() != (i != 1) {
				t.Errorf("entry %d: time %v", i, e.BookedAt)
			}
		}
		if diff := cmp.Diff([]string{"-12.3400 EUR", "7 USD"}, after); diff != "" {
			t.Error(diff)
		}
		want := bank.EntryShape{Count: 7, Booked: 6, Fields: map[string]int{
			"booking_date": 6, "booking_time": 1, "balance_after_transaction": 2, "note": 1, "counterparty_name": 1, "remittance_information": 1,
		}}
		if diff := cmp.Diff(want, p.Shape); diff != "" {
			t.Error(diff)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCountries(t *testing.T) {
	t.Parallel()
	endpoint := serve(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/aspsps" || q.Has("country") || q.Get("service") != "AIS" || q.Get("psu_type") != "personal" {
			t.Error("wrong discovery filters")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"aspsps":[{"country":"DE"},{"country":"at"},{"country":"AT"},{"country":"DE"},{"country":"USA"},{"country":"12"},{}]}`)
	}))
	c := newClient(t, endpoint, &http.Client{})
	got, err := c.Countries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]string{"AT", "DE"}, got); diff != "" {
		t.Error(diff)
	}
	if _, err := c.Banks(t.Context(), ""); err == nil {
		t.Error("missing country accepted")
	}
}

func TestExactAmounts(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ amount, unit, fallback, want string }{
		{`"-0007.7700"`, "", "EUR", "0007.7700 EUR"},
		{`"+1.00000"`, `,"currency":null`, "USD", "1 USD"},
		{`999999999999999.99990`, `,"currency":""`, "EUR", "999999999999999.9999 EUR"},
		{`-10E-5`, `,"currency":"CHF"`, "XXX", "0.0001 CHF"},
		{`1e+14`, "", "EUR", "100000000000000 EUR"},
		{`"00000000000000001.234500"`, "", "EUR", "1.2345 EUR"},
		{`1e-5`, "", "EUR", ""},
		{`1`, `,"currency":"XXX"`, "EUR", ""},
		{`1e15`, "", "EUR", ""},
		{`1e9999999999999999`, "", "EUR", ""},
		{`-1e-2147483648`, "", "EUR", ""},
		{`"1e2"`, "", "EUR", ""},
		{`"1.00001"`, "", "EUR", ""},
		{`false`, "", "EUR", ""},
		{`null`, "", "EUR", ""},
		{`{}`, "", "EUR", ""},
		{`1`, `,"amount":2`, "EUR", ""},
		{`1`, `,"currency":"eur"`, "EUR", ""},
		{`1`, `,"currency":123`, "EUR", ""},
		{`1`, "", "XXX", ""},
		{`1`, "", "eu", ""},
	} {
		body := `{"transactions":[{"status":"BOOK","booking_date":"2026-01-01","credit_debit_indicator":"CRDT","transaction_amount":{"amount":` + tc.amount + tc.unit + `}}]}`
		c := newClient(t, serve(t, answer(body)), nil)
		calls := 0
		err := c.Transactions(t.Context(), "uid", "", tc.fallback, func(page bank.Page) error {
			rows, refused := page.Entries, page.Refused
			calls++
			if tc.want == "" {
				if len(rows) != 0 || len(refused) != 1 {
					t.Errorf("expected refusal for %s", body)
				}
			} else if len(refused) != 0 || len(rows) != 1 || rows[0].Amount+" "+rows[0].Currency != tc.want {
				t.Errorf("wrong mapping for %s", body)
			}
			return nil
		})
		if err != nil || calls != 1 {
			t.Fatalf("calls %d, error %v", calls, err)
		}
	}
}

func TestRowsAroundRefusal(t *testing.T) {
	t.Parallel()
	const good = `{"status":"BOOK","booking_date":"2026-01-03","value_date":"2026-01-02","transaction_date":"2026-01-01","credit_debit_indicator":"DBIT","transaction_amount":{"amount":1.25}}`
	body := `{"transactions":[` + good + `,{"status":"BOOK","value_date":"2026-01-01"},{"status":"HOLD","transaction_amount":{"amount":-1234567890123456.123456}},{"status":"RJCT"},` + good + `]}`
	c := newClient(t, serve(t, answer(body)), nil)
	err := c.Transactions(t.Context(), "uid", "2026-01-03", "EUR", func(page bank.Page) error {
		rows, refused := page.Entries, page.Refused
		if len(rows) != 2 || rows[0].Amount != "-1.25" || rows[1].BookingDate != "2026-01-03" {
			t.Error("missing neighbors")
		}
		want := []bank.Refusal{{JSONType: "number", Sign: "negative", WholeDigits: 16, FractionDigits: 5, CurrencyEmpty: true}}
		if diff := cmp.Diff(want, refused); diff != "" {
			t.Error(diff)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPageResponses(t *testing.T) {
	t.Parallel()
	for _, body := range []string{"", "null", "[]", "false", `{"transactions":"secret"}`, `{"transactions":`, `{"continuation_key":"secret"}`, "{}", `{"transactions":null}`} {
		c := newClient(t, serve(t, answer(body)), nil)
		pages, err := read(t.Context(), c, "uid", "")
		if body == "{}" || body == `{"transactions":null}` {
			if err != nil || len(pages) != 1 || len(pages[0]) != 0 {
				t.Errorf("empty page: %v", err)
			}
		} else if !errors.Is(err, bank.ErrUnreadable) || strings.Contains(err.Error(), "secret") {
			t.Errorf("unexpected error for %q: %v", body, err)
		}
	}
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	_, err := read(ctx, newClient(t, serve(t, answer("{}")), nil), "uid", "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("deadline: %v", err)
	}
}

func TestEndlessPages(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	c := newClient(t, serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"continuation_key":"%d"}`, calls.Add(1))
	})), nil)
	_, err := read(t.Context(), c, "uid", "")
	if !errors.Is(err, bank.ErrUnreadable) || calls.Load() != 1000 {
		t.Errorf("pages %d, error %v", calls.Load(), err)
	}
}

func TestAttendedRequirements(t *testing.T) {
	t.Parallel()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/aspsps" {
			_, _ = io.WriteString(w, `{"aspsps":[{"country":"AT","name":"Bank","required_psu_headers":["Psu-Geo-Location"]},{"country":"DE","name":"Other","required_psu_headers":["Unknown"]},{"country":"DE","name":"Bank","required_psu_headers":["PSU-ACCEPT-LANGUAGE"]}]}`)
			return
		}
		if r.Header.Get("Psu-Accept-Language") != "de" || r.Header.Get("Psu-Referer") != "" {
			t.Error("wrong browser fields")
		}
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, `{"error":"PSU_HEADER_NOT_PROVIDED"}`)
	})
	c := newClient(t, serve(t, h), nil)
	data := bank.RequestData{IP: "192.0.2.1", UserAgent: "Browser", Referer: "https://example.com"}
	for _, name := range []string{"Other", "Bank", "Unknown"} {
		if _, err := c.Attended(t.Context(), "DE", name, data); !errors.Is(err, bank.ErrRequestData) {
			t.Errorf("missing requirement: %v", err)
		}
	}
	data.Language = "de"
	manual, err := c.Attended(t.Context(), "DE", "Bank", data)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := manual.Balances(t.Context(), "uid", ""); !errors.Is(err, bank.ErrRequestData) {
		t.Errorf("missing header response: %v", err)
	}
}

func TestBalanceCurrencies(t *testing.T) {
	t.Parallel()
	const usd = `{"balance_type":"CLBD","reference_date":"2026-02-01","balance_amount":{"currency":"USD","amount":"0"}}`
	const eur = `{"balance_type":"ITBD","reference_date":"2026-02-02","balance_amount":{"currency":"EUR","amount":"1"}}`
	for _, list := range []string{usd + "," + eur, eur + "," + usd} {
		c := newClient(t, serve(t, answer(`{"balances":[`+list+`]}`)), nil)
		for _, unit := range []string{"", "XXX", "USD", "CAD"} {
			got, _, err := c.Balances(t.Context(), "uid", unit)
			if err != nil {
				t.Fatal(err)
			}
			switch unit {
			case "CAD":
				if len(got) != 0 {
					t.Fatal("unrelated currency selected")
				}
			case "USD":
				if len(got) != 1 || got[0].Amount != "0" {
					t.Fatal("zero balance lost")
				}
			default:
				if len(got) != 2 || got[0].Currency != "EUR" || got[1].Currency != "USD" || got[0].Date == got[1].Date {
					t.Fatal("expected separate dated balances")
				}
			}
		}
	}
	for _, invalid := range []string{"XXX", "", "eu"} {
		c := newClient(t, serve(t, answer(`{"balances":[`+strings.Replace(usd, "USD", invalid, 1)+`]}`)), nil)
		if got, _, err := c.Balances(t.Context(), "uid", "XXX"); err != nil || len(got) != 0 {
			t.Fatal("expected an untyped balance to be skipped")
		}
	}
	c := newClient(t, serve(t, answer(`{"balances":[`+strings.Replace(usd, `"0"`, `"invalid"`, 1)+`]}`)), nil)
	if _, _, err := c.Balances(t.Context(), "uid", "XXX"); err == nil || !strings.Contains(err.Error(), "invalid amount") {
		t.Fatal("expected an invalid amount error")
	}
}

func TestEndSessionConfirmation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		code   string
		status int
		want   error
	}{
		{"SESSION_DOES_NOT_EXIST", 404, nil},
		{"CLOSED_SESSION", 401, bank.ErrConsentRevoked},
		{"REVOKED_SESSION", 401, bank.ErrConsentRevoked},
		{"EXPIRED_SESSION", 401, bank.ErrConsentExpired},
		{"", 404, nil},
		{"TEMPORARY", 503, nil},
	} {
		t.Run(http.StatusText(tc.status)+tc.code, func(t *testing.T) {
			c := newClient(t, serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprintf(w, `{"code":%d,"error":%q,"message":"private-detail"}`, tc.status, tc.code)
			})), &http.Client{})
			err := c.EndSession(t.Context(), "private-session")
			if tc.code == "" || tc.status == 503 {
				if err == nil || errors.Is(err, bank.ErrConsentRevoked) || errors.Is(err, bank.ErrConsentExpired) {
					t.Fatal("ambiguous response confirmed deletion")
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatalf("unexpected result %v", err)
			}
			if err != nil {
				checkClean(t, err, "private-detail", "private-session")
			}
			if tc.code == "SESSION_DOES_NOT_EXIST" {
				if _, err := c.CreateSession(t.Context(), "private-code"); err == nil || errors.Is(err, bank.ErrConsentRevoked) {
					t.Fatal("absence changed session creation")
				}
			}
		})
	}
}

func TestStoredDetails(t *testing.T) {
	t.Parallel()
	p := enablebanking.New("", nil)
	got := p.StoredDetails([]byte(`{"debtor":{"name":"Sender"},"creditor":{"name":"Receiver"},"exchange_rate":{"unit_currency":"EUR","exchange_rate":"1.012345678901","rate_type":"SPOT"},"original_amount":{"amount":"14.05","currency":"USD"},"end_to_end_id":"invoice","note":"Purchase","balance_after_transaction":{"amount":"bad","currency":"EUR"},"transaction_id":"internal"}`))
	want := bank.Details{DebtorName: "Sender", CreditorName: "Receiver", ExchangeRate: "1.012345678901", UnitCurrency: "EUR", RateType: "SPOT", OriginalAmount: "14.05", OriginalCurrency: "USD", EndToEndID: "invoice", Note: "Purchase"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
}
