// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"math/big"
	"time"
)

// unusual returns the IDs of the new charges that are more than unusualFactor times the largest of
// the earlier ones of their counterparty. since is when the kind became active.
func unusual(p parties, today, since time.Time) (out []string) {
	for _, c := range p.charges {
		if !recent(c, today) || !c.Stored.After(since) {
			continue
		}
		list, at := p.of(c)
		from := c.Date.AddDate(0, -historyMonths, 0)
		earlier, largest := 0, new(big.Rat)
		for i := at - 1; i >= 0 && !list[i].Date.Before(from); i-- {
			earlier++
			if list[i].Amount.Cmp(largest) > 0 {
				largest = list[i].Amount
			}
		}
		if earlier >= unusualEarlier && c.Amount.Cmp(new(big.Rat).Mul(largest, big.NewRat(unusualFactor, 1))) > 0 {
			out = append(out, c.ID.String())
		}
	}
	return out
}
