// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"math/big"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func TestFilteredAverages(t *testing.T) {
	t.Parallel()
	id, other, category := uuid.New(), uuid.New(), uuid.New()
	anchor := date(t, "2024-01-31")
	makeState := func(account uuid.UUID, name, amount, currency string, count int32, unit string) State {
		return State{anchor: anchor, Contract: Contract{
			ID: uuid.New(), Share: big.NewRat(1, 2), Household: true,
			Terms: Terms{AccountID: account, Name: name, Amount: amount, Currency: currency, Interval: Custom, IntervalCount: count, IntervalUnit: unit, Due: anchor},
		}}
	}
	first := makeState(id, "A", "12.99", "EUR", 2, "week")
	first.Latest = &Charge{CategoryID: &category, Category: "Travel"}
	last := makeState(id, "B", "12.99", "EUR", 2, "week")
	saving := makeState(other, "C", "100", "USD", 5, "month")
	saving.Saving = true
	in := Signals{
		Accounts: []sqlcgen.ListAccountsRow{{ID: id, Name: "Box"}, {ID: other, Name: "Cash"}},
		States:   []State{last, saving, first},
	}
	page := group(Signals{Receipts: []State{first}, Estimates: []State{saving}}, Filter{Scope: Person, Layout: "page"})
	if len(page.Page) != 0 || len(page.Confirmed) != 1 || page.Confirmed[0].Income.FloatString(2) != "14.08" {
		t.Fatal("only confirmed household shares contribute to personal page totals")
	}
	personal := group(in, Filter{Scope: Person, Sort: "name", Account: &id})
	if len(personal.Groups) != 1 || personal.Groups[0].Items[0].Name != "A" || personal.Totals[0].Fixed.FloatString(2) != "28.16" {
		t.Fatal("expected twice the displayed fortnightly share")
	}
	full := group(in, Filter{Scope: Household, Sort: "name", Order: "desc"})
	if len(full.Groups) != 2 || full.Totals[1].Savings.FloatString(2) != "20.00" || full.Groups[1].Items[0].Name != "B" {
		t.Fatal("household amounts or order differ")
	}
	for filter, name := range map[string]string{category.String(): "A", "unsorted": "B"} {
		report := group(in, Filter{Scope: Person, Account: &id, Category: filter})
		if len(report.Groups) != 1 || len(report.Groups[0].Items) != 1 || report.Groups[0].Items[0].Name != name || report.Totals[0].Fixed.FloatString(2) != "14.08" {
			t.Fatal("category filter must precede totals")
		}
	}
}

func TestIncomingDatesKeepTheirAnchor(t *testing.T) {
	t.Parallel()
	anchor := date(t, "2024-01-31")
	saved := State{anchor: anchor, Contract: Contract{Share: big.NewRat(1, 1), Terms: Terms{Due: anchor, Interval: Monthly, Amount: "120"}}}
	estimate := saved
	estimate.Interval, estimate.IntervalUnit, estimate.IntervalCount = Custom, "week", 2
	in := Signals{Receipts: []State{saved}, Estimates: []State{estimate}}
	got := in.receiptsUntil(date(t, "2024-03-31"))
	if len(got) != 8 || got[1].Due != date(t, "2024-02-29") || got[2].Due != date(t, "2024-03-31") || got[2].Estimate || !got[3].Estimate || got[7].Due != date(t, "2024-03-27") {
		t.Fatal("expected three calendar and five fortnightly receipts")
	}
}

func TestMissingBooking(t *testing.T) {
	t.Parallel()
	c := Contract{Terms: Terms{Due: date(t, "2026-01-01"), Starts: date(t, "2026-02-01"), Ends: date(t, "2026-03-01"), Interval: Monthly, Amount: "10"}}
	for _, tc := range []struct{ today, want string }{
		{"2026-02-01", ""}, {"2026-02-02", "2026-02-01"}, {"2026-02-20", "2026-02-01"}, {"2026-04-15", "2026-03-01"},
	} {
		t.Run(tc.today, func(t *testing.T) {
			states, _ := Follow([]Contract{c}, nil, nil, date(t, tc.today))
			got := states[0].Missing
			if !got.IsZero() && got.Format("2006-01-02") != tc.want || got.IsZero() && tc.want != "" {
				t.Fatal("unexpected missing occurrence")
			}
		})
	}
}

func TestPageOrderAndShares(t *testing.T) {
	t.Parallel()
	due := date(t, "2027-01-31")
	a := State{anchor: due, Contract: Contract{ID: uuid.MustParse("01970000-0000-7000-8000-000000000001"), Share: big.NewRat(1, 2), Terms: Terms{Due: due, Interval: Quarterly, Amount: "12.99", Currency: "EUR"}}}
	b := a
	b.ID = uuid.MustParse("01970000-0000-7000-8000-000000000002")
	b.Interval = Monthly
	c := a
	c.ID = uuid.New()
	c.anchor = date(t, "2027-01-30")
	c.Currency = "USD"
	in := Signals{States: []State{b, c, a}}
	report := group(in, Filter{Layout: "page", Scope: Person})
	if len(report.Page) != 3 || report.Page[0].Currency != "USD" || report.Page[1].Items[0].ID != a.ID || report.Confirmed[0].Fixed.FloatString(2) != "8.67" {
		t.Fatal("expected ascending date across schedules, ID ties and rounded shares")
	}
	desc := group(in, Filter{Layout: "page", Scope: Person, Order: "desc"})
	if desc.Page[0].Items[0].ID != a.ID || desc.Page[2].Currency != "USD" {
		t.Fatal("descending dates reversed the tie")
	}
}

func TestWeeklySummaryAndPage(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-03-01")
	c := monthlyContract(t, 1, "10", "2026-03-02")
	c.Interval, c.IntervalCount, c.IntervalUnit = Custom, 1, "week"
	states, _ := Follow([]Contract{c}, nil, nil, today)
	summary := Summarize(states, Person, today)
	report := group(Signals{States: states}, Filter{Scope: Person, Layout: "page"})
	if len(summary.Expected) != 5 || summary.Totals[0].Expected != "50.00" || len(report.Page) != 1 || report.Confirmed[0].Fixed.FloatString(2) != "43.33" {
		t.Fatal("five weekly occurrences should share one monthly average")
	}
}
