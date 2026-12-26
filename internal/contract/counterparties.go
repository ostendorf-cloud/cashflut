// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"slices"

	"github.com/google/uuid"
)

// CompareCharges puts charges in the order of their booking date, then their ID.
func CompareCharges(a, b *Charge) int { return compareCharges(a, b) }

// Counterparties finds the charges of one counterparty without looking at the others. It is not
// safe for concurrent use.
type Counterparties struct {
	byIBAN, byName map[partyKey][]*Charge
	// bare are the charges without an IBAN, by name: they also match a counterparty with one.
	bare   map[partyKey][]*Charge
	merged map[mergedKey][]*Charge
}

type mergedKey struct {
	account              uuid.UUID
	currency, iban, name string
}

// ByCounterparty groups charges by account, currency and counterparty.
func ByCounterparty(charges []*Charge) *Counterparties {
	g := &Counterparties{
		byIBAN: map[partyKey][]*Charge{}, byName: map[partyKey][]*Charge{}, bare: map[partyKey][]*Charge{},
		merged: map[mergedKey][]*Charge{},
	}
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

// Of returns the charges with the account, currency and counterparty of c, in the order of
// CompareCharges and c among them. The counterparty is the same by the IBAN when both have one,
// else by the name. Without name and IBAN there is none. The caller does not change the result.
func (g *Counterparties) Of(c *Charge) []*Charge {
	p := c.Party.compared()
	if p.iban == "" {
		return g.byName[partyKey{c.AccountID, c.Currency, p.name}]
	}
	key := mergedKey{c.AccountID, c.Currency, p.iban, p.name}
	out, ok := g.merged[key]
	if !ok {
		out = slices.Concat(g.byIBAN[partyKey{c.AccountID, c.Currency, p.iban}], g.bare[partyKey{c.AccountID, c.Currency, p.name}])
		slices.SortFunc(out, compareCharges)
		g.merged[key] = out
	}
	return out
}
