// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"context"
	"fmt"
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
// It stops when ctx ends.
func double(ctx context.Context, p parties, today, since time.Time) ([]string, error) {
	d := doubles{
		since: since, keys: make(map[*contract.Charge]pairKey, len(p.charges)),
		seen: map[**contract.Charge]*seen{}, byKey: map[**contract.Charge]map[pairKey][]*contract.Charge{},
	}
	for _, c := range p.charges {
		d.keys[c] = pairKey{c.Amount.RatString(), c.Origin}
	}
	// found are the charges that are due unless a pair across their two lists makes a habit, and
	// across are the positions in found of those with the same two lists, and combined names these
	// in the order of their first charge: in the order of a map, the lists would be read all over
	// the memory.
	var found []*contract.Charge
	across := map[[2]**contract.Charge][]int{}
	var combined [][2]**contract.Charge
	for _, c := range p.charges {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("look for double charges: %w", err)
		}
		if !recent(c, today) {
			continue
		}
		lists := p.groups.Lists(c)
		twin, habit := false, false
		for _, list := range lists {
			if len(list) == 0 {
				continue
			}
			s := d.upTo(list, c)
			twin = twin || s.hasTwin(d.keys[c], c, since)
			habit = habit || (!s.paired.IsZero() && !s.paired.Before(historyStart(c)))
		}
		if !twin || habit {
			continue
		}
		if len(lists[0]) > 0 && len(lists[1]) > 0 {
			id := [2]**contract.Charge{&lists[0][0], &lists[1][0]}
			if across[id] == nil {
				combined = append(combined, id)
			}
			across[id] = append(across[id], len(found))
		}
		found = append(found, c)
	}
	habits := make([]bool, len(found))
	for _, id := range combined {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("look for habits of double charges: %w", err)
		}
		asked := across[id]
		d.markAcross(p.groups.Lists(found[asked[0]]), found, asked, habits)
	}
	var out []string
	for i, c := range found {
		if !habits[i] {
			out = append(out, c.ID.String())
		}
	}
	return out, nil
}

// historyStart is the first day on which an earlier double makes a habit for c.
func historyStart(c *contract.Charge) time.Time { return c.Date.AddDate(0, -historyMonths, 0) }

// doubles is what the rule remembers, so that it reads each list once. A list is named by its first
// element. Nothing is kept for two lists together: there can be far more such combinations than
// charges.
type doubles struct {
	since time.Time
	keys  map[*contract.Charge]pairKey
	seen  map[**contract.Charge]*seen
	byKey map[**contract.Charge]map[pairKey][]*contract.Charge
	// reach is the working memory of markAcross, used again for each combination.
	reach []time.Time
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

// markAcross marks the asked charges, all with these two lists, before which a charge of one list
// and one of the other were a pair whose later charge is not before their history starts. asked are
// positions in found, in the order of CompareCharges. Pairs within one list are found by upTo.
//
// It goes through the shorter list once and looks up the longer one: a list that many others are
// combined with is not read again for each of them.
func (d *doubles) markAcross(lists [2][]*contract.Charge, found []*contract.Charge, asked []int, habits []bool) {
	a, b := lists[0], lists[1]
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
	// reach[i] is the latest day of a pair that is before the i-th asked charge and not before the
	// one ahead of it.
	d.reach = slices.Grow(d.reach[:0], len(asked))[:len(asked)]
	clear(d.reach)
	// completes notes a charge that is the later one of a pair.
	completes := func(x *contract.Charge) {
		i, _ := slices.BinarySearchFunc(asked, x, func(at int, x *contract.Charge) int {
			if contract.CompareCharges(found[at], x) > 0 {
				return 1
			}
			return -1
		})
		if i < len(asked) && x.Date.After(d.reach[i]) {
			d.reach[i] = x.Date
		}
	}
	for _, x := range a {
		same := longer[d.keys[x]]
		next, _ := slices.BinarySearchFunc(same, x, contract.CompareCharges)
		if next > 0 && within(same[next-1].Date, x.Date) {
			completes(x)
		}
		// The first one after x, and the first one on a later day.
		later, _ := slices.BinarySearchFunc(same, x.Date.AddDate(0, 0, 1),
			func(e *contract.Charge, day time.Time) int { return e.Date.Compare(day) })
		for _, i := range []int{next, later} {
			if i < len(same) && within(x.Date, same[i].Date) {
				completes(same[i])
			}
		}
	}
	var latest time.Time
	for i, at := range asked {
		if d.reach[i].After(latest) {
			latest = d.reach[i]
		}
		habits[at] = !latest.IsZero() && !latest.Before(historyStart(found[at]))
	}
}
