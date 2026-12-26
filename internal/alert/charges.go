// SPDX-License-Identifier: Elastic-2.0

package alert

import (
	"slices"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
)

// manual is the origin of a row entered by hand. The person typed it, so no rule reads it.
const manual = "manual"

// parties are the charges the two rules about charges read, in the order of CompareCharges. A rule
// goes once through them and through each list of a counterparty, so that the work does not grow
// with the square of the charges, however they share names and IBANs.
type parties struct {
	charges []*contract.Charge
	groups  *contract.Counterparties
}

// byCounterparty groups the charges once, so that the rules do not compare every pair.
func byCounterparty(all []*contract.Charge) parties {
	charges := slices.DeleteFunc(slices.Clone(all), func(c *contract.Charge) bool { return c.Origin == manual })
	slices.SortFunc(charges, contract.CompareCharges)
	return parties{charges: charges, groups: contract.ByCounterparty(charges)}
}

// recent says that the booking date is young enough to be news.
func recent(c *contract.Charge, today time.Time) bool {
	return !c.Date.Before(today.AddDate(0, 0, -newsDays))
}
