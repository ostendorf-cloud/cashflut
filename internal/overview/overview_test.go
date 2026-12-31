// SPDX-License-Identifier: Elastic-2.0

package overview_test

import (
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/overview"
)

func TestAvailability(t *testing.T) {
	t.Parallel()
	a, b := goal.AccountKey{ID: uuid.New(), Currency: "EUR"}, goal.AccountKey{ID: uuid.New(), Currency: "EUR"}
	accounts := map[goal.AccountKey]sqlcgen.ListAccountsRow{a: {Kind: "current", MyBalance: "1000", MySharePercent: "100"}, b: {Kind: "card", MyBalance: "30", MySharePercent: "100"}}
	signals := contract.Signals{Income: []contract.Payment{{AccountID: a.ID, Currency: "EUR", Amount: big.NewRat(300, 1)}}, Payments: []contract.Payment{{AccountID: a.ID, Currency: "EUR", Amount: big.NewRat(450, 1)}, {AccountID: b.ID, Currency: "EUR", Amount: big.NewRat(10, 1)}}}
	if got, err := overview.Calculate(accounts, nil, signals); err != nil || len(got) != 1 || got[0].Remaining != nil {
		t.Fatal("missing availability must not produce a total")
	}
	for state, want := range map[string]string{"manual": "870.00", "current": "870.00", "unknown_source": "850.00", "never_synced": "", "expired": "", "stale": "", "missing": "", "incomplete": "", "disconnected": ""} {
		t.Run(state, func(t *testing.T) {
			t.Parallel()
			got, err := overview.Calculate(accounts, overview.Availability{a: {Availability: "manual"}, b: {Availability: state}}, signals)
			if err != nil || len(got) != 1 {
				t.Fatal("expected a breakdown")
			}
			value := ""
			if got[0].Remaining != nil {
				value = got[0].Remaining.FloatString(2)
			}
			if value != want {
				t.Errorf("got %s, want %s", value, want)
			}
		})
	}
}

func TestDefaultHonorsEarmarksAndDepotLinks(t *testing.T) {
	t.Parallel()
	for name, account := range map[string]sqlcgen.ListAccountsRow{
		"liquid": {Kind: "current"}, "depot": {Kind: "current", DepotLinked: true}, "savings": {Kind: "savings"}, "goal": {Kind: "cash"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			key := goal.AccountKey{ID: uuid.New(), Currency: "EUR"}
			account.MySharePercent, account.MyBalance = "100", "12"
			rows := map[goal.AccountKey]sqlcgen.ListAccountsRow{key: account}
			status := overview.Availability{key: {Availability: "manual", Earmarked: name == "goal"}}
			totals, err := overview.Calculate(rows, status, contract.Signals{})
			if err != nil || (len(totals) > 0) != (name == "liquid") {
				t.Fatal("unexpected default inclusion")
			}
			var in contract.Signals
			in.Preferences.Choices = []sqlcgen.ListOverviewChoicesRow{{AccountID: key.ID, Included: true}}
			totals, err = overview.Calculate(rows, status, in)
			if err != nil || len(totals) != 1 || totals[0].Remaining.FloatString(2) != "12.00" {
				t.Fatal("choice ignored")
			}
		})
	}
}

func TestNextCrossesMonthBoundary(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	id := uuid.New()
	payment := contract.Payment{AccountID: id, Amount: big.NewRat(1, 1), Due: day}
	outlook := contract.Outlook{Payments: []contract.Payment{payment}}
	for _, offset := range []int{-1, 5, 4, 3, 2, 1} {
		payment.Due = day.AddDate(0, 0, offset)
		outlook.Receipts = append(outlook.Receipts, payment)
	}
	other := payment
	other.AccountID = uuid.New()
	outlook.Payments = append(outlook.Payments, other)
	next := overview.Next(outlook, day, &id)
	if len(next) != 4 || next[0].Amount.Sign() != -1 || next[1].Amount.Sign() != 1 || payment.Amount.Sign() != 1 {
		t.Fatal("incorrect direction or horizon")
	}
	for i, row := range next {
		if row.AccountID != id || !row.Due.Equal(day.AddDate(0, 0, i)) {
			t.Fatal("incorrect order or account")
		}
	}
}
