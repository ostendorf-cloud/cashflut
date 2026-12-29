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
