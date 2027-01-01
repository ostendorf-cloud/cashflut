// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"math/big"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

func toCategorySums(r sqlcgen.ListCategorySumsRow) gen.StatisticsSubcategory {
	ids := r.CategoryIds
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return gen.StatisticsSubcategory{
		CategoryIds: ids, Spent: r.Spent, PreviousMonth: optional(r.PreviousMonth),
		SameMonthLastYear: optional(r.SameMonthLastYear), Average: optional(r.Average),
	}
}

func toCurrency(c statistics.Currency) gen.StatisticsCurrency {
	out := gen.StatisticsCurrency{
		Currency: c.Currency, AverageMonths: c.AverageMonths, Months: []gen.StatisticsMonth{},
		Categories: []gen.StatisticsCategory{}, Counterparties: []gen.StatisticsCounterparty{}, Balances: []gen.StatisticsBalance{},
	}
	for _, m := range c.Months {
		out.Months = append(out.Months, gen.StatisticsMonth{
			Month: m.Month, Income: m.Income, Spending: m.Spending, Remaining: m.Remaining, Saved: m.Saved,
			SavingsRate: optional(m.SavingsRate),
		})
	}
	for _, x := range c.Categories {
		sums := toCategorySums(x.ListCategorySumsRow)
		category := gen.StatisticsCategory{
			CategoryIds: sums.CategoryIds, Spent: sums.Spent, PreviousMonth: sums.PreviousMonth,
			SameMonthLastYear: sums.SameMonthLastYear, Average: sums.Average, Subcategories: []gen.StatisticsSubcategory{},
		}
		for _, s := range x.Subcategories {
			category.Subcategories = append(category.Subcategories, toCategorySums(s))
		}
		out.Categories = append(out.Categories, category)
	}
	recipients := []gen.StatisticsRecipient{}
	for _, x := range c.Recipients {
		group := gen.StatisticsRecipient{Count: count(x.Payments), TransactionId: x.TransactionID, Name: x.Name, Side: gen.StatisticsRecipientSide(x.Side), Total: x.Total}
		if x.CategoryID != uuid.Nil {
			group.CategoryId = &x.CategoryID
		}
		recipients = append(recipients, group)
	}
	out.Recipients = &recipients
	for _, x := range c.Counterparties {
		out.Counterparties = append(out.Counterparties, gen.StatisticsCounterparty{Name: x.Name, Spent: x.Spent})
	}
	for _, b := range c.Balances {
		out.Balances = append(out.Balances, gen.StatisticsBalance{
			Month: b.Month, Amount: b.Balance, Computed: b.Computed, AccountsMissing: int(b.AccountsMissing), AccountsStale: count(b.AccountsStale),
		})
	}
	return out
}

// month is the requested month, or the running one.
func (a *api) month(chosen *string) string {
	if chosen != nil {
		return *chosen
	}
	return a.Now().UTC().Format("2006-01")
}

func (a *api) GetStatistics(ctx context.Context, r gen.GetStatisticsRequestObject) (gen.GetStatisticsResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p := r.Params
	if p.Reporting != nil && !p.Reporting.Valid() {
		return nil, fault.Invalid
	}
	month := a.month(p.Month)
	currencies, err := a.Statistics.Report(ctx, userFrom(ctx).ID, string(p.View), month, p.Reporting != nil)
	if err != nil {
		return nil, err
	}
	out := gen.GetStatistics200JSONResponse{View: p.View, Month: month, Currencies: []gen.StatisticsCurrency{}}
	if p.Reporting != nil {
		out.ExcludedBookings = new(int)
	}
	for _, c := range currencies {
		if p.Reporting != nil {
			kept := c.Months[:0]
			for _, m := range c.Months {
				*out.ExcludedBookings += int(m.Excluded)
				if m.Valued != 0 || m.Excluded == 0 {
					kept = append(kept, m)
				}
			}
			c.Months = kept
		}
		out.Currencies = append(out.Currencies, toCurrency(c))
	}
	return out, nil
}

func (a *api) ListStatisticsTransactions(ctx context.Context, r gen.ListStatisticsTransactionsRequestObject) (gen.ListStatisticsTransactionsResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p := r.Params
	if p.Reporting != nil && !p.Reporting.Valid() {
		return nil, fault.Invalid
	}
	f := statistics.Filter{
		ReportEUR: p.Reporting != nil, BudgetID: p.BudgetId,
		View: string(p.View), Currency: p.Currency, Figure: string(p.Figure), From: p.From, To: p.To,
		Unsorted: p.Unsorted != nil && *p.Unsorted, Counterparty: p.Counterparty, SpaceID: p.SpaceId, AccountID: p.AccountId, Limit: p.Limit, Cursor: p.Cursor,
	}
	if p.CategoryId != nil {
		f.CategoryIDs = *p.CategoryId
	}
	items, next, err := a.Statistics.Transactions(ctx, userFrom(ctx).ID, f)
	if err != nil {
		return nil, err
	}
	out := gen.ListStatisticsTransactions200JSONResponse{Items: []gen.StatisticsTransaction{}, NextCursor: next}
	if f.ReportEUR {
		n := 0
		if len(items) > 0 {
			n = int(items[0].Excluded)
		}
		out.ExcludedBookings = &n
	}
	for _, item := range items {
		out.Items = append(out.Items, gen.StatisticsTransaction{Transaction: toTransaction(item.Transaction), CountedAmount: item.Counted, CountedEur: optional(item.CountedEUR)})
	}
	return out, nil
}

func count(n int32) *int {
	v := int(n)
	return &v
}

func toNetWorthAccounts(accounts []statistics.NetWorthAccount) []gen.NetWorthAccount {
	out := make([]gen.NetWorthAccount, 0, len(accounts))
	for _, x := range accounts {
		valuation := toValuation(x.Valuation)
		out = append(out, gen.NetWorthAccount{
			Id: x.ID, Name: x.AccountName, Kind: gen.AccountKind(x.AccountKind), Amount: optional(x.Net), Computed: x.Computed,
			Valuation: &valuation, Previous: optional(x.Previous), Change: optional(x.Change),
		})
	}
	return out
}

func composition(accounts []statistics.NetWorthAccount) *[]gen.WorthKind {
	kinds := []gen.WorthKind{}
	indices := map[string]int{}
	for _, a := range accounts {
		i, found := indices[a.AccountKind]
		if !found {
			i = len(kinds)
			indices[a.AccountKind] = i
			kinds = append(kinds, gen.WorthKind{Kind: gen.AccountKind(a.AccountKind), Amount: optional("0")})
		}
		k := &kinds[i]
		k.Count++
		if k.Amount == nil || a.Net == "" {
			k.Amount = nil
			continue
		}
		sum, _ := new(big.Rat).SetString(*k.Amount)
		value, _ := new(big.Rat).SetString(a.Net)
		k.Amount = optional(sum.Add(sum, value).FloatString(4))
	}
	return &kinds
}

func toNetWorthCurrency(c statistics.NetWorthCurrency) gen.NetWorthCurrency {
	out := gen.NetWorthCurrency{
		Composition: composition(c.Accounts), Currency: c.Currency, Months: []gen.NetWorthMonth{}, Accounts: toNetWorthAccounts(c.Accounts),
		AccountsMissing: count(c.Missing), AccountsStale: count(c.Stale),
	}
	for _, m := range c.Months {
		out.Months = append(out.Months, gen.NetWorthMonth{
			Change: optional(m.Change), YearChange: optional(m.YearChange), Month: m.Month, Amount: m.Net, Assets: m.Assets, Debts: m.Debts, Computed: m.Computed,
			AccountsMissing: int(m.AccountsMissing), AccountsStale: count(m.AccountsStale),
		})
	}
	return out
}

func (a *api) GetNetWorth(ctx context.Context, r gen.GetNetWorthRequestObject) (gen.GetNetWorthResponseObject, error) {
	leave, err := a.turn(ctx, a.limits.statistics, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	p := r.Params
	if p.Reporting != nil && !p.Reporting.Valid() {
		return nil, fault.Invalid
	}
	month := a.month(p.Month)
	currencies, unknown, err := a.Statistics.WorthReport(ctx, userFrom(ctx).ID, string(p.View), month, p.All != nil && *p.All, p.Reporting != nil)
	if err != nil {
		return nil, err
	}
	out := gen.GetNetWorth200JSONResponse{View: p.View, Month: month, Currencies: []gen.NetWorthCurrency{}}
	for _, c := range currencies {
		out.Currencies = append(out.Currencies, toNetWorthCurrency(c))
	}
	missing := []gen.NetWorthMissingCurrency{}
	for _, c := range unknown {
		missing = append(missing, gen.NetWorthMissingCurrency{
			Currency: c.Currency, AccountsMissing: int(c.Missing), Accounts: toNetWorthAccounts(c.Accounts),
		})
	}
	out.MissingCurrencies = &missing
	return out, nil
}
