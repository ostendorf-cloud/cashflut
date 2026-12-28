// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"errors"
	"maps"
	"math/big"
	"slices"

	"github.com/ostendorf-cloud/cashflut/internal/goal"
)

var errNumber = errors.New("a stored number does not read")

func number(text string) (*big.Rat, error) {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, errNumber
	}
	return r, nil
}

// leftover returns the currencies whose balance, plus the expected income and less the expected
// payments of the month, is below the amount. A currency with an account of unknown balance is
// left out, because its sum would be wrong.
func leftover(in Input, below *big.Rat) ([]string, error) {
	sums := map[string]*big.Rat{}
	unknown := map[string]bool{}
	counted := map[goal.AccountKey]bool{}
	for id, a := range in.Accounts {
		if !slices.Contains(leftoverKinds, a.Kind) {
			continue
		}
		share, err := number(a.MySharePercent)
		if err != nil {
			return nil, err
		}
		if share.Sign() == 0 {
			continue
		}
		if a.MyBalance == "" {
			unknown[a.Currency] = true
			continue
		}
		balance, err := number(a.MyBalance)
		if err != nil {
			return nil, err
		}
		if sums[a.Currency] == nil {
			sums[a.Currency] = new(big.Rat)
		}
		sums[a.Currency].Add(sums[a.Currency], balance)
		counted[id] = true
	}
	for _, p := range in.Signals.Income {
		if sum := sums[p.Currency]; sum != nil && counted[goal.AccountKey{ID: p.AccountID, Currency: p.Currency}] {
			sum.Add(sum, p.Amount)
		}
	}
	for _, p := range in.Signals.Payments {
		if sum := sums[p.Currency]; sum != nil && counted[goal.AccountKey{ID: p.AccountID, Currency: p.Currency}] {
			sum.Sub(sum, p.Amount)
		}
	}
	var out []string
	month := in.Today.Format("2006-01")
	for _, currency := range slices.Sorted(maps.Keys(sums)) {
		if !unknown[currency] && sums[currency].Cmp(below) < 0 {
			out = append(out, currency+":"+month)
		}
	}
	return out, nil
}
