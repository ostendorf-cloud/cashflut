// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"math/big"
	"testing"
	"time"
)

func TestCustomSchedule(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		unit              string
		count             int32
		next, month, year string
	}{
		{"month", 5, "2024-06-30", "24.00", "288.00"},
		{"month", 6, "2024-07-31", "20.00", "240.00"},
		{"week", 2, "2024-02-14", "260.00", "3120.00"},
	} {
		t.Run(tc.next, func(t *testing.T) {
			day := time.Date(2024, 1, 31, 0, 0, 0, 0, time.UTC)
			c := Contract{Share: big.NewRat(1, 1), Terms: Terms{Due: day, Amount: "120", Currency: "EUR", Interval: Custom, IntervalCount: tc.count, IntervalUnit: tc.unit}}
			states, _ := Follow([]Contract{c}, nil, nil, day.AddDate(0, 0, 46))
			if got := states[0].NextDue().Format(time.DateOnly); tc.unit == "month" && got != tc.next {
				t.Errorf("next payment %s", got)
			}
			states, _ = Follow([]Contract{c}, nil, nil, day)
			total := Summarize(states, Person, day).Totals[0]
			if total.FixedPerMonth != tc.month || total.FixedPerYear != tc.year {
				t.Errorf("totals %+v", total)
			}
			dues := nativePayments.payments(states, Person, day.AddDate(0, 7, 0))
			if len(dues) < 2 || dues[1].Due.Format(time.DateOnly) != tc.next {
				t.Errorf("payments %+v", dues)
			}
		})
	}
}
