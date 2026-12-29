// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"fmt"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/repayment"
)

func (a *api) AllocateRepayment(ctx context.Context, r gen.AllocateRepaymentRequestObject) (gen.AllocateRepaymentResponseObject, error) {
	user := userFrom(ctx).ID
	err := db.InUserTx(ctx, a.Pool, user, func(q *sqlcgen.Queries) error { return repayment.Allocate(ctx, q, user, r.Body, false) })
	return gen.AllocateRepayment204Response{}, err
}

func (a *api) UndoRepayment(ctx context.Context, r gen.UndoRepaymentRequestObject) (gen.UndoRepaymentResponseObject, error) {
	err := db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error { return repayment.Undo(ctx, q, r.Id) })
	return gen.UndoRepayment204Response{}, err
}

func (a *api) SetRepaymentExpectation(ctx context.Context, r gen.SetRepaymentExpectationRequestObject) (gen.SetRepaymentExpectationResponseObject, error) {
	err := db.InUserTx(ctx, a.Pool, userFrom(ctx).ID, func(q *sqlcgen.Queries) error { return repayment.Expect(ctx, q, r.Id, r.Body) })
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
		d := &gen.RepaymentDetails{Booked: b.Booked, Allocated: b.Allocated, Available: b.Available, PersonalAvailable: b.PersonalAvailable, Payer: b.Payer, Links: []gen.RepaymentLink{}}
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
