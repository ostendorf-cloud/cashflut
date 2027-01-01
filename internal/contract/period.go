// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Horizons of the settings.
const (
	MonthEnd = "month_end"
	BySalary = "salary"
)

const (
	monthLayout = "2006-01"
	// firstYear is before the oldest booking any bank still reports.
	firstYear = 1900
	// lateDueDay is the last due day in a month whose salary pays for that month. A later one pays
	// for the next month.
	lateDueDay = 15
)

// Period is a span of days that a report adds up. Month is its unique name as YYYY-MM.
type Period struct {
	Month string
	// From and To are both included.
	From, To time.Time
}

// Timeline splits the days into periods. They never overlap and leave no gap.
type Timeline struct {
	Today time.Time
	// Salary is the income whose bookings start the periods, nil for calendar months.
	Salary *uuid.UUID
	// Fallback says that a salary was chosen but none is usable.
	Fallback bool
	// Late says that the next salary is due but not booked, so the running period ends today.
	Late bool
	// clamped replaces a month after the running period by the running one.
	clamped bool
	// salaries are the periods from the first known salary to the running one.
	salaries []Period
}

func monthOf(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func calendarMonth(month time.Time) Period {
	return Period{Month: month.Format(monthLayout), From: month, To: month.AddDate(0, 1, -1)}
}

// Calendar is the timeline of calendar months. It also knows the months to come.
func Calendar(today time.Time) Timeline {
	y, m, d := today.UTC().Date()
	return Timeline{Today: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

// Running is the period that holds today.
func (t Timeline) Running() Period {
	if n := len(t.salaries); n > 0 {
		return t.salaries[n-1]
	}
	return calendarMonth(monthOf(t.Today))
}

// At returns the period with a month name.
func (t Timeline) At(name string) (Period, error) {
	month, err := time.Parse(monthLayout, name)
	if err != nil || month.Year() < firstYear {
		return Period{}, fault.Invalid
	}
	if running := t.Running(); t.clamped && name > running.Month {
		return running, nil
	}
	return t.named(month), nil
}

func (t Timeline) named(month time.Time) Period {
	p := calendarMonth(month)
	if len(t.salaries) == 0 || p.Month > t.Running().Month {
		return p
	}
	first := t.salaries[0]
	start, _ := time.Parse(monthLayout, first.Month)
	n := (month.Year()-start.Year())*12 + int(month.Month()-start.Month())
	if n >= 0 {
		return t.salaries[n]
	}
	if n == -1 {
		p.To = first.From.AddDate(0, 0, -1)
	}
	return p
}

// Through returns n periods before p and p itself, oldest first.
func (t Timeline) Through(p Period, n int) []Period {
	month, _ := time.Parse(monthLayout, p.Month)
	out := make([]Period, 0, n+1)
	for ; n > 0; n-- {
		out = append(out, t.named(month.AddDate(0, -n, 0)))
	}
	return append(out, p)
}

// Since returns the periods from a month name to the running one, oldest first and at least n of
// them before it.
func (t Timeline) Since(name string, n int) []Period {
	running := t.Running()
	end, _ := time.Parse(monthLayout, running.Month)
	if start, err := time.Parse(monthLayout, name); err == nil {
		n = max(n, (end.Year()-start.Year())*12+int(end.Month()-start.Month()))
	}
	return t.Through(running, n)
}

// DaysLeft counts the days of the running period from today on. It is zero for another period and
// for one whose end is not known.
func (t Timeline) DaysLeft(p Period) int {
	if t.Late || p.Month != t.Running().Month {
		return 0
	}
	return days(t.Today, p.To) + 1
}

// BetweenSalaries builds the periods of a monthly income from the days it was booked on. Each month
// has one slot, its fixed due day. The next due date of the contract list does not serve here,
// because it moves with each booking.
func BetweenSalaries(terms Terms, booked []time.Time, today time.Time) Timeline {
	out := Calendar(today)
	out.clamped, out.Fallback = true, true
	if terms.Interval != Monthly {
		return out
	}
	// The booking nearest to the due date starts the period of a slot, then the earlier one.
	open := terms
	open.Ends = time.Time{}
	borders := map[int]time.Time{}
	first, last := 0, 0
	for _, day := range slices.SortedFunc(slices.Values(booked), time.Time.Compare) {
		if day.After(out.Today) {
			continue
		}
		due := nearest(open, day)
		n := stepAt(open, due)
		if len(borders) == 0 {
			first, last = n, n
		}
		first, last = min(first, n), max(last, n)
		if best, ok := borders[n]; !ok || abs(days(due, day)) < abs(days(due, best)) {
			borders[n] = day
		}
	}
	if len(borders) == 0 {
		return out
	}
	var periods []Period
	for n := first; ; n++ {
		due := open.step(open.Due, n)
		border, ok := borders[n]
		if !ok {
			if n > last && days(due, out.Today) <= terms.window() {
				if terms.final(due) {
					return out
				}
				out.Late = !due.After(out.Today)
				end := due.AddDate(0, 0, -1)
				if out.Late {
					end = out.Today
				}
				periods[len(periods)-1].To = end
				break
			}
			border = due
		}
		month := monthOf(due)
		if open.Due.Day() > lateDueDay {
			month = month.AddDate(0, 1, 0)
		}
		if len(periods) > 0 {
			periods[len(periods)-1].To = border.AddDate(0, 0, -1)
		}
		periods = append(periods, Period{Month: month.Format(monthLayout), From: border})
	}
	out.salaries, out.Fallback = periods, false
	return out
}

// Salary is a monthly income that a person can count by.
type Salary struct {
	ID             uuid.UUID
	Name, Currency string
	// Amount and ReceivedOn are those of the last booking, zero without one.
	Amount     string
	ReceivedOn time.Time
	// Running is the running period that it gives, nil when it starts none.
	Running *Period
}

// Periods returns the periods a person chose, and the income they can choose, the largest amount in
// euros first. Without choices it reads only the setting for calendar months.
func (s *Service) Periods(ctx context.Context, user uuid.UUID, choices bool) (Timeline, []Salary, error) {
	today := s.today()
	out := Calendar(today)
	out.clamped = true
	var chosen Preferences
	var in input
	err := db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		var err error
		if chosen, err = ReadPreferences(ctx, q, sqlcgen.GetOverviewSettingsParams{UserID: user}); err != nil {
			return fmt.Errorf("read the period: %w", err)
		}
		if !choices && chosen.Horizon != BySalary {
			return nil
		}
		in, _, err = readIncome(ctx, q, user, today, Person, time.Time{}, allYears)
		return err
	})
	if err != nil {
		return out, nil, err
	}
	out.Fallback = chosen.Horizon == BySalary
	if !choices && !out.Fallback {
		return out, nil, nil
	}
	v, err := New(s.pool, func() time.Time { return today }).compute(ctx, in)
	if err != nil {
		return out, nil, err
	}
	booked := map[uuid.UUID][]time.Time{}
	last := map[uuid.UUID]*Charge{}
	for _, c := range v.charges {
		if target := v.links[c.ID].Target; v.claimed[c.ID] && !c.Date.After(today) {
			booked[target] = append(booked[target], c.Date)
			last[target] = c
		}
	}
	var salaries []Salary
	var batch euro.Batch
	values := map[uuid.UUID]*big.Rat{}
	for _, c := range in.contracts {
		terms, _, _ := in.at(c, today)
		terms.Starts, terms.Ends = c.Starts, c.Ends
		if c.Share.Sign() <= 0 || terms.Interval != Monthly || terms.final(today) {
			continue
		}
		timeline := BetweenSalaries(terms, booked[c.ID], today)
		if out.Fallback && c.ID == value(chosen.Salary) && !timeline.Fallback {
			out = timeline
			out.Salary = &c.ID
		}
		x := Salary{ID: c.ID, Name: c.Name, Currency: terms.Currency}
		amount := terms.Amount
		if charge := last[c.ID]; charge != nil {
			amount = charge.Text
			x.Amount, x.ReceivedOn = charge.Text, charge.Date
		}
		if !timeline.Fallback {
			running := timeline.Running()
			x.Running = &running
		}
		batch.Add(amount, x.Currency, today, func(v string) {
			if v != "" {
				values[x.ID] = rat(v)
			}
		})
		salaries = append(salaries, x)
	}
	if !choices {
		return out, nil, nil
	}
	if err := batch.Value(ctx, sqlcgen.New(s.pool)); err != nil {
		return out, nil, err
	}
	slices.SortStableFunc(salaries, func(a, b Salary) int {
		x, y := values[a.ID], values[b.ID]
		switch {
		case x == nil && y == nil:
			return 0
		case x == nil:
			return 1
		case y == nil:
			return -1
		}
		return y.Cmp(x)
	})
	return out, salaries, nil
}
