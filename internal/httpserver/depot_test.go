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
	if rec.Code != http.StatusFound || err != nil || to.Path != "/de-DE/bank-access" {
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
	f.exec(t, "UPDATE web_sessions SET expires_at = expires_at + make_interval(secs => $1)", d.Seconds())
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
	f := newFixture(t)
	p := f.signIn(t, ada)
	trDepot := p.manualAccount("Trade Republic Depot", "depot", "90")
	scDepot := p.manualAccount("Scalable Capital Depot", "depot", "190")
	savings := p.manualAccount("Scalable Capital Tagesgeld", "savings", "25")
	clearing := p.manualAccount("Scalable Capital Broker Verrechnungskonto", "current", "35")
	bank := p.manualAccount("Trade Republic", "current", "50")
	stored := f.storedOnly(t)
	month := f.clock.Now().AddDate(0, 0, -f.clock.Now().Day()).Format("2006-01-02")
	for id, amount := range map[uuid.UUID]string{trDepot.Id: "90", scDepot.Id: "190", savings.Id: "25", clearing.Id: "35", bank.Id: "50"} {
		stored(id, month, amount)
	}
	before := p.netWorth("person", month[:7])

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
	if parts := found.Items[0].Parts; *parts[0].Amount != "100.0000" || parts[0].Positions != 2 || parts[0].ExcludedByDefault || !parts[1].ExcludedByDefault || parts[1].Id != "cash:c" {
		t.Errorf("parts of Trade Republic: %+v", parts)
	}
	p.get(second+"/portfolios", &found)
	if parts := found.Items[0].Parts; len(parts) != 3 || parts[1].ExcludedByDefault || parts[2].Name != "Tagesgeld" || parts[2].SubAccount != "Other Positions" {
		t.Errorf("parts of Scalable Capital: %+v", parts)
	}
	// Nothing is linked by itself.
	if got, _ := p.total("person"); got != "390.00" {
		t.Fatalf("before a link: %s", got)
	}

	var c gen.DepotConnection
	p.do(http.MethodPut, first+"/links/"+trDepot.Id.String(), partOf("tr", "securities", "securities"), 200, &c)
	if len(c.Links) != 1 || c.Links[0].AccountName != "Trade Republic Depot" || c.Reading {
		t.Errorf("%+v", c)
	}
	p.do(http.MethodPut, second+"/links/"+scDepot.Id.String(), partOf("sc", "securities", "securities"), 200, nil)
	p.do(http.MethodPut, second+"/links/"+clearing.Id.String(), partOf("sc", "cash:e", "clearing"), 200, nil)
	p.do(http.MethodPut, second+"/links/"+savings.Id.String(), partOf("sc", "cash:f", "savings"), 200, nil)

	want := func(amount string) {
		t.Helper()
		if got, _ := p.total("person"); got != amount {
			t.Errorf("total %s, want %s", got, amount)
		}
		// The past stays, and so do the accounts.
		if diff := cmp.Diff(before, p.netWorth("person", month[:7])); diff != "" {
			t.Errorf("the month before the link changed:\n%s", diff)
		}
		if len(p.accounts()) != 5 {
			t.Errorf("%d accounts", len(p.accounts()))
		}
	}
	want("420.00")
	p.refresh(first)
	p.refresh(second)
	p.refresh(second)
	want("420.00")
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
	want("430.50")

	// A holding without a value publishes no sum: the last complete one stays and is old.
	f.pass(t, 24*time.Hour)
	broken := sc
	broken.Holdings = append(slices.Clone(sc.Holdings), stock("g", "", f.clock.quote()))
	f.parqet.Set("client-sc", broken)
	f.readDepots(t)
	want("430.50")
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
	p.do(http.MethodDelete, second+"/links/"+scDepot.Id.String(), nil, http.StatusNoContent, nil)
	p.refused(http.MethodDelete, second+"/links/"+scDepot.Id.String(), nil, http.StatusNotFound, "not_found")
	want("430.50")
	if got, v := p.valuation(scDepot.Id); got != "210.50" || v.Linked || v.Source != gen.ValueSourceDepot || v.Availability != gen.ValueAvailable {
		t.Errorf("after the end: %s %+v", got, v)
	}
	p.do(http.MethodPut, "/v1/accounts/"+scDepot.Id.String()+"/balance", map[string]any{"amount": "300", "date": f.clock.Now().Format("2006-01-02")}, 200, nil)
	p.worthOf(scDepot.Id, "300.00", gen.ValueAvailable)
	want("520.00")
	f.pass(t, 24*time.Hour)
	f.readDepots(t)
	p.worthOf(scDepot.Id, "300.00", gen.ValueAvailable)
}

func TestDepotPositions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Depot", "depot", "1")
	odd := stock("odd", "1e2", "")
	odd.Shares, odd.Gain, odd.PurchasePrice = "1.5e-7", "", ""
	foreign := stock("us", "200.10", f.clock.quote())
	foreign.OriginalCurrency = "USD"
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{odd, foreign}})
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("p", "securities", "securities"), 200, nil)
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
	a := p.manualAccount("Depot", "depot", "1")
	quote := f.clock.quote()
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", quote)}})
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("p", "securities", "securities"), 200, nil)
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
	first, second := p.manualAccount("One", "depot", "1"), p.manualAccount("Two", "depot", "2")
	current := p.manualAccount("Current", "current", "3")
	portfolio := parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{
		stock("a", "10", ""), cash("c", "", "5"), {ID: "usd", Type: "cash", Value: "7", Currency: "USD"}, {ID: "locked", Type: "cash", Value: "1", Locked: true},
	}}
	_, path := p.connectDepot("client", portfolio)
	put := path + "/links/"
	securities := partOf("p", "securities", "securities")
	p.do(http.MethodPut, put+first.Id.String(), securities, 200, nil)
	links := func() int { return f.count(t, "SELECT count(*) FROM depot_links") }
	// The same again asks nobody and changes nothing.
	asked := len(f.parqet.Requests())
	p.do(http.MethodPut, put+first.Id.String(), securities, 200, nil)
	if len(f.parqet.Requests()) != asked || links() != 1 {
		t.Error("the same link again is not free")
	}
	p.refused(http.MethodPut, put+second.Id.String(), securities, 409, "depot_part_linked")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:usd", "clearing"), 409, "depot_part_unavailable")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:locked", "clearing"), 409, "depot_part_unavailable")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:none", "clearing"), 409, "depot_part_unavailable")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("none", "securities", "securities"), 409, "depot_part_unavailable")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:c", "savings"), 409, "depot_kind_mismatch")
	p.refused(http.MethodPut, put+current.Id.String(), partOf("p", "cash:c", "securities"), 400, "invalid_request")
	p.refused(http.MethodPut, put+uuid.NewString(), securities, 404, "not_found")
	if links() != 1 {
		t.Errorf("%d links after refusals", links())
	}
	// An account that a link gives the value of keeps its kind, its balance and itself.
	one := "/v1/accounts/" + first.Id.String()
	p.refused(http.MethodPatch, one, map[string]any{"kind": "savings"}, 409, "depot_kind_mismatch")
	p.do(http.MethodPatch, one, map[string]any{"name": "Renamed"}, 200, nil)
	p.refused(http.MethodDelete, one, nil, 409, "account_depot_linked")
	p.refused(http.MethodPost, "/v1/transactions", entry(first.Id, "-1", "x"), 409, "account_depot_linked")

	// A household counts one part once, also over two people, and a member changes no link.
	p.share(first.Id, h.Id, nil)
	_, theirs := other.connectDepot("client-2", portfolio)
	own := other.manualAccount("Own", "depot", "0")
	other.refused(http.MethodPut, theirs+"/links/"+own.Id.String(), securities, 409, "depot_part_linked")
	other.refused(http.MethodPut, theirs+"/links/"+first.Id.String(), securities, 403, "not_manager")
	other.refused(http.MethodDelete, put+first.Id.String(), nil, 404, "not_found")
	if got, _ := other.total("household"); got != "10.00" {
		t.Errorf("household: %s", got)
	}
	var shared gen.DepotPositionList
	other.get("/v1/accounts/"+first.Id.String()+"/positions", &shared)
	if len(shared.Items) != 1 {
		t.Errorf("a member sees %d positions", len(shared.Items))
	}

	// Another part takes the place of the link of the day.
	portfolio.ID = "p2"
	portfolio.Holdings = []parqetstub.Holding{stock("b", "20", "")}
	f.parqet.Set("client", portfolio)
	p.do(http.MethodPut, put+first.Id.String(), partOf("p2", "securities", "securities"), 200, nil)
	p.worthOf(first.Id, "20.00", gen.ValueAvailable)

	// Without the connection the accounts stay and take values by hand again.
	p.do(http.MethodDelete, path, nil, http.StatusNoContent, nil)
	p.refused(http.MethodGet, path, nil, 404, "not_found")
	p.worthOf(first.Id, "20.00", gen.ValueAvailable)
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
	p.refused(http.MethodPut, put, partOf("p", "cash:c", "clearing"), 409, "account_connected")
	p.do(http.MethodDelete, "/v1/bank-connections/"+c.Id.String(), nil, http.StatusNoContent, nil)
	p.do(http.MethodPut, put, partOf("p", "cash:c", "clearing"), 200, nil)
	var again gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": "DE"}, http.StatusCreated, &again)
	if got := p.callback(p.authorize(again.Id.String())); got != "depot_linked" {
		t.Errorf("a consent for a linked account: %s", got)
	}
	p.worthOf(a.Id, "5.00", gen.ValueAvailable)
	if source := p.get1(a.Id).Balance.Source; source != nil {
		t.Errorf("a value of a depot passes for one of %s", *source)
	}
	balance := "/v1/accounts/" + a.Id.String() + "/balance"
	enter := map[string]any{"amount": "77", "date": today()}
	p.refused(http.MethodPut, balance, enter, 409, "account_depot_linked")
	p.do(http.MethodDelete, put, nil, http.StatusNoContent, nil)
	f.balances(t)
	if got := p.callback(p.authorize(again.Id.String())); got != "connected" {
		t.Errorf("after the end of the link: %s", got)
	}
	f.run(t)
	// The bank gives no balance, so the last value stands until the person enters one, also on its day.
	p.worthOf(a.Id, "5.00", gen.ValueAvailable)
	p.do(http.MethodPut, balance, enter, http.StatusOK, nil)
	p.worthOf(a.Id, "77.00", gen.ValueAvailable)
	if source := p.get1(a.Id).Balance.Source; source == nil || *source != "manual" {
		t.Errorf("the entered balance has the source %v", source)
	}
}

func TestDepotCallbackNeedsTheOwnOpenState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	id := p.addDepot("client")
	var list gen.DepotConnectionList
	p.get("/v1/depot-connections", &list)
	if list.RedirectUrl != "https://api.example.com/v1/depot-callback" || len(list.Items) != 1 {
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
	_, path := p.connectDepot("client")
	before := len(f.parqet.Requests())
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
	a := p.manualAccount("Depot", "depot", "1")
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}})
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("p", "securities", "securities"), 200, nil)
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
	a := p.manualAccount("Depot", "depot", "1")
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}})
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("p", "securities", "securities"), 200, nil)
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
	a := p.manualAccount("Depot", "depot", "1")
	portfolio := parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}}
	id, path := p.connectDepot("client", portfolio)
	put := path + "/links/" + a.Id.String()
	p.do(http.MethodPut, put, partOf("p", "securities", "securities"), 200, nil)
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
		p.do(http.MethodDelete, put, nil, http.StatusNoContent, nil)
	})
	p.worthOf(a.Id, "10.00", gen.ValueAvailable)

	// A lease that ended belongs to the next read, and the first one stores nothing.
	p.do(http.MethodPut, put, partOf("p", "securities", "securities"), 200, nil)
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
	p.worthOf(a.Id, "51.00", gen.ValueAvailable)
	f.duringDepotRead(t, func() { p.do(http.MethodDelete, path, nil, http.StatusNoContent, nil) })
	p.worthOf(a.Id, "51.00", gen.ValueAvailable)
	if n := f.count(t, "SELECT count(*) FROM depot_connections WHERE tokens IS NOT NULL OR lease_id IS NOT NULL"); n != 0 {
		t.Error("a removed connection has work or a secret")
	}
}

func TestAnUnknownDepotValueIsNotZero(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": "Dollars", "kind": "depot", "currency": "USD", "balance": "5", "date": today()}, 201, &a)
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "USD", Holdings: []parqetstub.Holding{stock("a", "10", "")}})
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("p", "securities", "securities"), 200, nil)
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
	a := p.manualAccount("Depot", "depot", "1")
	_, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "10", "")}})
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("p", "securities", "securities"), 200, nil)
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
	a := p.manualAccount("Depot", "depot", "1")
	id, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Name: "Secret Portfolio", Currency: "EUR", Holdings: []parqetstub.Holding{stock("a", "1234.56", f.clock.quote())}})
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("p", "securities", "securities"), 200, nil)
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
	p.do(http.MethodDelete, "/v1/me", nil, http.StatusNoContent, nil)
	for _, table := range []string{"depot_connections", "depot_links", "depot_mappings", "depot_valuations", "depot_positions"} {
		if n := f.count(t, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%d rows in %s after the person left", n, table)
		}
	}
}
