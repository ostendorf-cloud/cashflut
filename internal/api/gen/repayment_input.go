// SPDX-License-Identifier: Elastic-2.0

package gen

import (
	"encoding/json"
	"errors"
)

// A missing choice must never clear a setting. Empty names are valid on bookings.
func requireField(data []byte, name string, nullable bool, dst any) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	value, ok := fields[name]
	if !ok || (!nullable && string(value) == "null") {
		return errors.New("missing required repayment field")
	}
	return json.Unmarshal(data, dst)
}

// UnmarshalJSON requires an explicit payer.
func (r *RepaymentProposal) UnmarshalJSON(data []byte) error {
	type input RepaymentProposal
	return requireField(data, "payer", false, (*input)(r))
}

// UnmarshalJSON requires an explicit recipient.
func (r *ReviewedPart) UnmarshalJSON(data []byte) error {
	type input ReviewedPart
	return requireField(data, "recipient", false, (*input)(r))
}

// UnmarshalJSON requires an explicit payer.
func (r *RepaymentRule) UnmarshalJSON(data []byte) error {
	type input RepaymentRule
	return requireField(data, "payer", true, (*input)(r))
}

// UnmarshalJSON requires an explicit payer.
func (r *RepaymentExpectationInput) UnmarshalJSON(data []byte) error {
	type input RepaymentExpectationInput
	return requireField(data, "payer", true, (*input)(r))
}

// UnmarshalJSON requires an explicit enabled.
func (r *RepaymentPayer) UnmarshalJSON(data []byte) error {
	type input RepaymentPayer
	return requireField(data, "enabled", false, (*input)(r))
}
