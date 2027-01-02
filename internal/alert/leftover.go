// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"math/big"
	"slices"

	"github.com/ostendorf-cloud/cashflut/internal/overview"
)

// outdated are the states of an account whose latest bookings may be missing. An income that was not
// read yet would cause a false alert.
var outdated = []string{"expired", "disconnected", "never_synced", "stale", "incomplete"}

// leftover compares what the card of the overview shows. The mark names the currency and the month
// name of the period, so each period is announced once.
func leftover(in Input, below *big.Rat) (out []string) {
	for key, a := range in.Accounts {
		share, ok := new(big.Rat).SetString(a.MySharePercent)
		state := in.Availability[key]
		if overview.Default(a, state) && ok && share.Sign() > 0 && (a.DepotFailed || slices.Contains(outdated, state.Availability)) {
			return nil
		}
	}
	for _, l := range in.Overview.Left {
		if l.Remaining != nil && !l.Excluded && l.Remaining.Cmp(below) < 0 {
			out = append(out, l.Currency+":"+in.Overview.Chosen.Month)
		}
	}
	return out
}
