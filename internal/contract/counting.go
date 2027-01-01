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
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
)

// Project schedules after matching so a mode switch never changes assignments.
func (in *Signals) countHousehold(user uuid.UUID, payments bool, today time.Time) {
	sources := map[uuid.UUID]string{}
	destinations := map[string]uuid.UUID{}
	names := map[uuid.UUID]string{}
	for _, a := range in.Accounts {
		if a.SpaceKind != "household" {
			sources[a.ID] = normalizeIBAN(value(a.Iban))
			continue
		}
		names[a.ID] = a.Name
		if iban := normalizeIBAN(value(a.Iban)); iban != "" {
			destinations[iban] = a.ID
		}
	}
	type schedule struct {
		id               uuid.UUID
		currency, amount string
	}
	confirmed := map[schedule][]int{}
	destination := func(c State) (uuid.UUID, bool) {
		iban := normalizeIBAN(c.Party.IBAN)
		if iban == "" && c.Latest != nil {
			iban = normalizeIBAN(c.Latest.Party.IBAN)
		}
		id, ok := destinations[iban]
		return id, ok && !c.Household
	}
	incoming := func(c State) bool {
		_, internal := destination(c)
		return internal || (payments && c.Household) || c.PersonID != nil
	}
	in.Estimates = slices.DeleteFunc(in.Estimates, incoming)
	shared := func(s State) bool { return s.Household }
	if payments {
		in.States = slices.DeleteFunc(in.States, shared)
	}
	for i, c := range in.States {
		if c.Household || c.Ended {
			continue
		}
		if target, ok := destination(c); ok {
			in.States[i].HouseholdDestination = &target
			in.States[i].Name = names[target]
			if c.Interval == Monthly && !c.final(c.NextDue()) {
				key := schedule{target, c.Currency, rat(c.Amount).RatString()}
				confirmed[key] = append(confirmed[key], i)
			}
		}
	}
	if !payments {
		in.States = slices.DeleteFunc(in.States, func(c State) bool { return c.HouseholdDestination != nil })
		in.Receipts = slices.DeleteFunc(in.Receipts, incoming)
		in.Charges = slices.DeleteFunc(in.Charges, func(c *Charge) bool {
			_, internal := destinations[normalizeIBAN(c.Party.IBAN)]
			_, shared := names[c.AccountID]
			return internal && !shared
		})
		return
	}
	db.ExcludeHouseholdBalances(in.Accounts)
	in.Charges = slices.DeleteFunc(in.Charges, func(c *Charge) bool { _, shared := names[c.AccountID]; return shared })
	// Household credits settle the oldest dues first. For personal dues,
	// offset only receipts that also appear as a paid private installment.
	type account struct {
		id       uuid.UUID
		currency string
	}
	type payment struct {
		account
		receiptBooking
	}
	credits := map[account]*big.Rat{}
	bookings := map[payment]int{}
	var paid []payment
	type openDue struct {
		index   int
		receipt State
	}
	var open []openDue
	month := today.Format("2006-01")

	for _, r := range in.Receipts {
		if r.MemberID == nil || *r.MemberID != user || r.PersonID == nil {
			continue
		}
		k := account{r.AccountID, r.Currency}
		if credits[k] == nil {
			credits[k] = new(big.Rat)
		}
		for _, booking := range r.currentReceipts {
			bookings[payment{k, booking}]++
		}
		if r.Due.Format("2006-01") <= month {
			credits[k].Add(credits[k], new(big.Rat).Sub(rat(r.Amount), r.Outstanding))
		}
		key := schedule{r.AccountID, r.Currency, rat(r.Amount).RatString()}
		if matches := confirmed[key]; len(matches) > 0 {
			index := matches[0]
			confirmed[key] = matches[1:]
			c := &in.States[index]
			c.settledReceipts = r.settledReceipts
			if r.Due.Format("2006-01") <= month {
				if c.LastCharge.Format("2006-01") == month && c.NextDue().Format("2006-01") > month {
					if c.Latest != nil {
						paid = append(paid, payment{k, receiptBooking{
							date:       c.LastCharge.Format(time.DateOnly),
							amount:     c.Latest.Amount.RatString(),
							sourceIBAN: sources[c.Latest.AccountID],
						}})
					}
				} else if c.NextDue().Format("2006-01") == month {
					open = append(open, openDue{index, r})
				}
			}
			continue
		}
		if r.Due.Format("2006-01") <= month {
			open = append(open, openDue{len(in.States), r})
		}
		r.Share = big.NewRat(1, 1)
		r.HouseholdDestination = &r.AccountID
		r.Name = names[r.AccountID]
		in.States = append(in.States, r)
	}
	for _, p := range paid {
		if bookings[p] > 0 {
			bookings[p]--
			credits[p.account].Sub(credits[p.account], rat(p.amount))
		}
	}
	for _, d := range open {
		c, r := &in.States[d.index], d.receipt
		remaining := rat(r.Amount)
		if left := credits[account{r.AccountID, r.Currency}]; left.Sign() > 0 {
			applied := new(big.Rat).Set(left)
			if applied.Cmp(remaining) > 0 {
				applied.Set(remaining)
			}
			remaining.Sub(remaining, applied)
			left.Sub(left, applied)
		}
		switch {
		case c.PersonID != nil:
			// Reopen this month if its credit paid the matched transfer instead.
			if remaining.Sign() > 0 && c.Outstanding.Sign() == 0 {
				c.steps--
			} else if remaining.Sign() == 0 && c.Outstanding.Sign() > 0 {
				c.steps++
			}
			c.Outstanding = remaining
		case remaining.Sign() == 0:
			c.steps++
		default:
			c.contributionDue = remaining
		}
	}
	in.Receipts = slices.DeleteFunc(in.Receipts, incoming)
}

// Figures holds the monthly report and current net worth for one currency.
type Figures struct {
	Monthly                  *Average
	NetWorth, HouseholdFixed *big.Rat
}

func figures(in Signals) []Figures {
	totals := map[string]*Average{}
	report := group(in, Filter{Scope: Person})
	fixed := map[string]*big.Rat{}
	for _, g := range report.Groups {
		for _, e := range g.Items {
			if g.Income || e.Saving || (!e.Household && e.HouseholdDestination == nil) {
				continue
			}
			if fixed[g.Currency] == nil {
				fixed[g.Currency] = new(big.Rat)
			}
			fixed[g.Currency].Add(fixed[g.Currency], e.Monthly)
		}
	}
	for _, t := range report.Confirmed {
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
		out = append(out, Figures{totals[code], worth[code], fixed[code]})
	}
	return out
}

// preview collects both alternatives in the same valuation batch.
type preview struct {
	monthly         *Average
	worth, fixed    *big.Rat
	missing, active bool
}

func (p *preview) collect(batch *euro.Batch, in Signals, today time.Time) {
	p.monthly = &Average{"EUR", new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)}
	p.fixed = new(big.Rat)
	p.worth = new(big.Rat)
	report := group(in, Filter{Scope: Person})
	for _, g := range report.Groups {
		for _, e := range g.Items {
			if e.Estimate {
				continue
			}
			day := e.NextDue()
			if day.IsZero() || day.After(today) {
				day = today
			}
			batch.Add(e.Monthly.FloatString(2), e.Currency, day, func(v string) {
				if v == "" {
					p.missing = true
					return
				}
				p.active = true
				n := rat(v)
				switch {
				case g.Income:
					p.monthly.Income.Add(p.monthly.Income, n)
				case e.Saving:
					p.monthly.Savings.Add(p.monthly.Savings, n)
				default:
					p.monthly.Fixed.Add(p.monthly.Fixed, n)
					if e.Household || e.HouseholdDestination != nil {
						p.fixed.Add(p.fixed, n)
					}
				}
			})
		}
	}
	for _, a := range in.Accounts {
		if rat(a.MySharePercent).Sign() == 0 {
			continue
		}
		if a.MyBalance == "" {
			p.worth = nil
			continue
		}
		batch.AddBalance(a.MyBalance, a.Currency, a.BalanceAsOf, today, func(v string) {
			if v == "" {
				p.worth = nil
				p.missing = true
				return
			}
			p.active = true
			if p.worth == nil {
				return
			}
			n := rat(v)
			if a.Kind == "loan" {
				n.Neg(n.Abs(n))
			}
			p.worth.Add(p.worth, n)
		})
	}
}

func (p preview) figures() []Figures {
	if !p.active {
		return nil
	}
	m := p.monthly
	m.Remaining.Sub(m.Income, m.Fixed).Sub(m.Remaining, m.Savings)
	return []Figures{{m, p.worth, p.fixed}}
}

// CompareCounting computes both choices from the same matched bookings.
func (s *Service) CompareCounting(ctx context.Context, user uuid.UUID, reportEUR bool) ([]Figures, []Figures, *bool, error) {
	in, err := s.loadRecurring(ctx, user, Person, time.Time{}, time.Time{}, time.Time{}, true)
	if err != nil {
		return nil, nil, nil, err
	}
	split := in
	split.Accounts = slices.Clone(in.Accounts)
	split.States = slices.Clone(in.States)
	split.Estimates = slices.Clone(in.Estimates)
	split.Charges = slices.Clone(in.Charges)
	split.Receipts = slices.Clone(in.Receipts)
	today := s.today()
	split.countHousehold(user, false, today)
	in.countHousehold(user, true, today)
	if !reportEUR {
		return figures(split), figures(in), nil, nil
	}
	var batch euro.Batch
	var share, payments preview
	share.collect(&batch, split, today)
	payments.collect(&batch, in, today)
	if err := batch.Value(ctx, sqlcgen.New(s.pool)); err != nil {
		return nil, nil, nil, err
	}
	missing := share.missing || payments.missing
	return share.figures(), payments.figures(), &missing, nil
}
