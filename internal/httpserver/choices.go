// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

func toLink(link *contract.Link) *gen.RecurringLink {
	if link == nil {
		return nil
	}
	out := &gen.RecurringLink{Explicit: link.Explicit, Income: link.Income, Active: link.Reason == "", DueOn: contractDay(link.Due), Name: optional(link.Name), Reason: (*gen.RecurringLinkReason)(optional(link.Reason))}
	if link.HistoryUnavailable {
		out.HistoryUnavailable = &link.HistoryUnavailable
	}
	if link.Target != uuid.Nil {
		out.TargetId = &link.Target
	}
	return out
}

func (a *api) GetPaymentOptions(ctx context.Context, r gen.GetPaymentOptionsRequestObject) (gen.GetPaymentOptionsResponseObject, error) {
	user := userFrom(ctx).ID
	leave, err := a.compute(ctx, user)
	if err != nil {
		return nil, err
	}
	defer leave()
	opts, err := a.Contracts.Options(ctx, user, r.Id)
	if err != nil {
		return nil, err
	}
	out := gen.GetPaymentOptions200JSONResponse{Items: []gen.PaymentCandidate{}, Income: opts.Income, Interval: (*gen.PaymentOptionsInterval)(optional(string(opts.Interval)))}
	for _, c := range opts.Candidates {
		out.Items = append(out.Items, gen.PaymentCandidate{Id: c.ID, Name: c.Name, AccountId: c.AccountID, Amount: c.Amount, DueOn: c.Due.Format(time.DateOnly), Matches: c.Matches})
	}
	return out, nil
}

func (a *api) SetPaymentChoice(ctx context.Context, r gen.SetPaymentChoiceRequestObject) (gen.SetPaymentChoiceResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	user := userFrom(ctx).ID
	leave, err := a.compute(ctx, user)
	if err != nil {
		return nil, err
	}
	defer leave()
	if err = a.Contracts.Choose(ctx, user, r.Id, contract.Choice{Target: r.Body.TargetId, Recipient: r.Body.DocumentRecipientId, Due: r.Body.DueOn, Future: r.Body.Future}); err != nil {
		return nil, err
	}
	return gen.SetPaymentChoice204Response{}, nil
}

func (a *api) ListRecurringPayments(ctx context.Context, r gen.ListRecurringPaymentsRequestObject) (gen.ListRecurringPaymentsResponseObject, error) {
	user := userFrom(ctx).ID
	leave, err := a.compute(ctx, user)
	if err != nil {
		return nil, err
	}
	defer leave()
	rows, next, err := a.Contracts.Payments(ctx, user, r.Id, r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListRecurringPayments200JSONResponse{Items: []gen.Transaction{}, NextCursor: next}
	for _, row := range rows {
		out.Items = append(out.Items, toTransaction(row))
	}
	return out, nil
}
