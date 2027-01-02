// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"slices"
	"testing"
	"time"
)

func dates(t *testing.T, texts ...string) []time.Time {
	t.Helper()
	out := make([]time.Time, len(texts))
	for i, text := range texts {
		out[i] = date(t, text)
	}
	return out
}

func (p Period) text() string {
	return p.Month + " " + p.From.Format(time.DateOnly) + " " + p.To.Format(time.DateOnly)
}

// checkTimeline reads every month from before the first salary on and proves that each day belongs
// to one period.
func checkTimeline(t *testing.T, line Timeline, from string) []Period {
	t.Helper()
	periods := line.Since(from, 0)
	month := date(t, from+"-01")
	next := month
	for _, p := range periods {
		if p.Month != month.Format("2006-01") {
			t.Fatalf("period %s: expected the name %s", p.text(), month.Format("2006-01"))
		}
		if !p.From.Equal(next) {
			t.Fatalf("period %s: expected the first day %s", p.text(), next.Format(time.DateOnly))
		}
		month, next = month.AddDate(0, 1, 0), p.To.AddDate(0, 0, 1)
		if again, err := line.At(p.Month); err != nil || again != p {
			t.Fatalf("period %s: read again as %s: %v", p.text(), again.text(), err)
		}
	}
	if running := line.Running(); running != periods[len(periods)-1] || line.Today.Before(running.From) || line.Today.After(running.To) {
		t.Fatalf("the running period %s does not hold today", running.text())
	}
	return periods
}

func TestPeriodsBetweenSalaries(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		due, today string
		booked     []string
		want       []string
		late       bool
		left       int
	}{
		"on time":                           {"2026-11-28", "2027-01-08", []string{"2026-11-28", "2026-12-28"}, []string{"2026-12 2026-11-28 2026-12-27", "2027-01 2026-12-28 2027-01-27"}, false, 20},
		"last day of the month on a Sunday": {"2026-12-31", "2027-03-05", []string{"2027-01-29", "2027-02-26"}, []string{"2027-02 2027-01-29 2027-02-25", "2027-03 2027-02-26 2027-03-30"}, false, 26},
		"early":                             {"2026-11-28", "2027-01-08", []string{"2026-11-28", "2026-12-23"}, []string{"2026-12 2026-11-28 2026-12-22", "2027-01 2026-12-23 2027-01-27"}, false, 20},
		"due today":                         {"2026-11-28", "2026-12-28", []string{"2026-11-28"}, []string{"2026-12 2026-11-28 2026-12-28"}, true, 0},
		"late":                              {"2026-11-28", "2027-01-02", []string{"2026-11-28"}, []string{"2026-12 2026-11-28 2027-01-02"}, true, 0},
		"booked late":                       {"2026-11-28", "2027-01-08", []string{"2026-11-28", "2027-01-03"}, []string{"2026-12 2026-11-28 2027-01-02", "2027-01 2027-01-03 2027-01-27"}, false, 20},
		"last day to wait":                  {"2026-11-28", "2027-01-11", []string{"2026-11-28"}, []string{"2026-12 2026-11-28 2027-01-11"}, true, 0},
		"missing":                           {"2026-11-28", "2027-01-12", []string{"2026-11-28"}, []string{"2026-12 2026-11-28 2026-12-27", "2027-01 2026-12-28 2027-01-27"}, false, 16},
		"missing in the past":               {"2026-10-28", "2027-01-08", []string{"2026-10-28", "2026-12-29"}, []string{"2026-11 2026-10-28 2026-11-27", "2026-12 2026-11-28 2026-12-28", "2027-01 2026-12-29 2027-01-27"}, false, 20},
		"booked twice":                      {"2026-11-28", "2027-01-08", []string{"2026-11-28", "2026-12-30", "2026-12-28"}, []string{"2026-12 2026-11-28 2026-12-27", "2027-01 2026-12-28 2027-01-27"}, false, 20},
		"equally near":                      {"2026-11-28", "2027-01-08", []string{"2026-11-28", "2026-12-30", "2026-12-26"}, []string{"2026-12 2026-11-28 2026-12-25", "2027-01 2026-12-26 2027-01-27"}, false, 20},
		"due day 10":                        {"2026-09-10", "2026-09-20", []string{"2026-09-10"}, []string{"2026-09 2026-09-10 2026-10-09"}, false, 20},
		"due day 15 and 16":                 {"2026-09-15", "2026-09-20", []string{"2026-09-16"}, []string{"2026-09 2026-09-16 2026-10-14"}, false, 25},
		"booked tomorrow":                   {"2026-11-28", "2026-12-27", []string{"2026-11-28", "2026-12-28"}, []string{"2026-12 2026-11-28 2026-12-27"}, false, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			line := BetweenSalaries(Terms{Interval: Monthly, Due: date(t, tc.due)}, dates(t, tc.booked...), date(t, tc.today))
			if line.Fallback || line.Late != tc.late || line.DaysLeft(line.Running()) != tc.left {
				t.Fatalf("fallback %t, late %t, %d days left", line.Fallback, line.Late, line.DaysLeft(line.Running()))
			}
			periods := checkTimeline(t, line, "2026-06")
			var got []string
			for _, p := range periods[len(periods)-len(tc.want):] {
				got = append(got, p.text())
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			before := periods[len(periods)-len(tc.want)-1]
			if before.From.Day() != 1 || before.From.Format("2006-01") != before.Month {
				t.Fatalf("expected a calendar month before the first salary, got %s", before.text())
			}
			if later, err := line.At("2030-01"); err != nil || later != line.Running() {
				t.Fatal("a later month must mean the running period", err)
			}
		})
	}
}

func TestLastCalendarMonthEndsBeforeFirstSalary(t *testing.T) {
	t.Parallel()
	line := BetweenSalaries(Terms{Interval: Monthly, Due: date(t, "2026-09-10")}, dates(t, "2026-09-10"), date(t, "2026-09-20"))
	if p, err := line.At("2026-08"); err != nil || p.text() != "2026-08 2026-08-01 2026-09-09" {
		t.Fatal(p.text(), err)
	}
	if p, err := line.At("2026-07"); err != nil || p.text() != "2026-07 2026-07-01 2026-07-31" {
		t.Fatal(p.text(), err)
	}
}

func TestPeriodsFallBackToCalendarMonths(t *testing.T) {
	t.Parallel()
	monthly := Terms{Interval: Monthly, Due: date(t, "2026-11-28")}
	ended := monthly
	ended.Ends = date(t, "2026-12-31")
	yearly := monthly
	yearly.Interval = Yearly
	for name, tc := range map[string]struct {
		terms  Terms
		booked []string
	}{
		"no booking yet": {monthly, nil},
		"only to come":   {monthly, []string{"2027-01-28"}},
		"ended":          {ended, []string{"2026-11-28", "2026-12-28"}},
		"not monthly":    {yearly, []string{"2026-11-28"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			line := BetweenSalaries(tc.terms, dates(t, tc.booked...), date(t, "2027-01-08"))
			if !line.Fallback || line.Late || line.Salary != nil || line.Running().text() != "2027-01 2027-01-01 2027-01-31" {
				t.Fatalf("expected calendar months, got %s", line.Running().text())
			}
			checkTimeline(t, line, "2026-06")
		})
	}
}

func TestCalendarPeriods(t *testing.T) {
	t.Parallel()
	line := Calendar(date(t, "2027-02-10"))
	periods := checkTimeline(t, line, "2026-01")
	if len(periods) != 14 || line.DaysLeft(line.Running()) != 19 || line.DaysLeft(periods[0]) != 0 {
		t.Fatal("wrong calendar months")
	}
	if p, err := line.At("2027-05"); err != nil || p.Month != "2027-05" {
		t.Fatal("an existing client can ask for a later month", err)
	}
	for _, month := range []string{"", "2027", "2027-13", "1899-12"} {
		if _, err := line.At(month); err == nil {
			t.Fatalf("accepted the month %q", month)
		}
	}
}
