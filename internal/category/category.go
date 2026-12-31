// SPDX-License-Identifier: Elastic-2.0

// Package category holds the categories of a space, the rules that sort its transactions and the
// values a person sets by hand. A manual value is never overwritten.
//
// Every change locks its space first. With two spaces the household comes before the personal
// space, and both come before an account, so two changes never wait for each other.
package category

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/repayment"
)

const (
	// maxCategories and maxRules keep a sort short. Moving an account or adding defaults
	// during an upgrade can put a space above the creation limit.
	maxCategories = 200
	maxRules      = 200
	// ownPosition orders the categories a person adds after the starting set.
	ownPosition = 1000

	keyTransfers     = "transfers"
	keyContributions = "contributions"
)

// Service reads and changes categories, rules and the category of a transaction.
type Service struct{ pool *pgxpool.Pool }

// New builds a Service.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Input is a category to add. A main category has a Kind, a subcategory a ParentID.
type Input struct {
	Icon, Color *string
	SpaceID     uuid.UUID
	ParentID    *uuid.UUID
	Kind        *string
	Name        string
}

func checkName(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > 100 || strings.ContainsRune(value, 0) {
		return "", fault.Invalid
	}
	return value, nil
}

func lockSpace(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	_, err := q.LockSpace(ctx, id)
	if db.IsNoRows(err) {
		return fault.NotFound
	}
	if err != nil {
		return fmt.Errorf("lock the space: %w", err)
	}
	return nil
}

// ownSpace locks a space of the person and returns it.
func ownSpace(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.GetOwnSpaceRow, error) {
	space, err := q.GetOwnSpace(ctx, sqlcgen.GetOwnSpaceParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return space, fault.NotFound
	}
	if err != nil {
		return space, fmt.Errorf("find the space: %w", err)
	}
	return space, lockSpace(ctx, q, id)
}

func find(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListCategoriesRow, error) {
	rows, err := q.ListCategories(ctx, sqlcgen.ListCategoriesParams{UserID: userID, ID: &id})
	if err != nil {
		return sqlcgen.ListCategoriesRow{}, fmt.Errorf("find the category: %w", err)
	}
	if len(rows) == 0 {
		return sqlcgen.ListCategoriesRow{}, fault.NotFound
	}
	return rows[0], nil
}

// lockCategory locks the space of a category and reads the category again, because another change
// may have ended it in between.
func lockCategory(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListCategoriesRow, error) {
	row, err := find(ctx, q, userID, id)
	if err != nil {
		return row, err
	}
	if err := lockSpace(ctx, q, row.SpaceID); err != nil {
		return row, err
	}
	return find(ctx, q, userID, id)
}

// fixed says that a category is one the sorting needs: it has no subcategory and stays.
func fixed(c sqlcgen.ListCategoriesRow) bool {
	return c.Key != nil && (*c.Key == keyTransfers || *c.Key == keyContributions)
}

// sortSpace sorts the space, which the caller locked.
func sortSpace(ctx context.Context, q *sqlcgen.Queries, spaceID uuid.UUID) (int64, error) {
	n, err := q.SortSpace(ctx, spaceID)
	if err != nil {
		return 0, fmt.Errorf("sort the space: %w", err)
	}
	if err := q.CloseProposals(ctx, sqlcgen.CloseProposalsParams{SpaceID: spaceID}); err != nil {
		return 0, fmt.Errorf("close stale proposals: %w", err)
	}
	return n, repayment.Sort(ctx, q, spaceID)
}

// Sort sorts a space after its transactions changed. q must be a transaction of a member that holds
// the lock of the space.
func Sort(ctx context.Context, q *sqlcgen.Queries, spaceID uuid.UUID) error {
	_, err := sortSpace(ctx, q, spaceID)
	return err
}

// SortPerson locks and sorts the household of a person and then their personal space. A space that
// ends while the lock waits for it is left out. q must be a transaction of that person.
func SortPerson(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	for _, kind := range []string{"household", "personal"} {
		space, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: kind})
		if db.IsNoRows(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("find a space: %w", err)
		}
		err = lockSpace(ctx, q, space.ID)
		if errors.Is(err, fault.NotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := sortSpace(ctx, q, space.ID); err != nil {
			return err
		}
	}
	return nil
}

// Page holds the requested categories and their current month's booking counts.
type Page struct {
	Rows   []sqlcgen.ListCategoriesRow
	Counts map[uuid.UUID]int64
	Next   *string
}

// List counts bookings only for categories on the requested page.
func (s *Service) List(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID, limit *int, cursor *string) (Page, error) {
	var out Page
	err := db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := q.LimitBookingRead(ctx); err != nil {
			return err
		}
		rows, err := q.ListCategories(ctx, sqlcgen.ListCategoriesParams{UserID: userID, SpaceID: spaceID})
		if err != nil {
			return err
		}
		out.Rows, out.Next, err = page.Cut(limit, cursor, rows, func(c sqlcgen.ListCategoriesRow) uuid.UUID { return c.ID })
		if err != nil || len(out.Rows) == 0 {
			return err
		}
		ids := make([]uuid.UUID, len(out.Rows))
		for i, c := range out.Rows {
			ids[i] = c.ID
		}
		counts, err := q.CategoryMonthCounts(ctx, ids)
		if err != nil {
			return err
		}
		out.Counts = make(map[uuid.UUID]int64, len(counts))
		for _, c := range counts {
			out.Counts[c.ID] = c.MonthCount
		}
		return nil
	})
	if err != nil {
		return Page{}, fmt.Errorf("list the categories: %w", err)
	}
	return out, nil
}

// Create adds a category.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in Input) (out sqlcgen.ListCategoriesRow, err error) {
	name, err := checkName(in.Name)
	if err != nil {
		return out, err
	}
	// A subcategory has the kind of its main category, so it names none.
	if (in.ParentID == nil) == (in.Kind == nil) {
		return out, fault.Invalid
	}
	kind := ""
	if in.Kind != nil {
		if kind = *in.Kind; !slices.Contains([]string{"income", "spending", "saving"}, kind) {
			return out, fault.Invalid
		}
	}
	id := uuid.Must(uuid.NewV7())
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := ownSpace(ctx, q, userID, in.SpaceID); err != nil {
			return err
		}
		if in.ParentID != nil {
			if in.Icon != nil || in.Color != nil {
				return fault.Invalid
			}
			parent, err := find(ctx, q, userID, *in.ParentID)
			if err != nil {
				return err
			}
			if parent.SpaceID != in.SpaceID || parent.ParentID != nil {
				return fault.Invalid
			}
			if fixed(parent) {
				return fault.CategoryFixed
			}
			kind = parent.Kind
		}
		n, err := q.CountCategories(ctx, in.SpaceID)
		if err != nil {
			return fmt.Errorf("count the categories: %w", err)
		}
		if n >= maxCategories {
			return fault.LimitReached
		}
		if err := q.InsertCategory(ctx, sqlcgen.InsertCategoryParams{
			ID: id, SpaceID: in.SpaceID, ParentID: in.ParentID, Name: &name, Kind: kind, Position: ownPosition, Icon: in.Icon, Color: in.Color,
		}); err != nil {
			return fmt.Errorf("store the category: %w", err)
		}
		if out, err = find(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// Rename gives a category a name. Nil gives a category of the starting set its translated name
// back.
func (s *Service) Rename(ctx context.Context, userID, id uuid.UUID, name, icon, color *string) (out sqlcgen.ListCategoriesRow, err error) {
	if name != nil {
		checked, err := checkName(*name)
		if err != nil {
			return out, err
		}
		name = &checked
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		row, err := lockCategory(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if (name == nil && row.Key == nil) || (row.ParentID != nil && (icon != nil || color != nil)) {
			return fault.Invalid
		}
		if err := q.RenameCategory(ctx, sqlcgen.RenameCategoryParams{ID: id, SpaceID: row.SpaceID, Name: name, Icon: icon, Color: color}); err != nil {
			return fmt.Errorf("rename the category: %w", err)
		}
		if out, err = find(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// Delete removes a category with its subcategories. When a transaction or a rule uses one of them,
// the replacement takes over, and manual values stay manual.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID, replacement *uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		row, err := lockCategory(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if fixed(row) {
			return fault.CategoryFixed
		}
		all, err := q.ListCategoriesOfSpace(ctx, row.SpaceID)
		if err != nil {
			return fmt.Errorf("list the categories: %w", err)
		}
		ids := []uuid.UUID{id}
		for _, c := range all {
			if c.ParentID != nil && *c.ParentID == id {
				ids = append(ids, c.ID)
			}
		}
		if replacement != nil {
			other, err := find(ctx, q, userID, *replacement)
			if err != nil {
				return err
			}
			if other.SpaceID != row.SpaceID || slices.Contains(ids, other.ID) {
				return fault.Invalid
			}
			if err := q.ReplaceCategoryOfTransactions(ctx, sqlcgen.ReplaceCategoryOfTransactionsParams{SpaceID: row.SpaceID, Ids: ids, ReplacementID: other.ID}); err != nil {
				return fmt.Errorf("replace the category of the transactions: %w", err)
			}
			if err := q.ReplaceCategoryOfRules(ctx, sqlcgen.ReplaceCategoryOfRulesParams{SpaceID: row.SpaceID, Ids: ids, ReplacementID: other.ID}); err != nil {
				return fmt.Errorf("replace the category of the rules: %w", err)
			}
		} else {
			used, err := q.CountCategoryUse(ctx, sqlcgen.CountCategoryUseParams{SpaceID: row.SpaceID, Ids: ids})
			if err != nil {
				return fmt.Errorf("count the use of the category: %w", err)
			}
			if used > 0 {
				return fault.CategoryInUse
			}
		}
		// So these transactions are asked again.
		if err := q.ClearSuggestionsOfCategories(ctx, sqlcgen.ClearSuggestionsOfCategoriesParams{SpaceID: row.SpaceID, Ids: ids}); err != nil {
			return fmt.Errorf("clear the suggestions of the category: %w", err)
		}
		if err := q.DeleteCategories(ctx, sqlcgen.DeleteCategoriesParams{SpaceID: row.SpaceID, Ids: ids}); err != nil {
			return fmt.Errorf("delete the category: %w", err)
		}
		if _, err := sortSpace(ctx, q, row.SpaceID); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
}

// lockTransaction locks the space of a transaction of the person and returns it.
func lockTransaction(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (uuid.UUID, error) {
	spaceID, err := q.GetTransactionSpace(ctx, sqlcgen.GetTransactionSpaceParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return spaceID, fault.NotFound
	}
	if err != nil {
		return spaceID, fmt.Errorf("find the transaction: %w", err)
	}
	return spaceID, lockSpace(ctx, q, spaceID)
}

func transaction(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListTransactionsRow, error) {
	rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, ID: &id, MaxRows: 1})
	if err != nil {
		return sqlcgen.ListTransactionsRow{}, fmt.Errorf("find the transaction: %w", err)
	}
	// The account may have moved to another space since the lock.
	if len(rows) == 0 {
		return sqlcgen.ListTransactionsRow{}, fault.NotFound
	}
	return rows[0], nil
}

// Set gives a transaction a category by hand. A nil categoryID chooses Unsorted.
func (s *Service) Set(ctx context.Context, userID, id uuid.UUID, categoryID *uuid.UUID) (out sqlcgen.ListTransactionsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		spaceID, err := lockTransaction(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if categoryID != nil {
			c, err := find(ctx, q, userID, *categoryID)
			if err != nil {
				return err
			}
			if c.SpaceID != spaceID {
				return fault.Invalid
			}
		}
		n, err := q.SetTransactionCategory(ctx, sqlcgen.SetTransactionCategoryParams{ID: id, SpaceID: spaceID, CategoryID: categoryID})
		if err != nil {
			return fmt.Errorf("set the category: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		if err := q.CloseProposals(ctx, sqlcgen.CloseProposalsParams{SpaceID: spaceID}); err != nil {
			return fmt.Errorf("close stale proposals: %w", err)
		}
		if out, err = transaction(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// Reset removes the value set by hand and sorts the space again.
func (s *Service) Reset(ctx context.Context, userID, id uuid.UUID) (out sqlcgen.ListTransactionsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		spaceID, err := lockTransaction(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if err := q.ResetTransactionCategory(ctx, sqlcgen.ResetTransactionCategoryParams{ID: id, SpaceID: spaceID}); err != nil {
			return fmt.Errorf("reset the category: %w", err)
		}
		if _, err := sortSpace(ctx, q, spaceID); err != nil {
			return err
		}
		if out, err = transaction(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// Label is what a category is called towards a model: its own name, else the last part of its key.
// Only the web app has the translations.
func Label(name, key *string) string {
	switch {
	case name != nil:
		return *name
	case key != nil && *key == "leisure.subscriptions":
		return "streaming and media"
	case key != nil && *key == "digital.ai_services":
		return "AI services"
	case key != nil:
		return strings.ReplaceAll((*key)[strings.LastIndex(*key, ".")+1:], "_", " ")
	}
	return ""
}

// Labels keeps a renamed default distinct from an explicit sibling name in model choices.
func Labels(rows []sqlcgen.ListCategoriesOfSpaceRow) map[uuid.UUID]string {
	labels := make(map[uuid.UUID]string, len(rows))
	for _, c := range rows {
		labels[c.ID] = modelLabel(c, rows)
	}
	return labels
}

func modelLabel(c sqlcgen.ListCategoriesOfSpaceRow, rows []sqlcgen.ListCategoriesOfSpaceRow) string {
	if c.WithholdText {
		return "[name]"
	}
	label := Label(c.Name, c.Key)
	if c.Name != nil || c.Key == nil || (*c.Key != "gifts" && *c.Key != "leisure.subscriptions") {
		return label
	}
	for _, other := range rows {
		if other.Name == nil || other.Kind != c.Kind || other.SpaceID != c.SpaceID || !strings.EqualFold(strings.TrimSpace(*other.Name), label) {
			continue
		}
		if c.ParentID == nil && other.ParentID == nil {
			return "gifts and donations"
		}
		if c.ParentID != nil && other.ParentID != nil && *c.ParentID == *other.ParentID {
			return "subscriptions"
		}
	}
	return label
}

// Review returns the visible categories with bookings from before the upgrade.
func (s *Service) Review(ctx context.Context, userID uuid.UUID) (ids []uuid.UUID, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		ids, err = q.CategoryReview(ctx, userID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("read category review: %w", err)
	}
	return ids, nil
}

// Acknowledge clears only this person's offer.
func (s *Service) Acknowledge(ctx context.Context, userID uuid.UUID) error {
	err := db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		return q.AcknowledgeCategoryReview(ctx, userID)
	})
	if err != nil {
		return fmt.Errorf("acknowledge category review: %w", err)
	}
	return nil
}

// Mark resolves the main category even when only one child is read.
func Mark(c sqlcgen.ListCategoriesRow) (string, string) {
	icon, color := "tag", "slate"
	switch c.Kind {
	case "income":
		icon, color = "banknote", "green"
	case "saving":
		icon, color = "landmark", "blue"
	case "spending":
		icon, color = "cart", "orange"
	}
	if c.MainKey != nil {
		switch *c.MainKey {
		case "housing":
			icon, color = "house", "blue"
		case "living":
			icon, color = "cart", "orange"
		case "insurance":
			icon, color = "umbrella", "teal"
		case "digital":
			icon, color = "smartphone", "violet"
		case "shopping":
			icon, color = "tag", "blue"
		case "gifts":
			icon, color = "sun", "amber"
		case "donations":
			icon, color = "heart", "green"
		case "taxes":
			icon, color = "file", "slate"
		case "transfers":
			icon, color = "landmark", "slate"
		case "health":
			icon, color = "heart", "pink"
		case "mobility":
			icon, color = "bike", "teal"
		case "leisure":
			icon, color = "film", "amber"
		case "contributions":
			icon, color = "users", "amber"
		}
	}
	if c.Icon != nil {
		icon = *c.Icon
	}
	if c.Color != nil {
		color = *c.Color
	}
	return icon, color
}
