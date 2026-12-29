// SPDX-License-Identifier: Elastic-2.0

package interest

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

type accountEntry struct {
	row     sqlcgen.ListAccountsRow
	balance *big.Rat
	terms   []Term
	daily   map[time.Time]*big.Rat
}

// AccountSnapshot is the in-memory data of one account for Loaded.
type AccountSnapshot struct {
	AccountID uuid.UUID
	Kind      string
	Balance   *big.Rat
	Terms     []Term
	Daily     map[time.Time]*big.Rat
}

// FromSnapshots builds a Loaded view from in-memory snapshots.
func FromSnapshots(snapshots []AccountSnapshot, today time.Time) *Loaded {
	today = utcDay(today)
	entries := make(map[uuid.UUID]*accountEntry, len(snapshots))
	for _, s := range snapshots {
		entries[s.AccountID] = &accountEntry{
			row:     sqlcgen.ListAccountsRow{ID: s.AccountID, Kind: s.Kind},
			balance: cloneRat(s.Balance),
			terms:   sortedTerms(s.Kind, s.Terms),
			daily:   s.Daily,
		}
	}
	return &Loaded{today: today, accounts: entries}
}

// Loaded holds the interest terms and running-year daily balances for the visible accounts in one
// transaction, used by goals, forecast and alerts.
type Loaded struct {
	today       time.Time
	accounts    map[uuid.UUID]*accountEntry
	settings    map[string]TaxSettings
	projections map[string]projection
}

// LoadTerms reads the visible accounts' terms for reminders without loading daily balances.
func LoadTerms(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, rows []sqlcgen.ListAccountsRow, today time.Time) (*Loaded, error) {
	today = utcDay(today)
	currencyCount := map[uuid.UUID]int{}
	for _, r := range rows {
		currencyCount[r.ID]++
	}
	entries := map[uuid.UUID]*accountEntry{}
	for _, r := range rows {
		if currencyCount[r.ID] != 1 || (r.Kind != KindSavings && r.Kind != KindFixedTerm) {
			continue
		}
		var bal *big.Rat
		if r.Balance != "" {
			b, ok := new(big.Rat).SetString(r.Balance)
			if !ok {
				return nil, fmt.Errorf("read balance")
			}
			bal = b
		}
		entries[r.ID] = &accountEntry{row: r, balance: bal}
	}
	if len(entries) == 0 {
		return &Loaded{today: today, accounts: entries}, nil
	}

	termRows, err := q.ListInterestTerms(ctx, sqlcgen.ListInterestTermsParams{UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list the interest terms: %w", err)
	}
	for _, tr := range termRows {
		e := entries[tr.AccountID]
		if e == nil || tr.Kind != e.row.Kind {
			continue
		}
		t, err := termFromRow(tr)
		if err != nil {
			return nil, err
		}
		e.terms = append(e.terms, t)
	}

	for _, e := range entries {
		e.terms = sortedTerms(e.row.Kind, e.terms)
	}
	return &Loaded{today: today, accounts: entries}, nil
}

// Load reads interest terms for visible accounts and daily balances since 1 January for savings
// accounts that have at least one term of their current kind.
func Load(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, rows []sqlcgen.ListAccountsRow, today time.Time) (*Loaded, error) {
	loaded, err := LoadTerms(ctx, q, userID, rows, today)
	if err != nil {
		return nil, err
	}
	settings, err := q.ListInterestTaxSettings(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("read interest tax settings: %w", err)
	}
	loaded.settings = map[string]TaxSettings{}
	for _, v := range settings {
		loaded.settings[v.Kind] = effective(v, loaded.today.Year())
	}
	entries, today := loaded.accounts, loaded.today
	savingsIDs := []uuid.UUID{}
	for id, e := range entries {
		if len(e.terms) == 0 {
			continue
		}
		if e.row.Kind == KindSavings {
			savingsIDs = append(savingsIDs, id)
		}
	}

	if len(savingsIDs) > 0 {
		jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
		dailyRows, err := q.ListDailyBalances(ctx, sqlcgen.ListDailyBalancesParams{
			AccountIds: savingsIDs,
			FromDay:    jan1.Format(time.DateOnly),
			ToDay:      today.Format(time.DateOnly),
		})
		if err != nil {
			return nil, fmt.Errorf("list daily balances: %w", err)
		}
		for _, dr := range dailyRows {
			e := entries[dr.AccountID]
			if e == nil || dr.Currency != e.row.Currency {
				continue
			}
			day, err := time.Parse(time.DateOnly, dr.Day)
			if err != nil {
				return nil, fmt.Errorf("parse balance day: %w", err)
			}
			bal, ok := new(big.Rat).SetString(dr.Balance)
			if !ok {
				return nil, fmt.Errorf("parse daily balance")
			}
			if e.daily == nil {
				e.daily = map[time.Time]*big.Rat{}
			}
			e.daily[day] = bal
		}
	}

	return loaded, nil
}

// Current returns the rate in force today for accountID, or nil.
func (l *Loaded) Current(accountID uuid.UUID) *Current {
	if l == nil {
		return nil
	}
	e := l.accounts[accountID]
	if e == nil || len(e.terms) == 0 {
		return nil
	}
	return CurrentRate(e.row.Kind, e.terms, l.today)
}

// HasRateForHorizon reports whether the account has a rate in force today or paying up to until.
func (l *Loaded) HasRateForHorizon(accountID uuid.UUID, until time.Time) bool {
	if l == nil {
		return false
	}
	e := l.accounts[accountID]
	if e == nil || len(e.terms) == 0 || e.balance == nil {
		return false
	}
	if CurrentRate(e.row.Kind, e.terms, l.today) != nil {
		return true
	}
	return len(Payments(e.row.Kind, e.terms, e.daily, e.balance, l.today, until)) > 0
}

// DepositStillPays reports whether a fixed-term deposit has at least one term ending after today.
func (l *Loaded) DepositStillPays(accountID uuid.UUID) bool {
	if l == nil {
		return false
	}
	e := l.accounts[accountID]
	if e == nil || e.row.Kind != KindFixedTerm {
		return false
	}
	for _, t := range e.terms {
		if t.EndsOn != nil && t.EndsOn.After(l.today) {
			return true
		}
	}
	return false
}

// Payments returns expected payments after today up to and including until for accountID.
func (l *Loaded) Payments(accountID uuid.UUID, until time.Time) []Payment {
	if l == nil {
		return nil
	}
	e := l.accounts[accountID]
	if e == nil || len(e.terms) == 0 || e.balance == nil {
		return nil
	}
	return Payments(e.row.Kind, e.terms, e.daily, e.balance, l.today, until)
}

// GoalInterest computes the expected interest up to and including due for a goal linked to
// accountID, scaled by sharePercent (0..100) and rounded half away from zero to the cent.
// The second return value is false when the account has no active or upcoming rate up to due.
func (l *Loaded) GoalInterest(accountID uuid.UUID, due time.Time, sharePercent *big.Rat) (*big.Rat, bool) {
	if l == nil || !l.HasRateForHorizon(accountID, due) {
		return nil, false
	}
	payments := l.Payments(accountID, due)
	sum := new(big.Rat)
	for _, p := range payments {
		if p.StaysOnAccount {
			sum.Add(sum, p.Interest)
		}
	}
	if sharePercent != nil {
		sum = Round2(new(big.Rat).Quo(new(big.Rat).Mul(sum, sharePercent), big.NewRat(100, 1)))
	}
	return sum, true
}

// Expiring returns alert subjects (termID:YYYY-MM-DD) for deposits and savings offers ending
// between today and today+withinDays (both inclusive) that have no later term of the same kind.
func (l *Loaded) Expiring(withinDays int) (deposits, offers []string) {
	if l == nil {
		return nil, nil
	}
	until := l.today.AddDate(0, 0, withinDays)
	for _, e := range l.accounts {
		if len(e.terms) == 0 {
			continue
		}
		last := e.terms[len(e.terms)-1]
		if last.EndsOn == nil || last.EndsOn.Before(l.today) || last.EndsOn.After(until) {
			continue
		}
		subject := last.ID.String() + ":" + last.EndsOn.Format(time.DateOnly)
		switch e.row.Kind {
		case KindFixedTerm:
			deposits = append(deposits, subject)
		case KindSavings:
			offers = append(offers, subject)
		}
	}
	slices.Sort(deposits)
	slices.Sort(offers)
	return deposits, offers
}

func termFromRow(r sqlcgen.ListInterestTermsRow) (Term, error) {
	validFrom, err := time.Parse(time.DateOnly, r.ValidFrom)
	if err != nil {
		return Term{}, fmt.Errorf("parse term valid_from: %w", err)
	}
	rate, ok := new(big.Rat).SetString(r.Rate)
	if !ok {
		return Term{}, fmt.Errorf("parse term rate")
	}
	t := Term{
		ID:        r.ID,
		Kind:      r.Kind,
		ValidFrom: validFrom,
		Rate:      rate,
		Payout:    r.Payout,
	}
	if r.EndsOn != "" {
		e, err := time.Parse(time.DateOnly, r.EndsOn)
		if err != nil {
			return Term{}, fmt.Errorf("parse term ends_on: %w", err)
		}
		t.EndsOn = &e
	}
	if r.AmountLimit != "" {
		al, ok := new(big.Rat).SetString(r.AmountLimit)
		if !ok {
			return Term{}, fmt.Errorf("parse term amount_limit")
		}
		t.AmountLimit = al
	}
	if r.BaseRate != "" {
		br, ok := new(big.Rat).SetString(r.BaseRate)
		if !ok {
			return Term{}, fmt.Errorf("parse term base_rate")
		}
		t.BaseRate = br
	}
	return t, nil
}
