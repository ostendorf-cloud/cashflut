// SPDX-License-Identifier: Elastic-2.0

package bank

import "strings"

// Remittance keeps the identifiers separate from the text shown for a payment.
type Remittance struct {
	MandateReference, CreditorID, Purpose string
}

// ParsePurpose recognizes only the complete ordered envelope. The last field may contain commas.
func ParsePurpose(raw string) Remittance {
	rest := strings.TrimSpace(raw)
	var result Remittance
	for _, field := range []struct {
		label string
		value *string
	}{
		{"mandatereference", &result.MandateReference},
		{"creditorid", &result.CreditorID},
	} {
		part, tail, comma := strings.Cut(rest, ",")
		label, value, colon := strings.Cut(part, ":")
		if !comma || !colon || strings.TrimSpace(label) != field.label {
			return Remittance{Purpose: raw}
		}
		*field.value = strings.TrimSpace(value)
		rest = tail
	}
	label, value, ok := strings.Cut(rest, ":")
	if !ok || strings.TrimSpace(label) != "remittanceinformation" {
		return Remittance{Purpose: raw}
	}
	result.Purpose = strings.TrimSpace(value)
	return result
}
