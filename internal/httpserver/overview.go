// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"slices"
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
)

func (a *api) GetOverview(ctx context.Context, r gen.GetOverviewRequestObject) (gen.GetOverviewResponseObject, error) {
	id := userFrom(ctx).ID
	leave, err := a.compute(ctx, id)
	if err != nil {
		return nil, err
	}
	defer leave()
	now := a.Now().UTC()
	view := "person"
	if r.Params.View != nil {
		view = string(*r.Params.View)
	}
	reportEUR := r.Params.Reporting != nil
	if reportEUR && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	own := r.Params.Period != nil
	if own && !r.Params.Period.Valid() {
		return nil, fault.Invalid
	}
	today := now.Truncate(24 * time.Hour)
	report, err := overview.Load(ctx, a.Pool, a.Contracts, id, now, overview.Query{
		View: view, Month: r.Params.Month, Account: r.Params.AccountId, ReportEUR: reportEUR, Own: own, Choices: own,
	})
	if err != nil {
		return nil, err
	}
	y, m, _ := now.Date()
	until := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	signals, err := a.Contracts.SignalsAt(ctx, id, now)
	if err != nil {
		return nil, err
	}
	if reportEUR {
		signals = signals.EuroPayments()
	}
	totals, err := overview.Calculate(goal.IndexAccounts(signals.Accounts), overview.Status(signals), signals)
	if err != nil {
		return nil, err
	}
	settings := toPreferences(signals.Preferences)
	if !own {
		settings.IncludeOpen = nil
	}
	out := gen.GetOverview200JSONResponse{
		Settings: settings, Fallback: signals.Fallback, Defaults: []gen.AccountChoice{},
		Upcoming: []gen.OverviewLine{}, Cutoff: signals.Cutoff.Format(time.DateOnly),
		Currencies: []gen.OverviewCurrency{},
	}
	if reportEUR {
		out.ExcludedBookings = new(int)
	}
	var batch euro.Batch
	lines := func(payments []contract.Payment) []gen.OverviewLine {
		out := make([]gen.OverviewLine, len(payments))
		for i, p := range payments {
			out[i] = overviewLine(p)
			if own {
				out[i].CategoryId = p.CategoryID
			}
			if reportEUR && p.Currency != "EUR" {
				valueOverviewLine(&batch, &out[i], p, today)
			}
		}
		return out
	}
	next := lines(overview.Next(report.Outlook, today, r.Params.AccountId))
	out.Upcoming = lines(signals.Upcoming(until))
	if reportEUR {
		err = db.InUserReport(ctx, a.Pool, id, func(q *sqlcgen.Queries) error {
			if totals, err = overview.Euro(ctx, q, today, totals); err != nil {
				return err
			}
			return batch.Value(ctx, q)
		})
		if err != nil {
			return nil, err
		}
	}
	monthly := []gen.OverviewMonth{}
	for _, currency := range report.Booked {
		for _, m := range currency.Months {
			if m.Month != report.Chosen.Month {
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
	if own {
		monthly = left((*gen.MoneyOverview)(&out), report, monthly)
	}
	latest := []gen.StatisticsTransaction{}
	for _, item := range report.Recent {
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

// left adds the period to the answer and returns the months with what is left. A currency that has
// only open payments gets a month too.
func left(out *gen.MoneyOverview, report overview.Report, months []gen.OverviewMonth) []gen.OverviewMonth {
	out.Period = toPeriod(report.Select)
	open := make([]gen.OverviewLine, len(report.Open))
	for i, p := range report.Open {
		open[i] = overviewLine(p.Payment)
		open[i].CategoryId = p.CategoryID
		switch {
		case p.Value == nil:
			open[i].MissingRate = missingRate(true)
		case p.Code != p.Currency:
			open[i].OriginalAmount, open[i].OriginalCurrency = open[i].Amount, &p.Currency
			open[i].Amount, open[i].Currency = optional(p.Value.FloatString(2)), p.Code
		}
	}
	out.Open = &open
	running := contract.Calendar(report.Periods.Today).Running()
	out.PeriodChoices = &gen.PeriodChoices{From: running.From.Format(time.DateOnly), To: running.To.Format(time.DateOnly), Salaries: []gen.SalaryChoice{}}
	for _, s := range report.Salaries {
		x := gen.SalaryChoice{Id: s.ID, Name: s.Name, Currency: s.Currency, Amount: optional(s.Amount), ReceivedOn: contractDay(s.ReceivedOn)}
		if s.Running != nil {
			x.From, x.To = contractDay(s.Running.From), contractDay(s.Running.To)
		}
		out.PeriodChoices.Salaries = append(out.PeriodChoices.Salaries, x)
	}
	entries := make([]gen.OverviewMonth, 0, len(report.Left))
	for _, l := range report.Left {
		i := slices.IndexFunc(months, func(m gen.OverviewMonth) bool { return m.Currency == l.Currency })
		entry := gen.OverviewMonth{Currency: l.Currency, Income: "0", Spending: "0", Saved: "0", Remainder: "0", Categories: []gen.StatisticsSubcategory{}}
		if i >= 0 {
			entry = months[i]
		}
		entry.SavingTotal = optional(l.SavingTotal().FloatString(2))
		if report.CountsOpen {
			entry.IncomeOpen, entry.IncomeOpenCount = optional(l.IncomeOpen.FloatString(2)), &l.IncomeOpenCount
			entry.CostsOpen, entry.CostsOpenCount = optional(l.CostsOpen.FloatString(2)), &l.CostsOpenCount
			entry.SavingOpen = optional(l.SavingOpen.FloatString(2))
		}
		if l.Remaining == nil {
			entry.MissingRate = missingRate(true)
		} else {
			entry.Left = optional(l.Remaining.FloatString(2))
		}
		if day := l.PerDay(report.Periods.DaysLeft(report.Chosen)); day != nil {
			entry.PerDay = optional(day.FloatString(2))
		}
		entries = append(entries, entry)
	}
	return entries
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

func valueOverviewLine(batch *euro.Batch, line *gen.OverviewLine, p contract.Payment, today time.Time) {
	day := today
	if !p.Due.IsZero() && p.Due.Before(day) {
		day = p.Due
	}
	batch.Add(p.Amount.FloatString(18), p.Currency, day, func(v string) {
		if v == "" {
			line.MissingRate = missingRate(true)
			return
		}
		line.OriginalAmount, line.OriginalCurrency = line.Amount, optional(line.Currency)
		line.Amount, line.Currency = optional(v), "EUR"
	})
}
