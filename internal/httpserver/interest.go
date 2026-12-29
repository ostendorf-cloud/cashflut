// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/interest"
)

func toAccountInterest(v interest.AccountView) gen.AccountInterest {
	out := gen.AccountInterest{Terms: []gen.InterestTerm{}, Payouts: []gen.InterestPayoutEstimate{}}
	for _, p := range v.Payouts {
		out.Payouts = append(out.Payouts, gen.InterestPayoutEstimate{Scope: p.Scope, Gross: p.Gross, Tax: p.Tax, Net: p.Net})
	}
	for _, t := range v.Terms {
		out.Terms = append(out.Terms, gen.InterestTerm{
			Id: t.ID, ValidFrom: t.ValidFrom, Rate: t.Rate, Payout: gen.InterestPayout(t.Payout),
			EndsOn: t.EndsOn, AmountLimit: t.AmountLimit, BaseRate: t.BaseRate,
		})
	}
	if c := v.Current; c != nil {
		out.Current = &gen.InterestCurrent{
			TermId: c.TermID, Rate: c.Rate, Payout: gen.InterestPayout(c.Payout),
			ValidFrom: c.ValidFrom, EndsOn: c.EndsOn, AmountLimit: c.AmountLimit, BaseRate: c.BaseRate,
		}
	}
	if y := v.Year; y != nil {
		out.Year = &gen.InterestYear{From: y.From, Earned: y.Earned, Expected: y.Expected}
	}
	if s := v.Suggestion; s != nil {
		out.Suggestion = &gen.InterestSuggestion{
			Rate: s.Rate, Payout: gen.InterestPayout(s.Payout), ValidFrom: s.ValidFrom, Payments: s.Payments,
		}
	}
	return out
}

func fromInterestInput(b *gen.InterestTermInput) interest.Input {
	return interest.Input{
		ValidFrom: b.ValidFrom, Rate: b.Rate, Payout: string(b.Payout),
		EndsOn: b.EndsOn, AmountLimit: b.AmountLimit, BaseRate: b.BaseRate,
	}
}

func (a *api) GetAccountInterest(ctx context.Context, r gen.GetAccountInterestRequestObject) (gen.GetAccountInterestResponseObject, error) {
	v, err := a.Interests.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetAccountInterest200JSONResponse(toAccountInterest(v)), nil
}

func (a *api) CreateInterestTerm(ctx context.Context, r gen.CreateInterestTermRequestObject) (gen.CreateInterestTermResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	v, err := a.Interests.Create(ctx, userFrom(ctx).ID, r.Id, fromInterestInput(r.Body))
	if err != nil {
		return nil, err
	}
	return gen.CreateInterestTerm201JSONResponse(toAccountInterest(v)), nil
}

func (a *api) UpdateInterestTerm(ctx context.Context, r gen.UpdateInterestTermRequestObject) (gen.UpdateInterestTermResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	v, err := a.Interests.Update(ctx, userFrom(ctx).ID, r.Id, r.TermId, fromInterestInput(r.Body))
	if err != nil {
		return nil, err
	}
	return gen.UpdateInterestTerm200JSONResponse(toAccountInterest(v)), nil
}

func (a *api) DeleteInterestTerm(ctx context.Context, r gen.DeleteInterestTermRequestObject) (gen.DeleteInterestTermResponseObject, error) {
	if err := a.Interests.Delete(ctx, userFrom(ctx).ID, r.Id, r.TermId); err != nil {
		return nil, err
	}
	return gen.DeleteInterestTerm204Response{}, nil
}

func taxSettings(v interest.TaxSettings) gen.InterestTaxSettings {
	return gen.InterestTaxSettings{Enabled: &v.Enabled, Rate: v.Rate, AnnualAllowance: v.AnnualAllowance, RemainingAllowance: v.RemainingAllowance, RemainingYear: v.RemainingYear}
}

func (a *api) GetInterestTaxSettings(ctx context.Context, r gen.GetInterestTaxSettingsRequestObject) (gen.GetInterestTaxSettingsResponseObject, error) {
	v, err := a.Interests.Tax(ctx, userFrom(ctx).ID, r.Id, nil)
	if err != nil {
		return nil, err
	}
	return gen.GetInterestTaxSettings200JSONResponse(taxSettings(v)), nil
}

func (a *api) PutInterestTaxSettings(ctx context.Context, r gen.PutInterestTaxSettingsRequestObject) (gen.PutInterestTaxSettingsResponseObject, error) {
	b := r.Body
	if b == nil || b.Enabled == nil {
		return nil, fault.Invalid
	}
	v, err := a.Interests.Tax(ctx, userFrom(ctx).ID, r.Id, &interest.TaxSettings{Enabled: *b.Enabled, Rate: b.Rate, AnnualAllowance: b.AnnualAllowance, RemainingAllowance: b.RemainingAllowance, RemainingYear: b.RemainingYear})
	if err != nil {
		return nil, err
	}
	return gen.PutInterestTaxSettings200JSONResponse(taxSettings(v)), nil
}
