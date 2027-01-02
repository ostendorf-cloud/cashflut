// SPDX-License-Identifier: Elastic-2.0

package overview_test

import (
	"math/big"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/overview"
)

func number(t *testing.T, text string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("amount %q", text)
	}
	return r
}

// toCome is an open payment in euros. Without a value it has no rate.
func toCome(t *testing.T, amount, value string, saving bool) overview.Open {
	t.Helper()
	out := overview.Open{Payment: contract.Payment{Amount: number(t, amount), Currency: "EUR", Saving: saving}, Code: "EUR"}
	if value != "" {
		out.Value = number(t, value)
	}
	return out
}

func TestRemaining(t *testing.T) {
	t.Parallel()
	booked := overview.Booked{Currency: "EUR", Income: "2900", Spending: "804.4", Saved: "200", Valued: 9}
	open := []overview.Open{
		toCome(t, "65", "65", false), toCome(t, "-890", "-890", false), toCome(t, "-128.5", "-128.50", false),
		toCome(t, "-100", "-100", true),
	}
	type line struct {
		Currency, Income, IncomeOpen, Spending, CostsOpen, Saving, Left, PerDay string
		IncomeCount, CostsCount                                                 int
	}
	for name, tc := range map[string]struct {
		booked []overview.Booked
		open   []overview.Open
		days   int
		want   []line
	}{
		"the draft": {[]overview.Booked{booked}, open, 20, []line{{"EUR", "2900.00", "65.00", "804.40", "1018.50", "300.00", "842.10", "42.10", 1, 2}}},
		"no day":    {[]overview.Booked{booked}, open, 0, []line{{"EUR", "2900.00", "65.00", "804.40", "1018.50", "300.00", "842.10", "", 1, 2}}},
		"each line rounds on its own": {
			[]overview.Booked{{Currency: "EUR", Income: "10.005", Spending: "3.005", Saved: "1.005"}},
			nil, 3,
			[]line{{"EUR", "10.01", "0.00", "3.01", "0.00", "1.01", "5.99", "1.99", 0, 0}},
		},
		"nothing left":             {[]overview.Booked{{Currency: "EUR", Income: "5", Spending: "5", Saved: "0"}}, nil, 3, []line{{"EUR", "5.00", "0.00", "5.00", "0.00", "0.00", "0.00", "", 0, 0}}},
		"without a booking":        {nil, []overview.Open{toCome(t, "-20", "-20", false)}, 3, []line{{"EUR", "0.00", "0.00", "0.00", "20.00", "0.00", "-20.00", "", 0, 1}}},
		"a payment without a rate": {[]overview.Booked{booked}, []overview.Open{toCome(t, "-20", "", false)}, 3, []line{{"EUR", "2900.00", "0.00", "804.40", "0.00", "200.00", "", "", 0, 1}}},
		"no booking has a rate":    {[]overview.Booked{{Currency: "EUR", Income: "0", Spending: "0", Saved: "0", Excluded: 2}}, open[:1], 3, []line{{"EUR", "0.00", "65.00", "0.00", "0.00", "0.00", "", "", 1, 0}}},
		"nothing known":            {[]overview.Booked{{Currency: "EUR", Income: "0", Spending: "0", Saved: "0", Excluded: 2}}, nil, 3, nil},
		"two currencies": {
			[]overview.Booked{{Currency: "USD", Income: "4", Spending: "1", Saved: "0"}, {Currency: "EUR", Income: "2", Spending: "1", Saved: "0"}},
			nil, 1,
			[]line{{"EUR", "2.00", "0.00", "1.00", "0.00", "0.00", "1.00", "1.00", 0, 0}, {"USD", "4.00", "0.00", "1.00", "0.00", "0.00", "3.00", "3.00", 0, 0}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := overview.Remaining(tc.booked, tc.open)
			if err != nil {
				t.Fatal(err)
			}
			text := func(r *big.Rat) string {
				if r == nil {
					return ""
				}
				return r.FloatString(2)
			}
			var lines []line
			for _, l := range got {
				lines = append(lines, line{l.Currency, text(l.Income), text(l.IncomeOpen), text(l.Spending), text(l.CostsOpen), text(l.SavingTotal()), text(l.Remaining), text(l.PerDay(tc.days)), l.IncomeOpenCount, l.CostsOpenCount})
			}
			if diff := cmp.Diff(tc.want, lines); diff != "" {
				t.Error(diff)
			}
		})
	}
	if _, err := overview.Remaining([]overview.Booked{{Currency: "EUR"}}, nil); err == nil {
		t.Error("accepted a sum that is no number")
	}
}
