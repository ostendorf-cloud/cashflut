// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

func toCategory(c sqlcgen.ListCategoriesRow) gen.Category {
	icon, color := category.Mark(c)
	i, k := gen.CategoryIcon(icon), gen.CategoryColor(color)
	return gen.Category{Icon: &i, Color: &k, Id: c.ID, SpaceId: c.SpaceID, ParentId: c.ParentID, Key: c.Key, Name: c.Name, Kind: gen.CategoryKind(c.Kind)}
}

func (a *api) ListCategories(ctx context.Context, r gen.ListCategoriesRequestObject) (gen.ListCategoriesResponseObject, error) {
	if _, _, err := page.Bounds(r.Params.Limit, r.Params.Cursor); err != nil {
		return nil, err
	}
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	result, err := a.Categories.List(ctx, userFrom(ctx).ID, r.Params.SpaceId, r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListCategories200JSONResponse{Items: []gen.Category{}, NextCursor: result.Next}
	for _, c := range result.Rows {
		item := toCategory(c)
		item.MonthCount = new(int(result.Counts[c.ID]))
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (a *api) CreateCategory(ctx context.Context, r gen.CreateCategoryRequestObject) (gen.CreateCategoryResponseObject, error) {
	if r.Body == nil || (r.Body.Icon != nil && !r.Body.Icon.Valid()) || (r.Body.Color != nil && !r.Body.Color.Valid()) {
		return nil, fault.Invalid
	}
	c, err := a.Categories.Create(ctx, userFrom(ctx).ID, category.Input{
		SpaceID: r.Body.SpaceId, ParentID: r.Body.ParentId, Kind: (*string)(r.Body.Kind), Name: r.Body.Name, Icon: (*string)(r.Body.Icon), Color: (*string)(r.Body.Color),
	})
	if err != nil {
		return nil, err
	}
	item := toCategory(c)
	item.MonthCount = new(int)
	return gen.CreateCategory201JSONResponse(item), nil
}

func (a *api) UpdateCategory(ctx context.Context, r gen.UpdateCategoryRequestObject) (gen.UpdateCategoryResponseObject, error) {
	if r.Body == nil || (r.Body.Icon != nil && !r.Body.Icon.Valid()) || (r.Body.Color != nil && !r.Body.Color.Valid()) {
		return nil, fault.Invalid
	}
	var name *string
	if json.Unmarshal(r.Body.Name, &name) != nil {
		return nil, fault.Invalid
	}
	c, err := a.Categories.Rename(ctx, userFrom(ctx).ID, r.Id, name, (*string)(r.Body.Icon), (*string)(r.Body.Color))
	if err != nil {
		return nil, err
	}
	return gen.UpdateCategory200JSONResponse(toCategory(c)), nil
}

func (a *api) DeleteCategory(ctx context.Context, r gen.DeleteCategoryRequestObject) (gen.DeleteCategoryResponseObject, error) {
	if err := a.Categories.Delete(ctx, userFrom(ctx).ID, r.Id, r.Params.ReplacementId); err != nil {
		return nil, err
	}
	return gen.DeleteCategory204Response{}, nil
}

func toRule(r sqlcgen.ListCategoryRulesRow) gen.CategoryRule {
	if r.MemberID != nil {
		r.PersonID = nil
	}
	direction := gen.CategoryRuleDirection(r.Direction)
	return gen.CategoryRule{
		PersonId: r.PersonID, UserId: r.MemberID,
		Id: r.ID, SpaceId: r.SpaceID, CategoryId: r.CategoryID, Priority: int(r.Priority),
		Counterparty: r.Counterparty, CounterpartyIban: r.CounterpartyIban, Purpose: r.Purpose,
		AmountMin: optional(r.AmountMin), AmountMax: optional(r.AmountMax), MerchantCategoryCode: r.MerchantCategoryCode,
		Direction: &direction,
	}
}

func ruleInput(b gen.CategoryRuleInput) category.RuleInput {
	return category.RuleInput{
		PersonID: b.PersonId, UserID: b.UserId, CategoryID: b.CategoryId, Priority: b.Priority,
		Counterparty: b.Counterparty, CounterpartyIBAN: b.CounterpartyIban, Purpose: b.Purpose,
		AmountMin: b.AmountMin, AmountMax: b.AmountMax, MerchantCategoryCode: b.MerchantCategoryCode, Direction: (*string)(b.Direction),
	}
}

func (a *api) ListCategoryRules(ctx context.Context, r gen.ListCategoryRulesRequestObject) (gen.ListCategoryRulesResponseObject, error) {
	rows, err := a.Categories.Rules(ctx, userFrom(ctx).ID, r.Params.SpaceId)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(x sqlcgen.ListCategoryRulesRow) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListCategoryRules200JSONResponse{Items: []gen.CategoryRule{}, NextCursor: next}
	for _, x := range rows {
		out.Items = append(out.Items, toRule(x))
	}
	return out, nil
}

func (a *api) CreateCategoryRule(ctx context.Context, r gen.CreateCategoryRuleRequestObject) (gen.CreateCategoryRuleResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	x, err := a.Categories.SaveRule(ctx, userFrom(ctx).ID, nil, ruleInput(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.CreateCategoryRule201JSONResponse(toRule(x)), nil
}

func (a *api) UpdateCategoryRule(ctx context.Context, r gen.UpdateCategoryRuleRequestObject) (gen.UpdateCategoryRuleResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	x, err := a.Categories.SaveRule(ctx, userFrom(ctx).ID, &r.Id, ruleInput(*r.Body))
	if err != nil {
		return nil, err
	}
	return gen.UpdateCategoryRule200JSONResponse(toRule(x)), nil
}

func (a *api) DeleteCategoryRule(ctx context.Context, r gen.DeleteCategoryRuleRequestObject) (gen.DeleteCategoryRuleResponseObject, error) {
	if err := a.Categories.DeleteRule(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteCategoryRule204Response{}, nil
}

func (a *api) PreviewCategoryRule(ctx context.Context, r gen.PreviewCategoryRuleRequestObject) (gen.PreviewCategoryRuleResponseObject, error) {
	b := r.Body
	if b == nil {
		return nil, fault.Invalid
	}
	limit := 50
	if b.Limit != nil {
		limit = *b.Limit
	}
	preview, err := a.Categories.Preview(ctx, userFrom(ctx).ID, b.RuleId, category.RuleInput{
		PersonID: b.PersonId, UserID: b.UserId, CategoryID: b.CategoryId, Priority: b.Priority,
		Counterparty: b.Counterparty, CounterpartyIBAN: b.CounterpartyIban, Purpose: b.Purpose,
		AmountMin: b.AmountMin, AmountMax: b.AmountMax, MerchantCategoryCode: b.MerchantCategoryCode, Direction: (*string)(b.Direction),
	}, b.Cursor, limit)
	if err != nil {
		return nil, err
	}
	out := gen.PreviewCategoryRule200JSONResponse{NextCursor: preview.NextCursor, Version: optional(preview.Version), Matched: preview.Matched, Changed: preview.Changed, Items: []gen.CategoryRuleMatch{}}
	for _, m := range preview.Items {
		out.Items = append(out.Items, gen.CategoryRuleMatch{Transaction: toTransaction(m.Transaction), Changed: m.Changed, NewCategoryId: m.NewCategoryID})
	}
	return out, nil
}

func (a *api) SetTransactionCategory(ctx context.Context, r gen.SetTransactionCategoryRequestObject) (gen.SetTransactionCategoryResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	t, err := a.Categories.Set(ctx, userFrom(ctx).ID, r.Id, r.Body.CategoryId)
	if err != nil {
		return nil, err
	}
	return gen.SetTransactionCategory200JSONResponse(toTransaction(t)), nil
}

func (a *api) ResetTransactionCategory(ctx context.Context, r gen.ResetTransactionCategoryRequestObject) (gen.ResetTransactionCategoryResponseObject, error) {
	t, err := a.Categories.Reset(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.ResetTransactionCategory200JSONResponse(toTransaction(t)), nil
}

func (a *api) GetCategoryReview(ctx context.Context, _ gen.GetCategoryReviewRequestObject) (gen.GetCategoryReviewResponseObject, error) {
	ids, err := a.Categories.Review(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return gen.GetCategoryReview200JSONResponse{CategoryIds: ids}, nil
}

func (a *api) AcknowledgeCategoryReview(ctx context.Context, _ gen.AcknowledgeCategoryReviewRequestObject) (gen.AcknowledgeCategoryReviewResponseObject, error) {
	if err := a.Categories.Acknowledge(ctx, userFrom(ctx).ID); err != nil {
		return nil, err
	}
	return gen.AcknowledgeCategoryReview204Response{}, nil
}
