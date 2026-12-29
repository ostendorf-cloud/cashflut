// SPDX-License-Identifier: Elastic-2.0

package interest

import (
	"iter"
	"math/big"
	"time"

	"github.com/google/uuid"
)

// ScopedPayment holds interest for the scope, but leaves principal at the whole deposit value.
type ScopedPayment struct {
	Payment
	Tax *big.Rat
}

type projection struct {
	until    time.Time
	payments map[uuid.UUID][]ScopedPayment
}

// stream pauses savings at each payment so all accounts can share the day's allowance
// before accrual resumes on the adjusted whole balance. Fixed deposits never compound.
func (e *accountEntry) stream(today, until time.Time) iter.Seq2[Payment, *big.Rat] {
	return func(yield func(Payment, *big.Rat) bool) {
		if e.row.Kind == KindSavings {
			simulateSavings(e.terms, e.daily, e.balance, today, until, yield)
			return
		}
		payments, _ := simulateFixedTerm(e.terms, e.balance, today, until)
		for _, p := range payments {
			if !yield(p, nil) {
				return
			}
		}
	}
}

type pending struct {
	next              func() (Payment, *big.Rat, bool)
	fraction, balance *big.Rat
	payment           Payment
}

func (p *pending) advance() bool {
	v, b, ok := p.next()
	if ok {
		v.Interest = Round2(new(big.Rat).Mul(v.Interest, p.fraction))
		p.payment, p.balance = v, b
	}
	return ok
}

func (l *Loaded) project(scope string, until time.Time) projection {
	settings := l.settings[scope]
	out := projection{until: until, payments: map[uuid.UUID][]ScopedPayment{}}
	pendingByID := map[uuid.UUID]*pending{}
	for id, e := range l.accounts {
		if e.row.Currency != "EUR" || e.balance == nil || len(e.terms) == 0 {
			continue
		}
		fraction := big.NewRat(1, 1)
		if scope == "household" {
			if e.row.SpaceKind != scope {
				continue
			}
		} else {
			share := decimal(e.row.MySharePercent)
			if share == nil || share.Sign() <= 0 {
				continue
			}
			fraction.Quo(share, big.NewRat(100, 1))
		}
		out.payments[id] = nil
		next, stop := iter.Pull2(e.stream(l.today, until))
		defer stop()
		p := &pending{next: next, fraction: fraction}
		if p.advance() {
			pendingByID[id] = p
		}
	}
	year, remaining := l.today.Year(), decimal(settings.RemainingAllowance)
	rate := new(big.Rat).Quo(decimal(settings.Rate), big.NewRat(100, 1))
	for len(pendingByID) > 0 {
		day := until
		for _, p := range pendingByID {
			day = minTime(day, p.payment.Day)
		}
		if year != day.Year() {
			year, remaining = day.Year(), decimal(settings.AnnualAllowance)
		}
		total := new(big.Rat)
		for _, p := range pendingByID {
			if p.payment.Day.Equal(day) && p.payment.Interest.Sign() > 0 {
				total.Add(total, p.payment.Interest)
			}
		}
		factor := new(big.Rat)
		if total.Cmp(remaining) > 0 {
			factor.Mul(factor.Quo(new(big.Rat).Sub(total, remaining), total), rate)
			remaining.SetInt64(0)
		} else {
			remaining.Sub(remaining, total)
		}
		for id, p := range pendingByID {
			v := p.payment
			if !v.Day.Equal(day) {
				continue
			}
			tax := new(big.Rat)
			if v.Interest.Sign() > 0 {
				tax = Round2(tax.Mul(v.Interest, factor))
				v.Interest = new(big.Rat).Sub(v.Interest, tax)
				if p.balance != nil {
					p.balance.Sub(p.balance, new(big.Rat).Quo(tax, p.fraction))
				}
			}
			out.payments[id] = append(out.payments[id], ScopedPayment{v, tax})
			if !p.advance() {
				delete(pendingByID, id)
			}
		}
	}
	return out
}

// NetPayments returns already scaled payments when the estimate applies. Other
// accounts keep their caller's original gross rounding rule.
func (l *Loaded) NetPayments(scope string, id uuid.UUID, until time.Time) ([]ScopedPayment, bool) {
	if !l.settings[scope].Enabled {
		return nil, false
	}
	if l.projections == nil {
		l.projections = map[string]projection{}
	}
	proj := l.projections[scope]
	if proj.until.Before(until) {
		proj = l.project(scope, until)
		l.projections[scope] = proj
	}
	payments, ok := proj.payments[id]
	for i, p := range payments {
		if p.Day.After(until) {
			return payments[:i], ok
		}
	}
	return payments, ok
}
