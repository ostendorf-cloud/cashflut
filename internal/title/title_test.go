// SPDX-License-Identifier: Elastic-2.0

package title_test

import (
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/title"
)

func TestOf(t *testing.T) {
	t.Parallel()
	text := func(s string) *string { return &s }
	for name, c := range map[string]struct {
		in    title.Entry
		want  title.Title
		extra string
	}{
		"counterparty": {title.Entry{Counterparty: " Shop ", Purpose: "Card", Fallback: text("Note")}, title.Title{Text: "Shop"}, ""},
		"purpose":      {title.Entry{Counterparty: "\u00a0\t", Purpose: " Card\n", Fallback: text("Note")}, title.Title{Text: "Card"}, ""},
		"fallback":     {title.Entry{Purpose: " ", Fallback: text(" Note "), Kind: text(title.Interest)}, title.Title{Text: "Note"}, "Note"},
		"kind":         {title.Entry{Fallback: text(" "), Kind: text(title.CardPayment), Amount: "-1"}, title.Title{Key: title.CardPayment}, "card payment"},
		"spent":        {title.Entry{Amount: "-0.01"}, title.Title{Key: title.Expense}, "expense"},
		"received":     {title.Entry{Amount: "5", Kind: text("")}, title.Title{Key: title.Income}, "income"},
	} {
		if got := title.Of(c.in); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
		if got := title.Extra(c.in); got != c.extra {
			t.Errorf("%s: extra %q, want %q", name, got, c.extra)
		}
	}
}
