// SPDX-License-Identifier: Elastic-2.0

// Package sqlcgen provides typed database queries and streams receipt history.
package sqlcgen

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// sqlc cannot resolve the CTEs inside DECLARE. FETCH limits each batch
// without rerunning the matching query or truncating a long history.
//
//go:embed receipts.sql
var openReceipts string

// ContributionReceiptsParams selects the viewer, scope and first date needing individual bookings.
type ContributionReceiptsParams struct {
	DetailFrom, CurrentMonth string
	Household                bool
	UserID                   uuid.UUID
}

// ContributionReceiptsRow represents one booking or a monthly sum with a nil booking ID.
type ContributionReceiptsRow struct {
	PersonID, AccountID                    uuid.UUID
	Currency, BookingDate, Month, Received string
	TransactionID                          uuid.UUID
	SourceIban                             string
}

// StreamContributionReceipts runs inside the report's user transaction.
// Rollback releases the cursor on error.
func (q *Queries) StreamContributionReceipts(ctx context.Context, arg ContributionReceiptsParams, apply func(ContributionReceiptsRow) bool) error {
	_, err := q.db.Exec(ctx, openReceipts, pgx.NamedArgs{
		"detail_from": arg.DetailFrom, "current_month": arg.CurrentMonth,
		"household": arg.Household, "user_id": arg.UserID,
	})
	if err != nil {
		return fmt.Errorf("open receipt cursor: %w", err)
	}
	for {
		rows, err := q.db.Query(ctx, "FETCH FORWARD 10000 FROM contribution_receipts")
		if err != nil {
			return fmt.Errorf("fetch receipts: %w", err)
		}
		more := false
		for rows.Next() {
			row, err := pgx.RowToStructByPos[ContributionReceiptsRow](rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("decode receipt: %w", err)
			}
			more = apply(row)
			if !more {
				break
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read receipt batch: %w", err)
		}
		if !more {
			break
		}
	}
	if _, err := q.db.Exec(ctx, "CLOSE contribution_receipts"); err != nil {
		return fmt.Errorf("close receipt cursor: %w", err)
	}
	return nil
}
