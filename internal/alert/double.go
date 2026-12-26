// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"slices"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// pairKey is what two charges of one counterparty share to be a pair. The origin is part of it: the
// same booking from a file and from the bank, or from two files, is not booked twice.
type pairKey struct{ amount, origin string }

// within says that two days, a not after b, lie close enough for a double.
func within(a, b time.Time) bool { return !b.After(a.AddDate(0, 0, doubleDays)) }

// double returns the IDs of the later charges of new doubles. since is when the kind became active.
func double(p parties, today, since time.Time) (out []string) {
	d := doubles{
		since: since, keys: make(map[*contract.Charge]pairKey, len(p.charges)),
		seen: map[**contract.Charge]*seen{}, byKey: map[**contract.Charge]map[pairKey][]*contract.Charge{},
		across: map[[2]**contract.Charge][]*contract.Charge{},
	}
	for _, c := range p.charges {
		d.keys[c] = pairKey{c.Amount.RatString(), c.Origin}
	}
	for _, c := range p.charges {
		if !recent(c, today) {
			continue
		}
		lists := p.groups.Lists(c)
		from := c.Date.AddDate(0, -historyMonths, 0)
		twin, habit := false, false
		for _, list := range lists {
			if len(list) == 0 {
				continue
			}
			s := d.upTo(list, c)
			twin = twin || s.hasTwin(d.keys[c], c, since)
			habit = habit || (!s.paired.IsZero() && !s.paired.Before(from))
		}
		if twin && !habit && !d.hadAcross(lists, c, from) {
			out = append(out, c.ID.String())
		}
	}
	return out
}

// doubles is what the rule remembers, so that it reads each list once. A list is named by its first
// element.
type doubles struct {
	since time.Time
	keys  map[*contract.Charge]pairKey
	seen  map[**contract.Charge]*seen
	byKey map[**contract.Charge]map[pairKey][]*contract.Charge
	// across are, for two lists, the charges that complete a pair with one of the other list.
	across map[[2]**contract.Charge][]*contract.Charge
}

// seen is what the charges of a list before a position hold.
type seen struct {
	end int
	// latest is the day of the latest charge of each key, and latestNew of those stored after the
	// kind became active.
	latest, latestNew map[pairKey]time.Time
	// paired is the day of the latest charge that completed a pair.
	paired time.Time
}

// upTo reads a list up to c. c may not go back from one call to the next.
func (d *doubles) upTo(list []*contract.Charge, c *contract.Charge) *seen {
	s := d.seen[&list[0]]
	if s == nil {
		s = &seen{latest: map[pairKey]time.Time{}, latestNew: map[pairKey]time.Time{}}
		d.seen[&list[0]] = s
	}
	for ; s.end < len(list) && contract.CompareCharges(list[s.end], c) < 0; s.end++ {
		e := list[s.end]
		key := d.keys[e]
		if day, ok := s.latest[key]; ok && within(day, e.Date) {
			s.paired = e.Date
		}
		s.latest[key] = e.Date
		if e.Stored.After(d.since) {
			s.latestNew[key] = e.Date
		}
	}
	return s
}

// hasTwin says that an earlier charge makes c a double, and that one of the two is new.
func (s *seen) hasTwin(key pairKey, c *contract.Charge, since time.Time) bool {
	days := s.latestNew
	if c.Stored.After(since) {
		days = s.latest
	}
	day, ok := days[key]
	return ok && within(day, c.Date)
}

// hadAcross says that a charge of one list and one of the other were a pair before c, whose later
// charge is from the day or after. Pairs within one list are found by upTo.
func (d *doubles) hadAcross(lists [2][]*contract.Charge, c *contract.Charge, from time.Time) bool {
	if len(lists[0]) == 0 || len(lists[1]) == 0 {
		return false
	}
	id := [2]**contract.Charge{&lists[0][0], &lists[1][0]}
	completing, ok := d.across[id]
	if !ok {
		completing = d.completing(lists[0], lists[1])
		d.across[id] = completing
	}
	at, _ := slices.BinarySearchFunc(completing, from, func(e *contract.Charge, day time.Time) int { return e.Date.Compare(day) })
	return at < len(completing) && contract.CompareCharges(completing[at], c) < 0
}

// completing returns for each day the first charge that completes a pair of the two lists, in the
// order of CompareCharges. It goes through the shorter list only and looks up the longer one: a list
// that many others are combined with is not read again for each of them.
func (d *doubles) completing(a, b []*contract.Charge) (out []*contract.Charge) {
	if len(a) > len(b) {
		a, b = b, a
	}
	longer := d.byKey[&b[0]]
	if longer == nil {
		longer = map[pairKey][]*contract.Charge{}
		for _, e := range b {
			longer[d.keys[e]] = append(longer[d.keys[e]], e)
		}
		d.byKey[&b[0]] = longer
	}
	for _, x := range a {
		same := longer[d.keys[x]]
		next, _ := slices.BinarySearchFunc(same, x, contract.CompareCharges)
		if next > 0 && within(same[next-1].Date, x.Date) {
			out = append(out, x)
		}
		// The first one after x, and the first one on a later day.
		later, _ := slices.BinarySearchFunc(same, x.Date.AddDate(0, 0, 1),
			func(e *contract.Charge, day time.Time) int { return e.Date.Compare(day) })
		for _, i := range []int{next, later} {
			if i < len(same) && within(x.Date, same[i].Date) {
				out = append(out, same[i])
			}
		}
	}
	slices.SortFunc(out, contract.CompareCharges)
	return slices.CompactFunc(out, func(a, b *contract.Charge) bool { return a.Date.Equal(b.Date) })
}
