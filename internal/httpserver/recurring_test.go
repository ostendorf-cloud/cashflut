// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"encoding/csv"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/alert"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

func incomeBody(id uuid.UUID, amount, due string) gen.IncomeInput {
	return gen.IncomeInput{Name: "Salary", AccountId: id, Amount: amount, Currency: "EUR", Interval: "monthly", NextDueOn: due}
}

func TestRecurringIncomeLifecycle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	p.monthly(cash.Id, "300", "Employer")
	report := func() gen.RecurringReport { var r gen.RecurringReport; p.get("/v1/recurring", &r); return r }
	r := report()
	if len(r.Groups) != 1 || !r.Groups[0].Items[0].Estimate {
		t.Fatal("missing estimate")
	}
	if r.Rows != nil || r.Totals[0].Income != "300.00" || (*r.Confirmed)[0].Income != "0.00" {
		t.Fatal("estimate changed confirmed income or legacy layout")
	}
	item := r.Groups[0].Items[0]
	p.do(http.MethodPost, "/v1/income-suggestions/"+item.Id.String()+"/dismiss", nil, 204, nil)
	r = report()
	if len(r.Groups) != 0 || len(r.Dismissed) != 1 {
		t.Fatal("dismissal failed")
	}
	for query, want := range map[string]int{"": 0, "&layout=grouped": 0, "&layout=page": 1, "&layout=page&direction=cost": 0} {
		var filtered gen.RecurringReport
		p.get("/v1/recurring?category=unsorted"+query, &filtered)
		if len(filtered.Dismissed) != want {
			t.Fatalf("unexpected dismissed income count for %q", query)
		}
	}
	p.do(http.MethodDelete, "/v1/income-rejections/"+r.Dismissed[0].Id.String(), nil, 204, nil)
	if restored := report(); (*restored.Confirmed)[0].Remaining != "0.00" {
		t.Fatal("restored estimate affected balance")
	}
	input := incomeBody(cash.Id, "300", item.NextDueOn)
	input.SuggestionId = &item.Id
	input.CounterpartyName = item.CounterpartyName
	p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	r = report()
	if len(r.Groups) != 1 || len(r.Groups[0].Items) != 1 || r.Groups[0].Items[0].Estimate {
		t.Fatal("confirmation must replace the estimate")
	}
	if (*r.Confirmed)[0].Remaining != "300.00" {
		t.Fatal("confirmation must count once")
	}
	id := r.Groups[0].Items[0].Id
	input = incomeBody(cash.Id, "320", ago(-5))
	p.do(http.MethodPut, "/v1/recurring-incomes/"+id.String(), input, 204, nil)
	if report().Totals[0].Income != "320.00" {
		t.Fatal("corrected receipt counted twice")
	}
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "salary", SalaryIncomeId: &id, Choices: []gen.AccountChoice{}}, 204, nil)
	var overview gen.MoneyOverview
	p.get("/v1/overview", &overview)
	if overview.Cutoff != ago(-4) || len(overview.Currencies[0].Lines) != 1 {
		t.Fatal("salary itself must be excluded")
	}
	p.do(http.MethodDelete, "/v1/recurring-incomes/"+id.String(), nil, 204, nil)
	p.get("/v1/overview", &overview)
	if !overview.Fallback || !report().Groups[0].Items[0].Estimate {
		t.Fatal("deleted salary must fall back and release its estimate")
	}
}

func TestRecurringAveragesAndCSV(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC))
	day := f.clock.Now().Format(time.DateOnly)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	p.do(http.MethodPost, "/v1/recurring-incomes", incomeBody(cash.Id, "2000", day), 204, nil)
	for name, amount := range map[string]string{"Rent": "600", "=Unsafe": "120", "Savings": "100"} {
		b := contractBody(cash.Id, name, amount, "monthly", day)
		if name == "=Unsafe" {
			b["interval"], b["interval_count"], b["interval_unit"] = "custom", 6, "month"
		}
		b["saving"] = name == "Savings"
		p.do(http.MethodPost, "/v1/contracts", b, 201, nil)
	}
	var r gen.RecurringReport
	p.get("/v1/recurring?sort=name&order=desc", &r)
	if len(r.Groups) != 3 || r.Groups[1].Monthly != "20.00" || r.Totals[0].Fixed != "620.00" || r.Totals[0].Savings != "100.00" || r.Totals[0].Remaining != "1280.00" {
		t.Fatal("wrong grouped totals")
	}
	csv := p.send(http.MethodGet, "/v1/exports/recurring?sort=name&order=desc", nil)
	if csv.Code != 200 || !strings.Contains(csv.Body.String(), "'=Unsafe,120.00,"+day+",20.00") {
		t.Fatal("CSV differs from the screen")
	}
	const query = "?layout=page&direction=cost&sort=name"
	p.get("/v1/recurring"+query, &r)
	if len(*r.Rows) != 3 || (*r.Rows)[0].Name != "=Unsafe" || (*r.Confirmed)[0].Remaining != "1280.00" {
		t.Fatal("page order or direction changed balance")
	}
	page := p.send(http.MethodGet, "/v1/exports/recurring"+query, nil)
	lines := strings.Split(strings.TrimSpace(page.Body.String()), "\n")
	if page.Code != 200 || len(lines) != 4 {
		t.Fatal("unexpected CSV rows")
	}
	for i, row := range *r.Rows {
		if !strings.Contains(lines[i+1], row.Name+",") {
			t.Fatal("page and CSV order differ")
		}
	}
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "month_end", Choices: []gen.AccountChoice{{AccountId: cash.Id, Included: false}}}, 204, nil)
	var o gen.MoneyOverview
	p.get("/v1/overview", &o)
	if len(o.Currencies) != 0 {
		t.Fatal("excluded account still counted")
	}
}

func TestIncomeMovesWithAccountAndSettingsStayPrivate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, owner, member)
	box := owner.manualAccount("Box", "cash", "100")
	input := incomeBody(box.Id, "12.99", ago(-5))
	owner.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	owner.do(http.MethodPut, "/v1/accounts/"+box.Id.String()+"/assignment", assign(&h.Id), 200, nil)
	var personal, household gen.RecurringReport
	member.get("/v1/recurring", &personal)
	member.get("/v1/recurring?view=household", &household)
	if personal.Totals[0].Income != "6.50" || household.Totals[0].Income != "12.99" {
		t.Fatal("incorrect income share")
	}
	var preview gen.HouseholdCountingPreview
	member.get("/v1/household-counting", &preview)
	if len(preview.Share) != 1 || preview.Share[0].Monthly.Income != "6.50" || text(preview.Share[0].NetWorth) != "50.00" || len(preview.Contributions) != 0 {
		t.Fatal("incorrect household preview")
	}
	member.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	var switched gen.RecurringReport
	member.get("/v1/recurring", &switched)
	if len(switched.Totals) != 0 {
		t.Fatal("household income still counted")
	}
	member.get("/v1/recurring?view=household", &switched)
	if len(switched.Totals) != 1 || switched.Totals[0].Income != "12.99" {
		t.Fatal("lost household income")
	}
	member.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "share"}, 204, nil)
	id := personal.Groups[0].Items[0].Id
	settings := gen.OverviewSettings{IncludeOpen: new(false), Horizon: "salary", SalaryIncomeId: &id, Choices: []gen.AccountChoice{{AccountId: box.Id, Included: true}}}
	member.do(http.MethodPut, "/v1/overview-settings", settings, 204, nil)
	var own, other gen.DataExport
	owner.get("/v1/exports/data", &own)
	member.get("/v1/exports/data", &other)
	if own.OverviewSettings.Horizon != "month_end" || len(*own.Accounts[0].RecurringIncomes) != 1 || len(other.Accounts) != 0 || other.OverviewSettings.Horizon != "salary" || len(other.OverviewSettings.Choices) != 1 || !*own.OverviewSettings.IncludeOpen || *other.OverviewSettings.IncludeOpen {
		t.Fatal("income and personal choices must export separately")
	}
	owner.do(http.MethodPut, "/v1/accounts/"+box.Id.String()+"/assignment", map[string]any{"household_id": nil}, 200, nil)
	var hidden gen.OverviewSettings
	member.get("/v1/overview-settings", &hidden)
	if hidden.SalaryIncomeId != nil || len(hidden.Choices) > 0 {
		t.Fatal("private account identifiers still visible")
	}
	member.refused(http.MethodPut, "/v1/overview-settings", settings, 404, "not_found")
	settings.Horizon = "month_end"
	settings.SalaryIncomeId = nil
	member.refused(http.MethodPut, "/v1/overview-settings", settings, 404, "not_found")
	var kept gen.OverviewSettings
	member.get("/v1/overview-settings", &kept)
	if kept.Horizon != "salary" || len(kept.Choices) != 0 {
		t.Fatal("failed account selection changed the settings")
	}
	owner.do(http.MethodDelete, "/v1/accounts/"+box.Id.String(), nil, 204, nil)
	var after gen.RecurringReport
	owner.get("/v1/recurring", &after)
	if len(after.Groups) != 0 {
		t.Fatal("income survived account deletion")
	}
}

func TestOverviewSalaryWithoutShare(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, owner, member)
	box := owner.manualAccount("Box", "cash", "100")
	owner.do(http.MethodPost, "/v1/recurring-incomes", incomeBody(box.Id, "12", ago(-5)), 204, nil)
	path := "/v1/accounts/" + box.Id.String() + "/assignment"
	owner.do(http.MethodPut, path, assign(&h.Id), 200, nil)
	var report gen.RecurringReport
	member.get("/v1/recurring", &report)
	id := report.Groups[0].Items[0].Id
	member.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "salary", SalaryIncomeId: &id, Choices: []gen.AccountChoice{}}, 204, nil)
	owner.do(http.MethodPut, path, assign(&h.Id, share{owner.me.Id, "100"}), 200, nil)
	var result gen.MoneyOverview
	member.get("/v1/overview", &result)
	if result.Settings.SalaryIncomeId != nil || !result.Fallback {
		t.Fatal("salary without a share must fall back to month end")
	}
	result.Settings.Horizon = "month_end"
	result.Settings.Choices = []gen.AccountChoice{{AccountId: box.Id, Included: false}}
	member.do(http.MethodPut, "/v1/overview-settings", result.Settings, 204, nil)
}

// warns proves that the alert announces a cent less than the overview shows, and nothing at the same amount.
func (p *person) warns(alerts *alert.Service, left string) {
	p.t.Helper()
	var overview gen.MoneyOverview
	p.get("/v1/overview?reporting=EUR&period=own", &overview)
	if overview.Monthly == nil || len(*overview.Monthly) != 1 || text((*overview.Monthly)[0].Left) != left {
		p.t.Fatalf("expected %s left, got %+v", left, overview.Monthly)
	}
	amount, _ := new(big.Rat).SetString(left)
	for cents := int64(0); cents <= 1; cents++ {
		due, err := alerts.Due(p.t.Context(), p.me.Id, alert.Wanted{LeftoverBelow: new(big.Rat).Add(amount, big.NewRat(cents, 100))})
		if err != nil || len(due) != int(cents) {
			p.t.Fatal("alert disagrees with overview", err)
		}
	}
}

func TestOverviewAndAlertsUseTheSameLines(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC))
	y, m, _ := f.clock.Now().Date()
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	joint := p.manualAccount("Joint", "current", "0")
	payday := time.Date(y, m, 25, 0, 0, 0, 0, time.UTC)
	for n := 3; n >= 1; n-- {
		p.pay(cash.Id, "300", "Employer", payday.AddDate(0, -n, 0).Format(time.DateOnly))
	}
	p.do(http.MethodPost, "/v1/contracts", contractBody(cash.Id, "Rent", "450", "monthly", payday.AddDate(0, 0, -1).Format(time.DateOnly)), 201, nil)
	alerts := alert.New(f.pool, contract.New(f.pool, f.clock.Now), f.clock.Now)
	check := func(want int64, left string) {
		t.Helper()
		p.warns(alerts, left)
		for _, path := range []string{"/v1/overview", "/v1/overview?reporting=EUR"} {
			var overview gen.MoneyOverview
			p.get(path, &overview)
			if len(overview.Currencies) != 1 || overview.Currencies[0].Remaining == nil || *overview.Currencies[0].Remaining != big.NewRat(want, 1).FloatString(2) {
				t.Fatalf("expected remainder %d", want)
			}
		}
	}
	check(850, "-150.00")
	var r gen.RecurringReport
	p.get("/v1/recurring", &r)
	item := r.Groups[1].Items[0]
	input := incomeBody(cash.Id, "300", item.NextDueOn)
	input.SuggestionId = &item.Id
	input.CounterpartyName = "Employer"
	p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	check(850, "-150.00")
	p.get("/v1/recurring", &r)
	id := r.Groups[1].Items[0].Id
	input.SuggestionId = nil
	input.Amount = "320"
	p.do(http.MethodPut, "/v1/recurring-incomes/"+id.String(), input, 204, nil)
	check(870, "-130.00")
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "salary", SalaryIncomeId: &id, Choices: []gen.AccountChoice{}}, 204, nil)
	check(550, "-150.00")

	var h gen.Household
	p.do(http.MethodPost, "/v1/households", map[string]string{"name": "Home"}, 201, &h)
	p.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/people", map[string]string{"name": "Alex"}, 201, &h)
	p.do(http.MethodPut, "/v1/accounts/"+joint.Id.String()+"/assignment", assign(&h.Id, share{p.me.Id, "60"}), 200, nil)
	deposit := incomeBody(joint.Id, "100", payday.Format(time.DateOnly))
	deposit.PersonId = &(*h.People)[0].Id
	p.do(http.MethodPost, "/v1/recurring-incomes", deposit, 204, nil)
	check(550, "-150.00")
	deposit.NextDueOn = payday.AddDate(0, 0, -1).Format(time.DateOnly)
	p.do(http.MethodPost, "/v1/recurring-incomes", deposit, 204, nil)
	check(550, "-150.00")
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "salary", SalaryIncomeId: &id, Choices: []gen.AccountChoice{{AccountId: joint.Id, Included: false}}}, 204, nil)
	check(550, "-150.00")
}

func TestIncomeConvertedToContribution(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.signIn(t, ada)
	var h gen.Household
	owner.do(http.MethodPost, "/v1/households", map[string]string{"name": "Home"}, http.StatusCreated, &h)
	path := "/v1/households/" + h.Id.String() + "/people"
	owner.do(http.MethodPost, path, map[string]string{"name": "Alex"}, http.StatusCreated, &h)
	person := (*h.People)[0]
	a := owner.manualAccount("Shared", "current", "0")
	allocation := assign(&h.Id, share{owner.me.Id, "60"})
	allocation["person_shares"] = []map[string]any{{"person_id": person.Id, "percent": "40"}}
	owner.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", allocation, http.StatusOK, nil)
	booking := owner.pay(a.Id, "50", "Employer", today())
	input := incomeBody(a.Id, "50", today())
	input.TransactionId = &booking.Id
	owner.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	link := owner.transaction(booking.Id).RecurringLink
	if link == nil || link.TargetId == nil || !link.Active || !link.Explicit {
		t.Fatal("missing initial income assignment")
	}
	id := *link.TargetId
	input.TransactionId = nil
	for _, bounds := range []bool{false, true} {
		invalid := input
		invalid.PersonId = &person.Id
		if bounds {
			invalid.StartsOn = new(today())
			invalid.EndsOn = new(monthStart(1))
		} else {
			invalid.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(1), Amount: "200"}}
		}
		owner.refused(http.MethodPost, "/v1/recurring-incomes", invalid, 400, "invalid_request")
		owner.refused(http.MethodPut, "/v1/recurring-incomes/"+id.String(), invalid, 400, "invalid_request")
	}
	edit := func(contribution bool) {
		t.Helper()
		input.PersonId = nil
		if contribution {
			input.PersonId = &person.Id
		}
		owner.do(http.MethodPut, "/v1/recurring-incomes/"+id.String(), input, 204, nil)
	}
	checkContribution := func() {
		t.Helper()
		got := owner.transaction(booking.Id).RecurringLink
		if got == nil || !got.Explicit || !got.Income || got.Active || got.TargetId == nil || *got.TargetId != id ||
			got.Name == nil || *got.Name != input.Name || got.Reason == nil || *got.Reason != "ineligible" ||
			got.HistoryUnavailable == nil || !*got.HistoryUnavailable {
			t.Fatal("converted income lost its inactive assignment or offered unavailable history")
		}
		owner.refused(http.MethodGet, "/v1/recurring-payments/"+id.String(), nil, 404, "not_found")
	}
	edit(true)
	checkContribution()
	edit(false)
	got := owner.transaction(booking.Id).RecurringLink
	if got == nil || !got.Active || !got.Explicit || got.TargetId == nil || *got.TargetId != id || got.HistoryUnavailable != nil {
		t.Fatal("ordinary income did not regain the assignment")
	}
	var history gen.TransactionList
	owner.get("/v1/recurring-payments/"+id.String(), &history)
	if len(history.Items) != 1 || history.Items[0].Id != booking.Id {
		t.Fatal("restored history is missing the booking")
	}
	edit(true)
	checkContribution()
	owner.do(http.MethodPut, "/v1/transactions/"+booking.Id.String()+"/recurrence", gen.PaymentChoice{}, 204, nil)
	edit(false)
	got = owner.transaction(booking.Id).RecurringLink
	if got == nil || got.TargetId != nil || got.Reason == nil || *got.Reason != "removed" {
		t.Fatal("removed assignment came back")
	}
}

func TestContributionSchedule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.signIn(t, ada)
	var h gen.Household
	owner.do(http.MethodPost, "/v1/households", map[string]string{"name": "Home"}, http.StatusCreated, &h)
	path := "/v1/households/" + h.Id.String() + "/people"
	owner.do(http.MethodPost, path, map[string]string{"name": "Alex"}, http.StatusCreated, &h)
	person := (*h.People)[0]
	a := owner.manualAccount("Shared", "current", "0")
	allocation := assign(&h.Id, share{owner.me.Id, "60"})
	allocation["person_shares"] = []map[string]any{{"person_id": person.Id, "percent": "40"}}
	owner.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", allocation, http.StatusOK, nil)
	category := owner.category(h.Id, "contributions")
	owner.addRule(category.Id, 10, map[string]any{"person_id": person.Id, "purpose": "Deposit"})
	input := incomeBody(a.Id, "400", today()[:8]+"01")
	input.PersonId = &person.Id
	owner.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	payment := owner.enter(a.Id, "300", "Alex", "Deposit")
	if got := owner.transaction(payment.Id); got.MatchedPersonId == nil || *got.MatchedPersonId != person.Id {
		t.Fatal("missing rule target")
	}
	var report gen.RecurringReport
	owner.get("/v1/recurring?view=household", &report)
	if len(report.Groups) != 1 || len(report.Groups[0].Items) != 1 {
		t.Fatal("wrong number of schedules")
	}
	item := report.Groups[0].Items[0]
	if item.Outstanding == nil || item.Late == nil || *item.Late != (today()[8:] != "01") {
		t.Fatal("wrong due status")
	}
	equalAmounts(t, *item.Outstanding, "100")
	var result gen.MoneyOverview
	owner.get("/v1/overview", &result)
	if len(result.Upcoming) != 0 {
		t.Fatal("participant receipt in personal income")
	}
	rent := owner.book(a.Id, today(), "-1000", "Rent")
	check := func(paid, cost, due string) {
		t.Helper()
		var lines []gen.HouseholdComparison
		owner.get("/v1/households/"+h.Id.String()+"/comparison?month="+today()[:7], &lines)
		var r gen.RecurringReport
		owner.get("/v1/recurring?view=household", &r)
		equalAmounts(t, *r.Groups[0].Items[0].Outstanding, due)
		for _, line := range lines {
			if line.PersonId != nil && *line.PersonId == person.Id {
				equalAmounts(t, line.Paid, paid)
				equalAmounts(t, line.TotalPaid, paid)
				equalAmounts(t, line.Cost, cost)
				equalAmounts(t, line.TotalCost, cost)
				return
			}
		}
		t.Fatal("missing contribution comparison")
	}
	link := gen.RepaymentInput{SpaceId: h.Id, PaymentId: payment.Id, Parts: []gen.RepaymentPart{{PurchaseId: rent.Id, Amount: "100"}}}
	owner.do(http.MethodPost, "/v1/repayments", link, 204, nil)
	check("200", "360", "200")
	owner.do(http.MethodDelete, "/v1/repayments/"+owner.repayment(payment).Links[0].Id.String(), nil, 204, nil)
	check("300", "400", "100")
	own := owner.manualAccount("Private", "current", "0")
	privateRent := owner.book(own.Id, today(), "-1000", "Private rent")
	refund := owner.book(own.Id, today(), "400", "Refund")
	owner.do(http.MethodPost, "/v1/repayments", gen.RepaymentInput{SpaceId: own.Space.Id, PaymentId: refund.Id, Parts: []gen.RepaymentPart{{PurchaseId: privateRent.Id, Amount: "400"}}}, 204, nil)
	equalAmounts(t, owner.repayment(privateRent).Available, "600")
	check("300", "400", "100")
	owner.enter(a.Id, "100", "Alex", "Deposit")
	owner.get("/v1/overview", &result)
	if len(result.Upcoming) != 0 {
		t.Fatal("settled contribution is still expected")
	}
	owner.get("/v1/recurring?view=household", &report)
	item = report.Groups[0].Items[0]
	if item.FirstDueOn == nil || *item.FirstDueOn != input.NextDueOn || item.NextDueOn <= input.NextDueOn {
		t.Fatal("settlement changed the start of the schedule or left the next due date behind")
	}
	ordinary := owner.pay(a.Id, "50", "Other", today())
	input.TransactionId = &ordinary.Id
	owner.refused(http.MethodPost, "/v1/recurring-incomes", input, 400, "invalid_request")
	var options gen.PaymentOptions
	owner.get("/v1/transactions/"+ordinary.Id.String()+"/recurrence", &options)
	if owner.transaction(ordinary.Id).RecurringLink != nil || len(options.Items) != 0 {
		t.Fatal("ordinary booking received a contribution schedule")
	}
}

func TestOneOffAndSwitchUseTheSameClaims(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, owner, member)
	a := owner.manualAccount("Old", "cash", "1000")
	b := member.manualAccount("New", "cash", "1000")
	owner.share(a.Id, h.Id, nil)
	member.share(b.Id, h.Id, map[uuid.UUID]string{owner.me.Id: "25", member.me.Id: "75"})
	day, err := time.Parse(time.DateOnly, today())
	if err != nil {
		t.Fatal(err)
	}
	next := contract.AddMonths(day, 1)
	cost := owner.contract(a.Id, "Rent")
	income := incomeBody(a.Id, "1000", today())
	raise := contract.AddMonths(day, 2)
	income.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: raise.Format(time.DateOnly), Amount: "2000"}}
	owner.do(http.MethodPost, "/v1/recurring-incomes", income, 204, nil)
	readSalary := func() gen.RecurringRow {
		t.Helper()
		var current gen.RecurringReport
		owner.get("/v1/recurring", &current)
		for _, group := range current.Groups {
			if group.Direction == "income" {
				return group.Items[0]
			}
		}
		t.Fatal("missing salary")
		return gen.RecurringRow{}
	}
	salary := readSalary().Id
	charge := member.pay(b.Id, "-80", "New shop", today())
	receipt := member.pay(b.Id, "1200", "New employer", today())
	service := contract.New(f.pool, f.clock.Now)
	check := func(future bool, account uuid.UUID, expense, earning string) {
		t.Helper()
		for _, choice := range []struct{ booking, target uuid.UUID }{{charge.Id, cost.Id}, {receipt.Id, salary}} {
			member.do(http.MethodPut, "/v1/transactions/"+choice.booking.String()+"/recurrence", gen.PaymentChoice{TargetId: &choice.target, Future: future}, 204, nil)
		}
		outlook, err := service.Outlook(t.Context(), owner.me.Id, contract.Person, day, next)
		if err != nil || len(outlook.Paid) != 2 || outlook.Paid[0] != charge.Id || outlook.Paid[1] != receipt.Id || len(outlook.Payments) != 1 || len(outlook.Receipts) != 1 {
			t.Fatal("outlook counted payment twice", err)
		}
		if outlook.Receipts[0].AccountID != account || outlook.Receipts[0].Amount.FloatString(2) != earning {
			t.Fatal("forecast uses wrong income period")
		}
		signals, err := service.Signals(t.Context(), owner.me.Id, raise)
		if err != nil || len(signals.Income) != 2 || signals.Income[0].AccountID != account || signals.Income[0].Amount.FloatString(2) != earning || signals.Income[1].AccountID != a.Id || signals.Income[1].Amount.FloatString(2) != "1000.00" {
			t.Fatal("overview uses wrong period", err)
		}
		payment := outlook.Payments[0]
		if payment.AccountID != account || payment.Amount.FloatString(2) != expense || !payment.Due.Equal(next) {
			t.Fatal("incorrect future expense or share")
		}
		item := readSalary()
		if item.AccountId != account || fixed(t, item.Amount) != earning || item.NextDueOn != next.Format(time.DateOnly) {
			t.Fatal("incorrect future income or share")
		}
	}
	check(false, a.Id, "5.00", "500.00")
	check(true, b.Id, "20.00", "300.00")
	row := readSalary()
	edit := incomeBody(row.AccountId, row.FullAmount, *row.FirstDueOn)
	edit.Name = "Updated salary"
	edit.CounterpartyName = row.CounterpartyName
	path := "/v1/recurring-incomes/" + salary.String()
	owner.do(http.MethodPut, path, edit, 204, nil)
	edit.AccountId = a.Id
	owner.refused(http.MethodPut, path, edit, 404, "not_found")
	if saved := readSalary(); saved.Name != edit.Name || saved.AccountId != b.Id || fixed(t, saved.Amount) != "300.00" {
		t.Fatal("edit lost switched income")
	}
	later := contract.New(f.pool, func() time.Time { return raise })
	after, err := later.Outlook(t.Context(), owner.me.Id, contract.Person, day, raise)
	if err != nil || len(after.Receipts) != 1 || after.Receipts[0].AccountID != a.Id || after.Receipts[0].Amount.FloatString(2) != "1000.00" {
		t.Fatal("wrong account after raise", err)
	}
	signals, err := later.Signals(t.Context(), owner.me.Id, raise)
	if err != nil || len(signals.Income) != 1 || signals.Income[0].AccountID != a.Id || signals.Income[0].Amount.FloatString(2) != "1000.00" {
		t.Fatal("wrong overview after raise", err)
	}
	r, err := later.Report(t.Context(), owner.me.Id, contract.Filter{Scope: contract.Person})
	if err != nil || len(r.Totals) != 1 || r.Totals[0].Income.FloatString(2) != "1000.00" {
		t.Fatal("wrong report after raise", err)
	}
}

func TestIncomeOriginalAfterSwitch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		shared bool
	}{{"same manager", false}, {"different managers", true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			shared := tc.shared
			f := newFixture(t)
			p := f.signIn(t, ada)
			other := p
			if shared {
				other = f.signIn(t, grace)
			}
			a := p.manualAccount("Old", "cash", "1000")
			b := other.manualAccount("New", "cash", "1000")
			if shared {
				h := makeHousehold(t, p, other)
				p.share(a.Id, h.Id, nil)
				other.share(b.Id, h.Id, nil)
			}
			p.monthly(a.Id, "300", "Employer")
			var report gen.RecurringReport
			p.get("/v1/recurring", &report)
			item := report.Groups[0].Items[0]
			input := incomeBody(a.Id, "300", item.NextDueOn)
			input.SuggestionId = &item.Id
			input.CounterpartyName = item.CounterpartyName
			p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
			var saved gen.RecurringReport
			p.get("/v1/recurring", &saved)
			id := saved.Groups[0].Items[0].Id
			tx := other.pay(b.Id, "350", "New employer", today())
			other.do(http.MethodPut, "/v1/transactions/"+tx.Id.String()+"/recurrence", gen.PaymentChoice{TargetId: &id, Future: true}, 204, nil)
			var data gen.DataExport
			other.get("/v1/exports/data", &data)
			var all []gen.SavedIncome
			for _, account := range data.Accounts {
				all = append(all, (*account.RecurringIncomes)...)
				if len(*account.IncomeRejections) != 0 {
					t.Fatal("original exported as rejection")
				}
			}
			if len(all) != 1 || all[0].Id != id || all[0].AccountId != b.Id {
				t.Fatal("missing switched income")
			}
			original := all[0].Original
			if shared && original != nil || !shared && (original == nil || original.AccountId != a.Id) {
				t.Fatal("incorrect original for managed accounts")
			}
		})
	}
}

func TestPaymentOccurrenceAcrossSwitch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		income bool
	}{{"expense", false}, {"income", true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			income := tc.income
			f := newFixture(t)
			f.clock.Advance(time.Until(time.Date(2026, 4, 26, 12, 0, 0, 0, time.UTC)))
			p := f.signIn(t, ada)
			var a gen.Account
			p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": "Cash", "kind": "cash", "currency": "EUR", "balance": "1000", "date": "2026-04-26"}, 201, &a)
			amount := "-10"
			if income {
				amount = "10"
				input := incomeBody(a.Id, "10", "2026-01-01")
				input.CounterpartyName = "Shop"
				p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
			} else {
				body := contractBody(a.Id, "Lease", "10", "monthly", "2026-01-01")
				body["counterparty_name"] = "Shop"
				p.do(http.MethodPost, "/v1/contracts", body, 201, nil)
			}
			p.pay(a.Id, amount, "Shop", "2026-01-03")
			feb := p.pay(a.Id, amount, "Shop", "2026-02-03")
			path := "/v1/transactions/" + feb.Id.String()
			var automatic gen.Transaction
			p.get(path, &automatic)
			if l := automatic.RecurringLink; l == nil || l.Explicit || l.DueOn == nil || *l.DueOn != "2026-02-03" {
				t.Fatal("expected shifted automatic match")
			}
			var options gen.PaymentOptions
			p.get(path+"/recurrence", &options)
			id := options.Items[0].Id
			due := options.Items[0].DueOn
			if due != "2026-02-01" {
				t.Fatal("wrong scheduled date")
			}
			p.do(http.MethodPut, path+"/recurrence", gen.PaymentChoice{TargetId: &id, DueOn: &due}, 204, nil)
			check := func(booking uuid.UUID, want, next string, count int) {
				t.Helper()
				var detail gen.Transaction
				p.get("/v1/transactions/"+booking.String(), &detail)
				if l := detail.RecurringLink; l == nil || !l.Explicit || !l.Active || l.DueOn == nil || *l.DueOn != want {
					t.Fatal("wrong reserved occurrence")
				}
				var history gen.TransactionList
				p.get("/v1/recurring-payments/"+id.String(), &history)
				found := false
				for _, row := range history.Items {
					if row.Id == booking {
						found = true
					}
				}
				if !found || len(history.Items) != count {
					t.Fatal("wrong history", len(history.Items))
				}
				var report gen.RecurringReport
				p.get("/v1/recurring", &report)
				if missing := report.Groups[0].Items[0].MissingOn; missing == nil || *missing != "2026-04-01" {
					t.Fatal("the unmatched April payment must survive assignments and the switch")
				}
				if got := report.Groups[0].Items[0].NextDueOn; got != next {
					t.Fatal("wrong next date", got)
				}
			}
			check(feb.Id, due, "2026-05-01", 2)
			early := p.pay(a.Id, amount, "Other", "2026-04-23")
			path = "/v1/transactions/" + early.Id.String() + "/recurrence"
			may := "2026-05-01"
			p.do(http.MethodPut, path, gen.PaymentChoice{TargetId: &id, DueOn: &may}, 204, nil)
			check(early.Id, may, "2026-06-01", 3)
			change := p.pay(a.Id, amount, "New", "2026-04-25")
			p.do(http.MethodPut, "/v1/transactions/"+change.Id.String()+"/recurrence", gen.PaymentChoice{TargetId: &id, Future: true}, 204, nil)
			var stale gen.Transaction
			p.get("/v1/transactions/"+early.Id.String(), &stale)
			if l := stale.RecurringLink; l == nil || !l.Explicit || l.Active || l.TargetId == nil || *l.TargetId != id || l.DueOn == nil || *l.DueOn != may || l.Reason == nil || *l.Reason != "ineligible" {
				t.Fatal("obsolete occurrence must remain reserved but inactive")
			}
			check(change.Id, "2026-04-25", "2026-05-25", 3)
			var choices gen.PaymentOptions
			p.get(path, &choices)
			if choices.Items[0].DueOn != "2026-04-25" {
				t.Fatal("candidate outside its period")
			}
			p.do(http.MethodPut, path, gen.PaymentChoice{TargetId: &id, DueOn: &choices.Items[0].DueOn}, 204, nil)
			check(early.Id, "2026-04-25", "2026-05-25", 4)

			p.refused(http.MethodPut, path, gen.PaymentChoice{TargetId: &id, DueOn: &may}, 400, "invalid_request")
			check(early.Id, "2026-04-25", "2026-05-25", 4)
		})
	}
}

func TestPaymentOccurrenceAtEnd(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, want string
		renew      bool
	}{
		{"final", "2026-04-01", false}, {"renewing", "2026-05-01", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newFixture(t).signIn(t, ada)
			a := p.manualAccount("Cash", "cash", "100")
			tx := p.pay(a.Id, "-10", "Other", "2026-04-29")
			body := contractBody(a.Id, "Lease", "10", "monthly", "2026-01-01")
			body["ends_on"] = "2026-04-30"
			if tc.renew {
				body["renewal_months"] = 12
			}
			var c gen.Contract
			p.do(http.MethodPost, "/v1/contracts", body, 201, &c)
			path := "/v1/transactions/" + tx.Id.String()
			var options gen.PaymentOptions
			p.get(path+"/recurrence", &options)
			if len(options.Items) != 1 || options.Items[0].DueOn != tc.want {
				t.Error("wrong candidate at contract end")
			}
			choice := gen.PaymentChoice{TargetId: &c.Id}
			p.do(http.MethodPut, path+"/recurrence", choice, 204, nil)
			may := "2026-05-01"
			choice.DueOn = &may
			if tc.renew {
				p.do(http.MethodPut, path+"/recurrence", choice, 204, nil)
			} else {
				p.refused(http.MethodPut, path+"/recurrence", choice, 400, "invalid_request")
			}
			var detail gen.Transaction
			p.get(path, &detail)
			if l := detail.RecurringLink; l == nil || !l.Active || l.DueOn == nil || *l.DueOn != tc.want {
				t.Fatal("wrong saved occurrence at contract end")
			}
		})
	}
}

func TestDatedIncome(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	a := p.manualAccount("Pay", "current", "0")
	p.history(a.Id, 3, map[string]string{"Bills": "-900"})
	input := incomeBody(a.Id, "1000", monthStart(1))
	input.StartsOn = new(monthStart(1))
	input.EndsOn = new(monthStart(3))
	input.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(2), Amount: "2000"}, {EffectiveOn: monthStart(3), Amount: "3000"}}
	p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	var report gen.RecurringReport
	p.get("/v1/recurring", &report)
	item := report.Groups[0].Items[0]
	if item.Amount != "1000.00" || item.AmountChanges == nil || len(*item.AmountChanges) != 2 {
		t.Fatal("future terms changed the current amount")
	}
	var data gen.DataExport
	p.get("/v1/exports/data", &data)
	saved := (*data.Accounts[0].RecurringIncomes)[0]
	if saved.AmountChanges == nil || len(*saved.AmountChanges) != 2 || text(saved.EndsOn) != monthStart(3) {
		t.Fatal("missing exported terms")
	}
	path := "/v1/recurring-incomes/" + item.Id.String()
	input.StartsOn, input.EndsOn, input.AmountChanges = nil, nil, nil
	p.do(http.MethodPut, path, input, 204, nil)
	got := p.euros("person")
	if text(got.ReceiptsPerMonth) != "500.00" || text(got.LeftPerMonth) != "-400.00" {
		t.Fatal("incorrect goal average")
	}
	for i, want := range []string{"0.00", "1000.00", "2000.00", "3000.00", "0.00"} {
		if text(got.Months[i].Receipts) != want {
			t.Errorf("month %d: incorrect receipt", i)
		}
	}
	input.StartsOn = new(monthStart(4))
	p.do(http.MethodPut, path, input, 400, nil)
	input.StartsOn = nil
	input.EndsOn = new("")
	input.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(2), Amount: "1900"}, {EffectiveOn: monthStart(2), Amount: "1800"}}
	p.do(http.MethodPut, path, input, 400, nil)
	if text(p.euros("person").ReceiptsPerMonth) != "500.00" {
		t.Fatal("partial update")
	}
	input.AmountChanges = nil
	p.do(http.MethodPut, path, input, 204, nil)
	if text(p.euros("person").Months[4].Receipts) != "3000.00" {
		t.Fatal("end date not cleared")
	}
}

func TestIncomeAcrossRaise(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, due, paid string
		count           int
	}{{"early", "2026-06-01", "2000", 0}, {"overdue", "2026-06-30", "", 2}, {"settled", "2026-06-30", "1000", 1}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			now := time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC)
			f.clock.Advance(now.Sub(f.clock.Now()))
			p := f.signIn(t, ada)
			var a gen.Account
			p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": "Pay", "kind": "cash", "currency": "EUR", "balance": "0", "date": "2026-07-02"}, 201, &a)
			in := incomeBody(a.Id, "1000", tc.due)
			in.CounterpartyName = "Employer"
			in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: "2026-07-01", Amount: "2000"}}
			p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
			for _, date := range []string{"2026-03-01", "2026-04-01", "2026-05-01", "2026-06-01"} {
				p.pay(a.Id, "-1", "Bills", date)
			}
			var paid []uuid.UUID
			if tc.paid != "" {
				paid = append(paid, p.pay(a.Id, tc.paid, "Employer", "2026-06-30").Id)
			}
			out, err := contract.New(f.pool, f.clock.Now).Outlook(t.Context(), p.me.Id, contract.Person, now.AddDate(0, -1, 0), now.AddDate(0, 1, -2))
			if err != nil || len(out.Receipts) != tc.count || len(out.Paid) != len(paid) || len(paid) > 0 && out.Paid[0] != paid[0] {
				t.Fatal("incorrect settlement across raise", err)
			}
			if tc.count == 2 && (out.Receipts[0].Amount.FloatString(2) != "1000.00" || out.Receipts[0].Due.Format(time.DateOnly) != tc.due) {
				t.Fatal("lost old amount")
			}
			if tc.count > 0 && (out.Receipts[tc.count-1].Amount.FloatString(2) != "2000.00" || out.Receipts[tc.count-1].Due.Format(time.DateOnly) != "2026-07-30") {
				t.Fatal("incorrect July payment")
			}
			got := p.euros("person")
			if got.Usual.Income != "0.00" || text(got.Months[0].Receipts) != []string{"0.00", "2000.00", "3000.00"}[tc.count] {
				t.Fatal("receipt counted in history or schedule twice")
			}
		})
	}
}

func TestIncomeDueEditBeforeRaise(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	now := time.Date(2026, 7, 2, 12, 0, 0, 0, time.UTC)
	f.clock.Advance(now.Sub(f.clock.Now()))
	p := f.signIn(t, ada)
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": "Pay", "kind": "cash", "currency": "EUR", "balance": "0", "date": "2026-07-02"}, 201, &a)
	in := incomeBody(a.Id, "1000", "2026-07-15")
	in.StartsOn = new("2026-07-01")
	in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: "2026-08-01", Amount: "2000"}}
	p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
	var report gen.RecurringReport
	p.get("/v1/recurring", &report)
	in.AmountChanges = nil
	in.NextDueOn = "2026-07-20"
	p.do(http.MethodPut, "/v1/recurring-incomes/"+report.Groups[0].Items[0].Id.String(), in, 204, nil)
	p.get("/v1/recurring", &report)
	if report.Groups[0].Items[0].NextDueOn != in.NextDueOn {
		t.Fatal("current due date unchanged")
	}
	out, err := contract.New(f.pool, f.clock.Now).Outlook(t.Context(), p.me.Id, contract.Person, now, now.AddDate(0, 2, 0))
	if err != nil || len(out.Receipts) != 2 || out.Receipts[0].Due.Format(time.DateOnly) != in.NextDueOn || out.Receipts[0].Amount.FloatString(2) != "1000.00" || out.Receipts[1].Due.Format(time.DateOnly) != "2026-08-15" || out.Receipts[1].Amount.FloatString(2) != "2000.00" {
		t.Fatal("incorrect calendar across raise", err)
	}
}

func TestBoundedBookingRollback(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	a := p.manualAccount("Pay", "cash", "0")
	booking := p.pay(a.Id, "100", "Employer", today())
	in := incomeBody(a.Id, "100", today())
	in.TransactionId = &booking.Id
	in.StartsOn = new(monthStart(1))
	p.refused(http.MethodPost, "/v1/recurring-incomes", in, 400, "invalid_request")
	var report gen.RecurringReport
	p.get("/v1/recurring", &report)
	if len(report.Groups) != 0 || p.transaction(booking.Id).RecurringLink != nil {
		t.Fatal("invalid booking left a schedule or link")
	}
	in.StartsOn = nil
	p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
	if p.transaction(booking.Id).RecurringLink == nil {
		t.Fatal("valid retry did not link booking")
	}
}

func TestIncomeHistoryAcrossWrites(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	a := p.manualAccount("Pay", "cash", "0")
	in := incomeBody(a.Id, "100", today())
	changes := make([]gen.IncomeChange, 120)
	for i := range changes {
		changes[i] = gen.IncomeChange{EffectiveOn: monthStart(i + 1), Amount: "200"}
	}
	in.AmountChanges = &changes
	p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
	read := func() gen.RecurringRow {
		var r gen.RecurringReport
		p.get("/v1/recurring", &r)
		return r.Groups[0].Items[0]
	}
	in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(121), Amount: "300"}}
	p.do(http.MethodPut, "/v1/recurring-incomes/"+read().Id.String(), in, 204, nil)
	var data gen.DataExport
	p.get("/v1/exports/data", &data)
	for _, list := range []*[]gen.IncomeChange{read().AmountChanges, (*data.Accounts[0].RecurringIncomes)[0].AmountChanges} {
		if list == nil || len(*list) != 121 || (*list)[0].EffectiveOn != monthStart(1) || (*list)[120].EffectiveOn != monthStart(121) {
			t.Fatal("lost dated changes")
		}
	}
}

func TestDatedCadence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		interval gen.ContractInterval
		step     int
		average  string
	}{{"quarterly", 3, "70.00"}, {"custom", 6, "30.00"}, {"yearly", 12, "10.00"}} {
		t.Run(string(tc.interval), func(t *testing.T) {
			t.Parallel()
			p := newFixture(t).signIn(t, ada)
			a := p.manualAccount("Pay", "cash", "0")
			p.history(a.Id, 3, map[string]string{"Bills": "-1"})
			in := incomeBody(a.Id, "120", monthStart(1))
			in.Interval = tc.interval
			if tc.interval == "custom" {
				in.IntervalCount = new(int32(6))
				in.IntervalUnit = new(gen.IncomeInputIntervalUnitMonth)
			}
			in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(4), Amount: "240"}}
			p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
			got := p.euros("person")
			if got.Schedule == nil || len(*got.Schedule) != 12/tc.step || text(got.ReceiptsPerMonth) != tc.average {
				t.Fatal("wrong schedule total")
			}
			for i, row := range *got.Schedule {
				m := 1 + i*tc.step
				want := "240.00"
				if i == 0 {
					want = "120.00"
				}
				if row.DueOn != monthStart(m) || row.Amount != want || text(got.Months[m].Receipts) != want {
					t.Fatal("wrong dated payment")
				}
			}
		})
	}
}

func TestScopedIncomeChanges(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, owner, member)
	a := owner.manualAccount("Joint", "cash", "0")
	owner.share(a.Id, h.Id, nil)
	in := incomeBody(a.Id, "1000", monthStart(1))
	in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(2), Amount: "2000"}}
	owner.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
	for _, tc := range []struct{ view, base, raise string }{{"person", "500.00", "1000.00"}, {"household", "1000.00", "2000.00"}} {
		var report gen.RecurringReport
		owner.get("/v1/recurring?view="+tc.view, &report)
		row := report.Groups[0].Items[0]
		change := (*row.AmountChanges)[0]
		if row.Amount != tc.base || text(change.ScopedAmount) != tc.raise || fixed(t, change.Amount) != "2000.00" {
			t.Fatal("wrong amount for view")
		}
		in.Amount = row.FullAmount
		in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: change.EffectiveOn, Amount: change.Amount}}
		owner.do(http.MethodPut, "/v1/recurring-incomes/"+row.Id.String(), in, 204, nil)
	}
}

func TestIncomeFutureLimit(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	a := p.manualAccount("Pay", "cash", "0")
	in := incomeBody(a.Id, "100", today())
	in.StartsOn = new(monthStart(241))
	p.refused(http.MethodPost, "/v1/recurring-incomes", in, 400, "invalid_request")
	in.StartsOn = nil
	in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(240), Amount: "200"}}
	p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
	var r gen.RecurringReport
	p.get("/v1/recurring", &r)
	in.AmountChanges = &[]gen.IncomeChange{{EffectiveOn: monthStart(1), Amount: "300"}, {EffectiveOn: monthStart(241), Amount: "400"}}
	p.refused(http.MethodPut, "/v1/recurring-incomes/"+r.Groups[0].Items[0].Id.String(), in, 400, "invalid_request")
	var after gen.RecurringReport
	p.get("/v1/recurring", &after)
	changes := after.Groups[0].Items[0].AmountChanges
	if len(after.Groups[0].Items) != 1 || changes == nil || len(*changes) != 1 || (*changes)[0].EffectiveOn != monthStart(240) {
		t.Fatal("refused edit changed the schedule")
	}
}

func TestIncomePeriodLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Pay", "cash", "0")
	in := incomeBody(a.Id, "100", today())
	p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
	var r gen.RecurringReport
	p.get("/v1/recurring", &r)
	path := "/v1/recurring-incomes/" + r.Groups[0].Items[0].Id.String()
	change := func(n int) gen.IncomeChange {
		return gen.IncomeChange{EffectiveOn: f.clock.Now().UTC().AddDate(0, 0, n).Format(time.DateOnly), Amount: "200"}
	}
	for offset := 0; offset < 2000; offset += 120 {
		changes := make([]gen.IncomeChange, min(120, 2000-offset))
		for i := range changes {
			changes[i] = change(offset + i + 1)
		}
		in.AmountChanges = &changes
		p.do(http.MethodPut, path, in, 204, nil)
	}
	in.AmountChanges = &[]gen.IncomeChange{change(2001)}
	p.refused(http.MethodPut, path, in, 409, "limit_reached")
	correction := change(2000)
	correction.Amount = "300"
	in.AmountChanges = &[]gen.IncomeChange{correction}
	p.do(http.MethodPut, path, in, 204, nil)
	var after gen.RecurringReport
	p.get("/v1/recurring", &after)
	changes := after.Groups[0].Items[0].AmountChanges
	if changes == nil || len(*changes) != 2000 || fixed(t, (*changes)[1999].Amount) != "300.00" {
		t.Fatal("correction at the history limit failed")
	}
}

func TestRecurringLegacyDueDate(t *testing.T) {
	t.Parallel()
	const due = "2050-01-01"
	for _, path := range []string{"/v1/contracts", "/v1/recurring-incomes"} {
		t.Run(strings.TrimPrefix(path, "/v1/"), func(t *testing.T) {
			t.Parallel()
			p := newFixture(t).signIn(t, ada)
			a := p.manualAccount("Cash", "cash", "0")
			body := contractBody(a.Id, "Original", "100", "monthly", due)
			create, update := http.StatusCreated, http.StatusOK
			if path == "/v1/recurring-incomes" {
				body = map[string]any{"account_id": a.Id, "name": "Original", "amount": "100", "currency": "EUR", "interval": "monthly", "next_due_on": due}
				create, update = http.StatusNoContent, http.StatusNoContent
			}
			p.do(http.MethodPost, path, body, create, nil)
			var before, after gen.RecurringReport
			p.get("/v1/recurring", &before)
			item := before.Groups[0].Items[0]
			body["name"] = "Renamed"
			p.do(http.MethodPut, path+"/"+item.Id.String(), body, update, nil)
			p.get("/v1/recurring", &after)
			got := after.Groups[0].Items[0]
			if got.Id != item.Id || got.Name != "Renamed" || got.NextDueOn != due {
				t.Fatal("rename did not preserve the schedule")
			}
		})
	}
}

func TestHiddenSalaryAndContract(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	salary := p.account(bankstub.CurrentIBAN)
	other := p.manualAccount("Other", "current", "1000")
	p.do(http.MethodPost, "/v1/recurring-incomes", incomeBody(salary.Id, "300", ago(-5)), 204, nil)
	var report gen.RecurringReport
	p.get("/v1/recurring", &report)
	id := report.Groups[0].Items[0].Id
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "salary", SalaryIncomeId: &id, Choices: []gen.AccountChoice{}}, 204, nil)
	hidden := contractBody(salary.Id, "Hidden", "30", "monthly", ago(-1))
	hidden["ends_on"], hidden["notice_count"], hidden["notice_unit"], hidden["renewal_months"] = ago(-10), 1, "day", 12
	p.do(http.MethodPost, "/v1/contracts", hidden, 201, nil)
	alerts := alert.New(f.pool, contract.New(f.pool, f.clock.Now), f.clock.Now)
	p.do(http.MethodPost, "/v1/contracts", contractBody(other.Id, "Bill", "20", "monthly", ago(-6)), 201, nil)
	for _, enabled := range []bool{true, false, true} {
		p.switchAccount(salary.Id, c.Id, enabled)
		var data gen.DataExport
		p.get("/v1/exports/data", &data)
		settings := data.OverviewSettings
		if settings == nil || settings.Horizon != "salary" || settings.SalaryIncomeId == nil || *settings.SalaryIncomeId != id {
			t.Fatalf("export lost salary preference with account enabled=%t", enabled)
		}
		var overview gen.MoneyOverview
		p.get("/v1/overview", &overview)
		if overview.Fallback == enabled || enabled && overview.Cutoff != ago(-4) {
			t.Fatal("wrong salary cutoff", overview)
		}
		due, err := alerts.Due(t.Context(), p.me.Id, alert.Wanted{Notice: true})
		if err != nil || (len(due) > 0) != enabled {
			t.Fatal("wrong notice alert", err)
		}
		if got := p.contracts(""); len(got) != map[bool]int{true: 2, false: 1}[enabled] {
			t.Fatal("wrong visible contracts")
		}
	}
}

func TestRecurringDateOrderCSV(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	p.monthly(cash.Id, "300", "Employer")
	for _, item := range []struct {
		name, rhythm string
		days         int
	}{
		{"Rent", "monthly", 9}, {"Annual", "yearly", 1}, {"Dues", "quarterly", 1},
	} {
		p.do(http.MethodPost, "/v1/contracts", contractBody(cash.Id, item.name, "100", item.rhythm, ago(-item.days)), 201, nil)
	}
	query := "?layout=page&sort=next&account_id=" + cash.Id.String()
	var report gen.RecurringReport
	p.get("/v1/recurring"+query, &report)
	if report.Rows == nil || len(*report.Rows) != 4 {
		t.Fatal("missing recurring rows")
	}
	rows := *report.Rows
	if rows[0].NextDueOn != ago(-1) || rows[1].NextDueOn != rows[0].NextDueOn || rows[0].Id.String() >= rows[1].Id.String() || rows[2].Name != "Rent" || !rows[3].Estimate {
		t.Fatal("expected tied costs by ID before rent and estimated income")
	}
	response := p.send(http.MethodGet, "/v1/exports/recurring"+query, nil)
	records, err := csv.NewReader(response.Body).ReadAll()
	if response.Code != http.StatusOK || err != nil || len(records) != len(rows)+1 {
		t.Fatal("invalid recurring CSV")
	}
	for i, row := range rows {
		record := records[i+1]
		if len(record) != 13 || record[0] != string(*row.Direction) || record[1] != string(row.Interval) || record[7] != row.Name || record[9] != row.NextDueOn || record[11] != strconv.FormatBool(row.Estimate) {
			t.Fatalf("CSV differs from report at row %d", i)
		}
	}
}

func TestOverviewReportDoesNotMoveCutoff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	other := p.manualAccount("Other", "cash", "0")
	savings := p.addCategory(map[string]any{"space_id": p.me.PersonalSpaceId, "name": "Reserve", "kind": "saving"})
	p.pay(cash.Id, "2965", "Employer", "2025-12-01")
	p.pay(cash.Id, "-1948.40", "Rent", "2025-12-31")
	for _, amount := range []string{"-350", "50"} {
		row := p.pay(cash.Id, amount, "Deposit", "2025-12-10")
		p.setCategory(row, &savings.Id)
	}
	p.pay(other.Id, "90", "Elsewhere", "2025-12-10")
	p.pay(cash.Id, "90", "Later", "2026-01-01")
	var before, after gen.MoneyOverview
	p.get("/v1/overview", &before)
	p.get("/v1/overview?month=2025-12&account_id="+cash.Id.String(), &after)
	if before.Cutoff != after.Cutoff || len(after.Currencies) != 1 || *before.Currencies[0].Remaining != *after.Currencies[0].Remaining {
		t.Fatal("temporary filters changed the projection")
	}
	if after.Monthly == nil || len(*after.Monthly) != 1 || after.Recent == nil || len(*after.Recent) != 4 {
		t.Fatal("incorrect report scope")
	}
	report := (*after.Monthly)[0]
	if strings.TrimRight(report.Remainder, "0") != "716.6" || !strings.HasPrefix(report.Saved, "300.") {
		t.Fatal("incorrect remainder or savings")
	}
	var entries gen.StatisticsTransactionList
	p.get("/v1/statistics/transactions?view=person&figure=after_saving&from=2025-12&to=2025-12&currency=EUR&account_id="+cash.Id.String(), &entries)
	if len(entries.Items) != 4 {
		t.Fatal("incorrect drill-down scope")
	}
	for _, item := range entries.Items {
		if item.Transaction.AccountId != cash.Id {
			t.Fatal("unrelated account in drill-down")
		}
	}
	p.refused(http.MethodGet, "/v1/overview?view=household", nil, 404, "not_found")
}

func TestOverviewSkipsSettledReceipt(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC))
	day := f.clock.Now().Format(time.DateOnly)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	in := incomeBody(cash.Id, "2000", day)
	in.CounterpartyName = "Employer"
	p.do(http.MethodPost, "/v1/recurring-incomes", in, 204, nil)
	first := func() gen.OverviewLine {
		t.Helper()
		var result gen.MoneyOverview
		p.get("/v1/overview?account_id="+cash.Id.String(), &result)
		if result.Next == nil || len(*result.Next) == 0 {
			t.Fatal("missing scheduled income")
		}
		return (*result.Next)[0]
	}
	before := first()
	p.pay(cash.Id, "2000", "Employer", day)
	after := first()
	if before.Due == nil || *before.Due != day || after.Due == nil || *after.Due <= day ||
		before.TargetId == nil || after.TargetId == nil || *after.TargetId != *before.TargetId {
		t.Fatal("settlement did not advance to the next occurrence")
	}
}

func TestHouseholdCounting(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	makeHousehold(t, a, b)
	const path = "/v1/household-counting"
	if rec := f.send(t, call{method: http.MethodPut, path: path, cookie: a.cookies, origin: appURL, body: gen.HouseholdCounting{Mode: "contributions"}}); rec.Code != http.StatusForbidden {
		t.Fatal("missing CSRF accepted", rec.Code)
	}
	check := func(p *person, want gen.HouseholdCountingMode) {
		t.Helper()
		var got gen.HouseholdCounting
		p.get(path, &got)
		if got.Mode != want {
			t.Fatalf("got mode %q, want %q", got.Mode, want)
		}
	}
	check(a, "share")
	box := a.manualAccount("Box", "cash", "100")
	a.do(http.MethodPost, "/v1/recurring-incomes", incomeBody(box.Id, "12.99", ago(-5)), 204, nil)
	var report gen.RecurringReport
	a.get("/v1/recurring", &report)
	id := report.Groups[0].Items[0].Id
	settings := gen.OverviewSettings{Horizon: "salary", SalaryIncomeId: &id, Choices: []gen.AccountChoice{{AccountId: box.Id, Included: true}}}
	a.do(http.MethodPut, "/v1/overview-settings", settings, 204, nil)
	for range 2 {
		a.do(http.MethodPut, path, gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	}
	a.refused(http.MethodPut, path, gen.HouseholdCounting{Mode: "both"}, 400, "invalid_request")
	check(a, "contributions")
	check(b, "share")
	var kept gen.OverviewSettings
	a.get("/v1/overview-settings", &kept)
	if kept.Horizon != "salary" || kept.SalaryIncomeId == nil || *kept.SalaryIncomeId != id || len(kept.Choices) != 1 || kept.Choices[0] != settings.Choices[0] {
		t.Fatal("counting change replaced overview settings")
	}
	settings.Horizon = "month_end"
	settings.SalaryIncomeId = nil
	a.do(http.MethodPut, "/v1/overview-settings", settings, 204, nil)
	check(a, "contributions")
	a.do(http.MethodPut, path, gen.HouseholdCounting{Mode: "share"}, 204, nil)
	check(a, "share")
}

func TestMemberContributionSchedule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	joint := a.manualAccount("Joint", "current", "100")
	a.share(joint.Id, h.Id, nil)
	input := incomeBody(joint.Id, "800", today()[:8]+"01")
	input.UserId = &a.me.Id
	a.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	for _, p := range []*person{a, b} {
		p.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	}
	var own, other, shared gen.RecurringReport
	a.get("/v1/recurring?layout=page", &own)
	b.get("/v1/recurring?layout=page", &other)
	b.get("/v1/recurring?view=household&layout=page", &shared)
	if len(own.Totals) != 1 || own.Totals[0].Fixed != "800.00" || own.Totals[0].Income != "0.00" || len(*own.Rows) != 1 || (*own.Rows)[0].Name != "Joint" {
		t.Fatal("missing contribution by destination")
	}
	if len(other.Totals) != 0 || len(shared.Totals) != 1 || shared.Totals[0].Income != "800.00" {
		t.Fatal("wrong member or household totals")
	}
	if s := a.summary("person"); len(s.Totals) != 1 || s.Totals[0].FixedPerMonth != "800.00" {
		t.Fatal("summary differs from contribution row")
	}
	a.manualAccount("Own", "cash", "1000")
	var overview gen.MoneyOverview
	a.get("/v1/overview", &overview)
	if len(overview.Currencies) != 1 || text(overview.Currencies[0].Remaining) != "200.00" {
		t.Fatal("receipt-only schedule was not deducted from personal cash")
	}
	a.addRule(a.category(h.Id, "contributions").Id, 10, map[string]any{"user_id": a.me.Id, "purpose": "Deposit"})
	a.enter(joint.Id, "300", "Home", "Deposit")
	a.get("/v1/overview", &overview)
	if len(overview.Currencies) != 1 || text(overview.Currencies[0].Remaining) != "500.00" {
		t.Fatal("expected only the outstanding contribution")
	}
	if summary := a.summary("person"); len(summary.Totals) != 1 || summary.Totals[0].Expected != "500.00" {
		t.Fatal("summary included settled amount")
	}
	a.book(joint.Id, today(), "-50", "Shared charge")
	signals, err := contract.New(f.pool, f.clock.Now).SignalsAt(t.Context(), a.me.Id, f.clock.Now())
	if len(signals.Charges) != 0 {
		t.Fatal("household charge reached personal alerts")
	}
	if err != nil || len(signals.Payments) != 1 || signals.Payments[0].Amount.Cmp(big.NewRat(500, 1)) != 0 {
		t.Fatal("alert and overview disagree", err)
	}
	outlook := func(scope contract.Scope, want int64) {
		t.Helper()
		now := f.clock.Now()
		until := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		got, err := contract.New(f.pool, f.clock.Now).Outlook(t.Context(), a.me.Id, scope, until.AddDate(0, -12, 0), until)
		if err != nil {
			t.Fatal(err)
		}
		items := got.Payments
		if scope == contract.Household {
			items = got.Receipts
		}
		if want == 0 && len(items) != 0 || want != 0 && (len(items) != 1 || items[0].Amount.Cmp(big.NewRat(want, 1)) != 0) {
			t.Fatalf("wrong open dues for %s", scope)
		}
		if len(got.Paid) == 0 {
			t.Fatal("settled receipt left in averages")
		}
	}
	outlook(contract.Person, 500)
	outlook(contract.Household, 500)
	a.enter(joint.Id, "500", "Home", "Deposit")
	outlook(contract.Person, 0)
	outlook(contract.Household, 0)
}

func TestRecurringHouseholdTransfers(t *testing.T) {
	t.Parallel()
	for _, amounts := range [][]string{{"800", "200"}, {"200", "800"}} {
		t.Run(strings.Join(amounts, "-"), func(t *testing.T) {
			t.Run("paired", func(t *testing.T) { testHouseholdTransfers(t, amounts, giroIBAN, "800") })
			t.Run("distinct", func(t *testing.T) { testHouseholdTransfers(t, amounts, giroIBAN, "200") })
			t.Run("second account", func(t *testing.T) { testHouseholdTransfers(t, amounts, "DE75512108001245126199", "800") })
		})
	}
}

func testHouseholdTransfers(t *testing.T, amounts []string, source, first string) {
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	own := a.newAccount("Own", "EUR", giroIBAN)
	joint := a.newAccount("Joint", "EUR", jointIBAN)
	a.share(joint.Id, h.Id, nil)
	var paid uuid.UUID
	for _, days := range []int{62, 31, 0} {
		x := a.book(own.Id, ago(days), "-800", "Home")
		paid = x.Id
		f.exec(t, "UPDATE transactions SET source='bank', counterparty_iban=$1 WHERE id=$2", jointIBAN, x.Id)
	}
	a.resort(a.me.PersonalSpaceId)
	if len(a.suggestions()) != 0 {
		t.Fatal("transfer suggested in share mode")
	}
	signals, err := contract.New(f.pool, f.clock.Now).SignalsAt(t.Context(), a.me.Id, f.clock.Now())
	if err != nil || len(signals.Charges) != 0 {
		t.Fatal("transfer reached charge alerts", err)
	}
	a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	offered := a.suggestions()
	if len(offered) != 1 || len(b.suggestions()) != 0 {
		t.Fatal("expected one private contribution suggestion")
	}
	a.confirm(offered[0])
	var r gen.RecurringReport
	a.get("/v1/recurring?layout=page", &r)
	if len(r.Totals) != 1 || r.Totals[0].Fixed != "800.00" || (*r.Rows)[0].Name != "Joint" {
		t.Fatal("expected a single contribution to Joint")
	}
	for _, amount := range amounts {
		input := incomeBody(joint.Id, amount, today()[:8]+"01")
		input.UserId = &a.me.Id
		a.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	}
	input := incomeBody(joint.Id, "500", today()[:8]+"01")
	input.UserId = &b.me.Id
	a.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	refund := incomeBody(own.Id, "50", today())
	refund.CounterpartyIban = jointIBAN
	refund.Name = "Household return"
	a.do(http.MethodPost, "/v1/recurring-incomes", refund, 204, nil)
	var preview gen.HouseholdCountingPreview
	a.get("/v1/household-counting", &preview)
	if len(preview.Contributions) != 1 || text(preview.Contributions[0].HouseholdFixed) != "1000.00" || preview.Share[0].Monthly.Income != "0.00" {
		t.Fatal("wrong preview")
	}
	a.get("/v1/recurring?layout=page", &r)
	if len(*r.Rows) != 2 || r.Totals[0].Fixed != "1000.00" {
		t.Fatal("unmatched due was lost")
	}
	a.get("/v1/recurring?view=household&layout=page", &r)
	if r.Totals[0].Income != "1500.00" {
		t.Fatal("missing household income")
	}
	csv := a.send(http.MethodGet, "/v1/exports/recurring", nil)
	if csv.Code != 200 || !strings.Contains(csv.Body.String(), "800.00") || !strings.Contains(csv.Body.String(), "200.00") || strings.Contains(csv.Body.String(), refund.Name) {
		t.Fatal("wrong personal export")
	}
	a.addRule(a.category(h.Id, "contributions").Id, 10, map[string]any{"user_id": a.me.Id, "purpose": "Deposit"})
	type step struct {
		credit string
		want   int64
	}
	cases := []step{{"800", 200}, {"100", 100}, {"100", 0}}
	if source != giroIBAN {
		a.newAccount("Second", "EUR", source)
	}
	if source != giroIBAN || first != "800" {
		cases = []step{{first, 0}}
	}
	for _, tc := range cases {
		receipt := a.enter(joint.Id, tc.credit, "Home", "Deposit")
		f.exec(t, "UPDATE transactions SET source='bank', counterparty_iban=$1 WHERE id=$2", source, receipt.Id)
		a.resort(h.Id)
		now := f.clock.Now()
		until := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		got, err := contract.New(f.pool, f.clock.Now).Outlook(t.Context(), a.me.Id, contract.Person, until.AddDate(0, -12, 0), until)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(got.Paid, receipt.Id) || !slices.Contains(got.Paid, paid) {
			t.Error("settled booking left in the average")
		}
		if tc.want == 0 && len(got.Payments) != 0 || tc.want != 0 && (len(got.Payments) != 1 || got.Payments[0].Amount.Cmp(big.NewRat(tc.want, 1)) != 0) || len(got.Receipts) != 0 {
			t.Fatalf("expected only %d outstanding after %s", tc.want, tc.credit)
		}
	}
	a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "share"}, 204, nil)
	a.get("/v1/recurring?layout=page", &r)
	if len(r.Totals) != 0 || len(a.contracts("")) != 1 {
		t.Fatal("mode switch must hide but retain the contribution")
	}
}

func TestSharedReceiptSettlesPrivateSchedule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	own := a.newAccount("Own", "EUR", giroIBAN)
	joint := a.newAccount("Joint", "EUR", jointIBAN)
	a.share(joint.Id, h.Id, nil)
	a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	body := contractBody(own.Id, "Home", "800", "monthly", today())
	body["counterparty_iban"] = jointIBAN
	a.do(http.MethodPost, "/v1/contracts", body, 201, nil)
	input := incomeBody(joint.Id, "800", today())
	input.UserId = &a.me.Id
	a.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	a.addRule(a.category(h.Id, "contributions").Id, 10, map[string]any{"user_id": a.me.Id, "purpose": "Deposit"})
	now := f.clock.Now()
	service := contract.New(f.pool, f.clock.Now)
	before, err := service.Outlook(t.Context(), a.me.Id, contract.Person, now.AddDate(0, 0, -1), now)
	if err != nil || len(before.Payments) != 1 {
		t.Fatal("expected one open payment", err)
	}
	receipt := a.enter(joint.Id, "800", "Home", "Deposit")
	after, err := service.Outlook(t.Context(), a.me.Id, contract.Person, now.AddDate(0, 0, -1), now)
	if err != nil || len(after.Payments) != 0 || !slices.Contains(after.Paid, receipt.Id) {
		t.Fatal("receipt did not settle the private schedule", err)
	}
	f.exec(t, "UPDATE transactions SET source='bank', counterparty_iban=$1 WHERE id=$2", giroIBAN, receipt.Id)
	for _, enabled := range []bool{false, true} {
		f.exec(t, "UPDATE accounts SET enabled=$1 WHERE id=$2", enabled, own.Id)
		personal, err := service.Outlook(t.Context(), a.me.Id, contract.Person, now.AddDate(0, 0, -1), now)
		if err != nil || slices.Contains(personal.Paid, receipt.Id) != enabled {
			t.Fatal("wrong private settlement", err)
		}
		shared, err := service.Outlook(t.Context(), b.me.Id, contract.Household, now.AddDate(0, 0, -1), now)
		if err != nil || !slices.Contains(shared.Paid, receipt.Id) {
			t.Fatal("missing shared settlement", err)
		}
	}
}

func TestPaidUpContractPage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.signIn(t, ada)
	own := a.newAccount("Own", "EUR", giroIBAN)
	body := contractBody(own.Id, "Phone", "20", "monthly", today())
	body["counterparty_name"], body["ends_on"] = "Phone", today()
	a.do(http.MethodPost, "/v1/contracts", body, 201, nil)
	a.book(own.Id, today(), "-20", "Phone")
	c := a.contracts("")[0]
	var page gen.RecurringReport
	a.get("/v1/recurring?layout=page", &page)
	if c.Ended || page.PaidUpContractIds == nil || !slices.Equal(*page.PaidUpContractIds, []uuid.UUID{c.Id}) || len(*page.Rows) != 0 || len(page.Totals) != 0 {
		t.Fatal("expected a paid-up contract without a recurring cost")
	}
}

type receiptTrace struct {
	matches, batches int
}

func (r *receiptTrace) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "FROM contribution_matches m") && strings.Contains(data.SQL, "WITH schedules AS") {
		r.matches++
	}
	if data.SQL == "FETCH FORWARD 10000 FROM contribution_receipts" {
		r.batches++
	}
	return ctx
}

func (*receiptTrace) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestContributionHistory(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, time.Now())
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	joint := a.manualAccount("Joint", "current", "100")
	a.share(joint.Id, h.Id, nil)
	now := f.clock.Now()
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	previous := month.AddDate(0, -1, 0)
	// Keep the bulk receipts in the current month and off today's verified share attribution path.
	bulkDay := month
	if now.Day() == 1 {
		bulkDay = month.AddDate(0, 0, 9)
	}
	input := incomeBody(joint.Id, "800", previous.Format(time.DateOnly))
	input.UserId = &a.me.Id
	a.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	cat := a.category(h.Id, "contributions").Id
	a.addRule(cat, 10, map[string]any{"user_id": a.me.Id, "purpose": "Deposit"})
	deposit := entry(joint.Id, "300", "Deposit")
	deposit["booking_date"], deposit["counterparty_name"] = now.Format(time.DateOnly), "Home"
	a.do(http.MethodPost, "/v1/transactions", deposit, http.StatusCreated, nil)
	// Exercise monthly aggregation and several pages of forecast evidence, including unmatched credits.
	f.exec(t, `INSERT INTO transactions (id, space_id, account_id, source, source_key,
        booking_date, amount, currency, raw_payload, key_id, category_id, category_source, purpose)
        SELECT uuidv7(), space_id, id, 'bank', uuidv7()::text, batch.day, batch.amount, 'EUR', '', '', $2, 'manual', batch.purpose
        FROM accounts CROSS JOIN (VALUES ('2010-01-02'::date, 1, 1, 'Deposit'),
            ($3::date, 0.01, 60000, 'Deposit'), ($3::date, 100, 2, 'Deposit'), ($4::date, 1, 2001, 'Other'), ($4::date, 0.01, 40000, 'Deposit'))
            AS batch(day, amount, entries, purpose)
        CROSS JOIN LATERAL generate_series(1, batch.entries) WHERE id=$1`, joint.Id, cat, previous, bulkDay)
	for _, scope := range []string{"person", "household"} {
		var report gen.RecurringReport
		a.get("/v1/recurring?view="+scope, &report)
		if len(report.Groups) != 1 || len(report.Groups[0].Items) != 1 {
			t.Fatal("missing contribution schedule", scope)
		}
		equalAmounts(t, text(report.Groups[0].Items[0].Outstanding), "100")
	}
	trace := &receiptTrace{}
	config := f.pool.Config()
	config.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	outlook, err := contract.New(pool, f.clock.Now).Outlook(t.Context(), a.me.Id, contract.Household, month, month.AddDate(0, 1, -1))
	if err != nil {
		t.Fatal(err)
	}
	if trace.matches != 1 || trace.batches < 5 {
		t.Fatalf("forecast ran %d matches and %d fetches, want one match and at least five fetches", trace.matches, trace.batches)
	}
	seen := make(map[uuid.UUID]bool, len(outlook.Paid))
	for _, id := range outlook.Paid {
		if id == uuid.Nil || seen[id] {
			t.Fatal("missing or repeated forecast receipt")
		}
		seen[id] = true
	}
	if len(outlook.Paid) != 40001 {
		t.Fatalf("expected only current receipts, got %d", len(outlook.Paid))
	}
}

func TestOverviewEuroAndIncompleteAlert(t *testing.T) {
	t.Parallel()
	f := newFixtureAt(t, time.Date(2026, time.June, 10, 12, 0, 0, 0, time.UTC))
	p := f.signIn(t, ada)
	p.manualAccount("Cash", "cash", "100")
	var usd gen.Account
	p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": "Card", "kind": "cash", "currency": "USD", "balance": "125", "date": "2026-06-10"}, http.StatusCreated, &usd)
	p.book(usd.Id, "2026-06-02", "-12.50", "Shop")
	alerts := alert.New(f.pool, contract.New(f.pool, f.clock.Now), f.clock.Now)
	check := func(want string, count int) {
		t.Helper()
		var report gen.MoneyOverview
		p.get("/v1/overview?reporting=EUR", &report)
		if len(report.Currencies) != 1 || report.Currencies[0].Currency != "EUR" {
			t.Fatal("expected a single EUR breakdown")
		}
		remaining := report.Currencies[0].Remaining
		if want == "" && remaining != nil || want != "" && (remaining == nil || *remaining != want) {
			t.Fatal("incorrect remainder")
		}
		due, err := alerts.Due(t.Context(), p.me.Id, alert.Wanted{LeftoverBelow: big.NewRat(201, 1)})
		if err != nil || len(due) != count {
			t.Fatal("unexpected alerts", err)
		}
	}
	check("", 0)
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2020-01-01',1.25)")
	check("200.00", 1)
	p.warns(alerts, "-10.00")
}

func TestOverviewEuroMonthlyShares(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.newAccount("Cash", "EUR", giroIBAN)
	dollars := p.newAccount("Dollars", "USD", "")
	category := p.category(p.me.PersonalSpaceId, "living.groceries").Id
	p.book(cash.Id, "2025-06-01", "100", "Income")
	p.book(dollars.Id, "2025-06-02", "-45", "Shop", category)
	p.book(dollars.Id, "2025-06-03", "5", "Shop", category)
	check := func(excluded int, spent, remaining string) {
		t.Helper()
		var report gen.MoneyOverview
		p.get("/v1/overview?month=2025-06&reporting=EUR", &report)
		if report.ExcludedBookings == nil || *report.ExcludedBookings != excluded || report.Monthly == nil || len(*report.Monthly) != 1 {
			t.Fatal("incorrect month coverage")
		}
		m := (*report.Monthly)[0]
		if m.Currency != "EUR" || fixed(t, m.Spending) != spent || fixed(t, m.Remainder) != remaining {
			t.Fatal("incorrect combined month")
		}
	}
	check(2, "0.00", "100.00")
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2025-06-01',1.25)")
	check(0, "32.00", "68.00")
}

func TestEuroHouseholdPreview(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, owner, member)
	box := owner.manualAccount("Box", "cash", "100")
	input := incomeBody(box.Id, "12.99", ago(-5))
	owner.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	owner.do(http.MethodPut, "/v1/accounts/"+box.Id.String()+"/assignment", assign(&h.Id), 200, nil)
	var preview gen.HouseholdCountingPreview
	var foreign gen.Account
	member.do(http.MethodPost, "/v1/accounts", map[string]any{"name": "Card", "kind": "cash", "currency": "USD", "balance": "125", "date": today()}, 201, &foreign)
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2020-01-01',1.25)")
	member.get("/v1/household-counting?reporting=EUR", &preview)
	if len(preview.Share) != 1 || len(preview.Contributions) != 1 || text(preview.Share[0].NetWorth) != "150.00" || text(preview.Contributions[0].NetWorth) != "100.00" || preview.Share[0].Monthly.Income != "6.50" {
		t.Fatal("incorrect combined household preview")
	}
}

func TestRecurringEuroCents(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	h := makeHousehold(t, p, f.signIn(t, grace))
	f.clock.Advance(time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC).Sub(f.clock.Now()))
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", map[string]any{"name": "Dollar", "kind": "current", "currency": "USD", "balance": "250", "date": "2026-06-15"}, 201, &a)
	for _, m := range []string{"01", "02", "03", "04", "05"} {
		p.book(a.Id, "2026-"+m+"-01", "1", "Deposit")
	}
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2020-01-01',1.25)")
	for _, name := range []string{"Rent", "Power"} {
		body := contractBody(a.Id, name, "10.03", "monthly", "2026-06-20")
		body["currency"] = "USD"
		p.do(http.MethodPost, "/v1/contracts", body, 201, nil)
	}
	check := func(item, total string) {
		t.Helper()
		var report gen.RecurringReport
		p.get("/v1/recurring?reporting=EUR", &report)
		download := p.send(http.MethodGet, "/v1/exports/recurring?reporting=EUR", nil)
		if download.Code != 200 || strings.Count(download.Body.String(), ","+item+","+item+",false") != 2 {
			t.Fatal("recurring CSV differs from monthly rows")
		}
		var summary gen.ContractSummary
		p.get("/v1/contract-summary?scope=person&reporting=EUR", &summary)
		if len(report.Groups) != 1 || len(report.Groups[0].Items) != 2 || text(report.Groups[0].Items[0].MonthlyEur) != item || report.Totals[0].Fixed != total || len(summary.Totals) != 1 || summary.Totals[0].FixedPerMonth != total || summary.Totals[0].Expected != total {
			t.Fatal("recurring cents disagree")
		}
	}
	check("8.02", "16.04")
	if p.summary("person").Totals[0].FixedPerMonth != "20.06" {
		t.Fatal("native total changed")
	}
	p.share(a.Id, h.Id, nil)
	check("4.01", "8.02")
	var preview gen.HouseholdCountingPreview
	p.get("/v1/household-counting?reporting=EUR", &preview)
	if len(preview.Share) != 1 || preview.Share[0].Monthly.Fixed != "8.02" {
		t.Fatal("household preview uses rounded native shares")
	}

	if p.summary("person").Totals[0].Expected != "10.04" {
		t.Fatal("native payments changed")
	}
	var overview gen.MoneyOverview
	p.get("/v1/overview?reporting=EUR", &overview)
	if len(overview.Currencies) != 1 || text(overview.Currencies[0].Remaining) != "91.98" || len(overview.Upcoming) != 2 || text(overview.Upcoming[0].Amount) != "-4.01" || text(overview.Upcoming[1].Amount) != "-4.01" || text(overview.Upcoming[0].OriginalAmount) != "-5.02" {
		t.Error("expected EUR 91.98 remaining and two upcoming payments of EUR 4.01")
	}
	var forecast gen.Forecast
	p.get("/v1/forecast?view=person&reporting=EUR", &forecast)
	if len(forecast.Currencies) != 1 || forecast.Currencies[0].Usual == nil || forecast.Currencies[0].Usual.Contracts != "8.02" {
		t.Error("expected EUR 8.02 per month in the forecast")
	}
	alerts := alert.New(f.pool, contract.New(f.pool, f.clock.Now), f.clock.Now)
	p.warns(alerts, "-8.02")
}

func TestRecurringSubcent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, p, other)
	a := p.newAccount("Pound", "GBP", "")
	body := contractBody(a.Id, "Power", "0.01", "monthly", today())
	body["currency"] = "GBP"
	p.do(http.MethodPost, "/v1/contracts", body, 201, nil)
	p.share(a.Id, h.Id, map[uuid.UUID]string{p.me.Id: "40", other.me.Id: "60"})
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('GBP','2020-01-01',0.80)")
	var summary gen.ContractSummary
	p.get("/v1/contract-summary?scope=person&reporting=EUR", &summary)
	if len(summary.Totals) != 1 || summary.Totals[0].Expected != "0.01" || summary.Totals[0].FixedPerMonth != "0.01" {
		t.Error("subcent share missing from summary")
	}
	var report gen.RecurringReport
	p.get("/v1/recurring?reporting=EUR", &report)
	if len(report.Totals) != 1 || report.Totals[0].Fixed != "0.01" {
		t.Error("subcent share missing from list")
	}
	var overview gen.MoneyOverview
	p.get("/v1/overview?reporting=EUR", &overview)
	if len(overview.Upcoming) != 1 || text(overview.Upcoming[0].Amount) != "-0.01" {
		t.Error("subcent share missing from upcoming payments")
	}
	if len(p.summary("person").Expected) != 0 {
		t.Error("native schedule changed")
	}
}

func TestRecurringPageSeparatesHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	joint := a.manualAccount("Joint", "current", "100")
	a.share(joint.Id, h.Id, map[uuid.UUID]string{a.me.Id: "50", b.me.Id: "50"})
	a.do(http.MethodPost, "/v1/contracts", contractBody(joint.Id, "Shared bill", "20", "monthly", today()), 201, nil)
	for _, mode := range []gen.HouseholdCountingMode{"share", "contributions"} {
		a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: mode}, 204, nil)
		for _, view := range []string{"person", "household"} {
			for _, reporting := range []string{"", "&reporting=EUR"} {
				query := "?layout=page&view=" + view + reporting
				var result gen.RecurringReport
				a.get("/v1/recurring"+query, &result)
				csv := a.send(http.MethodGet, "/v1/exports/recurring"+query, nil)
				want := view == "household"
				if !want && mode == "share" && (result.Confirmed == nil || len(*result.Confirmed) != 1 || (*result.Confirmed)[0].Fixed != "10.00") {
					t.Fatal("personal figures lost the shared cost")
				}
				if (len(*result.Rows) > 0) != want || csv.Code != 200 || strings.Contains(csv.Body.String(), "Shared bill") != want {
					t.Fatalf("unexpected %s rows in %s mode", view, mode)
				}
			}
		}
	}
}
