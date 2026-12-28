// SPDX-License-Identifier: Elastic-2.0

package parqet

import (
	"encoding/json/jsontext"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// The bounds of a number, so that an exponent never decides how much memory it takes.
const (
	maxDigits   = 60
	maxExponent = 30
)

var numberPattern = regexp.MustCompile(`^(-?)([0-9]+)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]{1,3}))?$`)

// decimal reads a JSON number without a float and returns it written out.
func decimal(raw jsontext.Value) (*big.Rat, string, bool) {
	if raw.Kind() != '0' || len(raw) > maxDigits {
		return nil, "", false
	}
	m := numberPattern.FindStringSubmatch(string(raw))
	if m == nil {
		return nil, "", false
	}
	exponent := 0
	if m[4] != "" {
		var err error
		if exponent, err = strconv.Atoi(m[4]); err != nil || exponent > maxExponent || exponent < -maxExponent {
			return nil, "", false
		}
	}
	value, ok := new(big.Rat).SetString(string(raw))
	if !ok {
		return nil, "", false
	}
	text := value.FloatString(max(len(m[3])-exponent, 0))
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	if text == "-0" {
		text = "0"
	}
	return value, text, true
}

// limit is the first amount that numeric(19, 4) does not hold.
var limit = new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(15), nil))

// amount rounds a sum to the four digits that a balance has, half away from zero.
func amount(sum *big.Rat) (string, bool) {
	text := sum.FloatString(4)
	rounded, ok := new(big.Rat).SetString(text)
	if !ok || rounded.Abs(rounded).Cmp(limit) >= 0 {
		return "", false
	}
	return text, true
}
