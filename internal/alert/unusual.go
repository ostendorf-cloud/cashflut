// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"math/big"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// unusual returns the IDs of the new charges that are more than unusualFactor times the largest of
// the earlier ones of their counterparty. since is when the kind became active.
func unusual(p parties, today, since time.Time) (out []string) {
	histories := map[**contract.Charge]*history{}
	factor := big.NewRat(unusualFactor, 1)
	for _, c := range p.charges {
		if !recent(c, today) || !c.Stored.After(since) {
			continue
		}
		from := c.Date.AddDate(0, -historyMonths, 0)
		earlier, largest := 0, new(big.Rat)
		for _, list := range p.groups.Lists(c) {
			if len(list) == 0 {
				continue
			}
			h := histories[&list[0]]
			if h == nil {
				h = &history{list: list}
				histories[&list[0]] = h
			}
			n, top := h.before(c, from)
			earlier += n
			if top != nil && top.Cmp(largest) > 0 {
				largest = top
			}
		}
		if earlier >= unusualEarlier && c.Amount.Cmp(new(big.Rat).Mul(largest, factor)) > 0 {
			out = append(out, c.ID.String())
		}
	}
	return out
}

// history is a window on the charges of a list, which only moves forward.
type history struct {
	list []*contract.Charge
	// The window is list[start:end].
	start, end int
	// largest are the positions in the window whose amount no later one reaches, so the first of
	// them holds the largest amount.
	largest []int
}

// before returns how many charges of the list lie before c and not before from, and the largest
// amount of them, nil without one. Neither c nor from may go back from one call to the next.
func (h *history) before(c *contract.Charge, from time.Time) (int, *big.Rat) {
	for ; h.end < len(h.list) && contract.CompareCharges(h.list[h.end], c) < 0; h.end++ {
		amount := h.list[h.end].Amount
		for n := len(h.largest); n > 0 && h.list[h.largest[n-1]].Amount.Cmp(amount) <= 0; n-- {
			h.largest = h.largest[:n-1]
		}
		h.largest = append(h.largest, h.end)
	}
	for h.start < h.end && h.list[h.start].Date.Before(from) {
		h.start++
	}
	for len(h.largest) > 0 && h.largest[0] < h.start {
		h.largest = h.largest[1:]
	}
	if len(h.largest) == 0 {
		return 0, nil
	}
	return h.end - h.start, h.list[h.largest[0]].Amount
}
