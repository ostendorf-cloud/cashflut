// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/repayment"
)

func (a *api) AllocateRepayment(ctx context.Context, r gen.AllocateRepaymentRequestObject) (gen.AllocateRepaymentResponseObject, error) {
	user := userFrom(ctx).ID
	err := db.InUserTx(ctx, a.Pool, user, func(q *sqlcgen.Queries) error { return repayment.Allocate(ctx, q, user, r.Body, false) })
	return gen.AllocateRepayment204Response{}, err
}

func (a *api) UndoRepayment(ctx context.Context, r gen.UndoRepaymentRequestObject) (gen.UndoRepaymentResponseObject, error) {
	err := db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error { return repayment.Undo(ctx, q, userFrom(ctx).ID, r.Id) })
	return gen.UndoRepayment204Response{}, err
}

func (a *api) SetRepaymentExpectation(ctx context.Context, r gen.SetRepaymentExpectationRequestObject) (gen.SetRepaymentExpectationResponseObject, error) {
	err := db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error { return repayment.Expect(ctx, q, userFrom(ctx).ID, r.Id, r.Body) })
	return gen.SetRepaymentExpectation204Response{}, err
}

func (a *api) repaymentDetails(ctx context.Context, t *gen.Transaction) error {
	user := userFrom(ctx).ID
	return db.InUserTx(ctx, a.Pool, user, func(q *sqlcgen.Queries) error {
		b, err := q.RepaymentDetails(ctx, sqlcgen.RepaymentDetailsParams{Booking: t.Id, Person: user})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("read repayment balances: %w", err)
		}
		d := &gen.RepaymentDetails{NeedsReview: &b.NeedsReview, Booked: b.Booked, Allocated: b.Allocated, Available: b.Available, PersonalAvailable: b.PersonalAvailable, Payer: b.Payer, Links: []gen.RepaymentLink{}}
		links, err := q.RepaymentLinks(ctx, t.Id)
		if err != nil {
			return fmt.Errorf("read repayment links: %w", err)
		}
		for _, l := range links {
			d.Links = append(d.Links, gen.RepaymentLink{Id: l.ID, TransactionId: l.TransactionID, SpaceId: l.SpaceID, Amount: l.Amount, BookingDate: l.BookingDate, Source: l.Source})
		}
		t.Repayment = d
		return nil
	})
}

func (a *api) ConfirmRepayment(ctx context.Context, r gen.ConfirmRepaymentRequestObject) (gen.ConfirmRepaymentResponseObject, error) {
	user := userFrom(ctx).ID
	err := db.InUserTx(ctx, a.Pool, user, func(q *sqlcgen.Queries) error { return repayment.Confirm(ctx, q, user, r.Body) })
	return gen.ConfirmRepayment204Response{}, err
}

func (a *api) SetRepaymentRule(ctx context.Context, r gen.SetRepaymentRuleRequestObject) (gen.SetRepaymentRuleResponseObject, error) {
	err := db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error {
		if _, err := repayment.Rule(ctx, q, r.Body, false); err != nil {
			return err
		}
		return repayment.Announce(ctx, q, userFrom(ctx).ID, r.Body.SpaceId)
	})
	return gen.SetRepaymentRule204Response{}, err
}

func (a *api) PreviewRepaymentRule(ctx context.Context, r gen.PreviewRepaymentRuleRequestObject) (gen.PreviewRepaymentRuleResponseObject, error) {
	var out gen.PreviewRepaymentRule200JSONResponse
	err := db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error {
		n, err := repayment.Rule(ctx, q, r.Body, true)
		out.Count = int(n)
		return err
	})
	return out, err
}

func (a *api) SetRepaymentPayer(ctx context.Context, r gen.SetRepaymentPayerRequestObject) (gen.SetRepaymentPayerResponseObject, error) {
	in := r.Body
	if in == nil || strings.TrimSpace(in.Payer) == "" || utf8.RuneCountInString(in.Payer) > 200 {
		return nil, fault.Invalid
	}
	err := db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error {
		spaces, err := q.LockRepaymentSpaces(ctx)
		if err != nil {
			return fmt.Errorf("lock payer space: %w", err)
		}
		if !slices.Contains(spaces, in.SpaceId) {
			return fault.NotFound
		}
		n, err := q.ChangeRepaymentPayer(ctx, sqlcgen.ChangeRepaymentPayerParams{Area: in.SpaceId, Payer: in.Payer, Enabled: in.Enabled})
		if err != nil {
			return fmt.Errorf("change payer: %w", err)
		}
		if n == 0 {
			return fault.PreviewChanged
		}
		return repayment.Announce(ctx, q, userFrom(ctx).ID, in.SpaceId)
	})
	return gen.SetRepaymentPayer204Response{}, err
}

func repaymentPage(limit *int, cursor *string) (int32, uuid.UUID, error) {
	n, err := page.Limit(limit)
	if err != nil || n < 1 || n > page.MaxLimit {
		return 0, uuid.Nil, fault.Invalid
	}
	var after uuid.UUID
	if cursor != nil {
		after, err = uuid.Parse(*cursor)
		if err != nil {
			return 0, uuid.Nil, fault.Invalid
		}
	}
	return int32(n + 1), after, nil
}

func (a *api) ListRepaymentSuggestions(ctx context.Context, r gen.ListRepaymentSuggestionsRequestObject) (gen.ListRepaymentSuggestionsResponseObject, error) {
	n, after, err := repaymentPage(r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var out gen.RepaymentProposalList
	err = db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error {
		var err error
		out, err = repayment.Suggestions(ctx, q, sqlcgen.RepaymentMatchesParams{AfterID: after, MaxRows: n})
		return err
	})
	return gen.ListRepaymentSuggestions200JSONResponse(out), err
}

func toRepaymentSetting(row sqlcgen.RepaymentSettingsRow) gen.RepaymentSetting {
	return gen.RepaymentSetting{Id: row.ID, SpaceId: row.SpaceID, Payer: row.Payer, Enabled: row.Enabled, Recipient: optional(row.Recipient), Confirmations: int(row.Confirmations)}
}

func (a *api) ListRepaymentSettings(ctx context.Context, r gen.ListRepaymentSettingsRequestObject) (gen.ListRepaymentSettingsResponseObject, error) {
	n, after, err := repaymentPage(r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListRepaymentSettings200JSONResponse{Items: []gen.RepaymentSetting{}}
	err = db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error {
		rows, err := q.RepaymentSettings(ctx, sqlcgen.RepaymentSettingsParams{AfterID: after, MaxRows: n})
		if err != nil {
			return fmt.Errorf("list settings: %w", err)
		}
		if len(rows) == int(n) {
			out.NextCursor = optional(rows[n-2].ID.String())
			rows = rows[:n-1]
		}
		for _, row := range rows {
			out.Items = append(out.Items, toRepaymentSetting(row))
		}
		return nil
	})
	return out, err
}

func (a *api) ListOpenPurchases(ctx context.Context, r gen.ListOpenPurchasesRequestObject) (gen.ListOpenPurchasesResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	n, err := page.Limit(r.Params.Limit)
	if err != nil || n < 1 || n > page.MaxLimit {
		return nil, fault.Invalid
	}
	user := userFrom(ctx).ID
	args := sqlcgen.ListOpenPurchasesParams{ReportEur: r.Params.Reporting != nil, Person: user, Day: "0001-01-01", MaxRows: int32(n + 1)}
	if r.Params.Cursor != nil {
		args.Day, args.AfterID, err = page.ParseDated(*r.Params.Cursor)
		if err != nil {
			return nil, fault.Invalid
		}
	}
	out := gen.ListOpenPurchases200JSONResponse{Items: []gen.OpenPurchase{}, Totals: []gen.RepaymentTotal{}}
	err = db.InUserReport(ctx, a.Pool, user, func(q *sqlcgen.Queries) error {
		rows, err := q.ListOpenPurchases(ctx, args)
		if err != nil {
			return fmt.Errorf("list open purchases: %w", err)
		}
		if len(rows) > n {
			out.NextCursor = optional(page.Dated(rows[n-1].BookingDate, rows[n-1].ID))
			rows = rows[:n]
		}
		for _, v := range rows {
			out.Items = append(out.Items, gen.OpenPurchase{BookedEur: optional(v.BookedEur), RemainingEur: optional(v.RemainingEur), Id: v.ID, SpaceId: v.SpaceID, BookingDate: v.BookingDate, AgeDays: int(v.AgeDays), Currency: v.Currency, Booked: v.Booked, Remaining: v.Remaining, Recipient: v.Recipient, Payer: v.Payer})
		}
		totals, err := q.OutstandingTotals(ctx, sqlcgen.OutstandingTotalsParams{Person: user, ReportEur: r.Params.Reporting != nil})
		if err != nil {
			return fmt.Errorf("sum purchases: %w", err)
		}
		if r.Params.Reporting != nil {
			n := 0
			out.ExcludedBookings = &n
		}
		for _, v := range totals {
			if out.ExcludedBookings != nil {
				*out.ExcludedBookings += int(v.Excluded)
			}
			if v.Amount == "" {
				continue
			}
			out.Totals = append(out.Totals, gen.RepaymentTotal{Currency: v.Currency, Amount: v.Amount})
		}
		return nil
	})
	return out, err
}
