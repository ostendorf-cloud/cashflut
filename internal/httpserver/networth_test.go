// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"errors"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/parqetstub"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

func (p *person) netWorth(view, month string) []gen.NetWorthCurrency {
	p.t.Helper()
	var out gen.NetWorth
	p.get("/v1/net-worth?view="+view+"&month="+month, &out)
	return out.Currencies
}

func thisMonth() string { return time.Now().UTC().Format("2006-01") }

// storedOnly replaces every stored balance with those the test adds, on days in the past, which no
// request can set.
func (f *fixture) storedOnly(t *testing.T) func(account uuid.UUID, day, amount string) {
	t.Helper()
	f.exec(t, `DELETE FROM balances`)
	return func(account uuid.UUID, day, amount string) {
		t.Helper()
		f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
			SELECT uuidv7(), space_id, id, $2, $3, currency FROM accounts WHERE id = $1`, account, day, amount)
	}
}

// listed are the accounts of a currency with what they count.
func listed(t *testing.T, c gen.NetWorthCurrency) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, a := range c.Accounts {
		out[a.Name] = rounded(t, a.Amount)
	}
	return out
}

func worth(month, amount, assets, debts string, missing int) gen.NetWorthMonth {
	return gen.NetWorthMonth{Month: month, Amount: amount, Assets: assets, Debts: debts, AccountsMissing: missing, AccountsStale: new(0)}
}

func TestNetWorthOfAPersonAndAHousehold(t *testing.T) {
	t.Parallel()
	// PostgreSQL checks invitation expiry against its own clock. Start in the
	// next month so the invitations stay open and opening balances stay in that month.
	year, currentMonth, _ := time.Now().UTC().Date()
	f := newFixtureAt(t, time.Date(year, currentMonth+1, 10, 12, 0, 0, 0, time.UTC))
	month := f.clock.Now().Format("2006-01")
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	anna.manualAccount("Current", "current", "1000")
	// A loan counts as a minus, however it was entered.
	anna.manualAccount("Loan entered as owed", "loan", "-200")
	anna.manualAccount("Loan entered as a figure", "loan", "300")
	anna.manualAccount("Depot", "depot", "5000")
	joint := anna.manualAccount("Joint", "current", "100.01")
	jointLoan := anna.manualAccount("Joint loan", "loan", "50.01")
	anna.share(joint.Id, h.Id, nil)
	anna.share(jointLoan.Id, h.Id, nil)
	ben.manualAccount("Private of Ben", "savings", "999")

	only := func(p *person, view string) gen.NetWorthCurrency {
		t.Helper()
		got := p.netWorth(view, month)
		if len(got) != 1 || got[0].Currency != "EUR" || len(got[0].Months) == 0 {
			t.Fatalf("%s: %+v", view, got)
		}
		return got[0]
	}
	for _, c := range []struct {
		name     string
		who      *person
		view     string
		want     gen.NetWorthMonth
		accounts map[string]string
	}{
		{
			// Each half is rounded before it is added: 50.01 and 25.01.
			"person", anna, "person", worth(month, "5525.00", "6050.01", "-525.01", 0),
			map[string]string{
				"Current": "1000.00", "Loan entered as owed": "-200.00", "Loan entered as a figure": "-300.00",
				"Depot": "5000.00", "Joint": "50.01", "Joint loan": "-25.01",
			},
		},
		{
			"household", anna, "household", worth(month, "50.00", "100.01", "-50.01", 0),
			map[string]string{"Joint": "100.01", "Joint loan": "-50.01"},
		},
		{
			"person of the other member", ben, "person", worth(month, "1024.00", "1049.01", "-25.01", 0),
			map[string]string{"Private of Ben": "999.00", "Joint": "50.01", "Joint loan": "-25.01"},
		},
		{
			"household of the other member", ben, "household", worth(month, "50.00", "100.01", "-50.01", 0),
			map[string]string{"Joint": "100.01", "Joint loan": "-50.01"},
		},
	} {
		// Manual balances are stored as of yesterday. On the first day
		// the previous month therefore has the same known balance.
		if f.clock.Now().Day() == 1 {
			c.want.Change = new("0")
		}
		got := only(c.who, c.view)
		if diff := cmp.Diff(c.want, got.Months[len(got.Months)-1], cmpAmounts()); diff != "" {
			t.Errorf("%s: %s", c.name, diff)
		}
		if diff := cmp.Diff(c.accounts, listed(t, got)); diff != "" {
			t.Errorf("%s: %s", c.name, diff)
		}
	}

	// The accounts of the running month are what the accounts say, apart from the sign of a loan.
	mine := map[uuid.UUID]string{}
	for _, a := range anna.accounts() {
		r, ok := new(big.Rat).SetString(*a.MyBalance)
		if !ok {
			t.Fatal(*a.MyBalance)
		}
		if a.Kind == "loan" {
			r.Abs(r).Neg(r)
		}
		mine[a.Id] = r.FloatString(2)
	}
	counted := map[uuid.UUID]string{}
	for _, a := range only(anna, "person").Accounts {
		counted[a.Id] = rounded(t, a.Amount)
	}
	if diff := cmp.Diff(mine, counted); diff != "" {
		t.Error(diff)
	}
}

func TestNetWorthCourseOfADepot(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	depot := p.manualAccount("Depot", "depot", "0")
	current := p.manualAccount("Current", "current", "0")
	stored := f.storedOnly(t)
	stored(depot.Id, "2025-02-10", "5000")
	stored(depot.Id, "2025-05-31", "6000")
	stored(current.Id, "2025-03-31", "500")
	stored(current.Id, "2025-05-10", "700")
	p.book(current.Id, "2025-04-10", "-50", "x")
	p.book(current.Id, "2025-05-20", "-30", "x")

	got := p.netWorth("person", chosen)
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	want := []gen.NetWorthMonth{
		// Before the first value of the depot it is missing. Before the first transaction the current
		// account is missing too, so these months have no point.
		worth("2025-02", "5000.00", "5000.00", "0", 1),
		worth("2025-03", "5500.00", "5500.00", "0", 0),
		// The depot keeps its value. The current account is the next stored balance.
		worth("2025-04", "5700.00", "5700.00", "0", 0),
		worth("2025-05", "6670.00", "6670.00", "0", 0),
		worth("2025-06", "6670.00", "6670.00", "0", 0),
	}
	want[2].Change = new("200")
	want[3].Change = new("970")
	want[4].Change = new("0")
	if diff := cmp.Diff(want, got[0].Months, cmpAmounts()); diff != "" {
		t.Error(diff)
	}
	if diff := cmp.Diff(map[string]string{"Current": "670.00", "Depot": "6000.00"}, listed(t, got[0])); diff != "" {
		t.Error(diff)
	}

	path := "/v1/accounts/" + current.Id.String()
	p.do(http.MethodPatch, path, map[string]any{"kind": "depot"}, 200, nil)
	if fixed(t, p.netWorth("person", chosen)[0].Months[2].Amount) != "5450.00" {
		t.Error("depot should carry the last stored balance plus the manual entry")
	}
	p.do(http.MethodPatch, path, map[string]any{"kind": "fixed_term"}, 200, nil)
	if diff := cmp.Diff(want, p.netWorth("person", chosen)[0].Months, cmpAmounts()); diff != "" {
		t.Error(diff)
	}

	// The balances of the statistics have the same values of the depot.
	balances := p.currency("person", chosen, "EUR").Balances
	if len(balances) != len(got[0].Months) {
		t.Fatalf("%d balances, %d months", len(balances), len(got[0].Months))
	}
	for i, b := range balances {
		if fixed(t, b.Amount) != fixed(t, got[0].Months[i].Amount) {
			t.Errorf("%s: balance %s, net worth %s", b.Month, b.Amount, got[0].Months[i].Amount)
		}
	}

	// An account without a balance in the chosen month is listed without an amount.
	early := p.netWorth("person", "2025-02")
	if len(early) != 1 {
		t.Fatalf("%+v", early)
	}
	if diff := cmp.Diff(map[string]string{"Current": "null", "Depot": "5000.00"}, listed(t, early[0])); diff != "" {
		t.Error(diff)
	}
	// Without any value in the 13 months there is no currency.
	if before := p.netWorth("person", "2024-01"); len(before) != 0 {
		t.Errorf("before the first value: %+v", before)
	}
}

func TestNetWorthKeepsTheCurrenciesApart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.manualAccount("Current", "current", "10")
	p.newAccount("Dollars", "USD", "")

	got := p.netWorth("person", thisMonth())
	if len(got) != 2 || got[0].Currency != "EUR" || got[1].Currency != "USD" {
		t.Fatalf("%+v", got)
	}
	for i, want := range []string{"10.00", "0.00"} {
		months := got[i].Months
		if len(months) == 0 || fixed(t, months[len(months)-1].Amount) != want || len(got[i].Accounts) != 1 {
			t.Errorf("%s: %+v", got[i].Currency, got[i])
		}
	}
}

func TestNetWorthRefusals(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	if got := p.netWorth("person", chosen); len(got) != 0 {
		t.Errorf("without accounts: %+v", got)
	}
	p.refused(http.MethodGet, "/v1/net-worth?view=household&month="+chosen, nil, 404, "not_found")
	for _, query := range []string{
		"view=person&period=own&all=true", "view=person&period=month", "month=" + chosen, "view=all&month=" + chosen, "view=person&month=2025-13", "view=person&month=0000-01",
	} {
		p.refused(http.MethodGet, "/v1/net-worth?"+query, nil, 400, "invalid_request")
	}
}

func TestDisabledAccountKeepsHistory(t *testing.T) {
	for _, bankFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "bank first", false: "depot first"}[bankFirst], func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			var bankID, depotID, bankAccount, depotAccount uuid.UUID
			bank := func() {
				bankID = p.connect().Id
				bankAccount = p.account(bankstub.CurrentIBAN).Id
				for _, a := range p.accounts() {
					if a.Id != bankAccount && a.Id != depotAccount {
						p.switchAccount(a.Id, bankID, false)
					}
				}
				f.storedOnly(t)(bankAccount, "2026-02-01", "100")
			}
			depot := func() {
				id, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Broker: "traderepublic", Holdings: []parqetstub.Holding{cash("c", "Cash", "100")}})
				depotID = uuid.MustParse(id)
				for _, link := range p.depot(path).Links {
					if link.PartId == "cash:c" {
						depotAccount = link.AccountId
					} else {
						p.switchAccount(link.AccountId, depotID, false)
					}
				}
			}
			if bankFirst {
				bank()
				depot()
			} else {
				depot()
				bank()
			}
			f.exec(t, "UPDATE accounts SET institution_name='Demo', institution_country='DE' WHERE id IN ($1,$2)", bankAccount, depotAccount)
			f.exec(t, "UPDATE depot_links SET started_at='2026-02-01' WHERE account_id=$1", depotAccount)
			f.exec(t, "UPDATE depot_valuations SET as_of='2026-02-01' WHERE account_id=$1", depotAccount)
			original := p.transactions("&account_id=" + bankAccount.String())
			if len(original) == 0 {
				t.Fatal("missing bank history")
			}
			check := func(total string, both bool) {
				t.Helper()
				for _, month := range []string{"2026-03", thisMonth()} {
					points := p.netWorth("person", month)[0].Months
					if fixed(t, points[len(points)-1].Amount) != total {
						t.Fatalf("wrong total for %s: %v", month, points)
					}
				}
				for id, other := range map[uuid.UUID]uuid.UUID{bankAccount: depotAccount, depotAccount: bankAccount} {
					path := "/v1/accounts?connections=true&limit=1"
					for {
						var page gen.AccountList
						p.get(path, &page)
						if len(page.Items) == 1 && page.Items[0].Id == id {
							hint := page.Items[0].CounterpartId
							if both && (hint == nil || *hint != other) || !both && hint != nil {
								t.Fatal("wrong counterpart")
							}
							break
						}
						if page.NextCursor == nil {
							t.Fatal("missing account after reload")
						}
						path = "/v1/accounts?connections=true&limit=1&cursor=" + *page.NextCursor
					}
				}
			}
			check("200.00", true)
			for id, parent := range map[uuid.UUID]uuid.UUID{bankAccount: bankID, depotAccount: depotID} {
				p.switchAccount(id, parent, false)
				check("100.00", false)
				if id == bankAccount && len(p.transactions("&account_id="+id.String())) != 0 {
					t.Fatal("hidden bookings")
				}
				p.switchAccount(id, parent, true)
				check("200.00", true)
				if got := p.transactions("&account_id=" + bankAccount.String()); len(got) != len(original) || got[0].Id != original[0].Id {
					t.Fatal("lost booking history")
				}
			}
		})
	}
}

func TestPossibleDuplicate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	a := p.account(bankstub.CurrentIBAN)
	id, path := p.connectDepot("client", parqetstub.Portfolio{ID: "p", Currency: "EUR", Holdings: []parqetstub.Holding{cash("c", "Cash", "100")}})
	var b uuid.UUID
	for _, link := range p.depot(path).Links {
		if link.PartId == "cash:c" {
			b = link.AccountId
		}
	}
	f.exec(t, "UPDATE accounts SET institution_name='Demo', institution_country='DE' WHERE id IN ($1,$2)", a.Id, b)
	check := func(want bool) {
		t.Helper()
		var rows gen.AccountList
		p.get("/v1/accounts?connections=true", &rows)
		for _, row := range rows.Items {
			if row.Id == a.Id || row.Id == b {
				if (row.CounterpartId != nil) != want {
					t.Fatal("wrong duplicate warning")
				}
			}
		}
	}
	check(false)
	f.exec(t, "UPDATE accounts SET iban=$1 WHERE id=$2", bankstub.CurrentIBAN, b)
	check(true)
	for _, column := range []string{"institution_name", "institution_country", "kind", "currency"} {
		var original string
		if err := f.owner.QueryRow(t.Context(), "SELECT "+column+" FROM accounts WHERE id=$1", b).Scan(&original); err != nil {
			t.Fatal(err)
		}
		value := map[string]string{"institution_name": "Other", "institution_country": "AT", "kind": "savings", "currency": "USD"}[column]
		f.exec(t, "UPDATE accounts SET "+column+"=$1 WHERE id=$2", value, b)
		check(false)
		f.exec(t, "UPDATE accounts SET "+column+"=$1 WHERE id=$2", original, b)
	}
	p.switchAccount(a.Id, c.Id, false)
	check(false)
	p.switchAccount(a.Id, c.Id, true)
	p.switchAccount(b, uuid.MustParse(id), false)
	check(false)
}

func TestNetWorthHistoryRange(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Loan", "loan", "0")
	stored := f.storedOnly(t)
	stored(a.Id, "2023-01-31", "500")
	stored(a.Id, "2025-05-31", "400")
	stored(a.Id, "2025-06-30", "300")
	if len(p.netWorth("person", "2025-06")[0].Months) != 13 {
		t.Fatal("default course is not bounded")
	}
	var out gen.NetWorth
	p.get("/v1/net-worth?view=person&month=2025-06&all=true", &out)
	c := out.Currencies[0]
	if len(c.Months) != 30 || c.Months[0].Month != "2023-01" {
		t.Fatal("missing history")
	}
	equalAmounts(t, *c.Accounts[0].Previous, "-400")
	equalAmounts(t, *c.Accounts[0].Change, "100")
	equalAmounts(t, *c.Months[29].YearChange, "100")
	equalAmounts(t, *(*c.Composition)[0].Amount, "-300")
}

func TestNetWorthHistoryTimeout(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.manualAccount("Current", "current", "100")
	lock, err := f.owner.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Rollback(t.Context()) })
	if _, err := lock.Exec(t.Context(), "LOCK TABLE balances IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	service := statistics.New(f.pool, f.clock.Now)
	line := contract.Calendar(f.clock.Now())
	june, err := line.At("2025-06")
	if err != nil {
		t.Fatal(err)
	}
	in := statistics.Select{Periods: line, Chosen: june}
	_, _, err = service.WorthReport(ctx, p.me.Id, "person", in, true, false)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "57014" {
		t.Fatalf("expected PostgreSQL to cancel the statement, got %v", err)
	}
	if err := lock.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.WorthReport(ctx, p.me.Id, "person", in, true, false); err != nil {
		t.Fatal(err)
	}
}

func TestNetWorthSparseHistory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Current", "current", "0")
	stored := f.storedOnly(t)
	stored(a.Id, "1900-01-31", "100")
	stored(a.Id, "2025-04-15", "200")
	p.book(a.Id, "2025-02-28", "10", "x")
	p.book(a.Id, "2025-03-01", "30", "x")
	p.book(a.Id, "2025-04-15", "60", "x")
	p.book(a.Id, "2025-04-16", "-5", "x")
	p.book(a.Id, "2025-06-30", "1", "x")

	var out gen.NetWorth
	p.get("/v1/net-worth?view=person&month=2025-06&all=true", &out)
	months := out.Currencies[0].Months
	if len(months) != 1506 || months[0].Month != "1900-01" {
		t.Fatal("incomplete history")
	}
	for i, want := range []string{"100", "110", "140", "195", "195", "196"} {
		equalAmounts(t, months[1500+i].Amount, want)
	}
}

func TestEuroNetWorthUsesMonthEnd(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	eur := p.newAccount("Current", "EUR", giroIBAN)
	usd := p.newAccount("Dollars", "USD", "")
	store := f.storedOnly(t)
	store(usd.Id, "2025-05-01", "125")
	const path = "/v1/net-worth?view=person&month=2025-06&reporting=EUR"
	var unknown gen.NetWorth
	p.get(path, &unknown)
	if len(unknown.Currencies) != 0 || unknown.MissingCurrencies == nil || len(*unknown.MissingCurrencies) != 1 || (*unknown.MissingCurrencies)[0].AccountsMissing != 2 {
		t.Fatal("unknown balances must not create a zero point")
	}
	store(eur.Id, "2025-05-01", "10")
	var partial gen.NetWorth
	p.get(path, &partial)
	if len(partial.Currencies) != 1 || len(partial.Currencies[0].Months) != 2 {
		t.Fatal("expected the known portion of the course")
	}
	last := partial.Currencies[0].Months[1]
	if fixed(t, last.Amount) != "10.00" || last.AccountsMissing != 1 || last.Change != nil {
		t.Fatal("a missing rate must suppress the change")
	}
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2025-05-01',1.25),('USD','2025-06-30',2.50),('USD','2025-07-01',5)")
	var out gen.NetWorth
	p.get(path, &out)
	if len(out.Currencies) != 1 || out.Currencies[0].Currency != "EUR" {
		t.Fatal("expected a single EUR series")
	}
	months := out.Currencies[0].Months
	if len(months) < 2 || fixed(t, months[len(months)-2].Amount) != "110.00" || fixed(t, months[len(months)-1].Amount) != "60.00" {
		t.Fatal("unexpected course")
	}
	june := months[len(months)-1]
	if june.AccountsMissing != 0 || june.Change == nil || fixed(t, *june.Change) != "-50.00" {
		t.Fatal("dated quotes must restore the change")
	}
}
