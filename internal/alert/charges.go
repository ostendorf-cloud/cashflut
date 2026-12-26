// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"slices"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// manual is the origin of a row entered by hand. The person typed it, so no rule reads it.
const manual = "manual"

// parties are the charges the two rules about charges read.
type parties struct {
	charges []*contract.Charge
	groups  *contract.Counterparties
}

// byCounterparty groups the charges once, so that the rules do not compare every pair.
func byCounterparty(all []*contract.Charge) parties {
	charges := slices.DeleteFunc(slices.Clone(all), func(c *contract.Charge) bool { return c.Origin == manual })
	return parties{charges: charges, groups: contract.ByCounterparty(charges)}
}

// recent says that the booking date is young enough to be news.
func recent(c *contract.Charge, today time.Time) bool {
	return !c.Date.Before(today.AddDate(0, 0, -newsDays))
}

// of returns the charges of the counterparty of c and where c is among them. It is empty when c has
// no counterparty.
func (p parties) of(c *contract.Charge) ([]*contract.Charge, int) {
	list := p.groups.Of(c)
	at, found := slices.BinarySearchFunc(list, c, contract.CompareCharges)
	if !found {
		return nil, 0
	}
	return list, at
}
