// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func TestSuggestNames(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("ä", 120)
	id := func(n byte) uuid.UUID { return uuid.UUID{0: n, 15: n} }
	rows := []sqlcgen.ListLinkedAccountsRow{
		{ID: id(1), Kind: "savings", BankName: "Trade Republic", BankCountry: "DE"},
		{ID: id(2), Kind: "current", BankName: "Trade Republic", BankCountry: "DE", Locale: "en-US"},
		{ID: id(3), Kind: "card", BankName: "Two", BankCountry: "AT", Iban: "AT611904300234573201"},
		{ID: id(4), Kind: "card", BankName: "Two", BankCountry: "AT", Iban: "AT021000000000343210"},
		{ID: id(5), Kind: "loan", BankName: "Same", BankCountry: "AT", Iban: "AT611904300234573201"},
		{ID: id(6), Kind: "loan", BankName: "Same", BankCountry: "AT", Iban: "XX003201"},
		{ID: id(7), Kind: "loan", BankName: "Same", BankCountry: "AT"},
		{ID: id(8), Kind: "other", BankName: long, BankCountry: "DE"},
		{ID: id(9), Kind: "other", BankName: long, BankCountry: "DE"},
	}
	got := suggestNames(rows)
	want := map[uuid.UUID]string{
		id(1): "Trade Republic, Tagesgeld",
		id(2): "Trade Republic, Current account",
		id(3): "Two, Card 3201",
		id(4): "Two, Card 3210",
		id(5): "Same, Loan 000005",
		id(6): "Same, Loan 000006",
		id(7): "Same, Loan",
		id(8): strings.Repeat("ä", 76) + ", Sonstiges Konto 000008",
		id(9): strings.Repeat("ä", 76) + ", Sonstiges Konto 000009",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
	for _, name := range got {
		if utf8.RuneCountInString(name) > maxLabel {
			t.Errorf("%d characters", utf8.RuneCountInString(name))
		}
	}
	slices.Reverse(rows)
	if diff := cmp.Diff(got, suggestNames(rows)); diff != "" {
		t.Error("the order changed the names:", diff)
	}
}
