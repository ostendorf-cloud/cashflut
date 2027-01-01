// SPDX-License-Identifier: Elastic-2.0

package household

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

var ibanPattern = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)

// ValidIBAN checks the form and the check number of an IBAN without spaces.
func ValidIBAN(iban string) bool {
	if !ibanPattern.MatchString(iban) {
		return false
	}
	var digits strings.Builder
	for _, c := range iban[4:] + iban[:4] {
		if c >= 'A' {
			digits.WriteString(strconv.Itoa(int(c-'A') + 10))
		} else {
			digits.WriteRune(c)
		}
	}
	n, ok := new(big.Int).SetString(digits.String(), 10)
	return ok && new(big.Int).Mod(n, big.NewInt(97)).Int64() == 1
}

// Change holds the entry revision and replacement values.
type Change struct {
	Name        string
	Color       *string
	IBANs       []string
	Transaction *uuid.UUID
	UpdatedAt   time.Time
}

// Choice replaces one allocation or leaves it unassigned.
type Choice struct {
	Account      uuid.UUID
	User, Person *uuid.UUID
	Percent      string
}

// ChangePerson edits an entry or removes it with its allocation choices.
func (s *Service) ChangePerson(ctx context.Context, user, space, id uuid.UUID, in Change, remove []Choice) (out Household, err error) {
	err = db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		if _, err := q.LockSpace(ctx, space); db.IsNoRows(err) {
			return fault.NotFound
		} else if err != nil {
			return fmt.Errorf("lock household: %w", err)
		}
		h, err := load(ctx, q, user, space)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(h.People, func(p sqlcgen.ListHouseholdPeopleRow) bool { return p.ID == id }) {
			return fault.NotFound
		}
		if remove != nil {
			err = removeEntry(ctx, q, h, id, in.UpdatedAt, remove)
		} else {
			err = editEntry(ctx, q, space, id, in)
		}
		if err != nil {
			return err
		}
		if err = category.Sort(ctx, q, space); err != nil {
			return err
		}
		out, err = load(ctx, q, user, space)
		if err != nil {
			return err
		}
		return events.Announce(ctx, q, user)
	})
	return out, err
}

func editEntry(ctx context.Context, q *sqlcgen.Queries, space, id uuid.UUID, in Change) error {
	name, err := Name(in.Name)
	if err != nil {
		return err
	}
	if in.Color != nil && !slices.Contains([]string{"blue", "green", "red", "orange"}, *in.Color) {
		return fault.Invalid
	}
	if in.Transaction != nil {
		number, err := q.VisibleCounterparty(ctx, sqlcgen.VisibleCounterpartyParams{SpaceID: space, ID: *in.Transaction})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("read counterparty: %w", err)
		}
		in.IBANs = append(in.IBANs, number)
	}
	if len(in.IBANs) > 20 {
		return fault.Invalid
	}
	for i, raw := range in.IBANs {
		number := strings.ToUpper(strings.ReplaceAll(raw, " ", ""))
		if !ValidIBAN(number) || slices.Contains(in.IBANs[:i], number) {
			return fault.Invalid
		}
		in.IBANs[i] = number
	}
	n, err := q.EditHouseholdPerson(ctx, sqlcgen.EditHouseholdPersonParams{SpaceID: space, ID: id, UpdatedAt: in.UpdatedAt, Name: name, Color: in.Color})
	if err != nil {
		return fmt.Errorf("edit entry: %w", err)
	}
	if n != 1 {
		return fault.Invalid
	}
	if err = q.ClearHouseholdIBANs(ctx, sqlcgen.ClearHouseholdIBANsParams{SpaceID: space, PersonID: id}); err != nil {
		return fmt.Errorf("clear registrations: %w", err)
	}
	err = q.RegisterHouseholdIBANs(ctx, sqlcgen.RegisterHouseholdIBANsParams{SpaceID: space, PersonID: id, Numbers: in.IBANs})
	if db.IsUniqueViolation(err) {
		return fault.Invalid
	}
	if err != nil {
		return fmt.Errorf("register accounts: %w", err)
	}
	return nil
}

func removeEntry(ctx context.Context, q *sqlcgen.Queries, h Household, id uuid.UUID, revision time.Time, choices []Choice) error {
	rows, err := q.LockPersonAllocations(ctx, sqlcgen.LockPersonAllocationsParams{SpaceID: h.ID, PersonID: id})
	if err != nil {
		return fmt.Errorf("lock allocations: %w", err)
	}
	if len(rows) > 500 || len(rows) != len(choices) {
		return fault.Invalid
	}
	for _, r := range rows {
		i := slices.IndexFunc(choices, func(c Choice) bool { return c.Account == r.ID && c.Percent == r.Percent })
		if i < 0 {
			return fault.Invalid
		}
		c := choices[i]
		switch {
		case c.User != nil:
			if c.Person != nil || !slices.ContainsFunc(h.Members, func(m sqlcgen.ListMembersRow) bool { return m.UserID == *c.User }) {
				return fault.Invalid
			}
			err = q.GiveMemberAllocation(ctx, sqlcgen.GiveMemberAllocationParams{SpaceID: h.ID, AccountID: r.ID, UserID: *c.User, Percent: r.Percent})
		case c.Person != nil:
			if *c.Person == id || !slices.ContainsFunc(h.People, func(p sqlcgen.ListHouseholdPeopleRow) bool { return p.ID == *c.Person }) {
				return fault.Invalid
			}
			err = q.GivePersonAllocation(ctx, sqlcgen.GivePersonAllocationParams{SpaceID: h.ID, AccountID: r.ID, PersonID: *c.Person, Percent: r.Percent})
		}
		if err != nil {
			return fmt.Errorf("transfer allocation: %w", err)
		}
	}
	n, err := q.RemoveHouseholdPerson(ctx, sqlcgen.RemoveHouseholdPersonParams{SpaceID: h.ID, ID: id, UpdatedAt: revision})
	if err != nil {
		return fmt.Errorf("remove entry: %w", err)
	}
	if n != 1 {
		return fault.Invalid
	}
	return nil
}

// Compare uses one member's household view for every target.
func (s *Service) Compare(ctx context.Context, user, space uuid.UUID, month *string, reportEUR bool) (rows []sqlcgen.CompareHouseholdRow, err error) {
	date := s.now().UTC()
	if month != nil {
		date, err = time.Parse("2006-01", *month)
		if err != nil || date.Year() < 1 {
			return nil, fault.Invalid
		}
	}
	err = db.InUserReport(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		if _, err := load(ctx, q, user, space); err != nil {
			return err
		}
		rows, err = q.CompareHousehold(ctx, sqlcgen.CompareHouseholdParams{ReportEur: reportEUR, SpaceID: space, UserID: user, Month: date.Format("2006-01") + "-01"})
		if err != nil {
			return fmt.Errorf("compare household: %w", err)
		}
		return nil
	})
	return rows, err
}
