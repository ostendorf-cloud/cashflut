// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// pairKey is what two charges of one counterparty share to be a pair. The origin is part of it: the
// same booking from a file and from the bank, or from two files, is not booked twice.
type pairKey struct{ amount, origin string }

func keyOf(c *contract.Charge) pairKey { return pairKey{c.Amount.RatString(), c.Origin} }

// within says that two charges, a not after b, lie close enough to be a double.
func within(a, b *contract.Charge) bool { return !b.Date.After(a.Date.AddDate(0, 0, doubleDays)) }

// double returns the IDs of the later charges of new doubles. since is when the kind became active.
func double(p parties, today, since time.Time) (out []string) {
	for _, c := range p.charges {
		if !recent(c, today) {
			continue
		}
		list, at := p.of(c)
		if at == 0 || !hasTwin(list[:at], c, since) || hadDouble(list[:at], c.Date.AddDate(0, -historyMonths, 0)) {
			continue
		}
		out = append(out, c.ID.String())
	}
	return out
}

// hasTwin says that an earlier charge makes c a double, and that one of the two is new.
func hasTwin(earlier []*contract.Charge, c *contract.Charge, since time.Time) bool {
	for i := len(earlier) - 1; i >= 0 && within(earlier[i], c); i-- {
		if keyOf(earlier[i]) == keyOf(c) && (c.Stored.After(since) || earlier[i].Stored.After(since)) {
			return true
		}
	}
	return false
}

// hadDouble says that the charges hold a pair whose later charge is from the day or after. Such a
// counterparty is paid twice by habit.
func hadDouble(charges []*contract.Charge, from time.Time) bool {
	latest := map[pairKey]*contract.Charge{}
	for _, c := range charges {
		key := keyOf(c)
		if before := latest[key]; before != nil && within(before, c) && !c.Date.Before(from) {
			return true
		}
		latest[key] = c
	}
	return false
}
