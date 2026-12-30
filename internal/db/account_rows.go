// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

const accountBatch = 500

func collectRows[T any](read func(int64) ([]T, error)) ([]T, error) {
	var all []T
	for {
		rows, err := read(int64(len(all)))
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
		if len(rows) < accountBatch {
			return all, nil
		}
	}
}

// ListPersonShares reads every batch for the requested accounts.
func ListPersonShares(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, ids []uuid.UUID) ([]sqlcgen.ListPersonSharesRow, error) {
	return collectRows(func(offset int64) ([]sqlcgen.ListPersonSharesRow, error) {
		return q.ListPersonShares(ctx, sqlcgen.ListPersonSharesParams{UserID: user, Ids: ids, BatchSize: accountBatch, RowOffset: offset})
	})
}

// ListSharesOfSpaces reads every batch for the requested accounts.
func ListSharesOfSpaces(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, ids []uuid.UUID) ([]sqlcgen.ListSharesOfSpacesRow, error) {
	return collectRows(func(offset int64) ([]sqlcgen.ListSharesOfSpacesRow, error) {
		return q.ListSharesOfSpaces(ctx, sqlcgen.ListSharesOfSpacesParams{UserID: user, Ids: ids, BatchSize: accountBatch, RowOffset: offset})
	})
}
