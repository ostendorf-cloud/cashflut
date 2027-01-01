// SPDX-License-Identifier: Elastic-2.0

package statistics

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// NetWorthAccount is what an account counts in the chosen month. Net is empty when no balance is
// known.
type NetWorthAccount struct {
	ID uuid.UUID
	sqlcgen.ListBalanceCourseRow
	Valuation account.Valuation
}

// NetWorthCurrency holds what is owned and owed in one currency.
type NetWorthCurrency struct {
	Currency string
	// Months holds only the months with a known balance, oldest first.
	Months []sqlcgen.ListBalanceCourseRow
	// Accounts are those of the chosen month.
	Accounts []NetWorthAccount
	// Missing and Stale count the accounts of the chosen month without a known balance and with an
	// old one, also when the month has no sum.
	Missing, Stale int32
}

// NetWorth returns the net worth of a month and of the 12 before it or all history, ordered by currency. A currency
// without any known balance in these months is in missing, without any figure.
func (s *Service) NetWorth(ctx context.Context, userID uuid.UUID, view, month string, all bool) (known, missing []NetWorthCurrency, err error) {
	return s.WorthReport(ctx, userID, view, month, all, false)
}

// WorthReport reconstructs balances in their account currency before valuing each point.
func (s *Service) WorthReport(ctx context.Context, userID uuid.UUID, view, month string, all, reportEUR bool) (known, missing []NetWorthCurrency, err error) {
	day, err := firstDay(month)
	if err != nil {
		return nil, nil, err
	}
	var rows []sqlcgen.ListBalanceCourseRow
	err = db.InUserReport(ctx, s.pool, userID, func(q *sqlcgen.Queries) (err error) {
		if err := checkView(ctx, q, userID, view); err != nil {
			return err
		}
		rows, err = s.course(ctx, q, userID, view, day, all, reportEUR)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return netWorth(rows, month)
}

// netWorth groups the rows by currency. They come ordered by currency and month, and the total of a
// month before its accounts.
func netWorth(rows []sqlcgen.ListBalanceCourseRow, month string) (known, missing []NetWorthCurrency, err error) {
	var current NetWorthCurrency
	keep := func() {
		switch {
		case len(current.Months) > 0:
			known = append(known, current)
		case current.Missing > 0:
			missing = append(missing, current)
		}
	}
	for _, row := range rows {
		if row.Currency != current.Currency {
			keep()
			current = NetWorthCurrency{Currency: row.Currency}
		}
		if row.AccountID != "" {
			id, err := uuid.Parse(row.AccountID)
			if err != nil {
				return nil, nil, fmt.Errorf("read the ID of an account: %w", err)
			}
			day, err := time.Parse(time.DateOnly, row.Day)
			if err != nil {
				return nil, nil, fmt.Errorf("read the day of a balance: %w", err)
			}
			current.Accounts = append(current.Accounts, NetWorthAccount{ID: id, ListBalanceCourseRow: row, Valuation: account.Judge(account.ValuationInput{
				Known: row.Net != "", FromDepot: row.FromDepot, Linked: row.DepotLinked, Failed: row.DepotFailed, ValuedOn: row.ValuedOn,
				FetchedAt: row.FetchedAt, BrokerAt: row.BrokerAt, QuotedAt: row.QuotedAt,
			}, day)})
			continue
		}
		if row.Month == month {
			current.Missing, current.Stale = row.AccountsMissing, row.AccountsStale
		}
		if row.Net != "" {
			current.Months = append(current.Months, row)
		}
	}
	keep()
	return known, missing, nil
}
