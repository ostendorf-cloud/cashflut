// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"math/big"

	"github.com/ostendorf-cloud/cashflut/internal/overview"
)

func leftover(in Input, below *big.Rat) ([]string, error) {
	totals := in.projected
	if totals == nil {
		var err error
		totals, err = overview.Calculate(in.Accounts, in.Availability, in.Signals)
		if err != nil {
			return nil, err
		}
	}
	var out []string
	for _, c := range totals {
		if c.Remaining != nil && c.Remaining.Cmp(below) < 0 {
			out = append(out, c.Code+":"+in.Today.Format("2006-01"))
		}
	}
	return out, nil
}
