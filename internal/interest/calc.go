// SPDX-License-Identifier: Elastic-2.0

// Package interest stores interest rate terms for savings accounts and fixed-term deposits,
// computes expected interest before tax, and derives rate suggestions from booked interest.
package interest

import (
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// The supported account kinds for interest terms.
const (
	KindSavings   = "savings"
	KindFixedTerm = "fixed_term"
)

// The supported payout schedules.
const (
	PayoutMonthly   = "monthly"
	PayoutQuarterly = "quarterly"
	PayoutYearly    = "yearly"
	PayoutAtEnd     = "at_end"
)

// Term is one entered interest rate term.
type Term struct {
	ID          uuid.UUID
	Kind        string
	ValidFrom   time.Time
	Rate        *big.Rat
	Payout      string
	EndsOn      *time.Time
	AmountLimit *big.Rat
	BaseRate    *big.Rat
}

// Current is the effective rate in force today.
type Current struct {
	TermID      uuid.UUID
	Rate        *big.Rat
	Payout      string
	ValidFrom   time.Time
	EndsOn      *time.Time
	AmountLimit *big.Rat
	BaseRate    *big.Rat
}

// Payment is an expected payment after today.
type Payment struct {
	Day      time.Time
	Interest *big.Rat
	// Principal is non-nil only when a fixed-term deposit returns its principal on Day.
	Principal *big.Rat
	// StaysOnAccount is true for savings payments and for the final payment of a fixed-term deposit.
	StaysOnAccount bool
}

// Year is the estimated interest of the running calendar year, before tax.
type Year struct {
	From     time.Time
	Earned   *big.Rat
	Expected *big.Rat
}

// Booking is one interest transaction for the rate suggestion.
type Booking struct {
	Day    time.Time
	Amount *big.Rat
}

// Suggestion is a rate derived from booked interest and daily balances.
type Suggestion struct {
	Rate      *big.Rat
	Payout    string
	ValidFrom time.Time
	Payments  int
}

func utcDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func cloneRat(r *big.Rat) *big.Rat {
	if r == nil {
		return nil
	}
	return new(big.Rat).Set(r)
}

func cloneTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := utcDay(*t)
	return &v
}

// roundHalfAway rounds r to the nearest multiple of 1/scale, half away from zero.
func roundHalfAway(r *big.Rat, scale int64) *big.Rat {
	if r == nil || r.Sign() == 0 {
		return new(big.Rat)
	}
	neg := r.Sign() < 0
	abs := new(big.Rat).Abs(r)
	scaled := new(big.Rat).Mul(abs, big.NewRat(scale, 1))
	q, rem := new(big.Int).QuoRem(scaled.Num(), scaled.Denom(), new(big.Int))
	twoRem := new(big.Int).Lsh(rem, 1)
	if twoRem.Cmp(scaled.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return new(big.Rat).SetFrac(q, big.NewInt(scale))
}

// Round2 rounds r half away from zero to two decimals.
func Round2(r *big.Rat) *big.Rat { return roundHalfAway(r, 100) }

func daysBetween(a, b time.Time) int64 {
	return int64(b.Sub(a) / (24 * time.Hour))
}

func daysInYear(year int) int64 {
	if (year%4 == 0 && year%100 != 0) || year%400 == 0 {
		return 366
	}
	return 365
}

func endOfMonth(d time.Time) time.Time {
	return time.Date(d.Year(), d.Month()+1, 0, 0, 0, 0, 0, time.UTC)
}

func endOfQuarter(d time.Time) time.Time {
	qEndMonth := ((d.Month()-1)/3 + 1) * 3
	return time.Date(d.Year(), qEndMonth+1, 0, 0, 0, 0, 0, time.UTC)
}

func endOfYear(d time.Time) time.Time {
	return time.Date(d.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)
}

func nextPayDay(d time.Time, payout string) time.Time {
	switch payout {
	case PayoutMonthly:
		return endOfMonth(d)
	case PayoutQuarterly:
		return endOfQuarter(d)
	default:
		return endOfYear(d)
	}
}

func isPaymentDay(d time.Time, payout string) bool {
	if d.AddDate(0, 0, 1).Day() != 1 {
		return false
	}
	switch payout {
	case PayoutMonthly:
		return true
	case PayoutQuarterly:
		return d.Month()%3 == 0
	case PayoutYearly:
		return d.Month() == time.December
	default:
		return false
	}
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// sortedTerms filters terms to kind (when set) and returns them sorted by ValidFrom ascending.
func sortedTerms(kind string, terms []Term) []Term {
	out := make([]Term, 0, len(terms))
	for _, t := range terms {
		if kind != "" && t.Kind != "" && t.Kind != kind {
			continue
		}
		t.ValidFrom = utcDay(t.ValidFrom)
		if t.EndsOn != nil {
			e := utcDay(*t.EndsOn)
			t.EndsOn = &e
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b Term) int {
		if a.ValidFrom.Before(b.ValidFrom) {
			return -1
		}
		if a.ValidFrom.After(b.ValidFrom) {
			return 1
		}
		return slices.Compare(a.ID[:], b.ID[:])
	})
	return out
}

// CurrentRate returns the rate in force on today, or nil when none applies.
func CurrentRate(kind string, terms []Term, today time.Time) *Current {
	today = utcDay(today)
	sorted := sortedTerms(kind, terms)
	switch kind {
	case KindSavings:
		var active *Term
		for i := range sorted {
			if !sorted[i].ValidFrom.After(today) {
				active = &sorted[i]
			}
		}
		if active == nil {
			return nil
		}
		if active.EndsOn == nil || !today.After(*active.EndsOn) {
			return &Current{
				TermID:      active.ID,
				Rate:        cloneRat(active.Rate),
				Payout:      active.Payout,
				ValidFrom:   active.ValidFrom,
				EndsOn:      cloneTime(active.EndsOn),
				AmountLimit: cloneRat(active.AmountLimit),
				BaseRate:    cloneRat(active.BaseRate),
			}
		}
		if active.BaseRate == nil {
			return nil
		}
		return &Current{
			TermID:    active.ID,
			Rate:      cloneRat(active.BaseRate),
			Payout:    active.Payout,
			ValidFrom: active.EndsOn.AddDate(0, 0, 1),
		}
	case KindFixedTerm:
		for i := range sorted {
			t := &sorted[i]
			if !t.ValidFrom.After(today) && t.EndsOn != nil && today.Before(*t.EndsOn) {
				return &Current{
					TermID:    t.ID,
					Rate:      cloneRat(t.Rate),
					Payout:    t.Payout,
					ValidFrom: t.ValidFrom,
					EndsOn:    cloneTime(t.EndsOn),
				}
			}
		}
		return nil
	default:
		return nil
	}
}

// dailySavingsInterest returns the unrounded daily interest for one day under term t.
func dailySavingsInterest(t Term, day time.Time, balance *big.Rat) *big.Rat {
	if balance == nil || balance.Sign() <= 0 {
		return new(big.Rat)
	}
	baseRate := t.BaseRate
	if baseRate == nil {
		baseRate = new(big.Rat)
	}
	denom := big.NewRat(100*daysInYear(day.Year()), 1)
	if t.EndsOn != nil && day.After(*t.EndsOn) {
		return new(big.Rat).Quo(new(big.Rat).Mul(balance, baseRate), denom)
	}
	if t.AmountLimit != nil && balance.Cmp(t.AmountLimit) > 0 {
		under := new(big.Rat).Mul(t.AmountLimit, t.Rate)
		over := new(big.Rat).Mul(new(big.Rat).Sub(balance, t.AmountLimit), baseRate)
		return new(big.Rat).Quo(under.Add(under, over), denom)
	}
	return new(big.Rat).Quo(new(big.Rat).Mul(balance, t.Rate), denom)
}

// Simulate computes payments due strictly after today up to and including until, and the yearly
// estimate for the running calendar year of today.
func Simulate(kind string, terms []Term, dailyBalances map[time.Time]*big.Rat, todayBalance *big.Rat, today, until time.Time) ([]Payment, *Year) {
	today = utcDay(today)
	until = utcDay(until)
	switch kind {
	case KindSavings:
		return simulateSavings(sortedTerms(KindSavings, terms), dailyBalances, todayBalance, today, until, nil)
	case KindFixedTerm:
		return simulateFixedTerm(sortedTerms(KindFixedTerm, terms), todayBalance, today, until)
	default:
		return nil, nil
	}
}

// Payments returns the expected payments strictly after today up to and including until.
func Payments(kind string, terms []Term, dailyBalances map[time.Time]*big.Rat, todayBalance *big.Rat, today, until time.Time) []Payment {
	p, _ := Simulate(kind, terms, dailyBalances, todayBalance, today, until)
	return p
}

// YearEstimate returns the estimated interest of the running calendar year, before tax, or nil.
func YearEstimate(kind string, terms []Term, dailyBalances map[time.Time]*big.Rat, todayBalance *big.Rat, today time.Time) *Year {
	_, y := Simulate(kind, terms, dailyBalances, todayBalance, today, endOfYear(utcDay(today)))
	return y
}

func simulateSavings(terms []Term, dailyBalances map[time.Time]*big.Rat, todayBalance *big.Rat, today, until time.Time, yield func(Payment, *big.Rat) bool) ([]Payment, *Year) {
	if len(terms) == 0 {
		return nil, nil
	}
	jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	dec31 := time.Date(today.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)
	simEnd := maxTime(until, dec31)

	futureBalance := cloneRat(todayBalance)
	accrued := new(big.Rat)
	yearEarnedPaid := new(big.Rat)
	yearExpectedPaid := new(big.Rat)
	var yearEarned, yearExpected *big.Rat
	var yearFrom time.Time
	var payments []Payment

	termIdx := -1
	cur := jan1
	for !cur.After(simEnd) {
		for termIdx+1 < len(terms) && !terms[termIdx+1].ValidFrom.After(cur) {
			termIdx++
		}
		var active *Term
		if termIdx >= 0 {
			active = &terms[termIdx]
		}

		// Determine the end of the stretch where year, term, offer phase, balance and payment boundary stay constant.
		stretchEnd := minTime(simEnd, endOfYear(cur))
		if termIdx+1 < len(terms) {
			beforeNext := terms[termIdx+1].ValidFrom.AddDate(0, 0, -1)
			stretchEnd = minTime(stretchEnd, beforeNext)
		}
		if active != nil {
			if active.EndsOn != nil && !cur.After(*active.EndsOn) {
				stretchEnd = minTime(stretchEnd, *active.EndsOn)
			}
			stretchEnd = minTime(stretchEnd, nextPayDay(cur, active.Payout))
		}
		if !cur.After(today) {
			// Past/today balances may vary per day, so step day by day (at most 366 days).
			stretchEnd = cur
		} else if !cur.After(dec31) {
			stretchEnd = minTime(stretchEnd, dec31)
		}

		var bal *big.Rat
		if !cur.After(today) {
			bal = dailyBalances[cur]
		} else {
			bal = futureBalance
		}

		expiredWithoutBase := active != nil && active.EndsOn != nil && cur.After(*active.EndsOn) && active.BaseRate == nil
		if active != nil && bal != nil && !expiredWithoutBase {
			if yearFrom.IsZero() && cur.Year() == today.Year() {
				yearFrom = cur
			}
			nDays := daysBetween(cur, stretchEnd) + 1
			daily := dailySavingsInterest(*active, cur, bal)
			if daily.Sign() != 0 {
				accrued.Add(accrued, daily.Mul(daily, big.NewRat(nDays, 1)))
			}
		}

		if active != nil && isPaymentDay(stretchEnd, active.Payout) {
			if !expiredWithoutBase || accrued.Sign() != 0 {
				paid := Round2(accrued)
				accrued = new(big.Rat)
				if stretchEnd.Year() == today.Year() {
					if !stretchEnd.After(today) {
						yearEarnedPaid.Add(yearEarnedPaid, paid)
					}
					yearExpectedPaid.Add(yearExpectedPaid, paid)
				}
				if stretchEnd.After(today) && futureBalance != nil {
					futureBalance = new(big.Rat).Add(futureBalance, paid)
					if !stretchEnd.After(until) {
						p := Payment{Day: stretchEnd, Interest: paid, StaysOnAccount: true}
						if yield == nil {
							payments = append(payments, p)
						} else if !yield(p, futureBalance) {
							return nil, nil
						}
					}
				}
			}
		}

		if stretchEnd.Equal(today) {
			yearEarned = Round2(new(big.Rat).Add(yearEarnedPaid, accrued))
		}
		if stretchEnd.Equal(dec31) {
			yearExpected = Round2(new(big.Rat).Add(yearExpectedPaid, accrued))
		}

		cur = stretchEnd.AddDate(0, 0, 1)
	}

	var year *Year
	if !yearFrom.IsZero() {
		if yearEarned == nil {
			yearEarned = new(big.Rat)
		}
		if yearExpected == nil {
			yearExpected = new(big.Rat)
		}
		year = &Year{From: yearFrom, Earned: yearEarned, Expected: yearExpected}
	}
	return payments, year
}

func simulateFixedTerm(terms []Term, principal *big.Rat, today, until time.Time) ([]Payment, *Year) {
	if len(terms) == 0 || principal == nil {
		return nil, nil
	}
	jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	nextJan1 := time.Date(today.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC)
	tomorrow := today.AddDate(0, 0, 1)

	earnPrincipal := principal
	if earnPrincipal.Sign() < 0 {
		earnPrincipal = new(big.Rat)
	}
	hundred := big.NewRat(100, 1)

	var payments []Payment
	var yearFrom time.Time
	earnedAcc := new(big.Rat)
	expectedAcc := new(big.Rat)

	for i, t := range terms {
		if t.EndsOn == nil || !t.EndsOn.After(t.ValidFrom) {
			continue
		}
		renewed := i+1 < len(terms)
		annual := new(big.Rat).Quo(new(big.Rat).Mul(earnPrincipal, t.Rate), hundred)
		termAcc := new(big.Rat)

		for k := 0; ; k++ {
			yStart := contract.AddMonths(t.ValidFrom, 12*k)
			if !yStart.Before(*t.EndsOn) {
				break
			}
			yNext := contract.AddMonths(t.ValidFrom, 12*(k+1))
			yearDays := daysBetween(yStart, yNext)
			segEnd := minTime(yNext, *t.EndsOn)
			segDays := daysBetween(yStart, segEnd)

			// Year estimate overlap for running calendar year.
			oStart, oEnd := maxTime(yStart, jan1), minTime(segEnd, nextJan1)
			if oStart.Before(oEnd) {
				if yearFrom.IsZero() || oStart.Before(yearFrom) {
					yearFrom = oStart
				}
				oDays := daysBetween(oStart, oEnd)
				expectedAcc.Add(expectedAcc, new(big.Rat).Mul(annual, big.NewRat(oDays, yearDays)))
			}
			eStart, eEnd := maxTime(yStart, jan1), minTime(segEnd, tomorrow)
			if eStart.Before(eEnd) {
				eDays := daysBetween(eStart, eEnd)
				earnedAcc.Add(earnedAcc, new(big.Rat).Mul(annual, big.NewRat(eDays, yearDays)))
			}

			segInterest := new(big.Rat).Mul(annual, big.NewRat(segDays, yearDays))
			if t.Payout == PayoutYearly {
				payDay := segEnd
				if payDay.After(today) && !payDay.After(until) {
					onEnd := payDay.Equal(*t.EndsOn)
					p := Payment{
						Day:            payDay,
						Interest:       Round2(segInterest),
						StaysOnAccount: onEnd,
					}
					if onEnd && !renewed && principal.Sign() > 0 {
						p.Principal = cloneRat(principal)
					}
					payments = append(payments, p)
				}
			} else {
				termAcc.Add(termAcc, segInterest)
			}
		}

		if t.Payout == PayoutAtEnd {
			payDay := *t.EndsOn
			if payDay.After(today) && !payDay.After(until) {
				p := Payment{
					Day:            payDay,
					Interest:       Round2(termAcc),
					StaysOnAccount: true,
				}
				if !renewed && principal.Sign() > 0 {
					p.Principal = cloneRat(principal)
				}
				payments = append(payments, p)
			}
		}
	}

	var year *Year
	if !yearFrom.IsZero() {
		year = &Year{From: yearFrom, Earned: Round2(earnedAcc), Expected: Round2(expectedAcc)}
	}
	return payments, year
}

// periodBoundary snaps a booking day in the last 3 or first 5 days of a month to the nearest month end.
func periodBoundary(day time.Time) time.Time {
	day = utcDay(day)
	if day.Day() <= 5 {
		return time.Date(day.Year(), day.Month(), 0, 0, 0, 0, 0, time.UTC)
	}
	eom := endOfMonth(day)
	if day.Day() >= eom.Day()-2 {
		return eom
	}
	return day
}

func periodPayout(gap int64) string {
	switch {
	case gap >= 26 && gap <= 35:
		return PayoutMonthly
	case gap >= 85 && gap <= 97:
		return PayoutQuarterly
	case gap >= 355 && gap <= 376:
		return PayoutYearly
	default:
		return ""
	}
}

// Suggest derives an interest rate suggestion for a savings account from booked interest and daily balances.
func Suggest(bookings []Booking, dailyBalances map[time.Time]*big.Rat, current *Current, today time.Time) *Suggestion {
	today = utcDay(today)
	cutoff := contract.AddMonths(today, -40)

	// 1. Add up bookings per day in the last 40 months, keep only sums > 0.
	byDay := map[time.Time]*big.Rat{}
	for _, b := range bookings {
		d := utcDay(b.Day)
		if d.Before(cutoff) || d.After(today) || b.Amount == nil {
			continue
		}
		if byDay[d] == nil {
			byDay[d] = new(big.Rat)
		}
		byDay[d].Add(byDay[d], b.Amount)
	}
	type daySum struct {
		day      time.Time
		boundary time.Time
		amount   *big.Rat
	}
	var days []daySum
	for d, amt := range byDay {
		if amt.Sign() > 0 {
			days = append(days, daySum{day: d, boundary: periodBoundary(d), amount: amt})
		}
	}
	if len(days) < 2 {
		return nil
	}
	slices.SortFunc(days, func(a, b daySum) int {
		if a.day.Before(b.day) {
			return -1
		}
		if a.day.After(b.day) {
			return 1
		}
		return 0
	})

	maxRate := big.NewRat(20, 1)
	minDenom := big.NewRat(10, 1) // 0.005 / denom * 100 >= 0.05 <=> denom <= 10
	tolFrac := big.NewRat(15, 1000)
	oneCent := big.NewRat(1, 100)
	hundred := big.NewRat(100, 1)

	periodRate := func(prev, curr daySum) (rate *big.Rat, payout string, start time.Time, ok bool) {
		gap := daysBetween(prev.boundary, curr.boundary)
		payout = periodPayout(gap)
		if payout == "" {
			return nil, "", time.Time{}, false
		}
		start = prev.boundary.AddDate(0, 0, 1)
		end := curr.boundary
		denom := new(big.Rat)
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			bal, known := dailyBalances[d]
			if !known || bal == nil {
				return nil, "", time.Time{}, false
			}
			if bal.Sign() > 0 {
				denom.Add(denom, new(big.Rat).Quo(bal, big.NewRat(daysInYear(d.Year()), 1)))
			}
		}
		if denom.Cmp(minDenom) <= 0 {
			return nil, "", time.Time{}, false
		}
		rawRate := new(big.Rat).Mul(new(big.Rat).Quo(curr.amount, denom), hundred)
		cand05 := roundHalfAway(rawRate, 20)
		expectedAtCand := new(big.Rat).Quo(new(big.Rat).Mul(denom, cand05), hundred)
		diff := new(big.Rat).Abs(new(big.Rat).Sub(expectedAtCand, curr.amount))
		tol := new(big.Rat).Mul(curr.amount, tolFrac)
		if tol.Cmp(oneCent) < 0 {
			tol = oneCent
		}
		if diff.Cmp(tol) <= 0 {
			rate = cand05
		} else {
			rate = Round2(rawRate)
		}
		if rate.Sign() <= 0 || rate.Cmp(maxRate) > 0 {
			return nil, "", time.Time{}, false
		}
		return rate, payout, start, true
	}

	n := len(days)
	latestRate, latestPayout, oldestStart, ok := periodRate(days[n-2], days[n-1])
	if !ok {
		return nil
	}
	periods := 1
	for p := 1; p < 3 && n-2-p >= 0; p++ {
		r, po, st, valid := periodRate(days[n-2-p], days[n-1-p])
		if !valid || po != latestPayout || r.Cmp(latestRate) != 0 {
			break
		}
		oldestStart = st
		periods++
	}
	if current != nil && current.Rate != nil && current.Rate.Cmp(latestRate) == 0 {
		return nil
	}
	return &Suggestion{
		Rate:      latestRate,
		Payout:    latestPayout,
		ValidFrom: oldestStart,
		Payments:  periods + 1,
	}
}
