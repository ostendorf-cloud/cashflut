// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/depot"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

func toValuation(v account.Valuation) gen.Valuation {
	out := gen.Valuation{
		Source: gen.ValuationSource(v.Source), Availability: gen.ValuationAvailability(v.Availability), Linked: v.Linked,
		AsOf: optional(v.AsOf), FetchedAt: v.FetchedAt, BrokerReadAt: v.BrokerAt, QuotedAt: v.QuotedAt, StaleReasons: []gen.StaleReason{},
	}
	for _, r := range v.Reasons {
		out.StaleReasons = append(out.StaleReasons, gen.StaleReason(r))
	}
	return out
}

func toDepotLinks(links []sqlcgen.ListDepotMappingsRow) []gen.DepotLink {
	out := make([]gen.DepotLink, 0, len(links))
	for _, l := range links {
		out = append(out, gen.DepotLink{
			AccountId: l.AccountID, AccountName: l.AccountName, Kind: gen.DepotPartKind(l.Kind), PortfolioId: l.PortfolioID,
			PartId: l.PartID, Currency: l.Currency, StartedAt: l.StartedAt, Failed: l.FailedAt != nil,
		})
	}
	return out
}

func toDepotConnection(c depot.Connection) gen.DepotConnection {
	return gen.DepotConnection{
		Id: c.ID, Provider: gen.DepotProvider(c.Provider), ClientId: c.ClientID, State: gen.DepotConnectionState(c.State),
		ErrorCode: (*gen.DepotReadError)(c.ErrorCode), Reading: c.Reading, LastAttemptAt: c.LastAttemptAt,
		LastSuccessAt: c.LastSuccessAt, NextReadAt: c.NextDueAt, RetryAt: c.RetryAt, Links: toDepotLinks(c.Links),
	}
}

func (a *api) ListDepotConnections(ctx context.Context, r gen.ListDepotConnectionsRequestObject) (gen.ListDepotConnectionsResponseObject, error) {
	rows, err := a.Depots.List(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(c depot.Connection) uuid.UUID { return c.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListDepotConnections200JSONResponse{Items: []gen.DepotConnection{}, NextCursor: next, RedirectUrl: a.Depots.RedirectURL()}
	for _, c := range rows {
		out.Items = append(out.Items, toDepotConnection(c))
	}
	return out, nil
}

func (a *api) CreateDepotConnection(ctx context.Context, r gen.CreateDepotConnectionRequestObject) (gen.CreateDepotConnectionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	c, err := a.Depots.Create(ctx, userFrom(ctx).ID, r.Body.ClientId)
	if err != nil {
		return nil, err
	}
	return gen.CreateDepotConnection201JSONResponse(toDepotConnection(c)), nil
}

func (a *api) GetDepotConnection(ctx context.Context, r gen.GetDepotConnectionRequestObject) (gen.GetDepotConnectionResponseObject, error) {
	c, err := a.Depots.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetDepotConnection200JSONResponse(toDepotConnection(c)), nil
}

func (a *api) DeleteDepotConnection(ctx context.Context, r gen.DeleteDepotConnectionRequestObject) (gen.DeleteDepotConnectionResponseObject, error) {
	if err := a.Depots.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteDepotConnection204Response{}, nil
}

func (a *api) AuthorizeDepotConnection(ctx context.Context, r gen.AuthorizeDepotConnectionRequestObject) (gen.AuthorizeDepotConnectionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	target, err := a.Depots.Authorize(ctx, userFrom(ctx).ID, r.Id, locale(string(r.Body.Locale)))
	if err != nil {
		return nil, err
	}
	return gen.AuthorizeDepotConnection200JSONResponse{AuthorizationUrl: target}, nil
}

func (a *api) SyncDepotConnection(ctx context.Context, r gen.SyncDepotConnectionRequestObject) (gen.SyncDepotConnectionResponseObject, error) {
	if err := a.Depots.Sync(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.SyncDepotConnection202Response{}, nil
}

func (a *api) ListDepotPortfolios(ctx context.Context, r gen.ListDepotPortfoliosRequestObject) (gen.ListDepotPortfoliosResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.depot, id); err != nil {
		return nil, err
	}
	rows, next, err := a.Depots.Portfolios(ctx, id, r.Id, r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListDepotPortfolios200JSONResponse{Items: []gen.DepotPortfolio{}, NextCursor: next}
	for _, p := range rows {
		portfolio := gen.DepotPortfolio{Id: p.ID, Name: p.Name, Currency: p.Currency, Brokers: p.Brokers, Parts: []gen.DepotPart{}}
		for _, x := range p.Parts {
			kind := gen.DepotPartTypeCash
			if x.ID == depot.PartSecurities {
				kind = gen.DepotPartTypeSecurities
			}
			portfolio.Parts = append(portfolio.Parts, gen.DepotPart{
				Id: x.ID, Type: kind, Name: x.Name, SubAccount: x.SubAccountName, Currency: x.Currency, Amount: optional(x.Amount),
				Positions: len(x.Positions), ExcludedByDefault: x.Excluded, LinkedAccountId: x.LinkedAccount,
			})
		}
		out.Items = append(out.Items, portfolio)
	}
	return out, nil
}

func (a *api) LinkDepotAccount(ctx context.Context, r gen.LinkDepotAccountRequestObject) (gen.LinkDepotAccountResponseObject, error) {
	id := userFrom(ctx).ID
	if r.Body == nil {
		return nil, fault.Invalid
	}
	if err := a.limited(a.limits.depot, id); err != nil {
		return nil, err
	}
	c, err := a.Depots.Link(ctx, id, r.Id, r.AccountId, depot.Target{
		PortfolioID: r.Body.PortfolioId, PartID: r.Body.PartId, Kind: string(r.Body.Kind),
	})
	if err != nil {
		return nil, err
	}
	return gen.LinkDepotAccount200JSONResponse(toDepotConnection(c)), nil
}

func (a *api) UnlinkDepotAccount(ctx context.Context, r gen.UnlinkDepotAccountRequestObject) (gen.UnlinkDepotAccountResponseObject, error) {
	if err := a.Depots.Unlink(ctx, userFrom(ctx).ID, r.Id, r.AccountId); err != nil {
		return nil, err
	}
	return gen.UnlinkDepotAccount204Response{}, nil
}

func (a *api) ListAccountPositions(ctx context.Context, r gen.ListAccountPositionsRequestObject) (gen.ListAccountPositionsResponseObject, error) {
	x, rows, err := a.Accounts.Positions(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(p sqlcgen.ListDepotPositionsRow) uuid.UUID { return p.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListAccountPositions200JSONResponse{Items: []gen.DepotPosition{}, NextCursor: next, Valuation: toValuation(x.Valuation)}
	for _, p := range rows {
		out.Items = append(out.Items, gen.DepotPosition{
			Id: p.ID, Name: p.Name, Isin: p.Isin, Currency: p.Currency, QuoteCurrency: p.QuoteCurrency, Shares: optional(p.Shares),
			PurchasePrice: optional(p.PurchasePrice), CurrentPrice: optional(p.CurrentPrice), Value: p.Value, Gain: optional(p.Gain),
			QuotedAt: p.QuotedAt,
		})
	}
	return out, nil
}
