// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Parent identifies the owner's connection while it exists.
func (a Account) Parent() *uuid.UUID {
	if a.BankConnectionID != nil {
		return a.BankConnectionID
	}
	return a.DepotConnectionID
}

// Connected keeps disabled accounts accessible to their manager after disconnection.
func (s *Service) Connected(ctx context.Context, userID uuid.UUID, after *uuid.UUID, limit int32) (out []Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := list(ctx, q, userID, nil, true, after, limit)
		if err != nil {
			return err
		}
		out = rows
		s.judge(out)
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		matches, err := q.ListCounterparts(ctx, sqlcgen.ListCounterpartsParams{UserID: userID, Ids: ids})
		if err != nil {
			return fmt.Errorf("find account counterparts: %w", err)
		}
		counterparts := make(map[uuid.UUID]uuid.UUID, len(matches))
		for _, match := range matches {
			counterparts[match.ID] = match.CounterpartID
		}
		for i, row := range rows {
			if id, ok := counterparts[row.ID]; ok {
				out[i].Counterpart = &id
			}
		}
		return nil
	})
	return out, err
}

// SetEnabled serializes with account publication and rechecks the parent under the lock.
func (s *Service) SetEnabled(ctx context.Context, userID, id uuid.UUID, parent *uuid.UUID, enabled bool) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		row, err := lock(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if row.ManagedBy != userID {
			return fault.NotFound
		}
		n, err := q.SetAccountEnabled(ctx, sqlcgen.SetAccountEnabledParams{ID: id, UserID: userID, ParentID: parent, Enabled: enabled})
		if err != nil {
			return fmt.Errorf("set account state: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Announce(ctx, q, userID)
	})
}
