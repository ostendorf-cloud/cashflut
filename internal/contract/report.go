// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"context"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Filter selects a recurring report for the screen or download.
type Filter struct {
	ReportEUR                                bool
	Scope                                    Scope
	Account                                  *uuid.UUID
	Category, Sort, Order, Direction, Layout string
}

// Entry is one recurring amount in the selected scope.
type Entry struct {
	AmountEUR, MonthlyEUR string
	State
	Account, Category string
	CategoryID        *uuid.UUID
	Estimate          bool
	Part, Monthly     *big.Rat
}

// Cadence separates currency and direction as well as the schedule.
type Cadence struct {
	summaryOnly bool
	Income      bool
	Currency    string
	Interval    Interval
	Unit        string
	Count       int32
}

// Group sums displayed amounts within a cadence.
type Group struct {
	Cadence
	Items           []Entry
	Amount, Monthly *big.Rat
}

// Average holds monthly sums in one currency.
type Average struct {
	Currency                          string
	Income, Fixed, Savings, Remaining *big.Rat
}

// Report contains active groups and the suggestions that may be restored.
type Report struct {
	ReportEUR, MissingRate bool
	PaidUpContractIDs      []uuid.UUID
	Groups                 []*Group
	Page                   []*Group
	Confirmed              []*Average
	Totals                 []*Average
	Dismissed              []sqlcgen.ListIncomeRejectionsRow
}

func (c Cadence) rank() int {
	switch c.Interval {
	case Monthly:
		return 1
	case Quarterly:
		return 2
	case Yearly:
		return 4
	case Custom:
		if c.Unit == "month" && c.Count == 6 {
			return 3
		}
	}
	return 5
}

func (f Filter) compare(a, b Entry) int {
	n := a.Part.Cmp(b.Part)
	switch f.Sort {
	case "name":
		n = cmp.Compare(a.Name, b.Name)
	case "next":
		n = a.NextDue().Compare(b.NextDue())
	case "category":
		n = cmp.Compare(a.Category, b.Category)
	}
	if f.Order == "desc" {
		n = -n
	}
	return cmp.Or(n, slices.Compare(a.ID[:], b.ID[:]))
}

// Report applies filters before grouping, rounding and summing.
func (s *Service) Report(ctx context.Context, user uuid.UUID, f Filter) (Report, error) {
	if f.Scope == "" {
		f.Scope = Person
	}
	if !slices.Contains([]string{"", "cost", "income"}, f.Direction) || !slices.Contains([]string{"", "grouped", "page"}, f.Layout) || f.Scope != Person && f.Scope != Household || !slices.Contains([]string{"", "amount", "name", "next", "category"}, f.Sort) || !slices.Contains([]string{"", "asc", "desc"}, f.Order) {
		return Report{}, fault.Invalid
	}
	if f.Category != "" && f.Category != "unsorted" {
		if _, err := uuid.Parse(f.Category); err != nil {
			return Report{}, fault.Invalid
		}
	}
	in, err := s.recurring(ctx, user, f.Scope, time.Time{}, time.Time{})
	if err != nil {
		return Report{}, err
	}
	if !f.ReportEUR {
		return group(in, f), nil
	}
	direction := f.Direction
	f.Direction = ""
	out := group(in, f)
	out.ReportEUR = true
	err = out.value(ctx, sqlcgen.New(s.pool), s.today(), f.Scope, direction)
	return out, err
}

func sumEntry(totals map[string]*Average, e Entry, income bool) {
	t := totals[e.Currency]
	if t == nil {
		t = &Average{e.Currency, new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)}
		totals[e.Currency] = t
	}
	switch {
	case income:
		t.Income.Add(t.Income, e.Monthly)
	case e.Saving:
		t.Savings.Add(t.Savings, e.Monthly)
	default:
		t.Fixed.Add(t.Fixed, e.Monthly)
	}
}

// EffectiveCategory prefers a saved choice over the last matching booking.
func (s State) EffectiveCategory() (*uuid.UUID, string) {
	if s.SavedCategory != nil {
		return s.SavedCategory, s.CategoryName
	}
	if s.Latest != nil && s.Latest.CategoryID != nil {
		return s.Latest.CategoryID, s.Latest.Category
	}
	return nil, ""
}

func group(in Signals, f Filter) Report {
	var out Report
	accounts := map[uuid.UUID]sqlcgen.ListAccountsRow{}
	for _, a := range in.Accounts {
		accounts[a.ID] = a
	}
	groups := map[Cadence]*Group{}
	totals := map[string]*Average{}
	confirmed := map[string]*Average{}
	for _, r := range in.Dismissed {
		a, ok := accounts[r.AccountID]
		if f.Layout == "page" && f.Scope == Person && a.SpaceKind == "household" {
			continue
		}
		if f.Direction == "cost" || !ok || (f.Category != "" && (f.Layout != "page" || f.Category != "unsorted")) || f.Scope == Person && rat(a.MySharePercent).Sign() == 0 {
			continue
		}
		if (f.Scope != Household || a.SpaceKind == "household") && (f.Account == nil || *f.Account == r.AccountID) {
			out.Dismissed = append(out.Dismissed, r)
		}
	}
	add := func(state State, income, estimate bool) {
		// Shared payments still contribute to the personal figures in share mode.
		sharedOnly := f.Layout == "page" && f.Scope == Person && state.Household && state.HouseholdDestination == nil
		if state.Ended || f.Account != nil && *f.Account != state.AccountID || f.Scope == Household && !state.Household {
			return
		}
		part := rat(state.Amount)
		if f.Scope == Person {
			part.Mul(part, state.Share)
		}
		part = paymentMode(f.ReportEUR).amount(part)
		if part.Sign() == 0 {
			return
		}
		for i, change := range state.Changes {
			amount := rat(change.Amount)
			if f.Scope == Person {
				amount.Mul(amount, change.share)
			}
			state.Changes[i].ScopedAmount = amount.FloatString(2)
		}
		e := Entry{State: state, Account: accounts[state.AccountID].Name, Estimate: estimate, Part: part}
		category := "unsorted"
		e.CategoryID, e.Category = state.EffectiveCategory()
		if e.CategoryID != nil {
			category = e.CategoryID.String()
		}
		if f.Category != "" && f.Category != category {
			return
		}
		if state.final(state.NextDue()) {
			if !sharedOnly && f.Layout == "page" && !income && !estimate && f.Direction != "income" {
				out.PaidUpContractIDs = append(out.PaidUpContractIDs, state.ID)
			}
			return
		}
		e.Monthly = round2(new(big.Rat).Quo(new(big.Rat).Mul(part, state.perYear()), big.NewRat(12, 1)))
		if !estimate {
			sumEntry(confirmed, e, income)
		} else if !sharedOnly && confirmed[state.Currency] == nil {
			confirmed[state.Currency] = &Average{state.Currency, new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)}
		}
		if (sharedOnly && (!f.ReportEUR || estimate)) || income && f.Direction == "cost" || !income && f.Direction == "income" {
			return
		}
		key := Cadence{summaryOnly: sharedOnly, Income: income, Currency: state.Currency, Interval: state.Interval, Unit: state.IntervalUnit, Count: state.IntervalCount}
		g := groups[key]
		if g == nil {
			g = &Group{Cadence: key, Amount: new(big.Rat), Monthly: new(big.Rat)}
			groups[key] = g
			out.Groups = append(out.Groups, g)
		}
		g.Items = append(g.Items, e)
		g.Amount.Add(g.Amount, part)
		g.Monthly.Add(g.Monthly, e.Monthly)
		sumEntry(totals, e, income)
	}
	for _, x := range in.States {
		add(x, false, false)
	}
	for _, x := range in.Receipts {
		add(x, true, false)
	}
	for _, x := range in.Estimates {
		add(x, true, true)
	}
	for _, code := range slices.Sorted(maps.Keys(confirmed)) {
		t := confirmed[code]
		t.Remaining.Sub(t.Income, t.Fixed).Sub(t.Remaining, t.Savings)
		out.Confirmed = append(out.Confirmed, t)
	}
	for _, code := range slices.Sorted(maps.Keys(totals)) {
		t := totals[code]
		t.Remaining.Sub(t.Income, t.Fixed).Sub(t.Remaining, t.Savings)
		out.Totals = append(out.Totals, t)
	}
	slices.SortFunc(out.Groups, func(a, b *Group) int {
		if a.Income != b.Income {
			if a.Income {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.rank(), b.rank()), cmp.Compare(a.Unit, b.Unit), cmp.Compare(a.Count, b.Count), cmp.Compare(a.Currency, b.Currency))
	})
	for _, g := range out.Groups {
		slices.SortFunc(g.Items, f.compare)
		if f.Layout == "page" {
			for i := range g.Items {
				out.Page = append(out.Page, &Group{Cadence: g.Cadence, Items: g.Items[i : i+1], Amount: g.Items[i].Part, Monthly: g.Items[i].Monthly})
			}
		}
	}
	if f.Layout == "page" {
		if f.Sort == "" {
			f.Sort = "next"
		}
		slices.SortFunc(out.Page, func(a, b *Group) int {
			if a.Income != b.Income {
				if a.Income {
					return 1
				}
				return -1
			}
			return f.compare(a.Items[0], b.Items[0])
		})
	}
	return out
}

// Keep the attributed amount unrounded until the dated conversion to cents.
func (s State) valuation(scope Scope, today time.Time) (part, monthly, annual *big.Rat, day time.Time) {
	part = rat(s.Amount)
	if scope == Person {
		part.Mul(part, s.Share)
	}
	annual = new(big.Rat).Mul(part, s.perYear())
	monthly = new(big.Rat).Quo(annual, big.NewRat(12, 1))
	day = s.NextDue()
	if day.IsZero() || day.After(today) {
		day = today
	}
	return part, monthly, annual, day
}

func (r *Report) value(ctx context.Context, q *sqlcgen.Queries, today time.Time, scope Scope, direction string) error {
	var batch euro.Batch
	for _, g := range r.Groups {
		for i := range g.Items {
			entry := &g.Items[i]
			part, monthly, _, day := entry.valuation(scope, today)
			batch.Add(part.FloatString(18), entry.Currency, day, func(v string) { entry.AmountEUR = v })
			batch.Add(monthly.FloatString(18), entry.Currency, day, func(v string) { entry.MonthlyEUR = v })
		}
	}
	if err := batch.Value(ctx, q); err != nil {
		return err
	}
	hidden := func(g *Group) bool {
		return g.summaryOnly || g.Income && direction == "cost" || !g.Income && direction == "income"
	}
	totals, confirmed := map[string]*Average{}, map[string]*Average{}
	for _, g := range r.Groups {
		for _, e := range g.Items {
			if e.MonthlyEUR == "" {
				r.MissingRate = true
				continue
			}
			e.Currency = "EUR"
			e.Monthly = rat(e.MonthlyEUR)
			if !e.Estimate {
				sumEntry(confirmed, e, g.Income)
			}
			if !hidden(g) {
				sumEntry(totals, e, g.Income)
			}
		}
	}
	r.Groups = slices.DeleteFunc(r.Groups, hidden)
	r.Page = slices.DeleteFunc(r.Page, hidden)
	finish := func(values map[string]*Average) []*Average {
		t := values["EUR"]
		if t == nil {
			return nil
		}
		t.Remaining.Sub(t.Income, t.Fixed).Sub(t.Remaining, t.Savings)
		return []*Average{t}
	}
	r.Totals, r.Confirmed = finish(totals), finish(confirmed)
	return nil
}
