// SPDX-License-Identifier: Elastic-2.0

package household

import (
	"bytes"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// DocumentSet locks the contracts before reading their files. Uploads take the same contract lock.
// The caller already holds the managed accounts, which excludes moving a contract in or out.
func DocumentSet(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, accountID *uuid.UUID) (sqlcgen.CountContractDocumentsGoingRow, error) {
	var empty sqlcgen.CountContractDocumentsGoingRow
	if err := q.LockDocumentParents(ctx, sqlcgen.LockDocumentParentsParams{UserID: userID, AccountID: accountID}); err != nil {
		return empty, fmt.Errorf("lock contracts: %w", err)
	}
	if err := q.LockAffectedDocuments(ctx, sqlcgen.LockAffectedDocumentsParams{UserID: userID, AccountID: accountID}); err != nil {
		return empty, fmt.Errorf("lock documents: %w", err)
	}
	return q.CountContractDocumentsGoing(ctx, sqlcgen.CountContractDocumentsGoingParams{UserID: userID, AccountID: accountID})
}

// CheckDocuments permits old clients only when there are no files to lose.
func CheckDocuments(set sqlcgen.CountContractDocumentsGoingRow, expected string) error {
	if expected == set.DocumentSet || (expected == "" && set.Documents == 0) {
		return nil
	}
	return fault.DocumentsChanged
}

func savedDocuments(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID, binding []byte, confirm bool) error {
	saved, err := q.ReadDeletionSet(ctx, id)
	if err != nil && !db.IsNoRows(err) {
		return fmt.Errorf("read deletion confirmation: %w", err)
	}
	if confirm && err == nil && !bytes.Equal(binding, saved.LinkBinding) {
		return fault.DocumentsChanged
	}
	set, err := DocumentSet(ctx, q, id, nil)
	if err != nil {
		return err
	}
	return CheckDocuments(set, saved.DocumentSet)
}

// ConfirmDocuments checks the warning at request time and again for the same confirmation link.
func ConfirmDocuments(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, expected string, binding []byte, confirm bool) error {
	return db.InUserTx(ctx, pool, id, func(q *sqlcgen.Queries) error {
		if _, err := q.LockUser(ctx, id); err != nil {
			return fmt.Errorf("lock profile: %w", err)
		}
		if err := lockDeletion(ctx, q, id); err != nil {
			return err
		}
		if confirm {
			return savedDocuments(ctx, q, id, binding, true)
		}
		set, err := DocumentSet(ctx, q, id, nil)
		if err != nil {
			return err
		}
		if err = CheckDocuments(set, expected); err != nil {
			return err
		}
		if err = q.SaveDeletionSet(ctx, sqlcgen.SaveDeletionSetParams{UserID: id, DocumentSet: set.DocumentSet, LinkBinding: binding}); err != nil {
			return fmt.Errorf("save deletion confirmation: %w", err)
		}
		return nil
	})
}
