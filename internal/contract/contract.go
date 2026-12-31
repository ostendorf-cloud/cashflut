// SPDX-License-Identifier: Elastic-2.0

// Package contract finds recurring payments in the transactions and holds the contracts of a
// space. Each read combines the saved terms and explicit choices with automatic matches
// to find the current amount, next due date, suggestions and sums.
//
// A change locks the spaces of the person before the account, in the order of the category
// package.
package contract

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

const (
	// maxContracts keeps following short. Contracts that arrive with an account do not count
	// against the limit.
	maxContracts = 200
	// pageRows is how many charges one query reads.
	pageRows = 2000

	maxName         = 100
	maxCounterparty = 200
	maxIBAN         = 34
	maxNote         = 1000

	// maxDueAgeYears bounds how far back a due date can be entered, and so how many due dates one
	// read follows.
	maxDueAgeYears = 10
)

var (
	amountPattern   = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)
	ibanPattern     = regexp.MustCompile(`^[A-Z0-9]{0,34}$`)
)

// Service reads and changes contracts.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New builds a Service. now is the clock, time.Now when nil.
func New(pool *pgxpool.Pool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, now: now}
}

// today is the UTC day of the clock.
func (s *Service) today() time.Time {
	y, m, d := s.now().UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Suggestion is a recurring payment that is no contract yet.
type Suggestion struct {
	CategoryID *uuid.UUID
	// ID is the one of its latest transaction.
	ID, SpaceID, AccountID uuid.UUID
	Name                   string
	Party                  Party
	Amount, Currency       string
	Interval               Interval
	Charges                int
	LastCharge, NextDue    time.Time
	Unconfirmed, Saving    bool
}

// view is everything one read computes from.
type view struct {
	links      map[uuid.UUID]Link
	states     []State
	rejections []Rejection
	offered    []*Series
	// charges are the payments the states were followed through, and claimed those they took.
	charges []*Charge
	claimed map[uuid.UUID]bool
}

func (v view) state(id uuid.UUID) (State, error) {
	i := slices.IndexFunc(v.states, func(s State) bool { return s.ID == id })
	if i < 0 {
		return State{}, fault.NotFound
	}
	return v.states[i], nil
}

func parseDay(text string) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		return time.Time{}, fmt.Errorf("read a date: %w", err)
	}
	return day, nil
}

func value[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

func stored(row sqlcgen.ListContractsRow) (Contract, error) {
	c := Contract{
		ID: row.ID, SpaceID: row.SpaceID, Household: row.SpaceKind == "household", WithholdText: row.WithholdText,
		Share: new(big.Rat).Quo(rat(row.MySharePercent), big.NewRat(100, 1)),
		Terms: Terms{
			SavedCategory: row.CategoryID, CategoryName: row.CategoryName, AccountID: row.AccountID, Name: row.Name, Amount: row.Amount, Currency: row.Currency,
			Interval: Interval(row.BillingInterval), IntervalCount: value(row.IntervalCount), IntervalUnit: value(row.IntervalUnit), NoticeCount: int(value(row.NoticeCount)),
			NoticeUnit: NoticeUnit(value(row.NoticeUnit)), RenewalMonths: int(value(row.RenewalMonths)),
			PriceNote: row.PriceNote, Saving: row.IsSaving,
			Party: Party{Name: row.CounterpartyName, IBAN: row.CounterpartyIban},
		},
	}
	var err error
	if c.Due, err = parseDay(row.DueOn); err != nil {
		return c, err
	}
	if row.EndsOn != "" {
		c.Ends, err = parseDay(row.EndsOn)
	}
	return c, err
}

// charges reads the outgoing payments of the spaces of a person from a day on.
func charges(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, from time.Time, scope Scope) ([]*Charge, error) {
	params := sqlcgen.ListChargesParams{UserID: userID, Household: scope == Household, FromDate: from.Format(time.DateOnly), MaxRows: pageRows}
	var out []*Charge
	for {
		rows, err := q.ListCharges(ctx, params)
		if err != nil {
			return nil, fmt.Errorf("list the charges: %w", err)
		}
		for _, row := range rows {
			day, err := parseDay(row.BookingDate)
			if err != nil {
				return nil, err
			}
			out = append(out, &Charge{
				CategoryID: row.CategoryID, Category: row.CategoryName, ID: row.ID, AccountID: row.AccountID, SpaceID: row.SpaceID, Date: day, Amount: rat(row.Amount), Text: row.Amount,
				Restricted: row.Restricted, Paired: row.Paired, Currency: row.Currency, Party: NewParty(row.CounterpartyName, row.CounterpartyIban, row.AccountIban), Saving: row.Saving,
				Stored: row.CreatedAt, Origin: row.Origin,
			})
		}
		if len(rows) < pageRows {
			return out, nil
		}
		last := rows[len(rows)-1]
		params.AfterDate, params.AfterID = &last.BookingDate, &last.ID
	}
}

func rejections(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Rejection, error) {
	rows, err := q.ListContractRejections(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the rejections: %w", err)
	}
	out := make([]Rejection, 0, len(rows))
	for _, row := range rows {
		day, err := parseDay(row.LastChargeOn)
		if err != nil {
			return nil, err
		}
		out = append(out, Rejection{
			ID: row.ID, SpaceID: row.SpaceID, AccountID: row.AccountID,
			Party:  Party{Name: row.CounterpartyName, IBAN: row.CounterpartyIban},
			Amount: row.Amount, Currency: row.Currency, Interval: Interval(row.BillingInterval), LastCharge: day,
		})
	}
	return out, nil
}

// input is what a view is computed from.
type input struct {
	through       time.Time
	contributions []State
	patterns      map[uuid.UUID][]pattern
	choices       []sqlcgen.ReadChoicesRow
	income        bool
	contracts     []Contract
	rejections    []Rejection
	charges       []*Charge
}

// fetch reads the rows of a person. The computation is not part of it, so that it can run without a
// database connection and without a lock.
func (s *Service) fetch(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, scope Scope) (in input, err error) {
	rows, err := q.ListContracts(ctx, sqlcgen.ListContractsParams{UserID: userID})
	if err != nil {
		return in, fmt.Errorf("list the contracts: %w", err)
	}
	from := AddMonths(s.today(), -12*historyYears)
	in.contracts = make([]Contract, 0, len(rows))
	for _, row := range rows {
		c, err := stored(row)
		if err != nil {
			return in, err
		}
		window := c.window()
		if first := c.step(c.Due, -1).AddDate(0, 0, -window); first.Before(from) {
			from = first
		}
		in.contracts = append(in.contracts, c)
	}
	if in.rejections, err = rejections(ctx, q, userID); err != nil {
		return in, err
	}
	from, err = in.loadChoices(ctx, q, userID, false, from)
	if err != nil {
		return in, err
	}
	in.charges, err = charges(ctx, q, userID, from, scope)
	return in, err
}

// compute follows the contracts and finds the series to suggest. It stops when nobody waits for the
// result any more.
func (s *Service) compute(ctx context.Context, in input) (v view, err error) {
	if err := ctx.Err(); err != nil {
		return v, fmt.Errorf("follow the contracts: %w", err)
	}
	v = in.resolve(ctx, s.today())
	if err := ctx.Err(); err != nil {
		return v, err
	}
	return v, nil
}

// read computes the view of a person after the transaction has ended. check runs inside it first,
// when it is not nil.
func (s *Service) read(ctx context.Context, userID uuid.UUID, scope Scope, check func(*sqlcgen.Queries) error) (v view, err error) {
	var in input
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if check != nil {
			if err := check(q); err != nil {
				return err
			}
		}
		in, err = s.fetch(ctx, q, userID, scope)
		return err
	})
	if err != nil {
		return v, err
	}
	return s.compute(ctx, in)
}

func inSpace[T any](items []T, spaceID *uuid.UUID, space func(T) uuid.UUID) []T {
	if spaceID == nil {
		return items
	}
	return slices.DeleteFunc(items, func(item T) bool { return space(item) != *spaceID })
}

// List returns the contracts of the own spaces, or of one of them.
func (s *Service) List(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID) ([]State, error) {
	v, err := s.read(ctx, userID, Person, nil)
	if err != nil {
		return nil, fmt.Errorf("list the contracts: %w", err)
	}
	return inSpace(v.states, spaceID, func(x State) uuid.UUID { return x.SpaceID }), nil
}

func suggestion(series *Series) Suggestion {
	last := series.last()
	name := last.Party.Name
	if name == "" {
		name = last.Party.IBAN
	}
	name = shorten(name, maxName)
	return Suggestion{
		CategoryID: last.CategoryID, ID: last.ID, SpaceID: last.SpaceID, AccountID: last.AccountID, Name: name, Party: last.Party,
		Amount: last.Text, Currency: last.Currency, Interval: series.Interval, Charges: len(series.Charges),
		LastCharge: last.Date, NextDue: AddMonths(last.Date, intervalRules[series.Interval].months),
		Unconfirmed: series.Unconfirmed, Saving: last.Saving,
	}
}

// Suggestions returns the recurring payments that are no contract yet.
func (s *Service) Suggestions(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID) ([]Suggestion, error) {
	v, err := s.read(ctx, userID, Person, nil)
	if err != nil {
		return nil, fmt.Errorf("list the suggestions: %w", err)
	}
	out := make([]Suggestion, 0, len(v.offered))
	for _, series := range v.offered {
		out = append(out, suggestion(series))
	}
	return inSpace(out, spaceID, func(x Suggestion) uuid.UUID { return x.SpaceID }), nil
}

// Rejections returns the rejected suggestions of the own spaces, or of one of them.
func (s *Service) Rejections(ctx context.Context, userID uuid.UUID, spaceID *uuid.UUID) (out []Rejection, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		out, err = rejections(ctx, q, userID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the rejections: %w", err)
	}
	return inSpace(out, spaceID, func(x Rejection) uuid.UUID { return x.SpaceID }), nil
}

// needs refuses the household scope for a person without a household.
func needs(ctx context.Context, userID uuid.UUID, scope Scope) func(*sqlcgen.Queries) error {
	return func(q *sqlcgen.Queries) error {
		if scope != Household {
			return nil
		}
		_, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "household"})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the household: %w", err)
		}
		return nil
	}
}

// Summary adds up the contracts. A person without a household has no household summary.
func (s *Service) Summary(ctx context.Context, userID uuid.UUID, scope Scope) (out Summary, err error) {
	if scope != Person && scope != Household {
		return out, fault.Invalid
	}
	v, err := s.recurring(ctx, userID, scope, time.Time{}, time.Time{})
	if err != nil {
		return out, err
	}
	return Summarize(v.States, scope, s.today()), nil
}

// Overview reads once and returns the contracts that have not ended, and the sums of the same
// states. Without the household its contracts are left out.
func (s *Service) Overview(ctx context.Context, userID uuid.UUID, scope Scope, withHousehold bool) ([]State, Summary, error) {
	return s.overview(ctx, userID, scope, withHousehold, nil)
}

// SpaceOverview excludes other spaces before calculating totals.
func (s *Service) SpaceOverview(ctx context.Context, userID uuid.UUID, scope Scope, space uuid.UUID) ([]State, Summary, error) {
	return s.overview(ctx, userID, scope, scope == Household, &space)
}

func (s *Service) overview(ctx context.Context, userID uuid.UUID, scope Scope, withHousehold bool, space *uuid.UUID) ([]State, Summary, error) {
	if scope != Person && scope != Household {
		return nil, Summary{}, fault.Invalid
	}
	var entries []State
	if space == nil && withHousehold && scope == Person {
		v, err := s.recurring(ctx, userID, scope, time.Time{}, time.Time{})
		if err != nil {
			return nil, Summary{}, err
		}
		entries = v.States
	} else {
		v, err := s.read(ctx, userID, scope, nil)
		if err != nil {
			return nil, Summary{}, fmt.Errorf("list the contracts: %w", err)
		}
		entries = v.states
	}
	states := slices.DeleteFunc(entries, func(x State) bool {
		return space != nil && x.SpaceID != *space || x.Ended || (x.Household && !withHousehold) || (scope == Household && !x.Household) ||
			(scope == Person && x.Share.Sign() == 0)
	})
	return states, Summarize(states, scope, s.today()), nil
}

func validText(value string, limit int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= limit && !strings.ContainsRune(value, 0)
}

func validDay(day time.Time) bool { return day.Year() >= 1900 && day.Year() <= 2200 }

// check returns the terms in the form they are stored in.
func (t Terms) check(today time.Time) (Terms, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Party = Party{Name: strings.TrimSpace(t.Party.Name), IBAN: normalizeIBAN(t.Party.IBAN)}
	interval := t.normalizeInterval()
	unit := t.NoticeUnit == Day || t.NoticeUnit == Week || t.NoticeUnit == Month
	switch {
	case t.Name == "" || !validText(t.Name, maxName),
		!amountPattern.MatchString(t.Amount) || rat(t.Amount).Sign() <= 0,
		!currencyPattern.MatchString(t.Currency),
		!interval,
		!validDay(t.Due) || t.Due.Before(AddMonths(today, -12*maxDueAgeYears)),
		!t.Ends.IsZero() && !validDay(t.Ends),
		t.NoticeCount < 0 || t.NoticeCount > 365,
		(t.NoticeCount == 0) != (t.NoticeUnit == ""),
		t.NoticeUnit != "" && !unit,
		t.RenewalMonths < 0 || t.RenewalMonths > 120,
		t.RenewalMonths > 0 && t.Ends.IsZero(),
		!validText(t.PriceNote, maxNote),
		!validText(t.Party.Name, maxCounterparty),
		!ibanPattern.MatchString(t.Party.IBAN):
		return t, fault.Invalid
	}
	return t, nil
}

// lockAccount locks an account of the spaces of the person and returns its space.
func lockAccount(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (uuid.UUID, error) {
	row, err := q.LockAccount(ctx, sqlcgen.LockAccountParams{ID: id, UserID: userID})
	if db.IsNoRows(err) {
		return uuid.Nil, fault.NotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("lock the account: %w", err)
	}
	return row.SpaceID, nil
}

// write runs a change that locks the spaces of the person first and tells the clients after.
func (s *Service) write(ctx context.Context, userID uuid.UUID, change func(*sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := account.LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		if err := change(q); err != nil {
			return err
		}
		return events.Announce(ctx, q, userID)
	})
}

func room(ctx context.Context, q *sqlcgen.Queries, spaceID uuid.UUID) error {
	n, err := q.CountContracts(ctx, spaceID)
	if err != nil {
		return fmt.Errorf("count the contracts: %w", err)
	}
	if n >= maxContracts {
		return fault.LimitReached
	}
	return nil
}

func optional[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

func day(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	text := t.Format(time.DateOnly)
	return &text
}

func params(id, spaceID uuid.UUID, t Terms) sqlcgen.InsertContractParams {
	return sqlcgen.InsertContractParams{
		CategoryID: t.SavedCategory, ID: id, SpaceID: spaceID, AccountID: t.AccountID, Name: t.Name, Amount: t.Amount, Currency: t.Currency,
		BillingInterval: string(t.Interval), IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit), DueOn: t.Due.Format(time.DateOnly),
		NoticeCount: optional(int32(t.NoticeCount)), //nolint:gosec // G115: check limits it to 365.
		NoticeUnit:  optional(string(t.NoticeUnit)), EndsOn: day(t.Ends),
		RenewalMonths: optional(int32(t.RenewalMonths)), //nolint:gosec // G115: check limits it to 120.
		PriceNote:     t.PriceNote, IsSaving: t.Saving, CounterpartyName: t.Party.Name, CounterpartyIban: t.Party.IBAN,
	}
}

// state computes one contract.
func (s *Service) state(ctx context.Context, in input, id uuid.UUID) (State, error) {
	v, err := s.compute(ctx, in)
	if err != nil {
		return State{}, err
	}
	return v.state(id)
}

// Create adds a contract, by hand or from a suggestion.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in Terms) (out State, err error) {
	if in, err = in.check(s.today()); err != nil {
		return out, err
	}
	id := uuid.Must(uuid.NewV7())
	var rows input
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		spaceID, err := lockAccount(ctx, q, userID, in.AccountID)
		if err != nil {
			return err
		}
		if err := room(ctx, q, spaceID); err != nil {
			return err
		}
		if err := validateCategory(ctx, q, spaceID, in); err != nil {
			return err
		}
		if err := q.InsertContract(ctx, params(id, spaceID, in)); err != nil {
			return fmt.Errorf("store the contract: %w", err)
		}
		if err := linkNew(ctx, q, userID, id, spaceID, in, false); err != nil {
			return err
		}
		rows, err = s.fetch(ctx, q, userID, Person)
		return err
	})
	if err != nil {
		return out, err
	}
	return s.state(ctx, rows, id)
}

// find returns a contract the person sees, and locks its account.
func find(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.ListContractsRow, error) {
	rows, err := q.ListContracts(ctx, sqlcgen.ListContractsParams{UserID: userID})
	if err != nil {
		return sqlcgen.ListContractsRow{}, fmt.Errorf("find the contract: %w", err)
	}
	i := slices.IndexFunc(rows, func(r sqlcgen.ListContractsRow) bool { return r.ID == id })
	if i < 0 {
		return sqlcgen.ListContractsRow{}, fault.NotFound
	}
	_, err = lockAccount(ctx, q, userID, rows[i].AccountID)
	return rows[i], err
}

// checkDocumentMove holds the contract until the move commits. Uploads take the same lock.
func checkDocumentMove(ctx context.Context, q *sqlcgen.Queries, userID, id, from, to uuid.UUID, recipient *uuid.UUID) error {
	if from == to {
		return nil
	}
	source, err := q.LockAccount(ctx, sqlcgen.LockAccountParams{ID: from, UserID: userID})
	if err != nil {
		return fmt.Errorf("lock source account: %w", err)
	}
	destination, err := q.LockAccount(ctx, sqlcgen.LockAccountParams{ID: to, UserID: userID})
	if err != nil {
		return fmt.Errorf("lock destination account: %w", err)
	}
	if source.ManagedBy == destination.ManagedBy {
		return nil
	}
	if _, err = q.LockContract(ctx, sqlcgen.LockContractParams{ID: id, UserID: userID}); err != nil {
		return fmt.Errorf("lock contract: %w", err)
	}
	count, err := q.CountContractDocuments(ctx, sqlcgen.CountContractDocumentsParams{UserID: userID, ContractID: id})
	if err != nil {
		return fmt.Errorf("check contract documents: %w", err)
	}
	if count == 0 {
		return nil
	}
	if userID != source.ManagedBy {
		return fault.DocumentManagerRequired
	}
	if recipient == nil || *recipient != destination.ManagedBy {
		return fault.ConfirmDocumentTransfer
	}
	return nil
}

// Update replaces the values of a contract.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, in Terms, recipient *uuid.UUID) (out State, err error) {
	if in, err = in.check(s.today()); err != nil {
		return out, err
	}
	var rows input
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		old, err := find(ctx, q, userID, id)
		if err != nil {
			return err
		}
		spaceID, err := lockAccount(ctx, q, userID, in.AccountID)
		if err != nil {
			return err
		}
		if err := checkDocumentMove(ctx, q, userID, id, old.AccountID, in.AccountID, recipient); err != nil {
			return err
		}
		if in.Booking != nil {
			return fault.Invalid
		}
		if err := validateCategory(ctx, q, spaceID, in); err != nil {
			return err
		}
		if spaceID != old.SpaceID {
			if err := q.DetachCostChoices(ctx, &id); err != nil {
				return err
			}
			if err := q.DetachCostPatterns(ctx, &id); err != nil {
				return err
			}
			in.ClearCategory = in.SavedCategory == nil

			if err := room(ctx, q, spaceID); err != nil {
				return err
			}
		}
		p := params(id, spaceID, in)
		if err := q.UpdateContract(ctx, sqlcgen.UpdateContractParams{
			ClearCategory: in.ClearCategory, CategoryID: in.SavedCategory, ID: p.ID, SpaceID: p.SpaceID, AccountID: p.AccountID, Name: p.Name, Amount: p.Amount, Currency: p.Currency,
			BillingInterval: p.BillingInterval, IntervalCount: p.IntervalCount, IntervalUnit: p.IntervalUnit, DueOn: p.DueOn, NoticeCount: p.NoticeCount, NoticeUnit: p.NoticeUnit,
			EndsOn: p.EndsOn, RenewalMonths: p.RenewalMonths, PriceNote: p.PriceNote, IsSaving: p.IsSaving,
			CounterpartyName: p.CounterpartyName, CounterpartyIban: p.CounterpartyIban,
		}); err != nil {
			return fmt.Errorf("change the contract: %w", err)
		}
		rows, err = s.fetch(ctx, q, userID, Person)
		return err
	})
	if err != nil {
		return out, err
	}
	return s.state(ctx, rows, id)
}

// Delete removes a contract.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		if _, err := find(ctx, q, userID, id); err != nil {
			return err
		}
		if err := q.DeleteContract(ctx, id); err != nil {
			return fmt.Errorf("delete the contract: %w", err)
		}
		return nil
	})
}

// Reject turns a suggestion down, by the ID it has now. The suggestion is found before the spaces
// are locked, so that the others of a household do not wait for the computation.
func (s *Service) Reject(ctx context.Context, userID, id uuid.UUID) error {
	v, err := s.read(ctx, userID, Person, nil)
	if err != nil {
		return fmt.Errorf("find the suggestion: %w", err)
	}
	i := slices.IndexFunc(v.offered, func(x *Series) bool { return x.last().ID == id })
	if i < 0 {
		return fault.NotFound
	}
	last, interval := v.offered[i].last(), v.offered[i].Interval
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		spaceID, err := lockAccount(ctx, q, userID, last.AccountID)
		if err != nil {
			return err
		}
		// Another request may have rejected it since it was found.
		all, err := rejections(ctx, q, userID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(all, func(r Rejection) bool {
			return r.AccountID == last.AccountID && r.Currency == last.Currency && r.Party == last.Party &&
				r.Interval == interval && r.LastCharge.Equal(last.Date) && rat(r.Amount).Cmp(last.Amount) == 0
		}) {
			return fault.NotFound
		}
		if err := q.InsertContractRejection(ctx, sqlcgen.InsertContractRejectionParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, AccountID: last.AccountID,
			CounterpartyName: last.Party.Name, CounterpartyIban: last.Party.IBAN, Amount: last.Text, Currency: last.Currency,
			BillingInterval: string(interval), LastChargeOn: last.Date.Format(time.DateOnly),
		}); err != nil {
			return fmt.Errorf("store the rejection: %w", err)
		}
		return nil
	})
}

// Restore removes a rejection, so the payments can be suggested again.
func (s *Service) Restore(ctx context.Context, userID, id uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		all, err := rejections(ctx, q, userID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(all, func(r Rejection) bool { return r.ID == id })
		if i < 0 {
			return fault.NotFound
		}
		if _, err := lockAccount(ctx, q, userID, all[i].AccountID); err != nil {
			return err
		}
		if err := q.DeleteContractRejection(ctx, id); err != nil {
			return fmt.Errorf("delete the rejection: %w", err)
		}
		return nil
	})
}
