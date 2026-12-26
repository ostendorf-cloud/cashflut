// SPDX-License-Identifier: Elastic-2.0

package contract

import "slices"

// CompareCharges puts charges in the order of their booking date, then their ID.
func CompareCharges(a, b *Charge) int { return compareCharges(a, b) }

// Counterparties finds the charges of one counterparty without looking at the others.
type Counterparties struct {
	byIBAN, byName map[partyKey][]*Charge
	// bare are the charges without an IBAN, by name: they also match a counterparty with one.
	bare map[partyKey][]*Charge
}

// ByCounterparty groups charges by account, currency and counterparty.
func ByCounterparty(charges []*Charge) *Counterparties {
	g := &Counterparties{byIBAN: map[partyKey][]*Charge{}, byName: map[partyKey][]*Charge{}, bare: map[partyKey][]*Charge{}}
	for _, c := range slices.SortedFunc(slices.Values(charges), compareCharges) {
		p := c.Party.compared()
		if p.iban != "" {
			k := partyKey{c.AccountID, c.Currency, p.iban}
			g.byIBAN[k] = append(g.byIBAN[k], c)
		}
		if p.name != "" {
			k := partyKey{c.AccountID, c.Currency, p.name}
			g.byName[k] = append(g.byName[k], c)
			if p.iban == "" {
				g.bare[k] = append(g.bare[k], c)
			}
		}
	}
	return g
}

// Lists returns the charges with the account, currency and counterparty of c, in one or two lists
// in the order of CompareCharges, c in the first. No charge is in both. The counterparty is the same
// by the IBAN when both have one, else by the name. Without name and IBAN there is none.
//
// The lists are shared between the charges of a counterparty, so that they take no memory of their
// own: the caller does not change them, and can tell them apart by their first element.
func (g *Counterparties) Lists(c *Charge) [2][]*Charge {
	p := c.Party.compared()
	name := partyKey{c.AccountID, c.Currency, p.name}
	if p.iban == "" {
		return [2][]*Charge{g.byName[name]}
	}
	return [2][]*Charge{g.byIBAN[partyKey{c.AccountID, c.Currency, p.iban}], g.bare[name]}
}
