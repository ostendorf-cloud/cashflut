// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// minIncomes is how many payments a series of incoming payments needs before it is expected again.
const minIncomes = 3

// Signals is what the notifications of a person are computed from.
type Signals struct {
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

// Signals reads once and returns the contracts and charges of a person, and what is expected to go
// out and to come in until a day. Nothing of the income is stored.
func (s *Service) Signals(ctx context.Context, userID uuid.UUID, until time.Time) (out Signals, err error) {
	today := s.today()
	var in input
	var incoming []*Charge
	shares := map[uuid.UUID]*big.Rat{}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if in, err = s.fetch(ctx, q, userID); err != nil {
			return err
		}
		if incoming, err = incomes(ctx, q, userID, AddMonths(today, -12*historyYears)); err != nil {
			return err
		}
		accounts, err := q.ListAccounts(ctx, sqlcgen.ListAccountsParams{UserID: userID})
		if err != nil {
			return fmt.Errorf("list the accounts: %w", err)
		}
		for _, a := range accounts {
			shares[a.ID] = new(big.Rat).Quo(rat(a.MySharePercent), big.NewRat(100, 1))
		}
		return nil
	})
	if err != nil {
		return out, fmt.Errorf("read the signals: %w", err)
	}
	v, err := s.compute(ctx, in)
	if err != nil {
		return out, err
	}
	return Signals{
		States: v.states, Charges: v.charges,
		Payments: expectedPayments(v.states, Person, until),
		Income:   expectedIncome(incoming, shares, today, until),
	}, nil
}

// incomes reads the incoming payments of the spaces of a person from a day on.
func incomes(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, from time.Time) ([]*Charge, error) {
	params := sqlcgen.ListIncomeParams{UserID: userID, FromDate: from.Format(time.DateOnly), MaxRows: pageRows}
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
				ID: row.ID, AccountID: row.AccountID, SpaceID: row.SpaceID, Date: day, Amount: rat(row.Amount), Text: row.Amount,
				Currency: row.Currency, Party: NewParty(row.CounterpartyName, row.CounterpartyIban, row.AccountIban),
			})
		}
		if len(rows) < pageRows {
			return out, nil
		}
		last := rows[len(rows)-1]
		params.AfterDate, params.AfterID = &last.BookingDate, &last.ID
	}
}

// expectedIncome finds the series among the incoming payments and returns the ones that are due
// until a day, each once, also when it is overdue. A series is given up when a payment could no
// longer extend it. shares are the own part of each account.
func expectedIncome(incoming []*Charge, shares map[uuid.UUID]*big.Rat, today, until time.Time) (out []Payment) {
	for _, series := range Detect(incoming, today) {
		last, rule := series.last(), intervalRules[series.Interval]
		share := shares[last.AccountID]
		if len(series.Charges) < minIncomes || days(last.Date, today) > rule.maxDays || share == nil {
			continue
		}
		due := AddMonths(last.Date, rule.months)
		if amount := round2(new(big.Rat).Mul(last.Amount, share)); !due.After(until) && amount.Sign() > 0 {
			out = append(out, Payment{Name: last.Party.Name, AccountID: last.AccountID, Currency: last.Currency, Due: due, Amount: amount})
		}
	}
	return out
}
