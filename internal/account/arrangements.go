// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

func validLabel(s string) bool {
	return s != "" && s == strings.TrimSpace(s) && utf8.RuneCountInString(s) <= 200
}

func validArrangement(a gen.AccountArrangement) bool {
	if !validLabel(a.Name) || a.Groups == nil || len(a.Groups) > 1000 {
		return false
	}
	groups := map[uuid.UUID]bool{}
	buckets := map[gen.AccountGroupBucket]bool{}
	accounts := map[uuid.UUID]bool{}
	place := func(ids []uuid.UUID) bool {
		if ids == nil || len(ids) > 10000 {
			return false
		}
		for _, id := range ids {
			if accounts[id] {
				return false
			}
			accounts[id] = true
		}
		return true
	}
	for _, g := range a.Groups {
		if !validLabel(g.Name) || g.Id == uuid.Nil || groups[g.Id] || !place(g.Accounts) {
			return false
		}
		groups[g.Id] = true
		if g.Bucket != nil {
			b := *g.Bucket
			if buckets[b] || !slices.Contains([]gen.AccountGroupBucket{"daily", "savings", "investments", "loans", "other"}, b) {
				return false
			}
			buckets[b] = true
		}
	}
	return place(a.Unsorted)
}

func validSettings(v gen.AccountArrangements) bool {
	if v.Revision < 0 || v.Arrangements == nil || len(v.Arrangements) > 10 || !slices.Contains([]gen.AccountArrangementsSort{"name", "amount", "manual"}, v.Sort) {
		return false
	}
	selected := v.Sort != "manual" && slices.Contains([]string{"kind", "bank", "space"}, v.Selected)
	seen := map[uuid.UUID]bool{}
	for _, a := range v.Arrangements {
		if a.Id == uuid.Nil || seen[a.Id] || !validArrangement(a) {
			return false
		}
		seen[a.Id] = true
		selected = selected || a.Id.String() == v.Selected
	}
	return selected
}

// A household change can make a saved placement private. Remove it before returning any layout.
func filterPlacements(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, v gen.AccountArrangements, write bool) error {
	var lists []*gen.AccountPlacements
	var ids []uuid.UUID
	for i := range v.Arrangements {
		a := &v.Arrangements[i]
		lists = append(lists, &a.Unsorted)
		for j := range a.Groups {
			lists = append(lists, &a.Groups[j].Accounts)
		}
	}
	for _, list := range lists {
		ids = append(ids, *list...)
	}
	if len(ids) == 0 {
		return nil
	}
	visible, err := q.VisiblePlacements(ctx, sqlcgen.VisiblePlacementsParams{UserID: user, Ids: ids})
	if err != nil {
		return err
	}
	allowed := map[uuid.UUID]bool{}
	for _, id := range visible {
		allowed[id] = true
	}
	for _, list := range lists {
		if write {
			for _, id := range *list {
				if !allowed[id] {
					return fault.Invalid
				}
			}
		} else {
			*list = slices.DeleteFunc(*list, func(id uuid.UUID) bool { return !allowed[id] })
		}
	}
	return nil
}

// Arrangements returns only placements still visible to this person.
func (s *Service) Arrangements(ctx context.Context, user uuid.UUID) (gen.AccountArrangements, error) {
	v := gen.AccountArrangements{Selected: "kind", Sort: "name", Arrangements: []gen.AccountArrangement{}}
	err := db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		raw, err := q.ReadAccountArrangements(ctx, user)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return filterPlacements(ctx, q, user, v, false)
	})
	return v, err
}

// SaveArrangements replaces the layout only if the revision still matches.
func (s *Service) SaveArrangements(ctx context.Context, user uuid.UUID, v gen.AccountArrangements) (gen.AccountArrangements, error) {
	if !validSettings(v) {
		return v, fault.Invalid
	}
	err := db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		if err := filterPlacements(ctx, q, user, v, true); err != nil {
			return err
		}
		v.Revision++
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		var n int64
		if v.Revision == 1 {
			n, err = q.CreateAccountArrangements(ctx, sqlcgen.CreateAccountArrangementsParams{UserID: user, Settings: raw})
		} else {
			n, err = q.UpdateAccountArrangements(ctx, sqlcgen.UpdateAccountArrangementsParams{UserID: user, Settings: raw, Revision: v.Revision - 1})
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return &fault.Error{Status: 409, Code: "arrangement_conflict", Detail: "The arrangement has changed. Reload it and try again."}
		}
		return nil
	})
	return v, err
}
