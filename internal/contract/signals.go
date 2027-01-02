// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// minIncomes is how many payments a series of incoming payments needs before it is expected again.
const minIncomes = 3

// Signals is what the notifications of a person are computed from.
type Signals struct {
	mode         paymentMode
	claimed      []*Charge
	targets      map[uuid.UUID]uuid.UUID
	Preferences  Preferences
	Cutoff       time.Time
	Fallback     bool
	Receipts     []State
	Estimates    []State
	Dismissed    []sqlcgen.ListIncomeRejectionsRow
	Accounts     []sqlcgen.ListAccountsRow
	Availability []sqlcgen.ListOverviewAccountsRow
	// States are the contracts of the own spaces.
	States []State
	// Charges are the booked outgoing payments of the last three years, or longer for an old
	// contract.
	Charges []*Charge
	// Payments are the ones the contracts still expect, the overdue ones included, with the own
	// share of the account.
	Payments []Payment
	// Income is what regular incoming payments are expected to bring, with the own share of the
	// account.
	Income []Payment
}

// Signals computes both directions from the same clock and visible accounts.
func (s *Service) Signals(ctx context.Context, userID uuid.UUID, until time.Time) (Signals, error) {
	return s.recurring(ctx, userID, Person, until, until)
}

// SignalsAt uses the caller's clock for the calendar month and for following bookings.
func (s *Service) SignalsAt(ctx context.Context, userID uuid.UUID, now time.Time) (Signals, error) {
	y, m, _ := now.UTC().Date()
	return New(s.pool, func() time.Time { return now }).Signals(ctx, userID, time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC))
}

func (s *Service) recurring(ctx context.Context, userID uuid.UUID, scope Scope, until, through time.Time) (out Signals, err error) {
	return s.loadRecurring(ctx, userID, scope, until, through, time.Time{}, false)
}

func (s *Service) loadRecurring(ctx context.Context, userID uuid.UUID, scope Scope, until, through, since time.Time, preview bool) (out Signals, err error) {
	var mode string
	today := s.today()
	fixed := New(s.pool, func() time.Time { return today })
	var in, incoming input
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := needs(ctx, userID, scope)(q); err != nil {
			return err
		}
		if scope == Person && !preview {
			if mode, err = q.GetHouseholdMode(ctx); err != nil {
				return err
			}
		}
		if in, err = fixed.fetch(ctx, q, userID, scope); err != nil {
			return err
		}
		if incoming, out.Dismissed, err = readIncome(ctx, q, userID, today, scope, since, recentYears); err != nil {
			return err
		}
		if out.Accounts, err = db.ListAccounts(ctx, q, sqlcgen.ListAccountsParams{UserID: userID}); err != nil {
			return err
		}
		if out.Availability, err = q.ListOverviewAccounts(ctx, userID); err != nil {
			return err
		}
		out.Preferences, err = ReadPreferences(ctx, q, sqlcgen.GetOverviewSettingsParams{UserID: userID})
		return err
	})
	if err != nil {
		return out, fmt.Errorf("read recurring payments: %w", err)
	}
	costs, err := fixed.compute(ctx, in)
	if err != nil {
		return out, err
	}
	incoming.through = through
	if !until.IsZero() && out.Preferences.Horizon == "salary" {
		// The salary cutoff is known only after matching the next receipt.
		incoming.through = AddMonths(today, 12*maxFutureYears)
	}
	receipts, err := fixed.compute(ctx, incoming)
	if err != nil {
		return out, err
	}
	out.targets = map[uuid.UUID]uuid.UUID{}
	for _, v := range []view{costs, receipts} {
		for _, c := range v.charges {
			if v.claimed[c.ID] {
				out.claimed = append(out.claimed, c)
				out.targets[c.ID] = v.links[c.ID].Target
			}
		}
	}
	out.States, out.Charges, out.Receipts = costs.states, costs.charges, slices.Concat(receipts.states, incoming.contributions)
	accounts := map[uuid.UUID]sqlcgen.ListAccountsRow{}
	for _, a := range out.Accounts {
		accounts[a.ID] = a
	}
	for _, x := range pending(receipts, today) {
		last := x.last()
		a, ok := accounts[last.AccountID]
		if !ok {
			continue
		}
		item := suggestion(x)
		c := Contract{
			ID: item.ID, SpaceID: item.SpaceID, Household: a.SpaceKind == "household",
			Share: new(big.Rat).Quo(rat(a.MySharePercent), big.NewRat(100, 1)),
			Terms: Terms{
				AccountID: item.AccountID, Name: item.Name, Amount: item.Amount,
				Currency: item.Currency, Interval: item.Interval, Due: item.NextDue, Party: item.Party,
			},
		}
		out.Estimates = append(out.Estimates, State{Contract: c, anchor: item.NextDue, Latest: last, Evidence: item.Charges})
	}
	if scope == Person && !preview {
		out.countHousehold(userID, mode == "contributions", today)
	}
	if until.IsZero() {
		return out, nil
	}
	out.Cutoff = until
	if out.Preferences.Horizon == "salary" {
		out.Fallback = true
		for _, salary := range out.Receipts {
			if salary.ID != value(out.Preferences.Salary) || salary.Share.Sign() == 0 {
				continue
			}
			due := salary.NextDue()
			for n := 1; !due.After(today) || salary.paid[due] != nil; n++ {
				due = salary.due(n)
			}
			if salary.final(due) {
				continue
			}
			out.Cutoff = due.AddDate(0, 0, -1)
			out.Fallback = false
			break
		}
	}
	return out.withPayments(nativePayments), nil
}

// EuroPayments keeps the attributed amounts until their dated conversion.
func (in Signals) EuroPayments() Signals {
	return in.withPayments(euroPayments)
}

func (in Signals) withPayments(mode paymentMode) Signals {
	in.mode = mode
	in.Payments = mode.payments(in.States, Person, in.Cutoff)
	in.Income = in.receiptsUntil(in.Cutoff)
	return in
}

func (in Signals) receiptsUntil(until time.Time) []Payment {
	var receipts []Payment
	for _, s := range in.Receipts {
		if s.PersonID == nil {
			receipts = append(receipts, in.mode.payments([]State{s}, Person, until)...)
			continue
		}
		if s.Outstanding.Sign() > 0 && s.Share.Sign() > 0 && !s.NextDue().After(until) {
			receipts = append(receipts, Payment{Uncounted: s.uncounted(Person), Name: s.Name, AccountID: s.AccountID, Currency: s.Currency, Due: s.NextDue(), Amount: in.mode.amount(new(big.Rat).Mul(s.Outstanding, s.Share)), Late: s.Late})
		}
	}
	estimates := in.mode.payments(in.Estimates, Person, until)
	for i := range estimates {
		estimates[i].Estimate = true
	}
	return append(receipts, estimates...)
}

// Upcoming lists signed occurrences through calendar month end, independent of preferences.
func (in Signals) Upcoming(until time.Time) []Payment {
	out := in.mode.payments(in.States, Person, until)
	for i := range out {
		out[i].Amount = new(big.Rat).Neg(out[i].Amount)
	}
	out = append(out, in.receiptsUntil(until)...)
	slices.SortStableFunc(out, func(a, b Payment) int { return a.Due.Compare(b.Due) })
	return out
}

// incomes reads the incoming payments of the spaces of a person from a day on.
func incomes(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, from time.Time, scope Scope) ([]*Charge, error) {
	params := sqlcgen.ListIncomeParams{UserID: userID, Household: scope == Household, FromDate: from.Format(time.DateOnly), MaxRows: pageRows}
	var out []*Charge
	for {
		rows, err := q.ListIncome(ctx, params)
		if err != nil {
			return nil, fmt.Errorf("list the incoming payments: %w", err)
		}
		for _, row := range rows {
			day, err := parseDay(row.BookingDate)
			if err != nil {
				return nil, err
			}
			out = append(out, &Charge{
				CategoryID: row.CategoryID, Category: row.CategoryName, CategoryKind: row.CategoryKind, ID: row.ID, AccountID: row.AccountID, SpaceID: row.SpaceID, Date: day, Amount: rat(row.Amount), Text: row.Amount,
				Restricted: row.Restricted, Paired: row.Paired, Currency: row.Currency, Party: NewParty(row.CounterpartyName, row.CounterpartyIban, row.AccountIban),
			})
		}
		if len(rows) < pageRows {
			return out, nil
		}
		last := rows[len(rows)-1]
		params.AfterDate, params.AfterID = &last.BookingDate, &last.ID
	}
}
