// SPDX-License-Identifier: Elastic-2.0

package bank

import "testing"

func TestParsePurpose(t *testing.T) {
	t.Parallel()
	const prefix = "mandatereference:,creditorid:,remittanceinformation:"
	for name, c := range map[string]struct {
		raw  string
		want Remittance
	}{
		"empty":       {prefix, Remittance{}},
		"punctuation": {prefix + "Order: A, B!,", Remittance{Purpose: "Order: A, B!,"}},
		"populated":   {" mandatereference: M , creditorid : C , remittanceinformation: Order ", Remittance{"M", "C", "Order"}},
	} {
		if ParsePurpose(c.raw) != c.want {
			t.Error(name)
		}
	}
	for _, raw := range []string{"see " + prefix + "Order", "mandatereference:,remittanceinformation:x", "mandatereference:,creditorid:,other:x", "  ordinary, prose  "} {
		if ParsePurpose(raw) != (Remittance{Purpose: raw}) {
			t.Error("changed unrelated text")
		}
	}
}
