// SPDX-License-Identifier: Elastic-2.0

package statistics

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

const (
	maxRecipientGroups  = 100
	maxRecipientAliases = 200
)

// Seed selects the name or IBAN of a visible transaction.
type Seed struct {
	Transaction uuid.UUID
	Kind        string
}

// GroupChange keeps hidden aliases untouched on rename.
type GroupChange struct {
	Name   string
	Add    []Seed
	Remove []uuid.UUID
}

func seed(ctx context.Context, q *sqlcgen.Queries, user, id uuid.UUID) (sqlcgen.RecipientSeedRow, error) {
	row, err := q.RecipientSeed(ctx, sqlcgen.RecipientSeedParams{UserID: user, ID: id})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	return row, err
}

// Groups includes only aliases backed by currently visible transactions.
func (s *Service) Groups(ctx context.Context, user uuid.UUID) (rows []sqlcgen.RecipientGroupsRow, err error) {
	err = db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		var e error
		rows, e = q.RecipientGroups(ctx, sqlcgen.RecipientGroupsParams{UserID: user})
		return e
	})
	return rows, err
}

// SaveGroup creates a group or edits just the selected members of an existing group.
func (s *Service) SaveGroup(ctx context.Context, user uuid.UUID, id *uuid.UUID, change GroupChange) (rows []sqlcgen.RecipientGroupsRow, err error) {
	name := strings.TrimSpace(change.Name)
	if name == "" || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > 100 || len(change.Add) > 100 || len(change.Remove) > 100 || id == nil && (len(change.Add) == 0 || len(change.Remove) > 0) {
		return nil, fault.Invalid
	}
	err = db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		if _, e := q.LockUser(ctx, user); e != nil {
			return e
		}
		if id == nil {
			created, e := q.CreateRecipientGroup(ctx, sqlcgen.CreateRecipientGroupParams{UserID: user, Name: name})
			if e != nil {
				return e
			}
			id = &created
		} else {
			n, e := q.RenameRecipientGroup(ctx, sqlcgen.RenameRecipientGroupParams{UserID: user, ID: *id, Name: name})
			if e != nil {
				return e
			}
			if n == 0 {
				return fault.NotFound
			}
			if e = q.RemoveRecipientAliases(ctx, sqlcgen.RemoveRecipientAliasesParams{UserID: user, GroupID: *id, Ids: change.Remove}); e != nil {
				return e
			}
		}
		seen := map[string]bool{}
		for _, add := range change.Add {
			row, e := seed(ctx, q, user, add.Transaction)
			if e != nil {
				return e
			}
			value := row.NormalizedName
			if add.Kind == "iban" {
				value = row.Iban
			} else if add.Kind != "name" {
				return fault.Invalid
			}
			if value == "" || len(value) > 2000 {
				return fault.Invalid
			}
			if seen[add.Kind+":"+value] {
				continue
			}
			seen[add.Kind+":"+value] = true
			n, e := q.AddRecipientAlias(ctx, sqlcgen.AddRecipientAliasParams{UserID: user, GroupID: *id, Kind: add.Kind, Value: value})
			if e != nil {
				return e
			}
			if n == 0 {
				return fault.Invalid
			}
		}
		counts, e := q.RecipientGroupCounts(ctx, user)
		if e != nil {
			return e
		}
		if counts.GroupsCount > maxRecipientGroups || counts.AliasesCount > maxRecipientAliases {
			return fault.LimitReached
		}
		rows, e = q.RecipientGroups(ctx, sqlcgen.RecipientGroupsParams{UserID: user, GroupID: id})
		if e != nil {
			return e
		}
		return events.Tell(ctx, q, user)
	})
	return rows, err
}

// Ungroup removes a personal grouping without changing any booking.
func (s *Service) Ungroup(ctx context.Context, user, id uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		n, err := q.DeleteRecipientGroup(ctx, sqlcgen.DeleteRecipientGroupParams{UserID: user, ID: id})
		if err != nil {
			return err
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Tell(ctx, q, user)
	})
}

// Recipient holds the counted course and a page of the payments behind it.
type Recipient struct {
	Name     string
	Group    *uuid.UUID
	Months   []sqlcgen.RecipientCourseRow
	Payments []Item
	Next     *string
}

// Recipient resolves the seed under the viewer's policies, then applies the same filters to sums and rows.
func (s *Service) Recipient(ctx context.Context, user, id uuid.UUID, f Filter) (out Recipient, err error) {
	p, limit, err := f.params(user)
	if err != nil || len(p.Sides) != 1 {
		return out, fault.Invalid
	}
	from, _ := time.Parse(time.DateOnly, p.FromMonth)
	if p.ToMonth >= from.AddDate(0, 120, 0).Format(time.DateOnly) {
		return out, fault.Invalid
	}
	err = db.InUserReport(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		if e := checkView(ctx, q, user, f.View); e != nil {
			return e
		}
		row, e := seed(ctx, q, user, id)
		if e != nil {
			return e
		}
		out.Name, out.Group = row.Label, row.GroupID
		out.Months, e = q.RecipientCourse(ctx, sqlcgen.RecipientCourseParams{ReportEur: f.ReportEUR, UserID: user, View: p.View, Currency: p.Currency, Side: f.Figure, IdentityKey: row.IdentityKey, FromMonth: p.FromMonth, ToMonth: p.ToMonth, CurrentMonth: s.now().UTC().Format("2006-01") + "-01"})
		if e != nil {
			return e
		}
		payments, e := q.ListRecipientPayments(ctx, sqlcgen.ListRecipientPaymentsParams{ReportEur: f.ReportEUR, UserID: user, View: p.View, Currency: p.Currency, Side: f.Figure, IdentityKey: row.IdentityKey, FromMonth: p.FromMonth, ToMonth: p.ToMonth, AfterDate: p.AfterDate, AfterID: p.AfterID, MaxRows: p.MaxRows})
		if e != nil {
			return e
		}
		counted := make([]sqlcgen.ListCountedTransactionsRow, len(payments))
		for i, r := range payments {
			counted[i] = sqlcgen.ListCountedTransactionsRow{TransactionID: r.TransactionID, BookingDate: r.BookingDate, CountedAmount: r.CountedAmount, CountedEur: r.CountedEur}
		}
		out.Payments, out.Next, e = pageItems(ctx, q, user, counted, limit)
		return e
	})
	return out, err
}
