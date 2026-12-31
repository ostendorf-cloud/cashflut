// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/forecast"
)

func toForecastCurrency(c forecast.Currency) gen.ForecastCurrency {
	out := gen.ForecastCurrency{
		Currency: c.Currency, Balance: optional(c.Balance), AccountsMissing: c.AccountsMissing, FullMonths: c.FullMonths,
		Months: []gen.ForecastMonth{}, AfterTax: c.AfterTax, EstimatedTax: c.EstimatedTax, Interest: optional(c.Interest), LeftPerMonth: optional(c.LeftPerMonth),
		GoalsPerMonth: optional(c.GoalsPerMonth), GoalsState: (*gen.GoalsState)(optional(c.GoalsState)),
	}
	if c.SuggestIncome {
		out.SuggestIncome = &c.SuggestIncome
	}
	out.ReceiptsPerMonth = optional(c.ReceiptsPerMonth)
	var schedule []gen.ForecastPayment
	for _, p := range c.Payments {
		schedule = append(schedule, gen.ForecastPayment{Infrequent: &p.Infrequent, Name: p.Name, DueOn: p.Due.Format(time.DateOnly), Amount: p.Amount.FloatString(2)})
	}
	for _, p := range c.Receipts {
		schedule = append(schedule, gen.ForecastPayment{Infrequent: &p.Infrequent, Name: p.Name, DueOn: p.Due.Format(time.DateOnly), Amount: p.Amount.FloatString(2), Income: true})
	}
	if len(schedule) > 0 {
		out.Schedule = &schedule
	}
	if u := c.Usual; u != nil {
		out.Usual = &gen.ForecastUsual{
			Costs: &u.Costs, Income: u.Income, Spending: u.Spending, Saved: u.Saved, Moved: u.Moved, Contracts: u.Contracts,
		}
	}
	for _, m := range c.Months {
		out.Months = append(out.Months, gen.ForecastMonth{
			Receipts: optional(m.Receipts), Month: m.Month, Amount: m.Amount, Low: m.Low, High: m.High, Contracts: m.Contracts,
			AfterTax: c.AfterTax, EstimatedTax: m.EstimatedTax, Interest: m.Interest, Deposits: m.Deposits,
		})
	}
	return out
}

// GetForecast loads the same payments as the contracts, so it takes the same turn.
func (a *api) GetForecast(ctx context.Context, r gen.GetForecastRequestObject) (gen.GetForecastResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	f, err := a.Forecasts.Report(ctx, userFrom(ctx).ID, string(r.Params.View), r.Params.Reporting != nil)
	if err != nil {
		return nil, err
	}
	out := gen.GetForecast200JSONResponse{
		View: gen.StatisticsView(f.View), Today: f.Today.Format(time.DateOnly), Currencies: []gen.ForecastCurrency{},
	}
	if r.Params.Reporting != nil {
		count := int(f.Excluded)
		out.ExcludedBookings = &count
		out.MissingInputs = &f.MissingInputs
	}
	for _, c := range f.Currencies {
		out.Currencies = append(out.Currencies, toForecastCurrency(c))
	}
	return out, nil
}
