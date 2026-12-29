// SPDX-License-Identifier: Elastic-2.0

package overview_test

import (
	"math/big"
	"testing"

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
