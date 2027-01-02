// SPDX-License-Identifier: Elastic-2.0

package overview

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

// Booked holds the sums of the bookings of a period in one currency.
type Booked struct {
	Currency, Income, Spending, Saved string
	// Excluded counts the bookings without a rate, Valued those that the sums hold.
	Excluded, Valued int64
}

// Open is a payment still to come in a period. Its amount is negative for a cost.
type Open struct {
	contract.Payment
	// Value is the amount in cents of the currency Code of the report, nil without a rate.
	Value *big.Rat
	Code  string
}

// Left is what remains of a period in one currency. Every line is rounded to cents, and Remaining is
// their sum.
type Left struct {
	Currency                          string
	Income, Spending, Saved           *big.Rat
	IncomeOpen, CostsOpen, SavingOpen *big.Rat
	IncomeOpenCount, CostsOpenCount   int
	// Excluded says that a booking without a rate is missing in the sums.
	Excluded bool
	// Remaining is nil when a payment, or every booking, has no rate.
	Remaining *big.Rat
}

// SavingTotal is what is saved with what is planned to be saved.
func (l Left) SavingTotal() *big.Rat { return new(big.Rat).Add(l.Saved, l.SavingOpen) }

// PerDay spreads the rest over days, cut to cents. It is nil when nothing is left or no day is known.
func (l Left) PerDay(days int) *big.Rat {
	if l.Remaining == nil || l.Remaining.Sign() <= 0 || days <= 0 {
		return nil
	}
	cents := new(big.Rat).Mul(l.Remaining, big.NewRat(100, int64(days)))
	return new(big.Rat).SetFrac(new(big.Int).Quo(cents.Num(), cents.Denom()), big.NewInt(100))
}

func cents(amount *big.Rat) *big.Rat {
	out, _ := new(big.Rat).SetString(amount.FloatString(2))
	return out
}

// Remaining adds up the lines of each currency, ordered by currency. One with open payments but
// without a booking starts from zero.
func Remaining(booked []Booked, open []Open) ([]Left, error) {
	lines := map[string]*Left{}
	missing := map[string]bool{}
	of := func(code string) *Left {
		if lines[code] == nil {
			lines[code] = &Left{
				Currency: code, Income: new(big.Rat), Spending: new(big.Rat), Saved: new(big.Rat),
				IncomeOpen: new(big.Rat), CostsOpen: new(big.Rat), SavingOpen: new(big.Rat),
			}
		}
		return lines[code]
	}
	for _, p := range open {
		l := of(p.Code)
		value := p.Value
		if value == nil {
			missing[p.Code] = true
			value = new(big.Rat)
		}
		switch {
		case p.Saving:
			l.SavingOpen.Sub(l.SavingOpen, value)
		case p.Amount.Sign() < 0:
			l.CostsOpen.Sub(l.CostsOpen, value)
			l.CostsOpenCount++
		default:
			l.IncomeOpen.Add(l.IncomeOpen, value)
			l.IncomeOpenCount++
		}
	}
	for _, b := range booked {
		if b.Excluded > 0 && b.Valued == 0 {
			if lines[b.Currency] == nil {
				continue
			}
			missing[b.Currency] = true
		}
		l := of(b.Currency)
		l.Excluded = b.Excluded > 0
		for line, text := range map[*big.Rat]string{l.Income: b.Income, l.Spending: b.Spending, l.Saved: b.Saved} {
			amount, ok := new(big.Rat).SetString(text)
			if !ok {
				return nil, errNumber
			}
			line.Set(cents(amount))
		}
	}
	out := make([]Left, 0, len(lines))
	for _, code := range slices.Sorted(maps.Keys(lines)) {
		l := lines[code]
		if !missing[code] {
			l.Remaining = new(big.Rat).Add(l.Income, l.IncomeOpen)
			for _, line := range []*big.Rat{l.Spending, l.CostsOpen, l.SavingTotal()} {
				l.Remaining.Sub(l.Remaining, line)
			}
		}
		out = append(out, *l)
	}
	return out, nil
}

// Query selects what Load reads.
type Query struct {
	View string
	// Month names the period, nil the running one.
	Month     *string
	Account   *uuid.UUID
	ReportEUR bool
	// Own counts by the periods of the person and adds what is left. Without it the months are those
	// of the calendar.
	Own bool
	// Choices adds the income that can start a period.
	Choices bool
}

// Report holds the bookings of a period and, for the periods of the person, what is left of it.
type Report struct {
	statistics.Select
	Salaries []contract.Salary
	Booked   []statistics.Currency
	Recent   []statistics.Item
	// Outlook holds the payments of the year to come.
	Outlook contract.Outlook
	// CountsOpen says that the payments to come are part of Left: in the running period, unless the
	// person switched them off.
	CountsOpen bool
	Open       []Open
	Left       []Left
}

// Load reads the overview. The low money alert reads it too, so both always show the same figure.
func Load(ctx context.Context, pool *pgxpool.Pool, contracts *contract.Service, user uuid.UUID, today time.Time, in Query) (out Report, err error) {
	out.Periods = contract.Calendar(today)
	if in.Own {
		if out.Periods, out.Salaries, err = contracts.Periods(ctx, user, in.Choices); err != nil {
			return out, err
		}
	}
	today = out.Periods.Today
	out.Chosen = out.Periods.Running()
	if in.Month != nil {
		if out.Chosen, err = out.Periods.At(*in.Month); err != nil {
			return out, err
		}
	}
	if out.Outlook, err = contracts.ReportOutlook(ctx, user, contract.Scope(in.View), today, today.AddDate(1, 0, 0), in.ReportEUR); err != nil {
		return out, err
	}
	out.CountsOpen = in.Own && out.Chosen.Month == out.Periods.Running().Month && *out.Outlook.Preferences.IncludeOpen
	if out.CountsOpen {
		out.Open = open(out.Outlook, out.Chosen.To, out.Periods.Salary, in.Account)
	}
	var batch euro.Batch
	for i := range out.Open {
		p := &out.Open[i]
		p.Code = p.Currency
		if in.ReportEUR {
			p.Code = "EUR"
		}
		if p.Code == p.Currency {
			p.Value = cents(p.Amount)
			continue
		}
		day := today
		if p.Due.Before(day) {
			day = p.Due
		}
		batch.Add(p.Amount.FloatString(18), p.Currency, day, func(v string) {
			if value, ok := new(big.Rat).SetString(v); ok {
				p.Value = value
			}
		})
	}
	err = db.InUserReport(ctx, pool, user, func(q *sqlcgen.Queries) error {
		if out.Booked, out.Recent, err = statistics.Month(ctx, q, user, in.View, out.Select, in.Account, in.ReportEUR); err != nil {
			return err
		}
		return batch.Value(ctx, q)
	})
	if err != nil || !in.Own {
		return out, err
	}
	var booked []Booked
	for _, c := range out.Booked {
		for _, m := range c.Months {
			if m.Month == out.Chosen.Month {
				booked = append(booked, Booked{Currency: m.Currency, Income: m.Income, Spending: m.Spending, Saved: m.Saved, Excluded: m.Excluded, Valued: m.Valued})
			}
		}
	}
	if out.Left, err = Remaining(booked, out.Open); err != nil {
		return out, fmt.Errorf("add up what is left: %w", err)
	}
	return out, nil
}

// open takes the payments due until a day whose bookings would count. The salary that starts the next
// period belongs to that one.
func open(outlook contract.Outlook, until time.Time, salary, account *uuid.UUID) (out []Open) {
	add := func(payments []contract.Payment, cost, estimate bool) {
		for _, p := range payments {
			if p.Uncounted || p.Due.After(until) || account != nil && p.AccountID != *account || salary != nil && p.Target == *salary {
				continue
			}
			p.Estimate = estimate
			if cost {
				p.Amount = new(big.Rat).Neg(p.Amount)
			}
			out = append(out, Open{Payment: p})
		}
	}
	add(outlook.Payments, true, false)
	add(outlook.Receipts, false, false)
	add(outlook.Suggestions, false, true)
	slices.SortStableFunc(out, func(a, b Open) int {
		return cmp.Or(a.Due.Compare(b.Due), bytes.Compare(a.Target[:], b.Target[:]))
	})
	return out
}
