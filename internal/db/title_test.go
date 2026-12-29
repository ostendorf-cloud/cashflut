// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/title"
)

// The title that a search and a rule compare is the one a person reads, in both languages of the app.
func TestTitlesOfTheDatabaseAndTheAppAgree(t *testing.T) {
	t.Parallel()
	labels, locales := map[string]string{}, os.DirFS(filepath.Join("..", "..", "apps", "app", "i18n", "locales"))
	for i, locale := range []string{"en-US", "de-DE"} {
		data, err := fs.ReadFile(locales, locale+".json")
		if err != nil {
			t.Fatal(err)
		}
		var texts struct {
			TransactionTitle map[string]string `json:"transactionTitle"`
		}
		if err := json.Unmarshal(data, &texts); err != nil {
			t.Fatal(err)
		}
		for kind, label := range texts.TransactionTitle {
			if i > 0 {
				label = "\n" + label
			}
			labels[kind] += label
		}
	}
	if len(labels) != 7 {
		t.Fatalf("%d kinds", len(labels))
	}
	conn, err := pgx.Connect(t.Context(), dbtest.NewMigrated(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(t.Context()) }()
	text := func(s string) *string { return &s }
	entries := []title.Entry{
		{Counterparty: "Shop", Purpose: "Bread", Fallback: text("Note"), Amount: "-1"},
		{Counterparty: " \t\u00a0\u3000", Purpose: "\u2003Bread\n", Amount: "-1"},
		{Purpose: " ", Fallback: text("\u0085 Note \v"), Kind: text("transfer"), Amount: "1"},
		{Fallback: text(" "), Kind: text("transfer"), Amount: "1"},
		{Amount: "-0.01"},
		{Amount: "0"},
		{Amount: "1"},
	}
	for kind := range labels {
		entries = append(entries, title.Entry{Kind: &kind, Amount: "-1"})
	}
	for _, e := range entries {
		of := title.Of(e)
		want := of.Text
		if of.Key != "" {
			want = labels[of.Key]
		}
		var got string
		if err := conn.QueryRow(t.Context(), "SELECT cashflut_title($1, $2, $3, $4, $5::text::numeric)", e.Counterparty, e.Purpose, e.Fallback, e.Kind, e.Amount).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want || want == "" {
			t.Errorf("%+v: %q, want %q", of, got, want)
		}
	}
}
