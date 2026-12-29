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
