// SPDX-License-Identifier: Elastic-2.0

package enablebanking

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
)

var decimalString = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?$`)

type wireMoney struct {
	Amount   jsontext.Value `json:"amount"`
	Currency jsontext.Value `json:"currency"`
}

// Decode strictly so duplicate fields cannot silently change the amount.
func transactionAmount(raw []byte, fallback string) (string, string, bank.Refusal) {
	var entry struct {
		Money wireMoney `json:"transaction_amount"`
	}
	if json.Unmarshal(raw, &entry) != nil {
		return "", "", unavailable
	}
	return money(entry.Money, fallback)
}

// balanceAfter reads what the account held after an entry. It keeps the sign of the bank and takes no
// currency from elsewhere.
func balanceAfter(raw []byte) *bank.Money {
	var entry struct {
		Money *wireMoney `json:"balance_after_transaction"`
	}
	if json.Unmarshal(raw, &entry) != nil || entry.Money == nil {
		return nil
	}
	amount, currency, shape := money(*entry.Money, "XXX")
	if amount == "" || currency == "" {
		return nil
	}
	return &bank.Money{Amount: signed(amount, shape.Sign == "negative"), Currency: currency}
}

var unavailable = bank.Refusal{JSONType: "unavailable", Sign: "unavailable", WholeDigits: -1, FractionDigits: -1}

// money returns an amount without its sign, which the shape holds.
func money(in wireMoney, fallback string) (string, string, bank.Refusal) {
	shape := unavailable
	var currency string
	unit := in.Currency
	if unit.Kind() == '"' {
		if err := json.Unmarshal(unit, &currency); err != nil {
			return "", "", shape
		}
	}
	if len(unit) == 0 || unit.Kind() == 'n' || (unit.Kind() == '"' && currency == "") {
		shape.CurrencyEmpty = true
		if fallback != "XXX" {
			currency = fallback
		}
	}
	if currency == "XXX" || !currencyPattern.MatchString(currency) {
		currency = ""
	}
	value := in.Amount
	var number string
	switch value.Kind() {
	case jsontext.KindInvalid, jsontext.KindEndArray, jsontext.KindEndObject:
		return "", currency, shape
	case '"':
		shape.JSONType = "string"
		if json.Unmarshal(value, &number) != nil || !decimalString.MatchString(number) {
			return "", currency, shape
		}
	case '0':
		shape.JSONType = "number"
		number = string(value)
	case 'n':
		shape.JSONType = "null"
	case 't', 'f':
		shape.JSONType = "boolean"
	case '[':
		shape.JSONType = "array"
	case '{':
		shape.JSONType = "object"
	}
	if number == "" {
		return "", currency, shape
	}
	return exactAmount(number, &shape), currency, shape
}

// Move the decimal point only after checking the first and last nonzero
// digits against numeric(19,4). The exponent never determines allocation size.
func exactAmount(number string, shape *bank.Refusal) string {
	shape.Sign = "unsigned"
	switch number[0] {
	case '-':
		shape.Sign = "negative"
		number = number[1:]
	case '+':
		shape.Sign = "positive"
		number = number[1:]
	}
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(number), "e")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	shape.WholeDigits = min(len(whole), 16)
	shape.FractionDigits = min(len(fraction), 5)
	// Keep legacy spellings for source keys, including leading zeros.
	if amountPattern.MatchString(number) {
		return number
	}
	shift := 0
	if hasExponent {
		n, err := strconv.ParseInt(exponent, 10, 32)
		if err != nil {
			return ""
		}
		shift = int(n)
	}
	digits := whole + fraction
	significant := strings.Trim(digits, "0")
	if significant == "" {
		return "0"
	}
	point := len(whole) - strings.IndexAny(digits, "123456789") + shift
	if point > 15 || point < len(significant)-4 {
		return ""
	}
	if point <= 0 {
		return "0." + strings.Repeat("0", -point) + significant
	}
	if point >= len(significant) {
		return significant + strings.Repeat("0", point-len(significant))
	}
	return significant[:point] + "." + significant[point:]
}
