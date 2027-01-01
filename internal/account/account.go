// SPDX-License-Identifier: Elastic-2.0

// Package account reads accounts and transactions, and assigns accounts to a household.
package account

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/household"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
)

// hundred is 100 percent in hundredths.
const hundred = 10000

// Share is the part of a household account that counts for a member.
type Share struct {
	UserID uuid.UUID
	Name   string
	Email  string
	// Percent has two digits after the point.
	Percent string
}

// Account is an account as one person sees it.
type Account struct {
	Counterpart *uuid.UUID
	sqlcgen.ListAccountsRow
	Balances []sqlcgen.ListAccountsRow
	// Shares has every member of the household, and is empty for a personal account.
	Shares       []Share
	PersonShares []sqlcgen.ListPersonSharesRow
	Unassigned   string
	// Connection is the own bank connection that reads the account, or nil.
	Connection *sqlcgen.ListAccountStatesRow
	Valuation  Valuation
}

// The states of a balance of a connected account.
const (
	BalanceWaiting  = "waiting"
	BalanceFailed   = "failed"
	BalanceSupplied = "supplied"
	BalanceMissing  = "missing"
)

// BalanceState says what the last read of the bank brought for a currency. It is empty for an account
// that the own connections do not read.
func (a Account) BalanceState(currency string) string {
	switch {
	case a.Connection == nil:
		return ""
	case a.Connection.FetchState == "waiting":
		return BalanceWaiting
	case a.Connection.FetchState == "failed":
		return BalanceFailed
	case slices.Contains(a.Connection.BalanceCurrencies, currency):
		return BalanceSupplied
	}
	return BalanceMissing
}

// Service reads and changes accounts.
type Service struct {
	lastCount atomic.Pointer[bookingCount]
	pool      *pgxpool.Pool
	cipher    *seal.Cipher
	now       func() time.Time
}

// New builds a Service. The cipher seals the payload of a transaction entered by hand. now is the
// clock, time.Now when nil.
func New(pool *pgxpool.Pool, cipher *seal.Cipher, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, cipher: cipher, now: now}
}

var percentPattern = regexp.MustCompile(`^(100(\.0{1,2})?|[0-9]{1,2}(\.[0-9]{1,2})?)$`)

// hundredths reads a percentage without a float.
func hundredths(percent string) (int, error) {
	if !percentPattern.MatchString(percent) {
		return 0, fault.SharesInvalid
	}
	whole, fraction, _ := strings.Cut(percent, ".")
	n, err := strconv.Atoi(whole + (fraction + "00")[:2])
	if err != nil {
		return 0, fault.SharesInvalid
	}
	return n, nil
}

func format(hundredths int) string { return fmt.Sprintf("%d.%02d", hundredths/100, hundredths%100) }

func list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, id *uuid.UUID, management bool, after *uuid.UUID, limit int32) ([]Account, error) {
	rows, err := q.ListAccounts(ctx, sqlcgen.ListAccountsParams{UserID: userID, ID: id, IncludeDisabled: management, ConnectedOnly: management, AfterID: after, MaxRows: limit})
	if err != nil {
		return nil, fmt.Errorf("list the accounts: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	people, err := db.ListPersonShares(ctx, q, userID, ids)
	if err != nil {
		return nil, fmt.Errorf("read household allocations: %w", err)
	}
	byAccount := map[uuid.UUID][]sqlcgen.ListPersonSharesRow{}
	for _, p := range people {
		byAccount[p.AccountID] = append(byAccount[p.AccountID], p)
	}
	shares, err := db.ListSharesOfSpaces(ctx, q, userID, ids)
	if err != nil {
		return nil, fmt.Errorf("list the shares: %w", err)
	}
	states, err := q.ListAccountStates(ctx, sqlcgen.ListAccountStatesParams{UserID: userID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("list the connections: %w", err)
	}
	members := map[uuid.UUID][]sqlcgen.ListMembersRow{}
	out := make([]Account, 0, len(rows))
	for _, row := range rows {
		if len(out) > 0 && out[len(out)-1].ID == row.ID {
			a := &out[len(out)-1]
			a.Balances = append(a.Balances, row)
			a.Currency, a.Balance, a.MyBalance, a.BalanceAsOf = "XXX", "", "", ""
			// Only one currency of an account can come from a depot, and that one says how it stands.
			if row.FromDepot {
				a.FromDepot, a.DepotLinked, a.DepotFailed, a.ValuedOn = row.FromDepot, row.DepotLinked, row.DepotFailed, row.ValuedOn
				a.ValuationID, a.FetchedAt, a.BrokerAt, a.QuotedAt = row.ValuationID, row.FetchedAt, row.BrokerAt, row.QuotedAt
			}
			continue
		}
		a := Account{ListAccountsRow: row, Balances: []sqlcgen.ListAccountsRow{row}, Shares: []Share{}, Unassigned: format(0)}
		if row.SpaceKind == "household" {
			if members[row.SpaceID] == nil {
				if members[row.SpaceID], err = q.ListMembers(ctx, row.SpaceID); err != nil {
					return nil, fmt.Errorf("list the members: %w", err)
				}
			}
			assigned := 0
			a.PersonShares = byAccount[row.ID]
			for _, p := range a.PersonShares {
				n, err := hundredths(p.Percent)
				if err != nil {
					return nil, fmt.Errorf("read household allocation: %w", err)
				}
				assigned += n
			}
			for _, m := range members[row.SpaceID] {
				share := Share{UserID: m.UserID, Name: m.Name, Email: m.Email, Percent: format(0)}
				for _, s := range shares {
					if s.AccountID == row.ID && s.UserID == m.UserID {
						share.Percent = s.Percent
						n, err := hundredths(s.Percent)
						if err != nil {
							return nil, fmt.Errorf("read a share: %w", err)
						}
						assigned += n
					}
				}
				a.Shares = append(a.Shares, share)
			}
			a.Unassigned = format(max(hundred-assigned, 0))
		}
		if i := slices.IndexFunc(states, func(s sqlcgen.ListAccountStatesRow) bool { return s.AccountID == row.ID }); i >= 0 {
			a.Connection = &states[i]
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *Service) one(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Account, error) {
	a, err := one(ctx, q, userID, id)
	if err != nil {
		return a, err
	}
	all := []Account{a}
	s.judge(all)
	return all[0], nil
}

func one(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Account, error) {
	all, err := list(ctx, q, userID, &id, false, nil, 1)
	if err != nil {
		return Account{}, err
	}
	if len(all) == 0 {
		return Account{}, fault.NotFound
	}
	return all[0], nil
}

// List returns the own accounts and those of the household.
func (s *Service) List(ctx context.Context, userID uuid.UUID, after *uuid.UUID, limit int32) (out []Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if after != nil {
			ids, e := q.VisiblePlacements(ctx, sqlcgen.VisiblePlacementsParams{UserID: userID, Ids: []uuid.UUID{*after}})
			if e != nil {
				return e
			}
			if len(ids) == 0 {
				return page.ErrInvalid
			}
		}
		out, err = list(ctx, q, userID, nil, false, after, limit)
		s.judge(out)
		return err
	})
	return out, err
}

// Get returns one account.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (a Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		a, err = s.one(ctx, q, userID, id)
		return err
	})
	return a, err
}

// lockHousehold locks the household of the person, before any account, so two changes never wait
// for each other. It returns uuid.Nil without a household.
func lockHousehold(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (uuid.UUID, error) {
	row, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "household"})
	if db.IsNoRows(err) {
		return uuid.Nil, nil
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find the household: %w", err)
	}
	if _, err := q.LockSpace(ctx, row.ID); err != nil && !db.IsNoRows(err) {
		return uuid.Nil, fmt.Errorf("lock the household: %w", err)
	}
	return row.ID, nil
}

// lockPersonal locks the personal space after the household and before an account, because a
// move sorts it.
func lockPersonal(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	row, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return fmt.Errorf("find the personal space: %w", err)
	}
	if _, err := q.LockSpace(ctx, row.ID); err != nil {
		return fmt.Errorf("lock the personal space: %w", err)
	}
	return nil
}

// LockSpaces locks the household of a person and then their personal space. A change that sorts
// the transactions of an account calls it before it locks the account.
func LockSpaces(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	if _, err := lockHousehold(ctx, q, userID); err != nil {
		return err
	}
	return lockPersonal(ctx, q, userID)
}

func lock(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockAccountRow, error) {
	row, err := q.LockAccount(ctx, sqlcgen.LockAccountParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("lock the account: %w", err)
	}
	return row, nil
}

// CheckManaged is LockManaged for a read, which takes no lock.
func CheckManaged(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) error {
	a, err := one(ctx, q, userID, id)
	if err == nil && a.ManagedBy != userID {
		err = fault.NotManager
	}
	return err
}

// LockManaged locks an account for a change that only its manager may make. An account that is not
// visible is not found.
func LockManaged(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockAccountRow, error) {
	row, err := lock(ctx, q, userID, id)
	if err == nil && row.ManagedBy != userID {
		err = fault.NotManager
	}
	return row, err
}

// CheckNotConnected is fault.AccountConnected for an account of the person that a bank connection
// reads.
func CheckNotConnected(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) error {
	connected, err := q.IsAccountConnected(ctx, sqlcgen.IsAccountConnectedParams{AccountID: id, UserID: userID})
	if err != nil {
		return fmt.Errorf("look for a connection: %w", err)
	}
	if connected {
		return fault.AccountConnected
	}
	return nil
}

func validKind(kind string) bool {
	switch kind {
	case "current", "savings", "fixed_term", "card", "loan", "cash", "depot", "other":
		return true
	}
	return false
}

func allowsIBAN(kind string) bool { return kind != "cash" && kind != "depot" }

// Edit selects a value or restores the latest bank default for each field. A kind that is selected or
// restored is confirmed.
type Edit struct {
	Name, Kind           *string
	ResetName, ResetKind bool
	// Institution is the bank or broker of an account without a bank connection.
	Institution      *Institution
	ClearInstitution bool
}

// Institution names a bank or broker as the list of the banks does.
type Institution struct{ Name, Country string }

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

func (i Institution) valid() bool {
	return strings.TrimSpace(i.Name) != "" && utf8.RuneCountInString(i.Name) <= 200 && !strings.ContainsRune(i.Name, 0) &&
		countryPattern.MatchString(i.Country)
}

// Update applies both choices under the same lock as consent renewal.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Edit) (a Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		// Another kind changes the suggested names, also those of other accounts.
		if in.Kind != nil || in.ResetKind {
			if err := LockLinked(ctx, q, userID); err != nil {
				return err
			}
		}
		row, err := LockManaged(ctx, q, userID, id)
		if err != nil {
			return err
		}
		institution := in.Institution != nil || in.ClearInstitution
		if in.Name == nil && in.Kind == nil && !in.ResetName && !in.ResetKind && !institution ||
			in.Institution != nil && (in.ClearInstitution || !in.Institution.valid()) ||
			in.ResetName && (in.Name != nil || row.BankName == nil) ||
			in.ResetKind && (in.Kind != nil || row.BankKind == nil) {
			return fault.Invalid
		}
		if in.ResetKind || in.Kind != nil {
			row.KindConfirmationNeeded = false
		}
		if in.ResetName {
			row.Name, row.NameOverridden = *row.BankName, false
		} else if in.Name != nil {
			name, err := household.Name(*in.Name)
			if err != nil || strings.ContainsRune(name, 0) {
				return fault.Invalid
			}
			row.Name, row.NameOverridden = name, true
		}
		if in.ResetKind {
			row.Kind, row.KindOverridden = *row.BankKind, false
		} else if in.Kind != nil {
			row.Kind, row.KindOverridden = *in.Kind, true
		}
		if !validKind(row.Kind) || row.Iban != nil && !allowsIBAN(row.Kind) {
			return fault.Invalid
		}
		link, err := q.GetActiveDepotLink(ctx, id)
		if err != nil && !db.IsNoRows(err) {
			return fmt.Errorf("look for a depot link: %w", err)
		}
		if err == nil && !FitsPart(row.Kind, link.Kind) {
			return fault.DepotKindMismatch
		}
		if institution {
			// A connected account has the bank of its connection.
			if err := CheckNotConnected(ctx, q, userID, id); err != nil {
				return err
			}
			row.InstitutionName, row.InstitutionCountry = nil, nil
			if i := in.Institution; i != nil {
				row.InstitutionName, row.InstitutionCountry = &i.Name, &i.Country
			}
		}
		if err := q.EditAccount(ctx, sqlcgen.EditAccountParams{
			ID: id, ManagedBy: userID, Name: row.Name, Kind: row.Kind,
			NameOverridden: row.NameOverridden, KindOverridden: row.KindOverridden,
			KindConfirmationNeeded: row.KindConfirmationNeeded,
			InstitutionName:        row.InstitutionName, InstitutionCountry: row.InstitutionCountry,
		}); err != nil {
			return fmt.Errorf("edit the account: %w", err)
		}
		if in.Kind != nil || in.ResetKind {
			if _, err := SuggestNames(ctx, q, userID); err != nil {
				return err
			}
		}
		if a, err = s.one(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return a, err
}

// Delete removes an account with its rows. Only the manager may, and not while it is connected.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID, expected string) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := lockHousehold(ctx, q, userID); err != nil {
			return err
		}
		row, err := lock(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if row.ManagedBy != userID {
			return fault.NotManager
		}
		if err := CheckNotConnected(ctx, q, userID, id); err != nil {
			return err
		}
		if err := refuseLinked(ctx, q, id); err != nil {
			return err
		}
		set, err := household.DocumentSet(ctx, q, userID, &id)
		if err != nil {
			return err
		}
		if err = household.CheckDocuments(set, expected); err != nil {
			return err
		}
		if err := q.DeleteAccount(ctx, sqlcgen.DeleteAccountParams{ID: id, ManagedBy: userID}); err != nil {
			return fmt.Errorf("delete the account: %w", err)
		}
		if err := category.SortPerson(ctx, q, userID); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
}

// ShareInput is a share a person asks for.
type ShareInput struct {
	UserID  uuid.UUID
	Percent string
}

// Assign puts an account into the household or takes it back, which only the manager may, or
// changes the shares of a household account, which every member may. A nil householdID takes the
// account back. Without shares an assignment splits evenly between the members.
func (s *Service) Assign(ctx context.Context, userID, id uuid.UUID, householdID *uuid.UUID, shares, people []ShareInput) (a Account, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		own, err := lockHousehold(ctx, q, userID)
		if err != nil {
			return err
		}
		if err := lockPersonal(ctx, q, userID); err != nil {
			return err
		}
		row, err := lock(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if householdID == nil {
			if people != nil {
				return fault.SharesInvalid
			}
			err = takeBack(ctx, q, userID, row, shares)
		} else {
			if own == uuid.Nil || *householdID != own {
				return fault.NotFound
			}
			err = share(ctx, q, userID, row, own, shares, people)
		}
		if err != nil {
			return err
		}
		if a, err = s.one(ctx, q, userID, id); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
	return a, err
}

func takeBack(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, row sqlcgen.LockAccountRow, shares []ShareInput) error {
	if row.ManagedBy != userID {
		return fault.NotManager
	}
	if shares != nil {
		return fault.SharesInvalid
	}
	if row.SpaceKind != "household" {
		return nil
	}
	personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return fmt.Errorf("find the personal space: %w", err)
	}
	if err := q.SavePurchaseShares(ctx, sqlcgen.SavePurchaseSharesParams{Household: row.SpaceID, MovingAccount: &row.ID}); err != nil {
		return fmt.Errorf("save purchase shares: %w", err)
	}
	if err := q.DeletePersonShares(ctx, row.ID); err != nil {
		return fmt.Errorf("clear household allocations: %w", err)
	}
	if err := q.DeleteShares(ctx, row.ID); err != nil {
		return fmt.Errorf("delete the shares: %w", err)
	}
	if err := category.Move(ctx, q, row.ID, row.SpaceID, personal.ID); err != nil {
		return err
	}
	return category.SortPerson(ctx, q, userID)
}

// Split replaces all allocations for an account already in the household.
type Split struct {
	AccountID                       uuid.UUID
	Members, People                 []ShareInput
	OriginalMembers, OriginalPeople []ShareInput
}

type allocations map[uuid.UUID]map[uuid.UUID]string

func (a allocations) matches(id uuid.UUID, original []ShareInput) bool {
	current := a[id]
	if len(current) != len(original) {
		return false
	}
	seen := make(map[uuid.UUID]bool, len(original))
	for _, share := range original {
		n, err := hundredths(share.Percent)
		if err != nil || seen[share.UserID] || current[share.UserID] != format(n) {
			return false
		}
		seen[share.UserID] = true
	}
	return true
}

// UpdateShares replaces complete allocations together without moving any accounts.
func (s *Service) UpdateShares(ctx context.Context, userID, householdID uuid.UUID, splits []Split) error {
	if len(splits) == 0 {
		return fault.SharesInvalid
	}
	splits = slices.Clone(splits)
	slices.SortFunc(splits, func(a, b Split) int { return slices.Compare(a.AccountID[:], b.AccountID[:]) })
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		own, err := lockHousehold(ctx, q, userID)
		if err != nil {
			return err
		}
		if own == uuid.Nil || own != householdID {
			return fault.NotFound
		}
		members, err := q.ListMembers(ctx, own)
		if err != nil {
			return fmt.Errorf("list members: %w", err)
		}
		if !slices.ContainsFunc(members, func(m sqlcgen.ListMembersRow) bool { return m.UserID == userID }) {
			return fault.NotFound
		}
		entries, err := q.ListHouseholdPeople(ctx, own)
		if err != nil {
			return fmt.Errorf("list household entries: %w", err)
		}
		rows := make([]sqlcgen.LockAccountRow, len(splits))
		ids := make([]uuid.UUID, len(splits))
		for i, split := range splits {
			if i > 0 && splits[i-1].AccountID == split.AccountID {
				return fault.SharesInvalid
			}
			row, err := lock(ctx, q, userID, split.AccountID)
			if err != nil {
				return err
			}
			if row.SpaceID != own {
				return fault.NotFound
			}
			rows[i], ids[i] = row, row.ID
		}
		current, err := db.ListSharesOfSpaces(ctx, q, userID, ids)
		if err != nil {
			return fmt.Errorf("read current member shares: %w", err)
		}
		people, err := db.ListPersonShares(ctx, q, userID, ids)
		if err != nil {
			return fmt.Errorf("read current household allocations: %w", err)
		}
		memberShares, personShares := make(allocations), make(allocations)
		for _, id := range ids {
			memberShares[id] = make(map[uuid.UUID]string)
			personShares[id] = make(map[uuid.UUID]string)
			for _, m := range members {
				memberShares[id][m.UserID] = "0.00"
			}
		}
		for _, m := range current {
			memberShares[m.AccountID][m.UserID] = m.Percent
		}
		for _, p := range people {
			personShares[p.AccountID][p.PersonID] = p.Percent
		}
		for i, split := range splits {
			row := rows[i]
			if !memberShares.matches(row.ID, split.OriginalMembers) || !personShares.matches(row.ID, split.OriginalPeople) {
				return fault.SharesChanged
			}
			if len(split.Members) != len(members) || len(split.People) != len(entries) {
				return fault.SharesInvalid
			}
			if err := writeShares(ctx, q, row, own, members, entries, split.Members, split.People, true); err != nil {
				return err
			}
		}
		return events.Announce(ctx, q, userID)
	})
}

func share(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, row sqlcgen.LockAccountRow, householdID uuid.UUID, shares, people []ShareInput) error {
	members, err := q.ListMembers(ctx, householdID)
	if err != nil {
		return fmt.Errorf("list the members: %w", err)
	}
	entries, err := q.ListHouseholdPeople(ctx, householdID)
	if err != nil {
		return fmt.Errorf("read household entries: %w", err)
	}
	if row.SpaceID != householdID {
		if row.ManagedBy != userID {
			return fault.NotManager
		}
		_, err := q.FindSameAccount(ctx, sqlcgen.FindSameAccountParams{ID: row.ID, SpaceID: householdID})
		if err == nil {
			return fault.AccountAlreadyInHousehold
		}
		if !db.IsNoRows(err) {
			return fmt.Errorf("look for the same account: %w", err)
		}
		if err := category.Move(ctx, q, row.ID, row.SpaceID, householdID); err != nil {
			return err
		}
		if err := category.SortPerson(ctx, q, userID); err != nil {
			return err
		}
		if shares == nil && people == nil {
			percent := format(hundred / (len(members) + len(entries)))
			for _, m := range members {
				shares = append(shares, ShareInput{UserID: m.UserID, Percent: percent})
			}
			for _, p := range entries {
				people = append(people, ShareInput{UserID: p.ID, Percent: percent})
			}
		}
	}
	return writeShares(ctx, q, row, householdID, members, entries, shares, people, false)
}

func writeShares(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.LockAccountRow, householdID uuid.UUID, members []sqlcgen.ListMembersRow, entries []sqlcgen.ListHouseholdPeopleRow, shares, people []ShareInput, complete bool) error {
	var err error
	if people != nil {
		if err = q.DeletePersonShares(ctx, row.ID); err != nil {
			return fmt.Errorf("clear household allocations: %w", err)
		}
		seen := map[uuid.UUID]bool{}
		for _, p := range people {
			if _, err = hundredths(p.Percent); err != nil || seen[p.UserID] || !slices.ContainsFunc(entries, func(e sqlcgen.ListHouseholdPeopleRow) bool { return e.ID == p.UserID }) {
				return fault.SharesInvalid
			}
			seen[p.UserID] = true
			if err = q.InsertPersonShare(ctx, sqlcgen.InsertPersonShareParams{SpaceID: householdID, AccountID: row.ID, PersonID: p.UserID, Percent: p.Percent}); err != nil {
				return fmt.Errorf("write household allocation: %w", err)
			}
		}
	}
	if shares != nil {
		if err = writeMemberShares(ctx, q, row.ID, householdID, members, shares); err != nil {
			return err
		}
	}
	assigned, err := q.AssignedPercent(ctx, row.ID)
	if err != nil {
		return fmt.Errorf("sum household allocations: %w", err)
	}
	total, err := hundredths(assigned)
	if err != nil {
		return fault.SharesExceed
	}
	if complete && total != hundred {
		return fault.SharesInvalid
	}
	return nil
}

func writeMemberShares(ctx context.Context, q *sqlcgen.Queries, accountID, householdID uuid.UUID, members []sqlcgen.ListMembersRow, shares []ShareInput) error {
	total := 0
	seen := map[uuid.UUID]bool{}
	for _, in := range shares {
		n, err := hundredths(in.Percent)
		if err != nil {
			return err
		}
		member := slices.ContainsFunc(members, func(m sqlcgen.ListMembersRow) bool { return m.UserID == in.UserID })
		if !member || seen[in.UserID] {
			return fault.SharesInvalid
		}
		seen[in.UserID] = true
		total += n
	}
	if total > hundred {
		return fault.SharesExceed
	}
	if err := q.DeleteShares(ctx, accountID); err != nil {
		return fmt.Errorf("delete the shares: %w", err)
	}
	for _, in := range shares {
		if err := q.InsertShare(ctx, sqlcgen.InsertShareParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: householdID, AccountID: accountID, UserID: in.UserID, Percent: in.Percent,
		}); err != nil {
			return fmt.Errorf("store a share: %w", err)
		}
	}
	return nil
}

// Filter narrows the list of transactions. The dates are YYYY-MM-DD.
type Filter struct {
	ReportEUR          bool
	AccountID, SpaceID *uuid.UUID
	From, To           *string
	Search             *string
	// CategoryID takes the subcategories of a main category with it.
	CategoryID *uuid.UUID
	// Unsorted keeps the transactions without a category, and does not go with CategoryID.
	Unsorted bool
	Limit    *int
	Cursor   *string
}

// pattern turns a search text into a pattern of ILIKE that holds the text as it is.
func pattern(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
}

// SearchPattern checks a search text and returns its pattern of ILIKE, or nil without one.
func SearchPattern(text *string) (*string, error) {
	if text == nil || *text == "" {
		return nil, nil
	}
	if len(*text) > 800 || strings.ContainsRune(*text, 0) {
		return nil, fault.Invalid
	}
	p := pattern(*text)
	return &p, nil
}

// Pending returns the pending entries, newest first. The limit and the cursor of the filter do not
// apply: the list is short and read as a whole.
func (s *Service) Pending(ctx context.Context, userID uuid.UUID, f Filter) (rows []sqlcgen.ListPendingTransactionsRow, err error) {
	params := sqlcgen.ListPendingTransactionsParams{UserID: userID, AccountID: f.AccountID, SpaceID: f.SpaceID, FromDate: f.From, ToDate: f.To}
	if params.Search, err = SearchPattern(f.Search); err != nil {
		return nil, err
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListPendingTransactions(ctx, params)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the pending transactions: %w", err)
	}
	return rows, nil
}

// Keep one count for consecutive pages. PostgreSQL checks the snapshot again
// in the page statement, so a committed change invalidates the count.
type bookingCount struct {
	filter   [sha256.Size]byte
	snapshot string
	total    int64
}

// Transactions returns one page, newest first, and the cursor of the next page or nil.
func (s *Service) Transactions(ctx context.Context, userID uuid.UUID, f Filter) (rows []sqlcgen.ListTransactionsRow, next *string, err error) {
	rows, next, _, err = s.TransactionPage(ctx, userID, f)
	return rows, next, err
}

// TransactionPage also reports exclusions across all matching bookings before pagination.
func (s *Service) TransactionPage(ctx context.Context, userID uuid.UUID, f Filter) (rows []sqlcgen.ListTransactionsRow, next *string, excluded int, err error) {
	limit, err := page.Limit(f.Limit)
	if err != nil {
		return nil, nil, 0, fault.Invalid
	}
	params := sqlcgen.ListTransactionsParams{
		UserID: userID, AccountID: f.AccountID, SpaceID: f.SpaceID, FromDate: f.From, ToDate: f.To,
		CategoryID: f.CategoryID, Unsorted: f.Unsorted,
		WithTotals: true, ReportEur: f.ReportEUR,
	}
	if f.CategoryID != nil && f.Unsorted {
		return nil, nil, 0, fault.Invalid
	}
	if params.Search, err = SearchPattern(f.Search); err != nil {
		return nil, nil, 0, err
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("encode booking filters: %w", err)
	}
	key := sha256.Sum256(raw)
	params.MaxRows = int32(limit + 1) //nolint:gosec // At most 201.
	if f.Cursor != nil && *f.Cursor != "" {
		date, id, err := page.ParseDated(*f.Cursor)
		if err != nil {
			return nil, nil, 0, fault.Invalid
		}
		params.AfterDate, params.AfterID = &date, &id
		if prev := s.lastCount.Load(); prev != nil && prev.filter == key {
			params.PreviousSnapshot, params.PreviousCount = prev.snapshot, prev.total
		}
	}
	err = db.InUserReport(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := q.LimitBookingRead(ctx); err != nil {
			return err
		}
		rows, err = q.ListTransactions(ctx, params)
		if err != nil || !f.ReportEUR {
			return err
		}
		countRows := rows
		if len(rows) == 0 && params.AfterDate != nil {
			// A later page can disappear between requests. Read one row from the same snapshot for its window count.
			params.AfterDate, params.AfterID, params.MaxRows = nil, nil, 1
			countRows, err = q.ListTransactions(ctx, params)
			if err != nil {
				return err
			}
		}
		if len(countRows) > 0 {
			excluded = int(countRows[0].ExcludedBookings)
		}
		return nil
	})
	if err != nil {
		return nil, nil, 0, fmt.Errorf("list the transactions: %w", err)
	}
	if len(rows) > limit {
		s.lastCount.Store(&bookingCount{filter: key, snapshot: rows[0].CountSnapshot, total: rows[0].FilteredCount})
		rows = rows[:limit]
		c := page.Dated(rows[limit-1].BookingDate, rows[limit-1].ID)
		next = &c
	}
	return rows, next, excluded, nil
}

// PendingTransaction finds one entry in the current pending snapshot.
func (s *Service) PendingTransaction(ctx context.Context, userID, id uuid.UUID) (row sqlcgen.ListPendingTransactionsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := q.ListPendingTransactions(ctx, sqlcgen.ListPendingTransactionsParams{UserID: userID, ID: &id})
		if err != nil {
			return fmt.Errorf("find the pending transaction: %w", err)
		}
		if len(rows) == 0 {
			return fault.NotFound
		}
		row = rows[0]
		return nil
	})
	return row, err
}

// OriginalMoney opens only the sealed payload selected for an authorized booking.
func (s *Service) OriginalMoney(row sqlcgen.ListTransactionsRow, provider interface{ StoredDetails([]byte) bank.Details }) (string, string) {
	if len(row.OriginalPayload) == 0 {
		return "", ""
	}
	raw, err := s.cipher.OpenBytes(row.OriginalPayload, row.OriginalKey, "transaction:"+row.ID.String())
	if err != nil {
		return "", ""
	}
	details := provider.StoredDetails(raw)
	return details.OriginalAmount, details.OriginalCurrency
}

// Transaction returns one transaction.
func (s *Service) Transaction(ctx context.Context, userID, id uuid.UUID, reportEUR bool, provider interface{ StoredDetails([]byte) bank.Details }) (row sqlcgen.ListTransactionsRow, details bank.Details, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		payload, err := q.BookingPayload(ctx, sqlcgen.BookingPayloadParams{ID: id, UserID: userID})
		if err != nil && !db.IsNoRows(err) {
			return fmt.Errorf("read booking details: %w", err)
		}
		rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, ID: &id, MaxRows: 1, ReportEur: reportEUR})
		if err != nil {
			return fmt.Errorf("find the transaction: %w", err)
		}
		if len(rows) == 0 {
			return fault.NotFound
		}
		row = rows[0]
		if len(payload.RawPayload) > 0 {
			raw, openErr := s.cipher.OpenBytes(payload.RawPayload, payload.KeyID, "transaction:"+id.String())
			if openErr == nil {
				details = provider.StoredDetails(raw)
			}
		}
		return nil
	})
	return row, details, err
}
