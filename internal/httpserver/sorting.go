// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

type sortingGroup struct {
	gen.SortingGroup
	draft   category.Proposal
	section string
	ids     []uuid.UUID
}

func (g *sortingGroup) inSection(section string) bool {
	return g.section == section || (section == "suggested" && g.section == "proposals" && g.Rule == nil)
}

type sortingReview struct {
	gen.SortingPage
	groups map[uuid.UUID]*sortingGroup
}

func (v *sortingReview) add(section string, ref uuid.UUID, label string, target *uuid.UUID, row sqlcgen.SortingRowsRow) {
	g := v.groups[ref]
	if g == nil {
		g = &sortingGroup{section: section, SortingGroup: gen.SortingGroup{Id: ref, Label: label, CategoryId: target, AppliedAt: row.AiAppliedAt}}
		v.groups[ref] = g
	}
	g.ids = append(g.ids, row.ID)
	g.Count++
	hash := sha256.Sum256([]byte(g.Version + row.ID.String() + row.UpdatedAt.UTC().Format(time.RFC3339Nano)))
	g.Version = hex.EncodeToString(hash[:])
}

func (v *sortingReview) include(row sqlcgen.SortingRowsRow, section string, space uuid.UUID) {
	if row.ProposalID != nil && (row.ProposalKind == "rule" || row.Source == "") {
		v.add("proposals", *row.ProposalID, row.CounterpartyName, nil, row)
	}
	if row.Source == "ai" && row.AiAppliedAt != nil && row.AiRunID != nil {
		recent := row.AiAppliedAt.After(v.Since) && !row.AiAppliedAt.After(v.Through)
		if recent {
			v.Recent++
		}
		if section == "runs" || (section == "recent" && recent) {
			v.add(section, *row.AiRunID, "", nil, row)
		}
		return
	}
	if row.Source != "" {
		return
	}
	kind := "unsorted"
	if row.SuggestedCategoryID != nil || row.ProposalKind == "category" {
		v.Suggested++
		kind = "suggested"
	} else {
		v.Unsorted++
	}
	if row.ProposalKind == "category" {
		return
	}
	name := strings.ToLower(strings.TrimSpace(row.CounterpartyName))
	iban := strings.ToUpper(strings.ReplaceAll(row.CounterpartyIban, " ", ""))
	identity := "name/" + name
	if iban != "" {
		identity = "iban/" + iban
	} else if name == "" {
		identity = row.ID.String()
	}
	key := fmt.Sprintf("%q/%q/%q/%q/%t/%q/%v", identity, name, strings.ToLower(strings.TrimSpace(row.Purpose)), row.Currency, row.Outgoing, row.MerchantCategoryCode, row.SuggestedCategoryID)
	digest := sha256.Sum256(append(space[:], key...))
	ref := uuid.UUID(digest[:16])
	label := row.CounterpartyName
	if label == "" {
		label = row.Purpose
	}
	v.add(kind, ref, string([]rune(label)[:min(500, len([]rune(label)))]), row.SuggestedCategoryID, row)
}

func sortingView(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, p gen.GetSortingParams, summary bool) (sortingReview, error) {
	v := sortingReview{groups: map[uuid.UUID]*sortingGroup{}}
	v.Groups = []gen.SortingGroup{}
	v.Items = []gen.Transaction{}
	if _, err := q.LockSpace(ctx, space); err != nil {
		if db.IsNoRows(err) {
			return v, fault.NotFound
		}
		return v, fmt.Errorf("lock sorting space: %w", err)
	}
	window, err := q.SortingWindow(ctx, space)
	if err != nil {
		return v, fmt.Errorf("read visit: %w", err)
	}
	v.Since, v.Through = window.SinceAt, window.ThroughAt
	if p.Since != nil && p.Through != nil && !p.Through.After(window.ThroughAt) && !p.Since.After(*p.Through) {
		v.Since, v.Through = *p.Since, *p.Through
	} else if p.Since != nil || p.Through != nil {
		return v, fault.Invalid
	}
	if summary {
		counts, err := q.SortingSummary(ctx, sqlcgen.SortingSummaryParams{SinceAt: v.Since, ThroughAt: v.Through, SpaceID: space})
		if err != nil {
			return v, fmt.Errorf("read sorting summary: %w", err)
		}
		v.Unsorted, v.Suggested, v.Recent, v.Proposals = int(counts.Unsorted), int(counts.Suggested), int(counts.Recent), int(counts.Proposals)
		return v, nil
	}
	section := ""
	if p.Section != nil {
		section = string(*p.Section)
	}
	args := sqlcgen.SortingRowsParams{SpaceID: space}
	for {
		rows, err := q.SortingRows(ctx, args)
		if err != nil {
			return v, fmt.Errorf("read sorting rows: %w", err)
		}
		for _, row := range rows {
			v.include(row, section, space)
			args.AfterID = row.ID
		}
		if len(rows) < 500 {
			break
		}
	}
	if section == "proposals" || section == "suggested" || section == "" {
		requests := sqlcgen.PendingProposalsParams{SpaceID: space}
		for {
			proposals, err := q.PendingProposals(ctx, requests)
			if err != nil {
				return v, fmt.Errorf("read proposals: %w", err)
			}
			for _, proposal := range proposals {
				requests.AfterID = proposal.ID
				g := v.groups[proposal.ID]
				if g == nil {
					continue
				}
				if json.Unmarshal(proposal.Draft, &g.draft) != nil {
					return v, fault.Invalid
				}
				g.Kind = &proposal.Kind
				g.CategoryId = proposal.TargetCategoryID
				if rule := g.draft.Rule; rule != nil {
					g.Rule = &gen.CategoryRuleInput{CategoryId: rule.CategoryID, Priority: rule.Priority, Counterparty: rule.Counterparty, CounterpartyIban: rule.CounterpartyIBAN}
				} else {
					g.Label = g.draft.Name
				}
				hash := sha256.Sum256([]byte(g.Version + proposal.UpdatedAt.UTC().Format(time.RFC3339Nano)))
				g.Version = hex.EncodeToString(hash[:])
			}
			if len(proposals) < 500 {
				break
			}
		}
	}
	for _, g := range v.groups {
		if g.section == "proposals" {
			v.Proposals++
		}
		if g.inSection(section) && (p.Cursor == nil || g.Id.String() > p.Cursor.String()) {
			v.Groups = append(v.Groups, g.SortingGroup)
		}
	}
	slices.SortFunc(v.Groups, func(a, b gen.SortingGroup) int { return strings.Compare(a.Id.String(), b.Id.String()) })
	if len(v.Groups) > 30 {
		v.Groups = v.Groups[:30]
		v.NextCursor = &v.Groups[29].Id
	}
	return v, nil
}

func (a *api) GetSorting(ctx context.Context, r gen.GetSortingRequestObject) (gen.GetSortingResponseObject, error) {
	user := userFrom(ctx).ID
	var out gen.GetSorting200JSONResponse
	err := db.InUserTx(ctx, a.Pool, user, func(q *sqlcgen.Queries) error {
		v, err := sortingView(ctx, q, r.Id, r.Params, r.Params.Section == nil)
		if err != nil {
			return err
		}
		out = gen.GetSorting200JSONResponse(v.SortingPage)
		if r.Params.Reference == nil {
			return nil
		}
		g := v.groups[*r.Params.Reference]
		if g == nil || r.Params.Section == nil || !g.inSection(string(*r.Params.Section)) {
			return fault.NotFound
		}
		out.Groups = []gen.SortingGroup{g.SortingGroup}
		out.NextCursor = nil
		ids := g.ids
		if c := r.Params.Cursor; c != nil {
			i := slices.Index(ids, *c)
			if i < 0 {
				return fault.PreviewChanged
			}
			ids = ids[i+1:]
		}
		if len(ids) > 50 {
			ids = ids[:50]
			out.NextCursor = &ids[49]
		}
		if len(ids) == 0 {
			return nil
		}
		rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: user, Ids: ids, MaxRows: 50})
		if err != nil {
			return fmt.Errorf("read transactions: %w", err)
		}
		for _, row := range rows {
			out.Items = append(out.Items, toTransaction(row))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (a *api) ReviewSorting(ctx context.Context, r gen.ReviewSortingRequestObject) (gen.ReviewSortingResponseObject, error) {
	b := r.Body
	if b == nil {
		return nil, fault.Invalid
	}
	user := userFrom(ctx).ID
	err := db.InUserTx(ctx, a.Pool, user, func(q *sqlcgen.Queries) error {
		v, err := sortingView(ctx, q, r.Id, gen.GetSortingParams{}, b.Action == "acknowledge")
		if err != nil {
			return err
		}
		if b.Action == "acknowledge" {
			if b.Through == nil || b.Through.After(v.Through) {
				return fault.Invalid
			}
			if err = q.VisitSorting(ctx, sqlcgen.VisitSortingParams{SpaceID: r.Id, Cutoff: *b.Through}); err != nil {
				return fmt.Errorf("save visit: %w", err)
			}
			return nil
		}
		if b.Id == nil || b.Version == nil {
			return fault.Invalid
		}
		g := v.groups[*b.Id]
		if g == nil || g.Version != *b.Version {
			return fault.PreviewChanged
		}
		if g.section == "proposals" {
			decision := "rejected"
			var target *uuid.UUID
			if b.Action == "approve" {
				decision = "accepted"
				version := ""
				if g.draft.Rule != nil {
					if b.Rule == nil || b.PreviewVersion == nil {
						return fault.Invalid
					}
					in := ruleInput(*b.Rule)
					g.draft.Rule = &in
					version = *b.PreviewVersion
				}
				target, err = g.draft.Approve(ctx, q, user, r.Id, g.Id, g.CategoryId, version)
				if err != nil {
					return err
				}
			} else if b.Action != "reject" {
				return fault.Invalid
			}
			n, err := q.ResolveProposal(ctx, sqlcgen.ResolveProposalParams{SpaceID: r.Id, ID: g.Id, Decision: decision})
			if err != nil {
				return fmt.Errorf("resolve proposal: %w", err)
			}
			if n != 1 {
				return fault.PreviewChanged
			}
			if err = q.UnlinkProposal(ctx, sqlcgen.UnlinkProposalParams{SpaceID: r.Id, ID: g.Id}); err != nil {
				return fmt.Errorf("unlink proposal: %w", err)
			}
			if target != nil {
				n, err = q.ReviewGroup(ctx, sqlcgen.ReviewGroupParams{SpaceID: r.Id, Ids: g.ids, Target: target})
				if err != nil {
					return fmt.Errorf("apply category: %w", err)
				}
				if n != int64(g.Count) {
					return fault.PreviewChanged
				}
			}
			return events.Announce(ctx, q, user)
		}
		target := b.CategoryId
		switch string(b.Action) {
		case "assign":
			if target == nil {
				return fault.Invalid
			}
		case "accept", "dismiss":
			if g.CategoryId == nil {
				return fault.Invalid
			}
			target = nil
			if b.Action == "accept" {
				target = g.CategoryId
			}
		default:
			return fault.Invalid
		}

		n, err := q.ReviewGroup(ctx, sqlcgen.ReviewGroupParams{SpaceID: r.Id, Ids: g.ids, Target: target})
		if err != nil {
			return fmt.Errorf("save group: %w", err)
		}
		if n != int64(g.Count) {
			return fault.PreviewChanged
		}
		return events.Announce(ctx, q, user)
	})
	if err != nil {
		return nil, err
	}
	return gen.ReviewSorting204Response{}, nil
}
