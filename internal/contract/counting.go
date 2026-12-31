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

// contributions projects the member's own schedules without changing shared contracts.
func (in *Signals) contributions(user uuid.UUID) {
	db.ExcludeHouseholdBalances(in.Accounts)
	shared := func(s State) bool { return s.Household }
	in.States = slices.DeleteFunc(in.States, shared)
	in.Estimates = slices.DeleteFunc(in.Estimates, shared)
	for _, r := range in.Receipts {
		if r.MemberID == nil || *r.MemberID != user || r.PersonID == nil {
			continue
		}
		r.Share = big.NewRat(1, 1)
		for _, a := range in.Accounts {
			if a.ID == r.AccountID {
				r.Name = a.Name
				break
			}
		}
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
	share := figures(in)
	in.contributions(user)
	return share, figures(in), nil
}
