// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"context"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
)

// Project schedules after matching so a mode switch never changes assignments.
func (in *Signals) countHousehold(user uuid.UUID, payments bool) {
	destinations := map[string]uuid.UUID{}
	names := map[uuid.UUID]string{}
	for _, a := range in.Accounts {
		if a.SpaceKind != "household" {
			continue
		}
		names[a.ID] = a.Name
		if iban := normalizeIBAN(value(a.Iban)); iban != "" {
			destinations[iban] = a.ID
		}
	}
	type schedule struct {
		id       uuid.UUID
		currency string
	}
	confirmed := map[schedule]bool{}
	for i, c := range in.States {
		if c.Household || c.Ended {
			continue
		}
		iban := normalizeIBAN(c.Party.IBAN)
		if iban == "" && c.Latest != nil {
			iban = normalizeIBAN(c.Latest.Party.IBAN)
		}
		if target, ok := destinations[iban]; ok {
			in.States[i].HouseholdDestination = &target
			in.States[i].Name = names[target]
			confirmed[schedule{target, c.Currency}] = true
		}
	}
	if !payments {
		in.States = slices.DeleteFunc(in.States, func(c State) bool { return c.HouseholdDestination != nil })
		in.Receipts = slices.DeleteFunc(in.Receipts, func(c State) bool { return c.MemberID != nil && *c.MemberID == user })
		return
	}
	db.ExcludeHouseholdBalances(in.Accounts)
	in.Charges = slices.DeleteFunc(in.Charges, func(c *Charge) bool { _, shared := names[c.AccountID]; return shared })
	shared := func(s State) bool { return s.Household }
	in.States = slices.DeleteFunc(in.States, shared)
	in.Estimates = slices.DeleteFunc(in.Estimates, shared)
	for _, r := range in.Receipts {
		if r.MemberID == nil || *r.MemberID != user || r.PersonID == nil {
			continue
		}
		if confirmed[schedule{r.AccountID, r.Currency}] {
			continue
		}
		r.Share = big.NewRat(1, 1)
		r.HouseholdDestination = &r.AccountID
		r.Name = names[r.AccountID]
		in.States = append(in.States, r)
	}
	in.Receipts = slices.DeleteFunc(in.Receipts, shared)
}

// Figures holds the monthly report and current net worth for one currency.
type Figures struct {
	Monthly  *Average
	NetWorth *big.Rat
}

func figures(in Signals) []Figures {
	totals := map[string]*Average{}
	for _, t := range group(in, Filter{Scope: Person}).Confirmed {
		totals[t.Currency] = t
	}
	worth := map[string]*big.Rat{}
	for _, a := range in.Accounts {
		if rat(a.MySharePercent).Sign() == 0 {
			continue
		}
		code := a.Currency
		if totals[code] == nil {
			totals[code] = &Average{code, new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)}
		}
		if _, ok := worth[code]; !ok {
			worth[code] = new(big.Rat)
		}
		if a.MyBalance == "" || worth[code] == nil {
			worth[code] = nil
			continue
		}
		v := rat(a.MyBalance)
		if a.Kind == "loan" {
			v.Neg(v.Abs(v))
		}
		worth[code].Add(worth[code], v)
	}
	out := make([]Figures, 0, len(totals))
	for _, code := range slices.Sorted(maps.Keys(totals)) {
		out = append(out, Figures{totals[code], worth[code]})
	}
	return out
}

// CompareCounting computes both choices from the same matched bookings.
func (s *Service) CompareCounting(ctx context.Context, user uuid.UUID) ([]Figures, []Figures, error) {
	in, err := s.loadRecurring(ctx, user, Person, time.Time{}, time.Time{}, true)
	if err != nil {
		return nil, nil, err
	}
	split := in
	split.States = slices.Clone(in.States)
	split.Receipts = slices.Clone(in.Receipts)
	split.countHousehold(user, false)
	share := figures(split)
	in.countHousehold(user, true)
	return share, figures(in), nil
}
