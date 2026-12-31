// SPDX-License-Identifier: Elastic-2.0

// Package sqlcgen provides typed database queries and streams receipt history.
package sqlcgen

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// StreamContributionReceipts keeps one ordered result open until every due is
// settled. The generated list method would collect the whole history in memory.
func (q *Queries) StreamContributionReceipts(ctx context.Context, arg ContributionReceiptsParams, apply func(ContributionReceiptsRow) bool) error {
	rows, err := q.db.Query(ctx, contributionReceipts, arg.DetailFrom, arg.Household, arg.CurrentMonth, arg.UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		row, err := pgx.RowToStructByPos[ContributionReceiptsRow](rows)
		if err != nil {
			return err
		}
		if !apply(row) {
			rows.Close()
			break
		}
	}
	return rows.Err()
}
