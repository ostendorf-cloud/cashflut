// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// ContributionTarget resolves a member or an unclaimed entry under the space lock.
func ContributionTarget(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, person, user *uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	var err error
	switch {
	case person != nil && user != nil:
		return nil, fault.Invalid
	case person != nil:
		id, err = q.UnclaimedEntry(ctx, sqlcgen.UnclaimedEntryParams{SpaceID: space, ID: *person})
	case user != nil:
		id, err = q.EnsureMemberEntry(ctx, sqlcgen.EnsureMemberEntryParams{SpaceID: space, UserID: *user})
	default:
		return nil, nil
	}
	if IsNoRows(err) {
		return nil, fault.Invalid
	}
	if err != nil {
		return nil, fmt.Errorf("resolve contribution target: %w", err)
	}
	return &id, nil
}
