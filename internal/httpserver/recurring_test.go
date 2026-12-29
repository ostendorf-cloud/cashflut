// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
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
	item := r.Groups[0].Items[0]
	p.do(http.MethodPost, "/v1/income-suggestions/"+item.Id.String()+"/dismiss", nil, 204, nil)
	r = report()
	if len(r.Groups) != 0 || len(r.Dismissed) != 1 {
		t.Fatal("dismissal failed")
	}
	p.do(http.MethodDelete, "/v1/income-rejections/"+r.Dismissed[0].Id.String(), nil, 204, nil)
	input := incomeBody(cash.Id, "300", item.NextDueOn)
	input.SuggestionId = &item.Id
	input.CounterpartyName = item.CounterpartyName
	p.do(http.MethodPost, "/v1/recurring-incomes", input, 204, nil)
	r = report()
	if len(r.Groups) != 1 || len(r.Groups[0].Items) != 1 || r.Groups[0].Items[0].Estimate {
		t.Fatal("confirmation must replace the estimate")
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
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "1000")
	p.do(http.MethodPost, "/v1/recurring-incomes", incomeBody(cash.Id, "2000", today()), 204, nil)
	for name, amount := range map[string]string{"Rent": "600", "=Unsafe": "120", "Savings": "100"} {
		b := contractBody(cash.Id, name, amount, "monthly", today())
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
	if csv.Code != 200 || !strings.Contains(csv.Body.String(), "'=Unsafe,120.00,"+time.Now().UTC().Format(time.DateOnly)+",20.00") {
		t.Fatal("CSV differs from the screen")
	}
	p.do(http.MethodPut, "/v1/overview-settings", gen.OverviewSettings{Horizon: "month_end", Choices: []gen.AccountChoice{{AccountId: cash.Id, Included: false}}}, 204, nil)
	var o gen.MoneyOverview
	p.get("/v1/overview", &o)
	if len(o.Currencies) != 0 {
		t.Fatal("excluded account still counted")
	}
}
