// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

func toRecipientGroups(rows []sqlcgen.RecipientGroupsRow) []gen.RecipientGroup {
	groups := []gen.RecipientGroup{}
	for _, r := range rows {
		if len(groups) == 0 || groups[len(groups)-1].Id != r.ID {
			groups = append(groups, gen.RecipientGroup{Id: r.ID, Name: r.Name, Aliases: []gen.RecipientAlias{}})
		}
		if r.AliasID != nil {
			g := &groups[len(groups)-1]
			g.Aliases = append(g.Aliases, gen.RecipientAlias{Id: *r.AliasID, Kind: gen.RecipientAliasKind(r.Kind), Value: r.Value})
		}
	}
	return groups
}

func (a *api) ListRecipientGroups(ctx context.Context, _ gen.ListRecipientGroupsRequestObject) (gen.ListRecipientGroupsResponseObject, error) {
	user := userFrom(ctx).ID
	leave, err := a.turn(ctx, a.limits.statistics, user)
	if err != nil {
		return nil, err
	}
	defer leave()
	rows, err := a.Statistics.Groups(ctx, user)
	if err != nil {
		return nil, err
	}
	return gen.ListRecipientGroups200JSONResponse{Items: toRecipientGroups(rows)}, nil
}

func (a *api) saveRecipientGroup(ctx context.Context, id *uuid.UUID, body *gen.RecipientGroupInput) (gen.RecipientGroup, error) {
	if body == nil {
		return gen.RecipientGroup{}, fault.Invalid
	}
	change := statistics.GroupChange{Name: body.Name}
	if body.Add != nil {
		for _, seed := range *body.Add {
			change.Add = append(change.Add, statistics.Seed{Transaction: seed.TransactionId, Kind: string(seed.Kind)})
		}
	}
	if body.Remove != nil {
		change.Remove = *body.Remove
	}
	user := userFrom(ctx).ID
	leave, err := a.turn(ctx, a.limits.statistics, user)
	if err != nil {
		return gen.RecipientGroup{}, err
	}
	defer leave()
	rows, err := a.Statistics.SaveGroup(ctx, user, id, change)
	if err != nil {
		return gen.RecipientGroup{}, err
	}
	return toRecipientGroups(rows)[0], nil
}

func (a *api) CreateRecipientGroup(ctx context.Context, r gen.CreateRecipientGroupRequestObject) (gen.CreateRecipientGroupResponseObject, error) {
	g, err := a.saveRecipientGroup(ctx, nil, r.Body)
	return gen.CreateRecipientGroup201JSONResponse(g), err
}

func (a *api) UpdateRecipientGroup(ctx context.Context, r gen.UpdateRecipientGroupRequestObject) (gen.UpdateRecipientGroupResponseObject, error) {
	g, err := a.saveRecipientGroup(ctx, &r.Id, r.Body)
	return gen.UpdateRecipientGroup200JSONResponse(g), err
}

func (a *api) DeleteRecipientGroup(ctx context.Context, r gen.DeleteRecipientGroupRequestObject) (gen.DeleteRecipientGroupResponseObject, error) {
	return gen.DeleteRecipientGroup204Response{}, a.Statistics.Ungroup(ctx, userFrom(ctx).ID, r.Id)
}

func (a *api) GetRecipient(ctx context.Context, r gen.GetRecipientRequestObject) (gen.GetRecipientResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	user := userFrom(ctx).ID
	leave, err := a.turn(ctx, a.limits.statistics, user)
	if err != nil {
		return nil, err
	}
	defer leave()
	p := r.Params
	report, err := a.Statistics.Recipient(ctx, user, r.Id, statistics.Filter{ReportEUR: p.Reporting != nil, View: string(p.View), Currency: p.Currency, Figure: string(p.Side), From: p.From, To: p.To, Limit: p.Limit, Cursor: p.Cursor})
	if err != nil {
		return nil, err
	}
	out := gen.GetRecipient200JSONResponse{Name: report.Name, GroupId: report.Group, Months: []gen.RecipientMonth{}, Payments: gen.StatisticsTransactionList{Items: []gen.StatisticsTransaction{}, NextCursor: report.Next}}
	for _, m := range report.Months {
		if p.Reporting != nil {
			count := int(m.ExcludedBookings)
			out.ExcludedBookings = &count
		}
		out.Total, out.Count, out.Average = m.Overall, int(m.Payments), optional(m.Average)
		if m.Total == "" {
			continue
		}
		if m.Eligible {
			out.AverageMonths++
		}
		out.Months = append(out.Months, gen.RecipientMonth{Month: m.Month, Eligible: m.Eligible, Total: m.Total})
	}
	for _, item := range report.Payments {
		out.Payments.Items = append(out.Payments.Items, gen.StatisticsTransaction{Transaction: toTransaction(item.Transaction), CountedAmount: item.Counted, CountedEur: optional(item.CountedEUR)})
	}
	return out, nil
}
