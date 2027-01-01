// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/overview"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

func (a *api) GetOverview(ctx context.Context, r gen.GetOverviewRequestObject) (gen.GetOverviewResponseObject, error) {
	id := userFrom(ctx).ID
	leave, err := a.compute(ctx, id)
	if err != nil {
		return nil, err
	}
	defer leave()
	now := a.Now().UTC()
	month, view := now.Format("2006-01"), "person"
	if r.Params.Month != nil {
		month = *r.Params.Month
	}
	if r.Params.View != nil {
		view = string(*r.Params.View)
	}
	reportEUR := r.Params.Reporting != nil
	if reportEUR && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	today := now.Truncate(24 * time.Hour)
	outlook, err := a.Contracts.Outlook(ctx, id, contract.Scope(view), today, today.AddDate(1, 0, 0))
	if err != nil {
		return nil, err
	}
	y, m, _ := now.Date()
	until := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	signals, err := a.Contracts.SignalsAt(ctx, id, now)
	if err != nil {
		return nil, err
	}
	totals, err := overview.Calculate(goal.IndexAccounts(signals.Accounts), overview.Status(signals), signals)
	if err != nil {
		return nil, err
	}
	settings := toPreferences(signals.Preferences)
	out := gen.GetOverview200JSONResponse{
		Settings: settings, Fallback: signals.Fallback, Defaults: []gen.AccountChoice{},
		Upcoming: []gen.OverviewLine{}, Cutoff: signals.Cutoff.Format(time.DateOnly),
		Currencies: []gen.OverviewCurrency{},
	}
	if reportEUR {
		out.ExcludedBookings = new(int)
	}
	next := []gen.OverviewLine{}
	for _, p := range overview.Next(outlook, today, r.Params.AccountId) {
		next = append(next, overviewLine(p))
	}
	for _, p := range signals.Upcoming(until) {
		out.Upcoming = append(out.Upcoming, overviewLine(p))
	}
	var booked []statistics.Currency
	var recent []statistics.Item
	err = db.InUserReport(ctx, a.Pool, id, func(q *sqlcgen.Queries) error {
		var err error
		booked, recent, err = statistics.Month(ctx, q, id, view, month, r.Params.AccountId, reportEUR)
		if err != nil || !reportEUR {
			return err
		}
		totals, err = overview.Euro(ctx, q, today, totals)
		if err != nil {
			return err
		}
		return valueOverviewLines(ctx, q, today, next, out.Upcoming)
	})
	if err != nil {
		return nil, err
	}
	monthly := []gen.OverviewMonth{}
	for _, currency := range booked {
		for _, m := range currency.Months {
			if m.Month != month {
				continue
			}
			if reportEUR {
				*out.ExcludedBookings += int(m.Excluded)
				if m.Excluded > 0 && m.Valued == 0 {
					continue
				}
			}
			entry := gen.OverviewMonth{Currency: m.Currency, Income: m.Income, Spending: m.Spending, Saved: m.Saved, Remainder: m.AfterSaving, Categories: []gen.StatisticsSubcategory{}}
			for _, cat := range currency.Categories {
				entry.Categories = append(entry.Categories, toCategorySums(cat.ListCategorySumsRow))
			}
			monthly = append(monthly, entry)
		}
	}
	latest := []gen.StatisticsTransaction{}
	for _, item := range recent {
		latest = append(latest, gen.StatisticsTransaction{Transaction: toTransaction(item.Transaction), CountedAmount: item.Counted, CountedEur: optional(item.CountedEUR)})
	}
	out.Monthly, out.Recent, out.Next = &monthly, &latest, &next
	seen := map[uuid.UUID]bool{}
	status := overview.Status(signals)
	for _, account := range signals.Accounts {
		if seen[account.ID] {
			continue
		}
		seen[account.ID] = true
		out.Defaults = append(out.Defaults, gen.AccountChoice{
			AccountId: account.ID, Included: overview.Default(account, status[goal.AccountKey{
				ID:       account.ID,
				Currency: account.Currency,
			}]),
		})
	}
	for _, c := range totals {
		x := gen.OverviewCurrency{Currency: c.Code}
		if c.Remaining != nil {
			x.Remaining = optional(c.Remaining.FloatString(2))
		}
		for _, l := range c.Lines {
			x.Lines = append(x.Lines, gen.OverviewLine{
				OriginalAmount: optional(l.OriginalAmount), OriginalCurrency: optional(l.OriginalCurrency), MissingRate: missingRate(l.MissingRate), Currency: c.Code, AccountId: l.AccountID, Name: l.Name, Kind: gen.OverviewLineKind(l.Kind),
				Amount: optional(l.Amount), Due: contractDay(l.Due), Late: &l.Late,
			})
		}
		out.Currencies = append(out.Currencies, x)
	}
	return out, nil
}

func overviewLine(p contract.Payment) gen.OverviewLine {
	kind := gen.OverviewLineKind("income")
	switch {
	case p.Estimate:
		kind = "estimate"
	case p.Saving:
		kind = "saving"
	case p.Amount.Sign() < 0:
		kind = "payment"
	}
	return gen.OverviewLine{
		TargetId: &p.Target, Currency: p.Currency, AccountId: p.AccountID, Name: p.Name, Kind: kind,
		Amount: optional(p.Amount.FloatString(2)), Due: contractDay(p.Due), Late: &p.Late,
	}
}

func missingRate(missing bool) *bool {
	if missing {
		return &missing
	}
	return nil
}

func valueOverviewLines(ctx context.Context, q *sqlcgen.Queries, today time.Time, groups ...[]gen.OverviewLine) error {
	var batch euro.Batch
	for _, lines := range groups {
		for i := range lines {
			line := &lines[i]
			if line.Currency == "EUR" || line.Amount == nil {
				continue
			}
			day := today
			if line.Due != nil {
				due, err := time.Parse(time.DateOnly, *line.Due)
				if err != nil {
					return err
				}
				if due.Before(day) {
					day = due
				}
			}
			batch.Add(*line.Amount, line.Currency, day, func(v string) {
				if v == "" {
					line.MissingRate = missingRate(true)
					return
				}
				line.OriginalAmount, line.OriginalCurrency = line.Amount, optional(line.Currency)
				line.Amount, line.Currency = optional(v), "EUR"
			})
		}
	}
	return batch.Value(ctx, q)
}
