// SPDX-License-Identifier: Elastic-2.0

package alert_test

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/alert"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// One person can import any number of new charges with one counterparty. The rules run in the
// server and for one person after the other, so they must not compare each charge with each other,
// nor keep a list of the others for each.
func TestManyRecentChargesOfOneCounterpartyStayFast(t *testing.T) {
	t.Parallel()
	const many = 100000
	iban := func(i int) string { return fmt.Sprintf("DE%020d", i) }
	for name, tc := range map[string]struct {
		party          func(i int) contract.Party
		amount         func(i int) int64
		doubles        int
		unusualAtLeast int
	}{
		"one IBAN, different names": {
			party:   func(i int) contract.Party { return contract.Party{Name: fmt.Sprintf("Shop %d", i), IBAN: iban(0)} },
			amount:  func(int) int64 { return 1 },
			doubles: 1,
		},
		"one name, different amounts": {
			party:          func(int) contract.Party { return contract.Party{Name: "Shop"} },
			amount:         func(i int) int64 { return int64(i + 1) },
			unusualAtLeast: 1,
		},
		// Each IBAN is combined with all the rows of the name that have none.
		"one name, many IBANs and none": {
			party: func(i int) contract.Party {
				if i%2 == 0 {
					return contract.Party{Name: "Shop"}
				}
				return contract.Party{Name: "Shop", IBAN: iban(i)}
			},
			amount: func(i int) int64 { return int64(i + 1) },
			// The third charge is not yet unusual, the ones after it never are.
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			charges := make([]*contract.Charge, many)
			for i := range charges {
				charges[i] = &contract.Charge{
					ID: id(i + 1), AccountID: giro, Currency: "EUR", Origin: "bank", Party: tc.party(i),
					Amount: big.NewRat(tc.amount(i), 1), Date: day(today), Stored: day(today),
				}
			}
			// The first three make the next one unusual.
			if tc.unusualAtLeast > 0 {
				charges[3].Amount = big.NewRat(1000000, 1)
			}
			start := time.Now()
			out := evaluate(t, alert.Input{Signals: contract.Signals{Charges: charges}}, alert.Wanted{Unusual: &before, Double: &before})
			// Comparing every pair takes minutes, this a few seconds at most.
			if took := time.Since(start); took > 30*time.Second {
				t.Errorf("took %s", took)
			}
			found := map[string]int{}
			for _, a := range out {
				found[a.Kind] = len(a.Subjects)
			}
			if found[alert.DoubleCharge] != tc.doubles || found[alert.UnusualCharge] != tc.unusualAtLeast {
				t.Errorf("found %v", found)
			}
		})
	}
}

func TestEvaluateStopsWithItsContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	in := alert.Input{Today: day(today), Signals: contract.Signals{Charges: []*contract.Charge{{ID: uuid.New(), Amount: big.NewRat(1, 1)}}}}
	if _, err := alert.Evaluate(ctx, in, alert.Wanted{Double: &before}); !errors.Is(err, context.Canceled) {
		t.Errorf("error: %v", err)
	}
}
