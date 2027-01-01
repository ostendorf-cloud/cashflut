// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

func toPreferences(p contract.Preferences) gen.OverviewSettings {
	out := gen.OverviewSettings{Horizon: gen.OverviewSettingsHorizon(p.Horizon), SalaryIncomeId: p.Salary, IncludeOpen: p.IncludeOpen, Choices: []gen.AccountChoice{}}
	for _, c := range p.Choices {
		out.Choices = append(out.Choices, gen.AccountChoice{AccountId: c.AccountID, Included: c.Included})
	}
	return out
}

func (a *api) GetOverviewSettings(ctx context.Context, _ gen.GetOverviewSettingsRequestObject) (gen.GetOverviewSettingsResponseObject, error) {
	p, err := a.Contracts.Preferences(ctx, userFrom(ctx).ID)
	return gen.GetOverviewSettings200JSONResponse(toPreferences(p)), err
}

func (a *api) SetOverviewSettings(ctx context.Context, r gen.SetOverviewSettingsRequestObject) (gen.SetOverviewSettingsResponseObject, error) {
	if r.Body == nil || r.Body.Choices == nil {
		return nil, fault.Invalid
	}
	p := contract.Preferences{Horizon: string(r.Body.Horizon), Salary: r.Body.SalaryIncomeId, IncludeOpen: r.Body.IncludeOpen}
	for _, c := range r.Body.Choices {
		p.Choices = append(p.Choices, sqlcgen.ListOverviewChoicesRow{AccountID: c.AccountId, Included: c.Included})
	}
	return gen.SetOverviewSettings204Response{}, a.Contracts.SetPreferences(ctx, userFrom(ctx).ID, p)
}

func (a *api) saveIncome(ctx context.Context, id *uuid.UUID, b *gen.IncomeInput) error {
	if b == nil {
		return fault.Invalid
	}
	t, err := contractTerms(&gen.ContractInput{
		CategoryId: b.CategoryId, ClearCategory: b.ClearCategory, TransactionId: b.TransactionId, AccountId: b.AccountId, Name: b.Name, Amount: b.Amount, Currency: b.Currency,
		Interval: b.Interval, IntervalUnit: (*gen.ContractInputIntervalUnit)(b.IntervalUnit),
		IntervalCount: b.IntervalCount, NextDueOn: b.NextDueOn, CounterpartyName: b.CounterpartyName,
		CounterpartyIban: b.CounterpartyIban,
	})
	if err != nil {
		return err
	}
	user := userFrom(ctx).ID
	leave, err := a.compute(ctx, user)
	if err != nil {
		return err
	}
	defer leave()
	t.StartEdit, t.EndEdit = b.StartsOn, b.EndsOn
	if b.AmountChanges != nil {
		for _, change := range *b.AmountChanges {
			day, err := time.Parse(time.DateOnly, change.EffectiveOn)
			if err != nil {
				return fault.Invalid
			}
			t.Changes = append(t.Changes, contract.AmountChange{Effective: day, Amount: change.Amount})
		}
	}
	return a.Contracts.SaveIncome(ctx, user, id, b.SuggestionId, b.PersonId, b.UserId, t)
}

func (a *api) CreateIncome(ctx context.Context, r gen.CreateIncomeRequestObject) (gen.CreateIncomeResponseObject, error) {
	return gen.CreateIncome204Response{}, a.saveIncome(ctx, nil, r.Body)
}

func (a *api) UpdateIncome(ctx context.Context, r gen.UpdateIncomeRequestObject) (gen.UpdateIncomeResponseObject, error) {
	return gen.UpdateIncome204Response{}, a.saveIncome(ctx, &r.Id, r.Body)
}

func (a *api) DeleteIncome(ctx context.Context, r gen.DeleteIncomeRequestObject) (gen.DeleteIncomeResponseObject, error) {
	return gen.DeleteIncome204Response{}, a.Contracts.DeleteIncome(ctx, userFrom(ctx).ID, r.Id)
}

func (a *api) DismissIncome(ctx context.Context, r gen.DismissIncomeRequestObject) (gen.DismissIncomeResponseObject, error) {
	user := userFrom(ctx).ID
	leave, err := a.compute(ctx, user)
	if err != nil {
		return nil, err
	}
	defer leave()
	return gen.DismissIncome204Response{}, a.Contracts.DismissIncome(ctx, user, r.Id)
}

func (a *api) RestoreIncome(ctx context.Context, r gen.RestoreIncomeRequestObject) (gen.RestoreIncomeResponseObject, error) {
	return gen.RestoreIncome204Response{}, a.Contracts.RestoreIncome(ctx, userFrom(ctx).ID, r.Id)
}

func incomeMatch(r sqlcgen.ListIncomeRejectionsRow) gen.IncomeMatch {
	return gen.IncomeMatch{
		Id: r.ID, AccountId: r.AccountID, Amount: r.Amount, Currency: r.Currency,
		CounterpartyName: r.CounterpartyName, CounterpartyIban: r.CounterpartyIban,
		Interval:     gen.ContractInterval(r.BillingInterval),
		IntervalUnit: (*gen.IncomeMatchIntervalUnit)(r.IntervalUnit), IntervalCount: r.IntervalCount,
		LastReceivedOn: r.LastReceivedOn,
	}
}

func exportIncome(x export.Account) ([]gen.SavedIncome, []gen.IncomeMatch) {
	saved, rejected := []gen.SavedIncome{}, []gen.IncomeMatch{}
	matches := map[uuid.UUID]*gen.IncomeMatch{}
	for _, r := range x.IncomeRejections {
		m := incomeMatch(r)
		if r.IncomeID == nil {
			rejected = append(rejected, m)
		} else {
			matches[*r.IncomeID] = &m
		}
	}
	for _, r := range x.Incomes {
		if r.MemberID != nil {
			r.PersonID = nil
		}
		saved = append(saved, gen.SavedIncome{
			StartsOn: optional(r.StartsOn), EndsOn: optional(r.EndsOn),
			PersonId: r.PersonID, UserId: r.MemberID,
			CategoryId: r.CategoryID, Id: r.ID, AccountId: r.AccountID, Name: r.Name, Amount: r.Amount, Currency: r.Currency,
			Interval:     gen.ContractInterval(r.BillingInterval),
			IntervalUnit: (*gen.SavedIncomeIntervalUnit)(r.IntervalUnit), IntervalCount: r.IntervalCount,
			CounterpartyName: r.CounterpartyName, CounterpartyIban: r.CounterpartyIban, NextDueOn: r.DueOn,
			Original: matches[r.ID],
		})
	}
	return saved, rejected
}

func queryText[T ~string](s *T) string {
	if s == nil {
		return ""
	}
	return string(*s)
}

func (a *api) report(ctx context.Context, f contract.Filter) (contract.Report, error) {
	user := userFrom(ctx).ID
	leave, err := a.compute(ctx, user)
	if err != nil {
		return contract.Report{}, err
	}
	defer leave()
	return a.Contracts.Report(ctx, user, f)
}

func (a *api) GetRecurring(ctx context.Context, r gen.GetRecurringRequestObject) (gen.GetRecurringResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	p := r.Params
	report, err := a.report(ctx, contract.Filter{
		ReportEUR: p.Reporting != nil,
		Scope:     contract.Scope(queryText(p.View)), Account: p.AccountId, Category: queryText(p.Category),
		Direction: queryText(p.Direction), Layout: queryText(p.Layout), Sort: queryText(p.Sort), Order: queryText(p.Order),
	})
	if err != nil {
		return nil, err
	}
	out := gen.GetRecurring200JSONResponse{Groups: []gen.RecurringGroup{}, Totals: []gen.RecurringTotal{}, Dismissed: []gen.IncomeMatch{}}
	if report.ReportEUR {
		out.MissingRate = &report.MissingRate
	}
	for _, r := range report.Dismissed {
		out.Dismissed = append(out.Dismissed, incomeMatch(r))
	}
	confirmed := make([]gen.RecurringTotal, 0, len(report.Confirmed))
	for _, t := range report.Confirmed {
		confirmed = append(confirmed, recurringTotal(t))
	}
	out.Confirmed = &confirmed
	for _, t := range report.Totals {
		out.Totals = append(out.Totals, recurringTotal(t))
	}
	if queryText(p.Layout) == "page" {
		rows := make([]gen.RecurringRow, 0, len(report.Page))
		for _, g := range report.Page {
			rows = append(rows, recurringGroup(g).Items[0])
		}
		out.Rows = &rows
		if len(report.PaidUpContractIDs) > 0 {
			out.PaidUpContractIds = &report.PaidUpContractIDs
		}
	}
	for _, g := range report.Groups {
		out.Groups = append(out.Groups, recurringGroup(g))
	}
	return out, nil
}

func recurringTotal(t *contract.Average) gen.RecurringTotal {
	return gen.RecurringTotal{
		Currency: t.Currency, Income: t.Income.FloatString(2), Fixed: t.Fixed.FloatString(2),
		Savings: t.Savings.FloatString(2), Remaining: t.Remaining.FloatString(2),
	}
}

func recurringGroup(g *contract.Group) gen.RecurringGroup {
	x := gen.RecurringGroup{
		Direction: "cost", Currency: g.Currency, Interval: gen.ContractInterval(g.Interval),
		IntervalUnit: (*gen.RecurringGroupIntervalUnit)(optional(g.Unit)),
		Amount:       g.Amount.FloatString(2), Monthly: g.Monthly.FloatString(2),
	}
	if g.Income {
		x.Direction = "income"
	}
	if g.Count != 0 {
		x.IntervalCount = &g.Count
	}
	for _, e := range g.Items {
		var last *string
		if e.Latest != nil {
			last = contractDay(e.Latest.Date)
		}
		direction := gen.RecurringRowDirection(x.Direction)
		var first, due, arrears *string
		if g.Income && !e.Estimate {
			first = contractDay(e.Due)
		}
		if e.Outstanding != nil {
			due, arrears = optional(e.Outstanding.FloatString(4)), optional(e.Arrears.FloatString(4))
			if e.MemberID != nil {
				e.PersonID = nil
			}
		}
		var changes *[]gen.IncomeChange
		if len(e.Changes) > 0 {
			list := make([]gen.IncomeChange, 0, len(e.Changes))
			for _, change := range e.Changes {
				list = append(list, gen.IncomeChange{EffectiveOn: change.Effective.Format(time.DateOnly), Amount: change.Amount, ScopedAmount: &change.ScopedAmount})
			}
			changes = &list
		}
		x.Items = append(x.Items, gen.RecurringRow{
			AmountEur: optional(e.AmountEUR), MonthlyEur: optional(e.MonthlyEUR),
			HouseholdDestinationId: e.HouseholdDestination, MyAmount: optional(e.MyAmount()), Charges: optionalNumber(e.Evidence), LastBookingOn: last, Direction: &direction, MissingOn: contractDay(e.Missing), StartsOn: contractDay(e.Starts), EndsOn: contractDay(e.Ends), AmountChanges: changes,
			FirstDueOn: first, PersonId: e.PersonID, UserId: e.MemberID, Late: &e.Late, Outstanding: due, Arrears: arrears,
			SavedCategoryId: e.SavedCategory, FullAmount: e.Amount, Id: e.ID, AccountId: e.AccountID, Account: e.Account,
			CategoryId: e.CategoryID, Category: e.Category, Name: e.Name, CounterpartyName: e.Party.Name,
			CounterpartyIban: e.Party.IBAN, Amount: e.Part.FloatString(2), Currency: g.Currency,
			Interval: x.Interval, IntervalUnit: (*gen.RecurringRowIntervalUnit)(x.IntervalUnit),
			IntervalCount: x.IntervalCount, Monthly: e.Monthly.FloatString(2), Saving: e.Saving,
			Estimate: e.Estimate, NextDueOn: e.NextDue().Format(time.DateOnly),
		})
	}
	return x
}

func (a *api) ExportRecurring(ctx context.Context, r gen.ExportRecurringRequestObject) (gen.ExportRecurringResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	if err := a.limited(a.limits.export, userFrom(ctx).ID); err != nil {
		return nil, err
	}
	p := r.Params
	report, err := a.report(ctx, contract.Filter{
		ReportEUR: p.Reporting != nil,
		Scope:     contract.Scope(queryText(p.View)), Account: p.AccountId, Category: queryText(p.Category),
		Direction: queryText(p.Direction), Layout: queryText(p.Layout), Sort: queryText(p.Sort), Order: queryText(p.Order),
	})
	if err != nil {
		return nil, err
	}
	data, err := export.Recurring(report)
	if err != nil {
		return nil, err
	}
	return gen.ExportRecurring200TextcsvResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: gen.ExportRecurring200ResponseHeaders{ContentDisposition: attachment("recurring.csv")},
	}, nil
}

func (a *api) GetHouseholdCounting(ctx context.Context, req gen.GetHouseholdCountingRequestObject) (gen.GetHouseholdCountingResponseObject, error) {
	if req.Params.Reporting != nil && !req.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	mode, err := a.Households.Counting(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	share, payments, missing, err := a.Contracts.CompareCounting(ctx, userFrom(ctx).ID, req.Params.Reporting != nil)
	if err != nil {
		return nil, err
	}
	convert := func(rows []contract.Figures) []gen.HouseholdFigures {
		out := make([]gen.HouseholdFigures, 0, len(rows))
		for _, r := range rows {
			x := gen.HouseholdFigures{Monthly: recurringTotal(r.Monthly)}
			if r.HouseholdFixed != nil {
				x.HouseholdFixed = optional(r.HouseholdFixed.FloatString(2))
			}
			if r.NetWorth != nil {
				x.NetWorth = optional(r.NetWorth.FloatString(2))
			}
			out = append(out, x)
		}
		return out
	}
	return gen.GetHouseholdCounting200JSONResponse{MissingRate: missing, Mode: gen.HouseholdCountingPreviewMode(mode), Share: convert(share), Contributions: convert(payments)}, nil
}

func (a *api) SetHouseholdCounting(ctx context.Context, r gen.SetHouseholdCountingRequestObject) (gen.SetHouseholdCountingResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	return gen.SetHouseholdCounting204Response{}, a.Households.SetCounting(ctx, userFrom(ctx).ID, string(r.Body.Mode))
}
