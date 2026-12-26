// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// notice returns the contracts whose last day to give notice lies from today to noticeDays later.
// A contract that does not renew itself ends without a notice, so there is nothing left to do.
func notice(states []contract.State, today time.Time) (out []string) {
	until := today.AddDate(0, 0, noticeDays)
	for _, s := range states {
		if s.Ended || s.RenewalMonths == 0 || s.CancelBy.IsZero() || s.CancelBy.Before(today) || s.CancelBy.After(until) {
			continue
		}
		out = append(out, s.ID.String()+":"+s.CancelBy.Format(time.DateOnly))
	}
	return out
}
