// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"strings"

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

func possibleDuplicate(a, b Account) bool {
	if !a.Enabled || !b.Enabled || a.Parent() == nil || b.Parent() == nil || *a.Parent() == *b.Parent() {
		return false
	}
	if a.Kind != b.Kind || a.Currency != b.Currency || a.Currency == "" || a.Currency == "XXX" {
		return false
	}
	if a.InstitutionName == nil || b.InstitutionName == nil || strings.TrimSpace(*a.InstitutionName) == "" || !strings.EqualFold(strings.TrimSpace(*a.InstitutionName), strings.TrimSpace(*b.InstitutionName)) {
		return false
	}
	if a.InstitutionCountry != nil && b.InstitutionCountry != nil && *a.InstitutionCountry != *b.InstitutionCountry {
		return false
	}
	normalize := func(v *string) string {
		if v == nil {
			return ""
		}
		return strings.ToUpper(strings.Join(strings.Fields(*v), ""))
	}
	if iban := normalize(a.Iban); iban != "" && iban == normalize(b.Iban) {
		return true
	}
	x, ok := new(big.Rat).SetString(a.Balance)
	y, valid := new(big.Rat).SetString(b.Balance)
	return ok && valid && x.Cmp(y) == 0
}

// Connected keeps disabled accounts accessible to their manager after disconnection.
func (s *Service) Connected(ctx context.Context, userID uuid.UUID) (out []Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := list(ctx, q, userID, nil, true)
		if err != nil {
			return err
		}
		out = slices.DeleteFunc(rows, func(a Account) bool { return a.ManagedBy != userID || a.Parent() == nil && a.Enabled })
		s.judge(out)
		for i, a := range out {
			for j, b := range out {
				if i != j && possibleDuplicate(a, b) {
					out[i].Counterpart = &out[j].ID
					break
				}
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
