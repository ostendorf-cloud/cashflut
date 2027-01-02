// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Payment is one payment of a contract that is still expected.
type Payment struct {
	// ReceiptOnly is a household contribution without a known private funding account.
	ReceiptOnly bool
	Target      uuid.UUID
	Late        bool
	Estimate    bool
	Name        string
	AccountID   uuid.UUID
	Currency    string
	Due         time.Time
	// Uncounted says that the statistics of the scope leave out the booking of this payment, such as
	// a transfer between own accounts.
	Uncounted bool
	// CategoryID is the effective category of the contract or income.
	CategoryID *uuid.UUID
	// Amount is the part that the scope counts.
	Amount     *big.Rat
	Saving     bool
	Infrequent bool
}

// Outlook is what the contracts say about the time ahead and about the past.
type Outlook struct {
	Preferences           Preferences
	Targets               map[uuid.UUID]uuid.UUID
	Receipts, Suggestions []Payment
	// Payments are the ones still due, the overdue ones included.
	Payments []Payment
	// Paid holds bookings that settled either direction.
	Paid []uuid.UUID
}

// Outlook returns the payments expected until a day and the transactions since a day that paid a
// contract. A person without a household has no household outlook.
func (s *Service) Outlook(ctx context.Context, userID uuid.UUID, scope Scope, since, until time.Time) (out Outlook, err error) {
	return s.ReportOutlook(ctx, userID, scope, since, until, false)
}

// ReportOutlook keeps fractional shares for conversion in EUR reports.
func (s *Service) ReportOutlook(ctx context.Context, userID uuid.UUID, scope Scope, since, until time.Time, reportEUR bool) (out Outlook, err error) {
	mode := paymentMode(reportEUR)
	if scope != Person && scope != Household {
		return out, fault.Invalid
	}
	v, err := s.loadRecurring(ctx, userID, scope, time.Time{}, until, since, false)
	if err != nil {
		return out, fmt.Errorf("look ahead: %w", err)
	}
	out.Targets, out.Preferences = v.targets, v.Preferences
	out.Payments = mode.payments(v.States, scope, until)
	out.Receipts = mode.payments(v.Receipts, scope, until)
	for _, states := range [][]State{v.States, v.Receipts} {
		for _, s := range states {
			out.Paid = append(out.Paid, s.settledReceipts...)
		}
	}
	out.Suggestions = mode.payments(v.Estimates, scope, until)
	for _, c := range v.claimed {
		if !c.Date.Before(since) {
			out.Paid = append(out.Paid, c.ID)
		}
	}
	return out, nil
}

func (s State) infrequent() bool {
	return s.Interval == Quarterly || s.Interval == Yearly || s.Interval == Custom && (s.IntervalUnit == "month" && s.IntervalCount >= 2 || s.IntervalUnit == "week" && s.IntervalCount >= 5)
}

// uncounted follows the view counted_transactions: transfers never count, and a contribution is no
// income of the person. A payment to the household counts as spending of the person.
func (s State) uncounted(scope Scope) bool {
	if s.HouseholdDestination != nil {
		return false
	}
	kind := ""
	if s.SavedCategory != nil {
		kind = s.CategoryKind
	} else if s.Latest != nil {
		kind = s.Latest.CategoryKind
	}
	return kind == "transfer" || scope == Person && kind == "contribution"
}

type paymentMode bool

const (
	nativePayments paymentMode = false
	euroPayments   paymentMode = true
)

func (m paymentMode) amount(part *big.Rat) *big.Rat {
	if m == nativePayments {
		return round2(part)
	}
	return part
}

func (m paymentMode) payments(states []State, scope Scope, until time.Time) (out []Payment) {
	for _, state := range states {
		if len(state.schedule) > 0 {
			out = append(out, m.payments(state.schedule, scope, until)...)
			continue
		}
		amount, dues := state.expected(scope, until, m)
		category, _ := state.EffectiveCategory()
		for _, due := range dues {
			part := state.dueAmount(due, amount, m)
			out = append(out, Payment{
				Uncounted:   state.uncounted(scope),
				CategoryID:  category,
				ReceiptOnly: state.HouseholdDestination != nil && state.PersonID != nil,
				Infrequent:  state.infrequent(), Target: state.ID, Name: state.Name, AccountID: state.AccountID, Currency: state.Currency, Due: due, Amount: part, Saving: state.Saving,
			})
		}
	}
	return out
}

// paidBy adds to the claimed charges those before the first one that Follow looks at: for each
// earlier due date the nearest amount within 50 % of the one after it. The search starts from the
// earliest claimed charge, because the current amount may be far from what was paid back then.
func paidBy(states []State, charges []*Charge, claimed map[uuid.UUID]bool, since time.Time) []uuid.UUID {
	all := maps.Clone(claimed)
	if all == nil {
		all = map[uuid.UUID]bool{}
	}
	matchEarlier(context.Background(), states, charges, all, since, nil, false)
	return slices.Collect(maps.Keys(all))
}

func matchEarlier(ctx context.Context, states []State, charges []*Charge, all map[uuid.UUID]bool, since time.Time, links map[uuid.UUID]Link, income bool) {
	found := newIndex(charges, nil)
	if all == nil {
		all = map[uuid.UUID]bool{}
	}
	for _, s := range states {
		// Without a claimed charge the amount is still the one that was entered.
		window, amount := s.window(), cmp.Or(s.earliest, rat(s.Amount))
		lists := found.lists(s.AccountID, s.Currency, s.Party.compared())
		if len(lists[0])+len(lists[1]) == 0 {
			continue
		}
		first := 2
		if !s.until.IsZero() {
			first = max(first, -stepAt(s.Terms, s.until.AddDate(0, 0, -1)))
		}
		for n := first; ; n++ {
			if ctx.Err() != nil {
				return
			}
			due := s.step(s.Due, -n)
			from, to := due.AddDate(0, 0, -window), due.AddDate(0, 0, window)
			if due.Before(s.Starts) || to.Before(since) || due.Before(s.start) {
				break
			}
			if s.final(due) || s.paid[due] != nil || !s.until.IsZero() && !due.Before(s.until) {
				continue
			}
			var fits []*Charge
			for _, list := range lists {
				i, _ := slices.BinarySearchFunc(list, from, func(d onDay, day time.Time) int { return d.date.Compare(day) })
				for ; i < len(list) && !list[i].date.After(to); i++ {
					if list[i].date.Before(s.start) || (!s.until.IsZero() && !list[i].date.Before(s.until)) {
						continue
					}
					l := list[i].first
					above, below := l.nearest(amount, func(c *Charge) bool { return all[c.ID] })
					for _, k := range []int{above, below} {
						if k >= 0 && around(amount, 50).has(l.items[k].Amount) {
							fits = append(fits, l.items[k])
						}
					}
				}
			}
			if len(fits) == 0 {
				continue
			}
			best := slices.MinFunc(fits, func(a, b *Charge) int {
				return cmp.Or(distance(a.Amount, amount).Cmp(distance(b.Amount, amount)),
					cmp.Compare(abs(days(due, a.Date)), abs(days(due, b.Date))), compareCharges(a, b))
			})
			all[best.ID], amount = true, best.Amount
			if links != nil {
				links[best.ID] = Link{Target: s.ID, Name: s.Name, Income: income, Due: due}
			}
		}
	}
}

// expected returns the due dates of a contract that has not ended, until a day, and its amount as
// the scope counts it. An overdue payment is still expected.
func (s *State) expected(scope Scope, until time.Time, m paymentMode) (amount *big.Rat, dues []time.Time) {
	if s.Ended || (scope == Household && !s.Household) {
		return new(big.Rat), nil
	}
	amount = rat(s.Amount)
	if scope == Person {
		amount.Mul(amount, s.Share)
	}
	if amount = m.amount(amount); amount.Sign() == 0 {
		return amount, nil
	}
	for n := 0; ; n++ {
		due := s.due(n)
		if due.After(until) || s.final(due) || !s.until.IsZero() && !due.Before(s.until) {
			return amount, dues
		}
		if s.paid[due] == nil {
			dues = append(dues, due)
		}
	}
}

// A receipt may settle part of this month while later months still use the full schedule.
func (s State) dueAmount(due time.Time, full *big.Rat, m paymentMode) *big.Rat {
	if s.contributionDue != nil && due.Equal(s.NextDue()) {
		return m.amount(s.contributionDue)
	}
	if s.PersonID != nil && s.Outstanding.Sign() > 0 && due.Equal(s.NextDue()) {
		return m.amount(s.Outstanding)
	}
	return full
}
