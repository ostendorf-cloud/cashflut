// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"math/big"
	"time"
)

// Custom schedules use IntervalCount and IntervalUnit.
const Custom Interval = "custom"

func (t *Terms) normalizeInterval() bool {
	if t.Interval != Custom {
		_, ok := intervalRules[t.Interval]
		return ok && t.IntervalCount == 0 && t.IntervalUnit == ""
	}
	if t.IntervalCount < 1 || t.IntervalCount > 1200 {
		return false
	}
	if t.IntervalUnit != "month" {
		return t.IntervalUnit == "week"
	}
	for interval, rule := range intervalRules {
		if rule.months == int(t.IntervalCount) {
			t.Interval, t.IntervalCount, t.IntervalUnit = interval, 0, ""
			break
		}
	}
	return true
}

func (t Terms) months() int {
	if t.Interval == Custom {
		return int(t.IntervalCount)
	}
	return intervalRules[t.Interval].months
}

func (t Terms) step(anchor time.Time, n int) time.Time {
	if t.IntervalUnit == "week" {
		return anchor.AddDate(0, 0, n*7*int(t.IntervalCount))
	}
	return AddMonths(anchor, n*t.months())
}

func (t Terms) window() int {
	if t.Interval != Custom {
		return intervalRules[t.Interval].window
	}
	// Keep adjacent matching windows disjoint even for weekly payments.
	if t.IntervalUnit == "week" {
		return min(45, (7*int(t.IntervalCount)-1)/2)
	}
	return min(45, 14*t.months()-1)
}

func (t Terms) perYear() *big.Rat {
	if t.IntervalUnit == "week" {
		return big.NewRat(52, int64(t.IntervalCount))
	}
	return big.NewRat(12, int64(t.months()))
}
