// SPDX-License-Identifier: Elastic-2.0

package alert_test

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"runtime"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/alert"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// maxBytesPerCharge is far above what the rules need and far below what a list for each
// combination takes.
const maxBytesPerCharge = 2000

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

// stopping is a context that ends after it was asked a number of times.
type stopping struct {
	context.Context
	left int
}

func (s *stopping) Err() error {
	if s.left--; s.left < 0 {
		return context.Canceled
	}
	return nil
}

func TestDoubleChargeRuleStopsWithItsContext(t *testing.T) {
	t.Parallel()
	many := make([]*contract.Charge, 100)
	for i := range many {
		many[i] = &contract.Charge{ID: id(i + 1), Amount: big.NewRat(1, 1), Date: day(today)}
	}
	// More often than between the rules, so only the rule itself can notice the end.
	ctx := &stopping{Context: t.Context(), left: 20}
	in := alert.Input{Today: day(today), Signals: contract.Signals{Charges: many}}
	if _, err := alert.Evaluate(ctx, in, alert.Wanted{Double: &before}); !errors.Is(err, context.Canceled) {
		t.Errorf("error: %v", err)
	}
}

// Charges of k IBANs under k names, each with a twin without IBAN, make k × k combinations of two
// lists, and each combination holds k pairs. No list holds a pair of its own. What the rule keeps
// for a combination adds up to far more than the charges.
//
//nolint:paralleltest // It reads how much the whole process allocates.
func TestDoubleChargesOfManyCombinationsTakeLittleMemory(t *testing.T) {
	const k = 224
	charges := make([]*contract.Charge, 0, 2*k*k)
	for i := range k {
		for j := range k {
			party := contract.Party{Name: fmt.Sprintf("Shop %d", j)}
			// The twin without IBAN comes first, so that the charge with one is the later of the two.
			for _, iban := range []string{"", fmt.Sprintf("DE%020d", i)} {
				party.IBAN = iban
				charges = append(charges, &contract.Charge{
					ID: id(len(charges) + 1), AccountID: giro, Currency: "EUR", Origin: "bank", Party: party,
					Amount: big.NewRat(int64((i+j)%k+1), 1), Date: day(today), Stored: day(today),
				})
			}
		}
	}
	var from, to runtime.MemStats
	runtime.ReadMemStats(&from)
	start := time.Now()
	out := evaluate(t, alert.Input{Signals: contract.Signals{Charges: charges}}, alert.Wanted{Double: &before})
	took := time.Since(start)
	runtime.ReadMemStats(&to)
	// The race detector makes it several times slower, and the memory is what counts here.
	if took > 2*time.Minute {
		t.Errorf("took %s", took)
	}
	perCharge := (to.TotalAlloc - from.TotalAlloc) / uint64(len(charges))
	t.Logf("%s, %d bytes allocated for each charge", took, perCharge)
	if perCharge > maxBytesPerCharge {
		t.Errorf("allocated %d bytes for each charge", perCharge)
	}
	// The first IBAN and the first name have no earlier pair across the lists.
	if len(out) != 1 || len(out[0].Subjects) != 2*k-1 {
		t.Errorf("found %d alerts", len(out))
	}
}
