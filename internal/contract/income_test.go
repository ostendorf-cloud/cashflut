// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"math/big"
	"testing"

	"github.com/google/uuid"
)

func TestExpectedIncome(t *testing.T) {
	t.Parallel()
	salary := []string{"2026-03-25 2000", "2026-04-25 2000", "2026-05-25 2000.01"}
	for _, tc := range []struct {
		name    string
		entries []string
		today   string
		// share is "1" when empty.
		share string
		// want is the due date and the amount, or empty.
		want string
	}{
		{name: "due later this month", entries: salary, today: "2026-06-10", want: "2026-06-25 2000.01"},
		{name: "half a share", entries: salary, today: "2026-06-10", share: "0.5", want: "2026-06-25 1000.01"},
		{name: "already paid this month", entries: []string{"2026-04-05 2000", "2026-05-05 2000", "2026-06-05 2000"}, today: "2026-06-10"},
		{name: "overdue", entries: salary, today: "2026-06-26", want: "2026-06-25 2000.01"},
		{name: "35 days after the last one", entries: salary, today: "2026-06-29", want: "2026-06-25 2000.01"},
		{name: "given up after 36 days", entries: salary, today: "2026-06-30"},
		{name: "two payments are no series", entries: salary[1:], today: "2026-06-10"},
		{name: "due next month", entries: salary, today: "2026-05-26"},
		{name: "no share", entries: salary, today: "2026-06-10", share: "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			incoming := payments(t, tc.entries...)
			share := big.NewRat(1, 1)
			if tc.share != "" {
				share = rat(tc.share)
			}
			shares := map[uuid.UUID]*big.Rat{incoming[0].AccountID: share}
			today := date(t, tc.today)
			until := date(t, today.Format("2006-01")+"-01").AddDate(0, 1, -1)
			var got string
			for _, series := range pending(view{offered: Detect(incoming, today)}, today) {
				last := series.last()
				state := State{Contract: Contract{Terms: Terms{AccountID: last.AccountID, Amount: last.Text, Interval: series.Interval}, Share: shares[last.AccountID]}, anchor: suggestion(series).NextDue}
				for _, p := range expectedPayments([]State{state}, Person, until) {
					got += p.Due.Format("2006-01-02") + " " + p.Amount.FloatString(2)
				}
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
