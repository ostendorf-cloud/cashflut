// SPDX-License-Identifier: Elastic-2.0

// Package gen contains the HTTP contract and its JSON decoding rules.
package gen

import (
	"encoding/json"
	"errors"
)

// UnmarshalJSON distinguishes omitted fields from explicit nulls, which
// encoding/json would otherwise decode to the same nil pointers.
func (a *AccountInput) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for _, value := range fields {
		if string(value) == "null" {
			return errors.New("null account field")
		}
	}
	type input AccountInput
	return json.Unmarshal(data, (*input)(a))
}
