// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// maxLabel is the most characters of the name of an account.
const maxLabel = 100

const german = "de-DE"

// kindNames name a kind in a suggested name. The name is stored, so everybody in a household reads
// the same one.
var kindNames = map[string]map[string]string{
	"en-US": {
		"current": "Current account", "savings": "Savings account", "fixed_term": "Fixed-term deposit", "card": "Card",
		"loan": "Loan", "cash": "Cash", "depot": "Depot", "other": "Other account",
	},
	german: {
		"current": "Girokonto", "savings": "Tagesgeld", "fixed_term": "Festgeld", "card": "Karte",
		"loan": "Kredit", "cash": "Bargeld", "depot": "Depot", "other": "Sonstiges Konto",
	},
}

// labelLocale is the language of the consent. A connection from before it was stored takes German for
// a German bank.
func labelLocale(stored, country string) string {
	if _, known := kindNames[stored]; known {
		return stored
	}
	if country == "DE" {
		return german
	}
	return "en-US"
}

func shorten(s string, limit int) string {
	r := []rune(strings.TrimSpace(strings.ReplaceAll(s, "\x00", "")))
	return strings.TrimSpace(string(r[:min(len(r), max(limit, 0))]))
}

// label puts the bank before the rest, and shortens only the bank.
func label(bank, rest string) string {
	if bank = shorten(bank, maxLabel-len([]rune(rest))-2); bank == "" {
		return rest
	}
	return bank + ", " + rest
}

func lastDigits(iban string) string {
	var digits []rune
	for _, r := range iban {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
		}
	}
	if len(digits) < 4 {
		return ""
	}
	return string(digits[len(digits)-4:])
}

// suggestNames names each account after its bank and its kind. Equal names get the last four digits
// of the IBAN, and what is still equal a part of the id, so the order of the accounts changes nothing.
func suggestNames(rows []sqlcgen.ListLinkedAccountsRow) map[uuid.UUID]string {
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b sqlcgen.ListLinkedAccountsRow) int { return cmp.Compare(a.ID.String(), b.ID.String()) })
	kinds, names := make([]string, len(rows)), make([]string, len(rows))
	count := func() map[string]int {
		counts := map[string]int{}
		for _, name := range names {
			counts[name]++
		}
		return counts
	}
	for i, r := range rows {
		kinds[i] = kindNames[labelLocale(r.Locale, r.BankCountry)][r.Kind]
		names[i] = label(r.BankName, kinds[i])
	}
	counts := count()
	for i, r := range rows {
		if digits := lastDigits(r.Iban); counts[names[i]] > 1 && digits != "" {
			names[i] = label(r.BankName, kinds[i]+" "+digits)
		}
	}
	counts = count()
	out := map[uuid.UUID]string{}
	for i, r := range rows {
		if counts[names[i]] > 1 {
			// UUIDv7 ends in random digits.
			tail := r.ID.String()[30:]
			names[i] = label(r.BankName, kinds[i]+" "+tail)
			for n := 2; counts[names[i]] > 0; n++ {
				names[i] = label(r.BankName, fmt.Sprintf("%s %s-%d", kinds[i], tail, n))
			}
			counts[names[i]]++
		}
		out[r.ID] = names[i]
	}
	return out
}

// lockLinked locks the connected accounts of a person, whose suggested names depend on each other.
// The spaces are locked before.
func lockLinked(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	if _, err := q.LockLinkedAccounts(ctx, userID); err != nil {
		return fmt.Errorf("lock the connected accounts: %w", err)
	}
	return nil
}

// LockLinked locks the spaces of a person and then all their connected accounts.
func LockLinked(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	if err := LockSpaces(ctx, q, userID); err != nil {
		return err
	}
	return lockLinked(ctx, q, userID)
}

// SuggestNames stores the suggested name of every connected account of a person. An account whose
// name the person chose keeps it. Call it after LockLinked. It reports whether a name changed.
func SuggestNames(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (bool, error) {
	rows, err := q.ListLinkedAccounts(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("list the connected accounts: %w", err)
	}
	names := suggestNames(rows)
	batch := sqlcgen.SetBankLabelsParams{ManagedBy: userID}
	for _, r := range rows {
		if names[r.ID] != r.Label {
			batch.Ids, batch.Labels = append(batch.Ids, r.ID), append(batch.Labels, names[r.ID])
		}
	}
	if len(batch.Ids) == 0 {
		return false, nil
	}
	if err := q.SetBankLabels(ctx, batch); err != nil {
		return false, fmt.Errorf("set the suggested names: %w", err)
	}
	return true, nil
}
