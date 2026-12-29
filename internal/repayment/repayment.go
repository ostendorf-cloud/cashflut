// SPDX-License-Identifier: Elastic-2.0

// Package repayment links incoming bookings to purchases.
package repayment

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

var amount = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)

func lock(ctx context.Context, q *sqlcgen.Queries, ids []uuid.UUID) error {
	if _, err := q.LockRepaymentSpaces(ctx); err != nil {
		return fmt.Errorf("lock spaces: %w", err)
	}
	rows, err := q.LockRepaymentBookings(ctx, ids)
	if err != nil {
		return fmt.Errorf("lock bookings: %w", err)
	}
	if len(rows) != len(ids) {
		return fault.NotFound
	}
	return nil
}

// Announce refreshes only the owner for a private change.
func Announce(ctx context.Context, q *sqlcgen.Queries, user, area uuid.UUID) error {
	own, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: user, Kind: "personal"})
	if err != nil {
		return fmt.Errorf("find personal space: %w", err)
	}
	if own.ID == area {
		return events.Tell(ctx, q, user)
	}
	return events.Announce(ctx, q, user)
}

// Allocate checks both ends together after waiting for earlier changes.
func Allocate(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, in *gen.RepaymentInput, automatic bool) error {
	if in == nil || len(in.Parts) == 0 || len(in.Parts) > 50 {
		return fault.Invalid
	}
	args := sqlcgen.AllocateRepaymentParams{Area: in.SpaceId, Payment: in.PaymentId, Person: user, Automatic: automatic}
	ids := []uuid.UUID{in.PaymentId}
	seen := map[uuid.UUID]bool{}
	for _, p := range in.Parts {
		if !amount.MatchString(p.Amount) || strings.Trim(p.Amount, "0.") == "" || p.PurchaseId == in.PaymentId {
			return fault.Invalid
		}
		if !seen[p.PurchaseId] {
			ids = append(ids, p.PurchaseId)
			seen[p.PurchaseId] = true
		}
		args.Purchases = append(args.Purchases, p.PurchaseId)
		args.Amounts = append(args.Amounts, p.Amount)
	}
	if err := lock(ctx, q, ids); err != nil {
		return err
	}
	n, err := q.AllocateRepayment(ctx, args)
	if err != nil {
		return fmt.Errorf("link payment: %w", err)
	}
	if n == 0 {
		return fault.PreviewChanged
	}
	if !automatic {
		return Announce(ctx, q, user, in.SpaceId)
	}
	return nil
}

// Expect records a manual choice, including an explicit clear.
func Expect(ctx context.Context, q *sqlcgen.Queries, user, id uuid.UUID, in *gen.RepaymentExpectationInput) error {
	if in == nil || in.Payer != nil && (strings.TrimSpace(*in.Payer) == "" || utf8.RuneCountInString(*in.Payer) > 200) {
		return fault.Invalid
	}
	if err := lock(ctx, q, []uuid.UUID{id}); err != nil {
		return err
	}
	n, err := q.SetRepaymentExpectation(ctx, sqlcgen.SetRepaymentExpectationParams{Purchase: id, Area: in.SpaceId, Payer: in.Payer})
	if err != nil {
		return fmt.Errorf("save expectation: %w", err)
	}
	if n == 0 {
		return fault.PreviewChanged
	}
	return Announce(ctx, q, user, in.SpaceId)
}

// Undo releases both bookings and retains the pair for matching.
func Undo(ctx context.Context, q *sqlcgen.Queries, user, id uuid.UUID) error {
	if _, err := q.LockRepaymentSpaces(ctx); err != nil {
		return fmt.Errorf("lock spaces: %w", err)
	}
	area, err := q.UndoRepayment(ctx, id)
	if db.IsNoRows(err) {
		return fault.NotFound
	}
	if err != nil {
		return fmt.Errorf("undo payment: %w", err)
	}
	return Announce(ctx, q, user, area)
}
