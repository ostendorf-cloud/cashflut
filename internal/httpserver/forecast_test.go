// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

// monthStart is the first day of a month before or after the running one. Bookings on it leave
// nothing for the rest of a month.
func monthStart(offset int) string {
	y, m, _ := time.Now().UTC().Date()
	return time.Date(y, m+time.Month(offset), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
}

func (p *person) forecast(view string) []gen.ForecastCurrency {
	p.t.Helper()
	var out gen.Forecast
	p.get("/v1/forecast?view="+view, &out)
	return out.Currencies
}

func (p *person) euros(view string) gen.ForecastCurrency {
	p.t.Helper()
	for _, c := range p.forecast(view) {
		if c.Currency == "EUR" {
			return c
		}
	}
	p.t.Fatal("no forecast in EUR")
	return gen.ForecastCurrency{}
}

// history books the same amounts on the first day of each of the past months. One month more than
// the average covers, because it starts after the month of the oldest booking.
func (p *person) history(account uuid.UUID, months int, rows map[string]string, category ...uuid.UUID) {
	p.t.Helper()
	for i := months + 1; i >= 1; i-- {
		for name, amount := range rows {
			p.book(account, monthStart(-i), amount, name, category...)
		}
	}
}

func usual(income, spending, saved, moved, contracts string) *gen.ForecastUsual {
	return &gen.ForecastUsual{Costs: &contracts, Income: income, Spending: spending, Saved: saved, Moved: moved, Contracts: contracts}
}

func TestForecastOfAPersonAndAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	current := anna.manualAccount("Current", "current", "1000")
	joint := anna.manualAccount("Joint", "current", "400")
	anna.manualAccount("Depot", "depot", "5000")
	anna.share(joint.Id, h.Id, nil)
	anna.history(current.Id, 4, map[string]string{"Employer": "3000", "Market": "-500", "Rent": "-1000"})
	anna.history(joint.Id, 4, map[string]string{"Power": "-100"})
	// Entered after many payments: none of them counts as usual spending as well.
	rent := contractBody(current.Id, "Rent", "1000", "monthly", monthStart(1))
	rent["counterparty_name"] = "Rent"
	anna.do(http.MethodPost, "/v1/contracts", rent, http.StatusCreated, nil)

	got := anna.euros("person")
	if got.FullMonths != 4 || text(got.Balance) != "1200.00" || got.AccountsMissing != 0 || len(got.Months) != 13 {
		t.Fatalf("%+v", got)
	}
	if diff := cmp.Diff(usual("3000.00", "550.00", "0.00", "0.00", "1000.00"), got.Usual); diff != "" {
		t.Error(diff)
	}
	if text(got.LeftPerMonth) != "1450.00" || got.GoalsPerMonth != nil || got.GoalsState != nil {
		t.Errorf("left %s, goals %v", text(got.LeftPerMonth), got.GoalsPerMonth)
	}
	// Nothing varies, so there is no range.
	for i, want := range map[int]gen.ForecastMonth{
		0:  {Month: monthStart(0)[:7], Amount: "1200.00", Low: "1200.00", High: "1200.00", Contracts: "0.00", EstimatedTax: "0.00", Interest: "0.00", Deposits: "0.00"},
		1:  {Month: monthStart(1)[:7], Amount: "2650.00", Low: "2650.00", High: "2650.00", Contracts: "1000.00", EstimatedTax: "0.00", Interest: "0.00", Deposits: "0.00"},
		12: {Month: monthStart(12)[:7], Amount: "18600.00", Low: "18600.00", High: "18600.00", Contracts: "1000.00", EstimatedTax: "0.00", Interest: "0.00", Deposits: "0.00"},
	} {
		want.Receipts = new("0.00")
		if diff := cmp.Diff(want, got.Months[i]); diff != "" {
			t.Errorf("month %d: %s", i, diff)
		}
	}

	path := "/v1/accounts/" + current.Id.String()
	f.exec(t, "UPDATE accounts SET bank_kind='current',kind_overridden=false WHERE id=$1", current.Id)
	anna.do(http.MethodPatch, path, map[string]any{"kind": "savings"}, 200, nil)
	if diff := cmp.Diff(got, anna.euros("person")); diff != "" {
		t.Error(diff)
	}
	anna.do(http.MethodPatch, path, map[string]any{"kind": "fixed_term"}, 200, nil)
	locked := anna.euros("person")
	if text(locked.Balance) != "200.00" || text(locked.LeftPerMonth) != "-50.00" || locked.Months[1].Contracts != "0.00" {
		t.Error("forecast kept locked balance, history or contract")
	}
	anna.do(http.MethodPatch, path, map[string]any{"reset_kind": true}, 200, nil)
	if diff := cmp.Diff(got, anna.euros("person")); diff != "" {
		t.Error(diff)
	}

	home := ben.euros("household")
	if text(home.Balance) != "400.00" || text(home.LeftPerMonth) != "-100.00" {
		t.Errorf("household %+v", home)
	}
	// The balance of today is what the accounts say.
	for _, p := range []*person{anna, ben} {
		sum := new(big.Rat)
		for _, a := range p.accounts() {
			if a.Kind == "depot" {
				continue
			}
			r, ok := new(big.Rat).SetString(*a.MyBalance)
			if !ok {
				t.Fatal(*a.MyBalance)
			}
			sum.Add(sum, r)
		}
		if got := text(p.euros("person").Balance); got != sum.FloatString(2) {
			t.Errorf("balance %s, accounts %s", got, sum.FloatString(2))
		}
	}

	// The private account of another member changes nothing in either view.
	before := [][]gen.ForecastCurrency{anna.forecast("person"), anna.forecast("household")}
	private := ben.manualAccount("Private", "savings", "999")
	ben.history(private.Id, 4, map[string]string{"Hobby": "-77"})
	ben.addGoal(goalBody(ben.me.PersonalSpaceId, "Secret", "50000", nil, "0"))
	after := [][]gen.ForecastCurrency{anna.forecast("person"), anna.forecast("household")}
	if diff := cmp.Diff(before, after); diff != "" {
		t.Error(diff)
	}

	// The goals of the matching space together, against what is left.
	for _, amount := range []string{"2000", "3000"} {
		body := goalBody(anna.me.PersonalSpaceId, amount, amount, nil, "0")
		body["due_on"] = monthStart(2)
		anna.addGoal(body)
	}
	got = anna.euros("person")
	if got.GoalsState == nil || *got.GoalsState != "short" || got.GoalsPerMonth == nil {
		t.Errorf("goals %v %v", text(got.GoalsPerMonth), got.GoalsState)
	}
	if home := anna.euros("household"); home.GoalsPerMonth != nil {
		t.Errorf("goals of the household %s", text(home.GoalsPerMonth))
	}
	small := goalBody(h.Id, "Small", "1", nil, "0")
	small["due_on"] = monthStart(2)
	anna.addGoal(small)
	if home := anna.euros("household"); home.GoalsState == nil || *home.GoalsState != "short" {
		t.Errorf("household with nothing left %+v", home)
	}
}

func TestForecastCountsTransfersByWhereTheyGo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	current := p.manualAccount("Current", "current", "1000")
	savings := p.manualAccount("Savings", "savings", "0")
	loan := p.manualAccount("Loan", "loan", "-5000")
	transfers := p.category(p.me.PersonalSpaceId, "transfers").Id
	p.history(current.Id, 3, map[string]string{"Employer": "2000"})
	before := p.euros("person")

	p.history(current.Id, 3, map[string]string{"Own": "-100"}, transfers)
	p.history(savings.Id, 3, map[string]string{"Own": "100"}, transfers)
	if diff := cmp.Diff(before, p.euros("person")); diff != "" {
		t.Errorf("between two counted accounts: %s", diff)
	}

	p.history(current.Id, 3, map[string]string{"Bank": "-300"}, transfers)
	p.history(loan.Id, 3, map[string]string{"Bank": "300"}, transfers)
	got := p.euros("person")
	if diff := cmp.Diff(usual("2000.00", "0.00", "0.00", "-300.00", "0.00"), got.Usual); diff != "" {
		t.Error(diff)
	}
	if text(got.LeftPerMonth) != "1700.00" || got.Months[1].Amount != "2700.00" {
		t.Errorf("left %s, next %+v", text(got.LeftPerMonth), got.Months[1])
	}
}

func TestForecastWithoutEnoughOfSomething(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	if got := p.forecast("person"); len(got) != 0 {
		t.Errorf("without accounts: %+v", got)
	}
	current := p.manualAccount("Current", "current", "10")
	p.history(current.Id, 2, map[string]string{"Market": "-1"})
	got := p.euros("person")
	if got.FullMonths != 2 || got.Usual != nil || len(got.Months) != 0 || got.LeftPerMonth != nil || text(got.Balance) != "10.00" {
		t.Errorf("two months: %+v", got)
	}

	// A second currency, and an account without a balance.
	p.newAccount("Dollars", "USD", "")
	unknown := p.manualAccount("Unknown", "cash", "5")
	f.exec(t, `DELETE FROM balances WHERE account_id = $1`, unknown.Id)
	all := p.forecast("person")
	if len(all) != 2 || all[0].Currency != "EUR" || all[0].AccountsMissing != 1 || text(all[0].Balance) != "10.00" ||
		all[1].Currency != "USD" || text(all[1].Balance) != "0.00" {
		t.Errorf("%+v", all)
	}

	p.refused(http.MethodGet, "/v1/forecast?view=household", nil, 404, "not_found")
	p.refused(http.MethodGet, "/v1/forecast", nil, 400, "invalid_request")
	p.refused(http.MethodGet, "/v1/forecast?view=all", nil, 400, "invalid_request")
}

func TestForecastWithInterestAndDeposits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)

	today := f.clock.Now().UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	firstOfThisMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	depositStart := firstOfThisMonth.AddDate(0, -3, 0)
	depositEnd := firstOfThisMonth.AddDate(0, 3, 0)
	renewEnd := firstOfThisMonth.AddDate(1, 3, 0)

	current := anna.manualAccount("Current", "current", "1000")
	savings := anna.manualAccount("Savings", "savings", "10000")
	deposit := anna.manualAccount("Deposit", "fixed_term", "10000")
	jointSav := anna.manualAccount("Joint Savings", "savings", "10000")
	anna.share(jointSav.Id, h.Id, nil)

	// Book 4 full months of history before the running month, including interest bookings.
	interestCat := anna.category(anna.me.PersonalSpaceId, "income.interest").Id
	anna.history(current.Id, 4, map[string]string{"Employer": "2000"})
	anna.history(current.Id, 4, map[string]string{"Deposit Interest": "25"})
	f.exec(t, `UPDATE transactions SET title_kind = 'interest' WHERE account_id = $1 AND amount = 25`, current.Id)
	anna.history(savings.Id, 4, map[string]string{"Savings Interest": "16.99"}, interestCat)
	anna.history(jointSav.Id, 4, map[string]string{"Joint Employer": "100"})
	// Reset balances as of today and store 1 Jan balances for savings so the running period has known balances.
	todayStr := today.Format(time.DateOnly)
	anna.do(http.MethodPut, "/v1/accounts/"+current.Id.String()+"/balance", map[string]any{"amount": "1000", "date": todayStr}, 200, nil)
	anna.do(http.MethodPut, "/v1/accounts/"+savings.Id.String()+"/balance", map[string]any{"amount": "10000", "date": todayStr}, 200, nil)
	anna.do(http.MethodPut, "/v1/accounts/"+deposit.Id.String()+"/balance", map[string]any{"amount": "10000", "date": todayStr}, 200, nil)
	anna.do(http.MethodPut, "/v1/accounts/"+jointSav.Id.String()+"/balance", map[string]any{"amount": "10000", "date": todayStr}, 200, nil)
	f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, $3, 10000, 'EUR') ON CONFLICT (account_id, as_of) DO UPDATE SET amount = 10000`, anna.me.PersonalSpaceId, savings.Id, jan1)
	f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, $3, 10000, 'EUR') ON CONFLICT (account_id, as_of) DO UPDATE SET amount = 10000`, h.Id, jointSav.Id, jan1)

	// Without rates, interest is null and past interest bookings stay in usual income.
	before := anna.euros("person")
	if before.Interest != nil {
		t.Fatalf("expected nil interest without rates, got %v", *before.Interest)
	}
	// Employer 2000 + current interest 25 + savings interest 16.99 + half of joint 100 (50) = 2091.99.
	if before.Usual.Income != "2091.99" {
		t.Fatalf("usual income before rates = %s, want 2091.99", before.Usual.Income)
	}

	// Add 2% monthly rate on personal and joint savings, and 3% at_end deposit ending in 3 months.
	anna.do(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": jan1.Format(time.DateOnly), "rate": "2", "payout": "monthly",
	}, 201, nil)
	anna.do(http.MethodPost, "/v1/accounts/"+jointSav.Id.String()+"/interest-terms", map[string]any{
		"valid_from": jan1.Format(time.DateOnly), "rate": "2", "payout": "monthly",
	}, 201, nil)
	anna.do(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": depositStart.Format(time.DateOnly), "rate": "3", "payout": "at_end", "ends_on": depositEnd.Format(time.DateOnly),
	}, 201, nil)

	got := anna.euros("person")
	if got.Interest == nil {
		t.Fatal("expected non-nil forecast interest")
	}
	// Both savings interest (16.99) and current interest (25, because deposit still pays) are excluded from usual income.
	if got.Usual.Income != "2050.00" || text(got.LeftPerMonth) != "2050.00" {
		t.Errorf("usual income = %s left = %s, want 2050.00 (no double count)", got.Usual.Income, text(got.LeftPerMonth))
	}
	// Month 1 (next full month) has savings + half of joint savings interest, and no deposit return.
	if got.Months[1].Interest == "0.00" || got.Months[1].Deposits != "0.00" {
		t.Errorf("month 1 = %+v, want positive interest and 0.00 deposits", got.Months[1])
	}
	// Month 3 (depositEnd month) returns 10000.00 principal and has higher interest than month 1.
	if got.Months[3].Deposits != "10000.00" {
		t.Errorf("month 3 deposits = %s, want 10000.00", got.Months[3].Deposits)
	}
	m1Int, _ := new(big.Rat).SetString(got.Months[1].Interest)
	m3Int, _ := new(big.Rat).SetString(got.Months[3].Interest)
	if m3Int.Cmp(m1Int) <= 0 {
		t.Errorf("month 3 interest %s should exceed month 1 interest %s because deposit pays", got.Months[3].Interest, got.Months[1].Interest)
	}

	// Household view sees 100% of joint savings, not personal savings or deposit.
	home := ben.euros("household")
	if home.Interest == nil || home.Months[1].Interest == "0.00" || home.Months[3].Deposits != "0.00" {
		t.Errorf("household forecast = %+v", home)
	}

	settings := gen.InterestTaxSettings{Enabled: new(true), Rate: "100", AnnualAllowance: "0", RemainingAllowance: "0", RemainingYear: today.Year()}
	path := "/v1/spaces/" + anna.me.PersonalSpaceId.String() + "/interest-tax-settings"
	anna.do(http.MethodPut, path, settings, 200, nil)
	net := anna.euros("person")
	if !net.AfterTax || text(net.Interest) != "0.00" || net.EstimatedTax == "0.00" || net.Months[3].Deposits != "10000.00" || text(net.LeftPerMonth) != text(got.LeftPerMonth) {
		t.Fatal("tax affected principal or usual income")
	}
	if ben.euros("household").AfterTax {
		t.Fatal("personal settings leaked")
	}
	var account gen.AccountInterest
	anna.get("/v1/accounts/"+savings.Id.String()+"/interest", &account)
	if len(account.Payouts) != 1 || account.Payouts[0].Net != "0.00" || account.Year == nil || account.Year.Expected == "0.00" {
		t.Fatal("missing gross or net estimate")
	}
	settings.Enabled = new(false)
	anna.do(http.MethodPut, path, settings, 200, nil)
	// Renewing the deposit keeps its principal out of month 3 while still paying its interest.
	anna.do(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": depositEnd.Format(time.DateOnly), "rate": "2.5", "payout": "at_end", "ends_on": renewEnd.Format(time.DateOnly),
	}, 201, nil)
	renewed := anna.euros("person")
	if renewed.Months[3].Deposits != "0.00" || renewed.Months[3].Interest != got.Months[3].Interest {
		t.Errorf("renewed month 3 = %+v, want interest %s deposits 0.00", renewed.Months[3], got.Months[3].Interest)
	}

	// A goal covered by interest alone needs 0.00 per month and is not part of goals_per_month.
	goalDue := firstOfThisMonth.AddDate(0, 8, 0).Format(time.DateOnly)
	anna.do(http.MethodPost, "/v1/goals", map[string]any{
		"space_id": anna.me.PersonalSpaceId, "name": "Covered", "amount": "10050.00", "currency": "EUR",
		"due_on": goalDue, "account_id": savings.Id,
	}, 201, nil)
	withGoal := anna.euros("person")
	if withGoal.GoalsPerMonth != nil {
		t.Errorf("goals_per_month = %v, want nil when goal needs 0.00", *withGoal.GoalsPerMonth)
	}
}

func TestForecastKeepsInterestInOtherCurrencies(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	current := p.manualAccount("Current", "current", "1000")
	deposit := p.manualAccount("Deposit", "fixed_term", "10000")
	p.history(current.Id, 4, map[string]string{"Euro interest": "25", "Dollar interest": "40"}, p.category(p.me.PersonalSpaceId, "income.interest").Id)
	f.exec(t, `UPDATE accounts SET currency = 'XXX' WHERE id = $1`, current.Id)
	f.exec(t, `UPDATE transactions SET currency = 'USD' WHERE account_id = $1 AND amount = 40`, current.Id)
	f.exec(t, `INSERT INTO additional_bank_balances (id, space_id, account_id, as_of, amount, currency)
		VALUES (gen_random_uuid(), $1, $2, $3, 500, 'USD')`, p.me.PersonalSpaceId, current.Id, monthStart(0))

	p.do(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": monthStart(-3), "rate": "3", "payout": "at_end", "ends_on": monthStart(3),
	}, http.StatusCreated, nil)
	got := map[string]string{}
	for _, c := range p.forecast("person") {
		if c.Usual != nil {
			got[c.Currency] = c.Usual.Income
		}
	}
	if diff := cmp.Diff(map[string]string{"EUR": "0.00", "USD": "40.00"}, got); diff != "" {
		t.Errorf("usual income (-want +got):\n%s", diff)
	}
}

func TestForecastCommonHistory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.clock.Advance(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC).Sub(f.clock.Now()))
	p := f.signIn(t, ada)
	var bills, pay gen.Account
	for name, a := range map[string]*gen.Account{"Bills": &bills, "Pay": &pay} {
		p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": name, "kind": "current", "currency": "EUR", "balance": "500", "date": "2026-06-15"}, 201, a)
	}
	for _, m := range []string{"01", "02", "03", "04", "05"} {
		p.book(bills.Id, "2026-"+m+"-01", "-900", "Rent")
		if m > "02" {
			p.book(pay.Id, "2026-"+m+"-25", "1000", "Employer")
		}
	}
	rent := contractBody(bills.Id, "Rent", "900", "monthly", "2026-07-01")
	rent["counterparty_name"] = "Rent"
	p.do(http.MethodPost, "/v1/contracts", rent, http.StatusCreated, nil)
	got := p.euros("person")
	if got.FullMonths != 2 || got.LeftPerMonth != nil || len(got.Months) != 0 {
		t.Errorf("short history %d %s %+v", got.FullMonths, text(got.LeftPerMonth), got.Usual)
	}
	p.book(pay.Id, "2026-02-25", "1000", "Employer")
	got = p.euros("person")
	if got.FullMonths != 3 || text(got.LeftPerMonth) != "100.00" {
		t.Errorf("common history %d %s", got.FullMonths, text(got.LeftPerMonth))
	}
	p.book(pay.Id, "2026-06-10", "1000", "Employer")
	input := incomeBody(pay.Id, "1000", "2026-06-25")
	input.CounterpartyName = "Employer"
	p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	got = p.euros("person")
	if got.Months[0].Amount != text(got.Balance) || got.Months[1].Amount != "1100.00" {
		t.Errorf("early receipt %s %s %+v", got.Months[0].Amount, got.Months[1].Amount, got.Usual)
	}
}

func TestForecastTransferRent(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	a := p.manualAccount("Cash", "current", "0")
	p.history(a.Id, 4, map[string]string{"Employer": "1000"})
	p.history(a.Id, 4, map[string]string{"Rent": "-900"}, p.category(p.me.PersonalSpaceId, "transfers").Id)
	rent := contractBody(a.Id, "Rent", "900", "monthly", monthStart(1))
	rent["counterparty_name"] = "Rent"
	p.do(http.MethodPost, "/v1/contracts", rent, http.StatusCreated, nil)
	got := p.euros("person")
	if text(got.LeftPerMonth) != "100.00" {
		t.Errorf("rent %s %+v", text(got.LeftPerMonth), got.Usual)
	}
}

func TestForecastGapAndPrivateSuggestion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member := f.signIn(t, ada), f.signIn(t, grace)
	makeHousehold(t, owner, member)
	private := owner.manualAccount("Pay", "current", "100")
	for _, m := range []int{-5, -4, -2, -1} {
		owner.book(private.Id, monthStart(m)[:8]+"28", "1000", "Employer")
	}
	got := owner.euros("person")
	if got.FullMonths != 2 || len(got.Months) > 0 {
		t.Fatal("gap filled as zero")
	}
	owner.book(private.Id, monthStart(-3)[:8]+"28", "1000", "Employer")
	got = owner.euros("person")
	if got.SuggestIncome == nil || !*got.SuggestIncome || text(got.LeftPerMonth) != "1000.00" {
		t.Fatal("missing suggestion or unconfirmed income")
	}
	input := incomeBody(private.Id, "1000", monthStart(1)[:8]+"28")
	input.CounterpartyName = "Employer"
	owner.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	got = owner.euros("person")
	if got.SuggestIncome != nil || got.Schedule == nil || got.Usual.Income != "0.00" || text(got.LeftPerMonth) != "1000.00" {
		t.Fatal("confirmed salary counted twice")
	}
	if len(member.forecast("household")) != 0 || len(member.forecast("person")) != 0 {
		t.Fatal("private income visible to member")
	}
}

func TestForecastLabeledSalary(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	a := p.manualAccount("Pay", "current", "100")
	p.history(a.Id, 3, map[string]string{"Employer": "1000"}, p.category(p.me.PersonalSpaceId, "transfers").Id)
	got := p.euros("person")
	if got.SuggestIncome != nil || got.Usual.Moved != "1000.00" || text(got.LeftPerMonth) != "1000.00" {
		t.Fatal("unconfirmed transfer changed")
	}
	input := incomeBody(a.Id, "1000", monthStart(1))
	input.CounterpartyName = "Employer"
	p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	got = p.euros("person")
	if got.Usual.Moved != "0.00" || text(got.LeftPerMonth) != "1000.00" {
		t.Fatal("confirmed transfer counted twice")
	}
}

func TestForecastLeavesPairedAndContestedTransfersAlone(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	current := p.manualAccount("Current", "current", "100")
	savings := p.manualAccount("Savings", "savings", "100")
	transfer := p.category(p.me.PersonalSpaceId, "transfers").Id
	p.history(current.Id, 3, map[string]string{"Rent": "-900", "Employer": "1000"}, transfer)
	p.history(savings.Id, 3, map[string]string{"Rent": "900"}, transfer)
	rent := contractBody(current.Id, "Rent", "900", "monthly", monthStart(1))
	rent["counterparty_name"] = "Rent"
	p.do(http.MethodPost, "/v1/contracts", rent, http.StatusCreated, nil)
	input := incomeBody(current.Id, "1000", monthStart(1))
	input.CounterpartyName = "Employer"
	for _, name := range []string{"Salary", "Other salary"} {
		input.Name = name
		p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	}
	got := p.euros("person")
	if got.Usual.Moved != "1000.00" {
		t.Fatal("ambiguous receipt or one side of a transfer removed")
	}
}

func TestForecastTransferScope(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, owner, member)
	joint := owner.manualAccount("Joint", "cash", "0")
	owner.share(joint.Id, h.Id, nil)
	transfer := owner.category(h.Id, "transfers").Id
	owner.history(joint.Id, 3, map[string]string{"Rent": "-900"}, transfer)
	rent := contractBody(joint.Id, "Rent", "900", "monthly", monthStart(1))
	rent["counterparty_name"] = "Rent"
	owner.do(http.MethodPost, "/v1/contracts", rent, 201, nil)
	private := owner.manualAccount("Private", "cash", "0")
	owner.history(private.Id, 3, map[string]string{"Incoming": "900"}, owner.category(owner.me.PersonalSpaceId, "transfers").Id)
	for _, p := range []*person{owner, member} {
		if got := p.euros("household"); got.Usual.Moved != "0.00" || text(got.LeftPerMonth) != "-900.00" {
			t.Fatal("private transfer affected household rent")
		}
	}
	f.exec(t, "DELETE FROM balances WHERE account_id = $1", private.Id)
	if owner.euros("person").Usual.Moved != "0.00" {
		t.Fatal("missing balance paired")
	}
	other := member.manualAccount("Other", "cash", "0")
	member.share(other.Id, h.Id, map[uuid.UUID]string{member.me.Id: "100", owner.me.Id: "0"})
	member.history(other.Id, 3, map[string]string{"Incoming": "900"}, transfer)
	if owner.euros("person").Usual.Moved != "0.00" {
		t.Fatal("zero share paired")
	}
}

func TestForecastScheduleBreakdown(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Current", "current", "100")
	p.history(a.Id, 4, map[string]string{"Market": "-100"})
	due := monthStart(1)
	saving := contractBody(a.Id, "Reserve", "80", "monthly", due)
	saving["saving"] = true
	for _, body := range []map[string]any{saving, contractBody(a.Id, "Rent", "500", "monthly", due), contractBody(a.Id, "Insurance", "120", "quarterly", due)} {
		p.do(http.MethodPost, "/v1/contracts", body, http.StatusCreated, nil)
	}
	salary := incomeBody(a.Id, "2000", due)
	bonus := incomeBody(a.Id, "1200", due)
	bonus.Name, bonus.Interval = "Bonus", "yearly"
	for _, body := range []gen.IncomeInput{salary, bonus} {
		p.do(http.MethodPost, "/v1/recurring-incomes", body, http.StatusNoContent, nil)
	}
	got := p.euros("person")
	if got.Usual == nil || got.Schedule == nil || text(got.Usual.Costs) != "540.00" || got.Usual.Contracts != "620.00" || text(got.LeftPerMonth) != "1460.00" {
		t.Fatalf("usual %+v left %s", got.Usual, text(got.LeftPerMonth))
	}
	type cadence struct{ income, infrequent bool }
	want := map[string]cadence{"Salary": {true, false}, "Bonus": {true, true}, "Rent": {}, "Insurance": {false, true}, "Reserve": {}}
	counts := map[string]int{}
	for _, payment := range *got.Schedule {
		expected, ok := want[payment.Name]
		if !ok || payment.Infrequent == nil || payment.Income != expected.income || *payment.Infrequent != expected.infrequent {
			t.Fatalf("unexpected schedule entry %+v", payment)
		}
		counts[payment.Name]++
	}
	if diff := cmp.Diff(map[string]int{"Salary": 12, "Bonus": 1, "Rent": 12, "Insurance": 4, "Reserve": 12}, counts); diff != "" {
		t.Error(diff)
	}
}

func TestForecastEuroCommonHistory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.clock.Advance(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC).Sub(f.clock.Now()))
	p := f.signIn(t, ada)
	var eur, usd gen.Account
	for unit, a := range map[string]*gen.Account{"EUR": &eur, "USD": &usd} {
		p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": unit, "kind": "current", "currency": unit, "balance": "125", "date": "2026-06-15"}, 201, a)
	}
	for _, m := range []string{"01", "02", "03", "04", "05"} {
		p.book(eur.Id, "2026-"+m+"-01", "100", "Income")
		if m != "01" {
			p.book(usd.Id, "2026-"+m+"-02", "-45", "Shop")
		}
	}
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2026-01-01',1.25)")
	var report gen.Forecast
	p.get("/v1/forecast?view=person&reporting=EUR", &report)
	if len(report.Currencies) != 1 {
		t.Fatal("expected combined forecast")
	}
	c := report.Currencies[0]
	if c.Currency != "EUR" || c.FullMonths != 3 || text(c.Balance) != "225.00" || text(c.LeftPerMonth) != "64.00" {
		t.Fatal("unexpected combined forecast")
	}
}
