// SPDX-License-Identifier: Elastic-2.0

package model

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Encode writes a value as JSON without escaping <, > and &.
func Encode(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encode the request: %w", err)
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}
