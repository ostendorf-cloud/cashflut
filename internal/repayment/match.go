// SPDX-License-Identifier: Elastic-2.0

package repayment

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// exact visits at most 2^14 subsets. A second solution rules out a proposal.
func exact(target string, parts []gen.ReviewedPart) []gen.ReviewedPart {
	if len(parts) > 14 {
		return nil
	}
	left, ok := new(big.Rat).SetString(target)
	if !ok || left.Sign() <= 0 {
		return nil
	}
	values := make([]*big.Rat, len(parts))
	for i, p := range parts {
		v, ok := new(big.Rat).SetString(p.Amount)
		if !ok || v.Sign() <= 0 {
			return nil
		}
		values[i] = v
	}
	var result []gen.ReviewedPart
	ambiguous := false
	var visit func(int, []gen.ReviewedPart)
	visit = func(i int, chosen []gen.ReviewedPart) {
		if ambiguous || left.Sign() < 0 {
			return
		}
		if left.Sign() == 0 {
			ambiguous = result != nil
			result = slices.Clone(chosen)
			return
		}
		if i == len(parts) {
			return
		}
		visit(i+1, chosen)
		left.Sub(left, values[i])
		visit(i+1, append(chosen, parts[i]))
		left.Add(left, values[i])
	}
	visit(0, nil)
	if ambiguous {
		return nil
	}
	return result
}

func proposal(rows []sqlcgen.RepaymentMatchesRow) *gen.RepaymentProposal {
	r := rows[0]
	if r.PersonID == nil {
		return nil
	}
	for _, mixed := range []bool{false, true} {
		area, target := r.SpaceID, r.Available
		if mixed && len(rows) >= 15 {
			return nil
		}
		if mixed {
			area, target = *r.PersonID, r.PersonalAvailable
		}
		var parts []gen.ReviewedPart
		for _, b := range rows {
			if b.Mixed == mixed && b.PurchaseID != r.PaymentID {
				parts = append(parts, gen.ReviewedPart{PurchaseId: b.PurchaseID, Amount: b.Remaining, Recipient: b.Recipient, BookingDate: b.PurchaseDate})
			}
		}
		if found := exact(target, parts); len(found) > 0 {
			return &gen.RepaymentProposal{Id: r.PaymentID, BookingDate: r.BookingDate, Amount: target, Payer: r.Payer, PayerReference: r.PayerReference, Currency: r.Currency, Allocation: gen.ReviewedAllocation{PaymentId: r.PaymentID, SpaceId: area, Parts: found}}
		}
	}
	return nil
}

// Suggestions pages by the receipts inspected, including ones with no unique match.
func Suggestions(ctx context.Context, q *sqlcgen.Queries, args sqlcgen.RepaymentMatchesParams) (gen.RepaymentProposalList, error) {
	out := gen.RepaymentProposalList{Items: []gen.RepaymentProposal{}}
	rows, err := q.RepaymentMatches(ctx, args)
	if err != nil {
		return out, fmt.Errorf("read repayment candidates: %w", err)
	}
	var last string
	for len(rows) > 0 {
		if args.MaxRows == 1 {
			out.NextCursor = &last
			break
		}
		n := 1
		for n < len(rows) && rows[n].PaymentID == rows[0].PaymentID {
			n++
		}
		if candidate := proposal(rows[:n]); candidate != nil {
			out.Items = append(out.Items, *candidate)
		}
		last = rows[0].PaymentID.String()
		rows = rows[n:]
		args.MaxRows--
	}
	return out, nil
}

func allocation(a gen.ReviewedAllocation) gen.RepaymentInput {
	in := gen.RepaymentInput{PaymentId: a.PaymentId, SpaceId: a.SpaceId}
	for _, part := range a.Parts {
		in.Parts = append(in.Parts, gen.RepaymentPart{PurchaseId: part.PurchaseId, Amount: part.Amount})
	}
	return in
}

// Confirm rechecks the entire proposal under the booking locks.
func Confirm(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, reviewed *gen.RepaymentProposal) error {
	if reviewed == nil || reviewed.BookingDate == "" || reviewed.PayerReference == "" || reviewed.Id != reviewed.Allocation.PaymentId || len(reviewed.Allocation.Parts) == 0 || len(reviewed.Allocation.Parts) > 14 {
		return fault.Invalid
	}
	for _, part := range reviewed.Allocation.Parts {
		if part.BookingDate == "" {
			return fault.Invalid
		}
	}
	in := allocation(reviewed.Allocation)
	ids := []uuid.UUID{in.PaymentId}
	for _, p := range in.Parts {
		ids = append(ids, p.PurchaseId)
	}
	if err := lock(ctx, q, ids); err != nil {
		return err
	}
	matches, err := Suggestions(ctx, q, sqlcgen.RepaymentMatchesParams{Payment: &in.PaymentId, MaxRows: 2})
	if err != nil {
		return err
	}
	if len(matches.Items) != 1 || !sameProposal(matches.Items[0], *reviewed) {
		return fault.PreviewChanged
	}
	return Allocate(ctx, q, user, &in, false)
}

func sameProposal(a, b gen.RepaymentProposal) bool {
	return a.Id == b.Id && a.Payer == b.Payer && a.PayerReference == b.PayerReference &&
		a.BookingDate == b.BookingDate && a.Amount == b.Amount && a.Currency == b.Currency &&
		a.Allocation.SpaceId == b.Allocation.SpaceId && slices.Equal(a.Allocation.Parts, b.Allocation.Parts)
}

func validLabel(s string) bool { return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= 200 }

// Rule previews or changes an exact recipient rule while preserving manual decisions.
func Rule(ctx context.Context, q *sqlcgen.Queries, in *gen.RepaymentRule, preview bool) (int64, error) {
	if in == nil || !validLabel(in.Recipient) || in.Payer != nil && !validLabel(*in.Payer) {
		return 0, fault.Invalid
	}
	spaces, err := q.LockRepaymentSpaces(ctx)
	if err != nil {
		return 0, fmt.Errorf("lock rule space: %w", err)
	}
	if !slices.Contains(spaces, in.SpaceId) {
		return 0, fault.NotFound
	}
	if preview {
		n, err := q.PreviewRepaymentRule(ctx, sqlcgen.PreviewRepaymentRuleParams{Area: in.SpaceId, Recipient: in.Recipient})
		if err != nil {
			return 0, fmt.Errorf("preview rule: %w", err)
		}
		return n, nil
	}
	if in.Payer == nil {
		err = q.DeleteRepaymentRule(ctx, sqlcgen.DeleteRepaymentRuleParams{Area: in.SpaceId, Recipient: in.Recipient})
	} else {
		err = q.PutRepaymentRule(ctx, sqlcgen.PutRepaymentRuleParams{Area: in.SpaceId, Recipient: in.Recipient, Payer: *in.Payer})
	}
	if err != nil {
		return 0, fmt.Errorf("change repayment rule: %w", err)
	}
	return 0, applyRules(ctx, q, in.SpaceId)
}

func applyRules(ctx context.Context, q *sqlcgen.Queries, area uuid.UUID) error {
	if err := q.RemoveOldExpectations(ctx, area); err != nil {
		return fmt.Errorf("clear old expectations: %w", err)
	}
	if err := q.ApplyRepaymentRules(ctx, area); err != nil {
		return fmt.Errorf("apply repayment rules: %w", err)
	}
	return nil
}

// Sort runs with the space locked. Only payments created in this transaction qualify.
func Sort(ctx context.Context, q *sqlcgen.Queries, area uuid.UUID) error {
	if err := applyRules(ctx, q, area); err != nil {
		return err
	}
	rows, err := q.RepaymentMatches(ctx, sqlcgen.RepaymentMatchesParams{Area: &area, MaxRows: 201})
	if err != nil {
		return fmt.Errorf("match new payments: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	user := rows[0].UserID
	var matches []gen.RepaymentInput
	uses := map[uuid.UUID]int{}
	receipts := 0
	for len(rows) > 0 {
		receipts++
		if receipts > 200 {
			return nil
		}
		n := 1
		for n < len(rows) && rows[n].PaymentID == rows[0].PaymentID {
			n++
		}
		if match := proposal(rows[:n]); match != nil {
			matches = append(matches, allocation(match.Allocation))
			for _, p := range match.Allocation.Parts {
				uses[p.PurchaseId]++
			}
		}
		rows = rows[n:]
	}
	for _, input := range matches {
		if slices.ContainsFunc(input.Parts, func(p gen.RepaymentPart) bool { return uses[p.PurchaseId] > 1 }) {
			continue
		}
		err = Allocate(ctx, q, user, &input, true)
		if err != nil && !errors.Is(err, fault.PreviewChanged) {
			return err
		}
	}
	return nil
}
