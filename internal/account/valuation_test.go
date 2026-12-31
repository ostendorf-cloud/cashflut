// SPDX-License-Identifier: Elastic-2.0

package account_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/cashflut/internal/account"
)

func TestJudge(t *testing.T) {
	t.Parallel()
	today := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)
	at := func(days int) *time.Time {
		v := today.AddDate(0, 0, -days).Add(20 * time.Hour)
		return &v
	}
	fresh := account.ValuationInput{Known: true, FromDepot: true, Linked: true, ValuedOn: "2026-03-10", QuotedAt: at(0)}
	with := func(change func(*account.ValuationInput)) account.ValuationInput {
		in := fresh
		change(&in)
		return in
	}
	for _, c := range []struct {
		name         string
		in           account.ValuationInput
		availability string
		reasons      []string
	}{
		{"fresh", fresh, account.Available, []string{}},
		{"read yesterday", with(func(in *account.ValuationInput) { in.ValuedOn = "2026-03-09" }), account.Available, []string{}},
		{"not read since", with(func(in *account.ValuationInput) { in.ValuedOn = "2026-03-08" }), account.Stale, []string{account.StaleMissed}},
		{"a price over the weekend", with(func(in *account.ValuationInput) { in.QuotedAt = at(3) }), account.Available, []string{}},
		{"an old price", with(func(in *account.ValuationInput) { in.QuotedAt = at(4) }), account.Stale, []string{account.StaleQuote}},
		{"no known price time", with(func(in *account.ValuationInput) { in.QuotedAt = nil }), account.Available, []string{}},
		{"an old broker read", with(func(in *account.ValuationInput) { in.BrokerAt = at(4) }), account.Stale, []string{account.StaleBroker}},
		{"failed", with(func(in *account.ValuationInput) { in.Failed = true }), account.Stale, []string{account.StaleFailed}},
		{"after the link", with(func(in *account.ValuationInput) { in.Linked, in.ValuedOn = false, "2026-01-01" }), account.Available, []string{}},
		{"unknown", account.ValuationInput{FromDepot: true, Linked: true, Failed: true}, account.Unavailable, []string{}},
		{"an old balance by hand", account.ValuationInput{Known: true, ValuedOn: "2020-01-01"}, account.Available, []string{}},
	} {
		got := account.Judge(c.in, today)
		if got.Availability != c.availability {
			t.Errorf("%s: %s, want %s", c.name, got.Availability, c.availability)
		}
		if diff := cmp.Diff(c.reasons, got.Reasons); diff != "" {
			t.Errorf("%s: %s", c.name, diff)
		}
	}
}

func TestFitsPart(t *testing.T) {
	t.Parallel()
	for part, kinds := range map[string][]string{
		account.PartSecurities: {"depot"}, account.PartClearing: {"current", "savings", "fixed_term", "cash", "other"},
		account.PartSavings: {"current", "savings", "fixed_term", "cash", "other"}, "x": nil,
	} {
		var got []string
		for _, kind := range []string{"current", "savings", "fixed_term", "card", "loan", "cash", "depot", "other", "unknown"} {
			if account.FitsPart(kind, part) {
				got = append(got, kind)
			}
		}
		if diff := cmp.Diff(kinds, got); diff != "" {
			t.Errorf("%s: %s", part, diff)
		}
	}
}
