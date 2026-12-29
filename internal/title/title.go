// SPDX-License-Identifier: Elastic-2.0

// Package title names a booking. Every list, search, rule and question uses the same name, so a
// bank that sends little still gives each booking one. The database function cashflut_title says the
// same for a search and a rule: keep both the same.
package title

import "strings"

// The kinds of bookings that a client shows in its own language.
const (
	Interest    = "interest"
	CardPayment = "card_payment"
	Transfer    = "transfer"
	Buy         = "buy"
	Sell        = "sell"
	Income      = "income"
	Expense     = "expense"
)

// Entry is what a title is made of.
type Entry struct {
	Counterparty, Purpose string
	// Fallback is another text of the bank, and Kind what its codes say. Both are nil for a booking
	// that no bank sent or that was not read for a title yet.
	Fallback, Kind *string
	// Amount is a signed decimal.
	Amount string
}

// Title holds either a text of the booking or a kind.
type Title struct{ Text, Key string }

// Of returns the first text that is not blank: the other side, the purpose, another text of the
// bank. Without one it is the kind of booking, and at least its direction.
func Of(e Entry) Title {
	texts := []string{e.Counterparty, e.Purpose}
	if e.Fallback != nil {
		texts = append(texts, *e.Fallback)
	}
	if text := First(texts...); text != "" {
		return Title{Text: text}
	}
	if e.Kind != nil && *e.Kind != "" {
		return Title{Key: *e.Kind}
	}
	return Title{Key: Direction(e.Amount)}
}

// Extra returns the title for a model as text, or nothing when the other side or the purpose, which
// the model gets as well, already is the title.
func Extra(e Entry) string {
	if First(e.Counterparty, e.Purpose) != "" {
		return ""
	}
	t := Of(e)
	if t.Key != "" {
		return strings.ReplaceAll(t.Key, "_", " ")
	}
	return t.Text
}

// First returns the first text that is not blank, without the blanks around it.
func First(texts ...string) string {
	for _, text := range texts {
		if text = strings.TrimSpace(text); text != "" {
			return text
		}
	}
	return ""
}

// Direction is the kind that only the sign of an amount gives.
func Direction(amount string) string {
	if strings.HasPrefix(amount, "-") {
		return Expense
	}
	return Income
}
