// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"math/big"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

// earner is a person whose salary is due on the 28th and was booked on 28 November and 28 December 2026.
type earner struct {
	*person
	giro, salary uuid.UUID
}

func newEarner(t *testing.T, f *fixture) earner {
	t.Helper()
	p := earner{person: f.signIn(t, ada)}
	p.giro = p.manualAccount("Giro", "current", "5000").Id
	p.book(p.giro, "2026-11-28", "2900", "Example Ltd")
	p.book(p.giro, "2026-12-28", "2900", "Example Ltd")
	income := incomeBody(p.giro, "2900", "2026-11-28")
	income.CounterpartyName = "Example Ltd"
	p.do(http.MethodPost, "/v1/recurring-incomes", income, 204, nil)
	var r gen.RecurringReport
	p.get("/v1/recurring", &r)
	p.salary = r.Groups[0].Items[0].Id
	return p
}

func (p earner) choose(t *testing.T, open *bool) {
	t.Helper()
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "salary", SalaryIncomeId: &p.salary, IncludeOpen: open, Choices: []gen.AccountChoice{}}, 204, nil)
}

func january(t *testing.T) *fixture {
	t.Helper()
	return newFixtureAt(t, time.Date(2027, time.January, 8, 12, 0, 0, 0, time.UTC))
}

func (p *person) own(query string) gen.MoneyOverview {
	p.t.Helper()
	var out gen.MoneyOverview
	p.get("/v1/overview?period=own&reporting=EUR"+query, &out)
	if out.Period == nil || out.Open == nil || out.PeriodChoices == nil {
		p.t.Fatal("the overview names no period")
	}
	return out
}

// given is empty for a figure that the answer leaves out.
func given(amount *string) string {
	if amount == nil {
		return ""
	}
	return *amount
}

// sums reads the lines of the only currency and proves that they add up, and that the payments to
// come are those behind the lines.
type sums struct {
	Income, IncomeOpen, Spending, CostsOpen, Saving, Left, PerDay string
}

func (p *person) sums(out gen.MoneyOverview) sums {
	p.t.Helper()
	if len(*out.Monthly) != 1 {
		p.t.Fatalf("expected one currency, got %+v", *out.Monthly)
	}
	m := (*out.Monthly)[0]
	got := sums{fixed(p.t, m.Income), given(m.IncomeOpen), fixed(p.t, m.Spending), given(m.CostsOpen), given(m.SavingTotal), given(m.Left), given(m.PerDay)}
	total := new(big.Rat)
	for _, x := range []struct {
		amount string
		minus  bool
	}{{got.Income, false}, {got.IncomeOpen, false}, {got.Spending, true}, {got.CostsOpen, true}, {got.Saving, true}} {
		if x.amount == "" {
			continue
		}
		amount, _ := new(big.Rat).SetString(x.amount)
		if x.minus {
			amount.Neg(amount)
		}
		total.Add(total, amount)
	}
	if got.Left != "" && total.FloatString(2) != got.Left {
		p.t.Errorf("the lines add up to %s, not %s", total.FloatString(2), got.Left)
	}
	if m.CostsOpen == nil {
		if len(*out.Open) != 0 {
			p.t.Error("payments without a line")
		}
		return got
	}
	lines := map[bool]*big.Rat{true: {}, false: {}}
	count := map[bool]int{}
	saving := new(big.Rat)
	for _, line := range *out.Open {
		amount, _ := new(big.Rat).SetString(text(line.Amount))
		if line.Kind == "saving" {
			saving.Sub(saving, amount)
			continue
		}
		income := amount.Sign() >= 0
		lines[income].Add(lines[income], amount)
		count[income]++
	}
	if lines[true].FloatString(2) != text(m.IncomeOpen) || lines[false].Neg(lines[false]).FloatString(2) != text(m.CostsOpen) || saving.FloatString(2) != text(m.SavingOpen) || count[true] != *m.IncomeOpenCount || count[false] != *m.CostsOpenCount {
		p.t.Errorf("the list %+v does not match its lines %+v", *out.Open, m)
	}
	return got
}

func TestOverviewFromSalaryToSalary(t *testing.T) {
	t.Parallel()
	f := january(t)
	p := newEarner(t, f)
	category := func(key string) uuid.UUID { return p.category(p.me.PersonalSpaceId, key).Id }
	card := p.manualAccount("Card", "card", "50").Id
	p.choose(t, nil)
	p.book(p.giro, "2026-12-27", "-11", "Before the period")
	p.book(p.giro, "2026-12-30", "-700.40", "Shop", category("living.groceries"))
	p.book(card, "2027-01-02", "-104", "Shop")
	p.book(p.giro, "2027-01-03", "-200", "Fund", category("savings"))
	p.book(p.giro, "2027-01-04", "-999", "Own account", category("transfers"))
	contract := func(name, amount, due string, change func(map[string]any)) {
		t.Helper()
		body := contractBody(p.giro, name, amount, "monthly", due)
		if change != nil {
			change(body)
		}
		p.do(http.MethodPost, "/v1/contracts", body, 201, nil)
	}
	contract("Rent", "890", "2027-01-27", nil)
	contract("Power", "128.50", "2027-01-15", func(b map[string]any) {
		b["counterparty_name"], b["category_id"] = "Power", category("living.groceries")
	})
	contract("Next period", "77", "2027-01-28", nil)
	contract("Fund", "100", "2027-01-20", func(b map[string]any) { b["saving"] = true })
	contract("Own reserve", "55", "2027-01-20", func(b map[string]any) { b["category_id"] = category("transfers") })
	refund := incomeBody(p.giro, "65", "2027-01-25")
	refund.Name = "Refund"
	p.do(http.MethodPost, "/v1/recurring-incomes", refund, 204, nil)

	out := p.own("")
	want := gen.ReportPeriod{Kind: "salary", Month: "2027-01", RunningMonth: "2027-01", From: "2026-12-28", To: "2027-01-27", DaysLeft: new(20)}
	if diff := cmp.Diff(want, *out.Period); diff != "" {
		t.Error(diff)
	}
	if diff := cmp.Diff(sums{"2900.00", "65.00", "804.40", "1018.50", "300.00", "842.10", "42.10"}, p.sums(out)); diff != "" {
		t.Error(diff)
	}
	for _, line := range *out.Open {
		if want := line.Name == "Power"; (line.CategoryId != nil) != want || want && *line.CategoryId != category("living.groceries") {
			t.Errorf("category of %s: %v", line.Name, line.CategoryId)
		}
	}
	choices := *out.PeriodChoices
	if choices.From != "2027-01-01" || choices.To != "2027-01-31" || len(choices.Salaries) != 2 || choices.Salaries[0].Id != p.salary || text(choices.Salaries[0].ReceivedOn) != "2026-12-28" || text(choices.Salaries[0].From) != "2026-12-28" || text(choices.Salaries[0].To) != "2027-01-27" || choices.Salaries[1].From != nil {
		t.Errorf("choices %+v", choices)
	}

	t.Run("a payment booked early counts once", func(t *testing.T) {
		p.book(p.giro, "2027-01-07", "-128.50", "Power")
		if diff := cmp.Diff(sums{"2900.00", "65.00", "932.90", "890.00", "300.00", "842.10", "42.10"}, p.sums(p.own(""))); diff != "" {
			t.Error(diff)
		}
	})
	t.Run("a transfer counts neither before nor after its booking", func(t *testing.T) {
		p.book(p.giro, "2027-01-08", "-55", "Own reserve", category("transfers"))
		if diff := cmp.Diff(sums{"2900.00", "65.00", "932.90", "890.00", "300.00", "842.10", "42.10"}, p.sums(p.own(""))); diff != "" {
			t.Error(diff)
		}
	})
	t.Run("one account", func(t *testing.T) {
		if diff := cmp.Diff(sums{"0.00", "0.00", "104.00", "0.00", "0.00", "-104.00", ""}, p.sums(p.own("&account_id="+card.String()))); diff != "" {
			t.Error(diff)
		}
	})
	t.Run("a past period holds only bookings", func(t *testing.T) {
		out := p.own("&month=2026-12")
		if out.Period.From != "2026-11-28" || out.Period.To != "2026-12-27" || out.Period.DaysLeft != nil || out.Period.RunningMonth != "2027-01" {
			t.Errorf("period %+v", *out.Period)
		}
		if diff := cmp.Diff(sums{"2900.00", "", "11.00", "", "0.00", "2889.00", ""}, p.sums(out)); diff != "" {
			t.Error(diff)
		}
	})
	t.Run("a later month is the running period", func(t *testing.T) {
		if out := p.own("&month=2027-06"); out.Period.Month != "2027-01" {
			t.Errorf("period %+v", *out.Period)
		}
	})
	t.Run("without the payments to come", func(t *testing.T) {
		p.choose(t, new(false))
		want := sums{"2900.00", "", "932.90", "", "200.00", "1767.10", "88.35"}
		if diff := cmp.Diff(want, p.sums(p.own(""))); diff != "" {
			t.Error(diff)
		}
		// An older client does not know the switch, so it must not change it.
		p.choose(t, nil)
		if diff := cmp.Diff(want, p.sums(p.own(""))); diff != "" {
			t.Error(diff)
		}
		p.choose(t, new(true))
	})
	t.Run("calendar months count the salary of the month", func(t *testing.T) {
		p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "month_end", Choices: []gen.AccountChoice{}}, 204, nil)
		out := p.own("")
		if out.Period.Kind != "month" || out.Period.Fallback || out.Period.From != "2027-01-01" || *out.Period.DaysLeft != 24 {
			t.Errorf("period %+v", *out.Period)
		}
		if diff := cmp.Diff(sums{"0.00", "2965.00", "232.50", "967.00", "300.00", "1465.50", "61.06"}, p.sums(out)); diff != "" {
			t.Error(diff)
		}
		p.choose(t, nil)
	})
	t.Run("an answer without own periods is unchanged", func(t *testing.T) {
		raw := p.send(http.MethodGet, "/v1/overview?reporting=EUR", nil).Body.String()
		for _, name := range []string{`"period"`, `"open"`, `"period_choices"`, `"left"`, `"include_open"`, `"saving_total"`} {
			if strings.Contains(raw, name) {
				t.Errorf("holds %s", name)
			}
		}
		var old gen.MoneyOverview
		p.do(http.MethodGet, "/v1/overview?reporting=EUR", nil, 200, &old)
		if slices.ContainsFunc(*old.Next, func(line gen.OverviewLine) bool { return line.CategoryId != nil }) {
			t.Error("a payment holds its category")
		}
	})
}

func TestStatisticsFromSalaryToSalary(t *testing.T) {
	t.Parallel()
	f := january(t)
	p := newEarner(t, f)
	p.choose(t, nil)
	groceries := p.category(p.me.PersonalSpaceId, "living.groceries").Id
	p.book(p.giro, "2026-10-31", "-1", "Shop", groceries)
	p.book(p.giro, "2026-11-27", "-2", "Shop", groceries)
	p.book(p.giro, "2026-11-28", "-4", "Shop", groceries)
	p.book(p.giro, "2026-12-27", "-8", "Shop", groceries)
	p.book(p.giro, "2026-12-28", "-16", "Shop", groceries)
	p.book(p.giro, "2027-01-08", "-32", "Shop", groceries)

	var out gen.Statistics
	p.get("/v1/statistics?view=person&reporting=EUR&period=own", &out)
	months := out.Currencies[0].Months
	type month struct{ name, from, to, spending string }
	var got []month
	for _, m := range months[len(months)-4:] {
		got = append(got, month{m.Month, text(m.From), text(m.To), fixed(t, m.Spending)})
	}
	want := []month{
		{"2026-10", "2026-10-01", "2026-10-31", "1.00"},
		{"2026-11", "2026-11-01", "2026-11-27", "2.00"},
		{"2026-12", "2026-11-28", "2026-12-27", "12.00"},
		{"2027-01", "2026-12-28", "2027-01-27", "48.00"},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(month{})); diff != "" {
		t.Error(diff)
	}
	if out.Month != "2027-01" || out.Period == nil || out.Period.Kind != "salary" {
		t.Errorf("period %+v", out.Period)
	}
	if spent := fixed(t, out.Currencies[0].Categories[0].Spent); spent != "48.00" {
		t.Errorf("category %s", spent)
	}
	for month, sum := range map[string]string{"2026-11": "-2.00", "2026-12": "-12.00", "2027-01": "-48.00"} {
		if got, _ := p.counted("person", "period=own&currency=EUR&figure=spending&from="+month+"&to="+month); got != sum {
			t.Errorf("list of %s: %s, want %s", month, got, sum)
		}
	}
	if got, n := p.counted("person", "period=own&currency=EUR&figure=spending&from=2026-10&to=2027-01"); got != "-63.00" || n != 6 {
		t.Errorf("list of all periods: %s of %d", got, n)
	}

	var worth gen.NetWorth
	p.get("/v1/net-worth?view=person&period=own&month=2026-12", &worth)
	ends := worth.Currencies[0].Months
	// The balance of 5000 follows every booking, so 48 of spending and a salary came after this period.
	if worth.Period == nil || ends[len(ends)-1].Month != "2026-12" {
		t.Errorf("net worth %+v", worth.Period)
	}
	var calendar gen.NetWorth
	p.get("/v1/net-worth?view=person&month=2026-12", &calendar)
	last := calendar.Currencies[0].Months
	before, _ := new(big.Rat).SetString(ends[len(ends)-1].Amount)
	after, _ := new(big.Rat).SetString(last[len(last)-1].Amount)
	if moved := new(big.Rat).Sub(after, before).FloatString(2); moved != "2884.00" {
		t.Errorf("between 27 and 31 December the worth moved by %s", moved)
	}
}

func TestPeriodsOfTwoMembers(t *testing.T) {
	t.Parallel()
	f := january(t)
	a, b := newEarner(t, f), f.signIn(t, grace)
	h := makeHousehold(t, a.person, b)
	joint := a.manualAccount("Joint", "current", "100").Id
	a.share(joint, h.Id, nil)
	a.choose(t, nil)
	groceries := a.category(h.Id, "living.groceries").Id
	a.book(joint, "2026-12-29", "-10", "Shop", groceries)
	a.book(joint, "2027-01-02", "-5", "Shop", groceries)
	a.do(http.MethodPost, "/v1/budgets", map[string]any{"category_id": groceries, "period": "monthly", "currency": "EUR", "amount": "100"}, 201, nil)
	for who, want := range map[*person]string{a.person: "15.00", b: "5.00"} {
		var list gen.BudgetList
		who.get("/v1/budgets?period=own", &list)
		if len(list.Items) != 1 || fixed(t, list.Items[0].Spent) != want {
			t.Errorf("shared budget %+v, want %s spent", list.Items, want)
		}
	}
	for _, view := range []string{"person", "household"} {
		mine, theirs := a.own("&view="+view), b.own("&view="+view)
		if mine.Period.Kind != "salary" || theirs.Period.Kind != "month" || theirs.Period.From != "2027-01-01" || len(theirs.PeriodChoices.Salaries) != 0 {
			t.Fatalf("%s: periods %+v and %+v", view, *mine.Period, *theirs.Period)
		}
		share := map[string][2]string{"person": {"7.50", "2.50"}, "household": {"15.00", "5.00"}}[view]
		if got := [2]string{a.sums(mine).Spending, b.sums(theirs).Spending}; got != share {
			t.Errorf("%s: spent %v, want %v", view, got, share)
		}
	}
}

func TestHouseholdPaymentIsStillToCome(t *testing.T) {
	t.Parallel()
	f := january(t)
	a, b := newEarner(t, f), f.signIn(t, grace)
	h := makeHousehold(t, a.person, b)
	joint := a.manualAccount("Joint", "current", "0").Id
	a.share(joint, h.Id, nil)
	a.choose(t, nil)
	rent := contractBody(joint, "Rent", "100", "monthly", "2027-01-20")
	a.do(http.MethodPost, "/v1/contracts", rent, 201, nil)
	for mode, want := range map[gen.HouseholdCountingMode]string{"share": "50.00", "contributions": "0.00"} {
		a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: mode}, 204, nil)
		if got := a.sums(a.own("")).CostsOpen; got != want {
			t.Errorf("%s: %s to come, want %s", mode, got, want)
		}
		if got := a.sums(a.own("&view=household")).CostsOpen; got != "100.00" {
			t.Errorf("%s: %s to come for the household", mode, got)
		}
	}
}

func TestLateSalaryAndFallback(t *testing.T) {
	t.Parallel()
	f := january(t)
	p := newEarner(t, f)
	p.choose(t, nil)
	f.clock.Advance(21 * 24 * time.Hour)
	p.person = f.signIn(t, ada)
	out := p.own("")
	if !out.Period.Late || out.Period.To != "2027-01-29" || out.Period.DaysLeft != nil || (*out.Monthly)[0].PerDay != nil {
		t.Errorf("period %+v", *out.Period)
	}
	p.do(http.MethodDelete, "/v1/recurring-incomes/"+p.salary.String(), nil, 204, nil)
	if out = p.own(""); !out.Period.Fallback || out.Period.Kind != "month" || out.Period.Late {
		t.Errorf("without the salary: %+v", *out.Period)
	}
}

func TestBudgetsFromSalaryToSalary(t *testing.T) {
	t.Parallel()
	f := january(t)
	p := newEarner(t, f)
	p.choose(t, nil)
	groceries := p.category(p.me.PersonalSpaceId, "living.groceries").Id
	p.book(p.giro, "2026-12-27", "-5", "Shop", groceries)
	p.book(p.giro, "2026-12-30", "-30", "Shop", groceries)
	p.book(p.giro, "2027-01-02", "-10", "Shop", groceries)
	for _, period := range []string{"monthly", "yearly"} {
		var created gen.Budget
		p.do(http.MethodPost, "/v1/budgets?period=own", map[string]any{"category_id": groceries, "period": period, "currency": "EUR", "amount": "100", "carry_over": period == "monthly"}, 201, &created)
		if created.FromDay == nil || created.ToDay == nil {
			t.Fatalf("the new budget names no days: %+v", created)
		}
	}
	type row struct{ from, to, spent, carried, available string }
	read := func(query string) map[gen.BudgetPeriod]row {
		t.Helper()
		var list gen.BudgetList
		p.get("/v1/budgets"+query, &list)
		if (list.Period != nil) != (query != "") {
			t.Fatalf("period %+v", list.Period)
		}
		out := map[gen.BudgetPeriod]row{}
		for _, b := range list.Items {
			out[b.Period] = row{given(b.FromDay), given(b.ToDay), fixed(t, b.Spent), fixed(t, b.Carried), fixed(t, b.Available)}
		}
		return out
	}
	same := func(what string, got, want map[gen.BudgetPeriod]row) {
		t.Helper()
		if diff := cmp.Diff(want, got, cmp.AllowUnexported(row{})); diff != "" {
			t.Errorf("%s: %s", what, diff)
		}
	}
	// A yearly budget keeps its calendar months up to the running one.
	yearly := row{"2027-01-01", "2027-01-31", "10.00", "0.00", "100.00"}
	same("running", read("?period=own"), map[gen.BudgetPeriod]row{"monthly": {"2026-12-28", "2027-01-27", "40.00", "0.00", "100.00"}, "yearly": yearly})
	same("calendar", read(""), map[gen.BudgetPeriod]row{"monthly": {"", "", "10.00", "0.00", "100.00"}, "yearly": {"", "", "10.00", "0.00", "100.00"}})

	f.clock.Advance(24 * 24 * time.Hour)
	p.person = f.signIn(t, ada)
	yearly.to = "2027-02-28"
	same("late", read("?period=own"), map[gen.BudgetPeriod]row{"monthly": {"2026-12-28", "2027-02-01", "40.00", "0.00", "100.00"}, "yearly": yearly})
	p.book(p.giro, "2027-01-28", "2900", "Example Ltd")
	p.book(p.giro, "2027-01-29", "-1", "Shop", groceries)
	yearly.spent = "11.00"
	salary := map[gen.BudgetPeriod]row{"monthly": {"2027-01-28", "2027-02-27", "1.00", "60.00", "160.00"}, "yearly": yearly}
	same("next salary", read("?period=own"), salary)
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "month_end", Choices: []gen.AccountChoice{}}, 204, nil)
	same("back to calendar months", read("?period=own"), map[gen.BudgetPeriod]row{"monthly": {"2027-02-01", "2027-02-28", "0.00", "89.00", "189.00"}, "yearly": yearly})
	p.choose(t, nil)
	same("back to the salary", read("?period=own"), salary)
}
