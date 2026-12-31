// SPDX-License-Identifier: Elastic-2.0

// Package sqlcgen provides typed database queries and streams receipt history.
package sqlcgen

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// StreamContributionReceipts runs inside the report's user transaction.
// Rollback releases the cursor on error.
func (q *Queries) StreamContributionReceipts(ctx context.Context, arg ContributionReceiptsParams, apply func(ContributionReceiptsRow) bool) error {
	// sqlc resolves the CTEs in the SELECT only. Declare it once and fetch bounded batches.
	const openReceipts = "DECLARE contribution_receipts NO SCROLL CURSOR FOR " + contributionReceipts
	_, err := q.db.Exec(ctx, openReceipts, arg.DetailFrom, arg.Household, arg.CurrentMonth, arg.UserID)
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
