// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/model"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

func (a *api) GetAiStatus(ctx context.Context, _ gen.GetAiStatusRequestObject) (gen.GetAiStatusResponseObject, error) {
	if a.Models != nil {
		st, err := a.Models.Status(ctx, userFrom(ctx).ID)
		if err != nil {
			return nil, err
		}
		out := gen.GetAiStatus200JSONResponse{Available: st.Available, Model: optional(st.Model), TokensUsed: int(st.TokensUsed), Spaces: []gen.AiSpace{}}
		if st.Available {
			n := int(st.DailyTokens)
			out.DailyTokens = &n
		}
		for _, space := range st.Spaces {
			out.Spaces = append(out.Spaces, modelSpace(space))
		}
		return out, nil
	}
	return nil, fault.AIUnavailable
}

func (a *api) SetAiEnabled(ctx context.Context, r gen.SetAiEnabledRequestObject) (gen.SetAiEnabledResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	if a.Models != nil {
		space, err := a.Models.Switch(ctx, userFrom(ctx).ID, r.Id, r.Body.Enabled, r.Body.AutoApply, r.Body.AutoApplyThreshold)
		if err != nil {
			return nil, err
		}
		return gen.SetAiEnabled200JSONResponse(modelSpace(space)), nil
	}
	return nil, fault.AIUnavailable
}

func (a *api) DismissCategorySuggestion(ctx context.Context, r gen.DismissCategorySuggestionRequestObject) (gen.DismissCategorySuggestionResponseObject, error) {
	if err := a.Suggestions.Dismiss(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DismissCategorySuggestion204Response{}, nil
}

func modelSpace(s model.Space) gen.AiSpace {
	has := s.Supplier != nil
	used := int(s.Used)
	out := gen.AiSpace{AutoApply: &s.AutoApply, AutoApplyThreshold: &s.Threshold, AutomationConfirmed: &s.AutomationConfirmed, AutomationPending: &s.AutomationPending, SpaceId: s.ID, Enabled: s.Enabled, Source: &s.Source, Model: optional(s.Model), Provider: optional(s.Provider), Destination: optional(s.Destination), SupplierId: s.Supplier, HasKey: &has, AllowOperator: &s.AllowOperator, AllowOwn: &s.AllowOwn, Revision: &s.Revision, Confirmed: &s.Confirmed, Pending: &s.Pending, TokensUsed: &used}
	if s.Limit != nil {
		limit := int(*s.Limit)
		out.DailyTokens = &limit
	}
	return out
}

func modelDraft(body *gen.AiDraft) (model.Draft, error) {
	if body == nil || !body.Action.Valid() || !body.Provider.Valid() || (body.Action == gen.Replace) != (body.Key != nil) {
		return model.Draft{}, fault.Invalid
	}
	c := ai.Credentials{Model: ai.Model{Provider: ai.Provider(body.Provider), Name: body.Model, Endpoint: body.Endpoint}}
	if body.Key != nil {
		if len(*body.Key) == 0 || len(*body.Key) > 4096 {
			return model.Draft{}, fault.Invalid
		}
		c.Key = ai.NewSecret(*body.Key)
	}
	return model.Draft{Selected: body.Action == "selected", Revision: body.Revision, Credentials: c}, nil
}

func (a *api) SaveAiModel(ctx context.Context, r gen.SaveAiModelRequestObject) (gen.SaveAiModelResponseObject, error) {
	if a.Models == nil {
		return nil, fault.AIUnavailable
	}
	d, err := modelDraft(r.Body)
	if err != nil {
		return nil, err
	}
	s, err := a.Models.Save(ctx, userFrom(ctx).ID, r.Id, d)
	if err != nil {
		return nil, err
	}
	return gen.SaveAiModel200JSONResponse(modelSpace(s)), nil
}

func (a *api) TestAiModel(ctx context.Context, r gen.TestAiModelRequestObject) (gen.TestAiModelResponseObject, error) {
	if a.Models == nil {
		return nil, fault.AIUnavailable
	}
	d, err := modelDraft(r.Body)
	if err != nil {
		return nil, err
	}
	user := userFrom(ctx).ID
	if err := a.limited(a.limits.question, user); err != nil {
		return nil, err
	}
	result, err := a.Models.Test(ctx, user, r.Id, d)
	if err != nil {
		return nil, err
	}
	return gen.TestAiModel200JSONResponse{Result: result}, nil
}

func (a *api) RemoveAiModel(ctx context.Context, r gen.RemoveAiModelRequestObject) (gen.RemoveAiModelResponseObject, error) {
	if a.Models == nil {
		return nil, fault.AIUnavailable
	}
	s, err := a.Models.Remove(ctx, userFrom(ctx).ID, r.Id, r.Params.Revision)
	if err != nil {
		return nil, err
	}
	return gen.RemoveAiModel200JSONResponse(modelSpace(s)), nil
}

func (a *api) ConfirmAiModel(ctx context.Context, r gen.ConfirmAiModelRequestObject) (gen.ConfirmAiModelResponseObject, error) {
	if a.Models == nil {
		return nil, fault.AIUnavailable
	}
	if r.Body == nil {
		return nil, fault.Invalid
	}
	s, err := a.Models.Confirm(ctx, userFrom(ctx).ID, r.Id, r.Body.Revision, r.Body.AcknowledgeAutomation != nil && *r.Body.AcknowledgeAutomation)
	if err != nil {
		return nil, err
	}
	return gen.ConfirmAiModel200JSONResponse(modelSpace(s)), nil
}

func (a *api) UndoSorting(ctx context.Context, r gen.UndoSortingRequestObject) (gen.UndoSortingResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	if err := a.Suggestions.Undo(ctx, userFrom(ctx).ID, r.Id, r.Body.RunId, r.Body.TransactionId); err != nil {
		return nil, err
	}
	return gen.UndoSorting204Response{}, nil
}
