// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
)

func TestEvidence(t *testing.T) {
	t.Parallel()
	entry := func(date, clock, unit, amount string) bank.Transaction {
		e := bank.Transaction{Booked: true, BookingDate: date, Currency: "EUR"}
		if unit != "" {
			e.BalanceAfter = &bank.Money{Amount: amount, Currency: unit}
		}
		if clock != "" {
			at, err := time.Parse(time.DateTime, date+" "+clock)
			if err != nil {
				t.Fatal(err)
			}
			e.BookedAt = at
		}
		return e
	}
	pending := entry("2026-12-09", "", "EUR", "1")
	pending.Booked = false
	dollars := entry("2026-12-03", "", "EUR", "7")
	dollars.Currency = "USD"
	for name, c := range map[string]struct {
		currency string
		entries  []bank.Transaction
		supplied map[string]bool
		want     []bank.Balance
	}{
		"latest day":              {"EUR", []bank.Transaction{entry("2026-12-01", "", "EUR", "5"), entry("2026-12-02", "", "EUR", "-6.50")}, nil, []bank.Balance{{Amount: "-6.50", Currency: "EUR", Date: "2026-12-02"}}},
		"latest has none":         {"EUR", []bank.Transaction{entry("2026-12-01", "", "EUR", "5"), entry("2026-12-02", "", "", "")}, nil, nil},
		"other currency":          {"EUR", []bank.Transaction{entry("2026-12-02", "", "USD", "5")}, nil, nil},
		"pending":                 {"EUR", []bank.Transaction{pending}, nil, nil},
		"same day agrees":         {"EUR", []bank.Transaction{entry("2026-12-02", "", "EUR", "5"), entry("2026-12-02", "", "EUR", "5.00")}, nil, []bank.Balance{{Amount: "5", Currency: "EUR", Date: "2026-12-02"}}},
		"same day disagrees":      {"EUR", []bank.Transaction{entry("2026-12-02", "", "EUR", "5"), entry("2026-12-02", "", "EUR", "6")}, nil, nil},
		"same day, one has none":  {"EUR", []bank.Transaction{entry("2026-12-02", "", "EUR", "5"), entry("2026-12-02", "", "", "")}, nil, nil},
		"times order":             {"EUR", []bank.Transaction{entry("2026-12-02", "08:00:00", "EUR", "5"), entry("2026-12-02", "09:00:00", "EUR", "6")}, nil, []bank.Balance{{Amount: "6", Currency: "EUR", Date: "2026-12-02"}}},
		"equal times disagree":    {"EUR", []bank.Transaction{entry("2026-12-02", "08:00:00", "EUR", "5"), entry("2026-12-02", "08:00:00", "EUR", "6")}, nil, nil},
		"one without a time":      {"EUR", []bank.Transaction{entry("2026-12-02", "08:00:00", "EUR", "5"), entry("2026-12-02", "09:00:00", "EUR", "6"), entry("2026-12-02", "", "EUR", "6")}, nil, []bank.Balance{{Amount: "6", Currency: "EUR", Date: "2026-12-02"}}},
		"supplied":                {"EUR", []bank.Transaction{entry("2026-12-02", "", "EUR", "5")}, map[string]bool{"EUR": true}, nil},
		"account without its own": {"XXX", []bank.Transaction{entry("2026-12-02", "", "EUR", "5"), dollars}, nil, []bank.Balance{{Amount: "7", Currency: "EUR", Date: "2026-12-03"}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for range 2 {
				e := newEvidence(c.currency)
				for _, entry := range c.entries {
					e.add(entry)
				}
				got := e.balances(c.supplied)
				for i := range got {
					got[i].Amount = canonical(got[i].Amount)
				}
				want := slices.Clone(c.want)
				for i := range want {
					want[i].Amount = canonical(want[i].Amount)
				}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Error(diff)
				}
				// The order of the pages must not matter.
				slices.Reverse(c.entries)
			}
		})
	}
}
