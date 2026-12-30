// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"testing"

	"github.com/google/uuid"
)

func TestPossibleDuplicate(t *testing.T) {
	var a Account
	a.BankConnectionID = new(uuid.New())
	a.Enabled, a.InstitutionName, a.InstitutionCountry = true, new("Demo"), new("DE")
	a.Kind, a.Currency, a.Balance, a.Iban = "checking", "EUR", "100.00", new("DE 12")
	for _, tc := range []struct {
		name   string
		change func(*Account)
		want   bool
	}{
		{"same decimal", func(b *Account) { b.Balance = "100" }, true},
		{"same IBAN", func(b *Account) { b.Iban = new("de12"); b.Balance = "99" }, true},
		{"missing balance", func(b *Account) { b.Balance = "" }, false},
		{"different value", func(b *Account) { b.Balance = "100.01" }, false},
		{"disabled", func(b *Account) { b.Enabled = false }, false},
		{"different institution", func(b *Account) { b.InstitutionName = new("Other") }, false},
		{"different country", func(b *Account) { b.InstitutionCountry = new("AT") }, false},
		{"different kind", func(b *Account) { b.Kind = "depot" }, false},
		{"different currency", func(b *Account) { b.Currency = "USD" }, false},
		{"same connection", func(b *Account) { b.BankConnectionID, b.DepotConnectionID = a.BankConnectionID, nil }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := a
			b.BankConnectionID, b.DepotConnectionID, b.Iban = nil, new(uuid.New()), nil
			tc.change(&b)
			if possibleDuplicate(a, b) != tc.want || possibleDuplicate(b, a) != tc.want {
				t.Fatal("unexpected duplicate hint")
			}
		})
	}
}
