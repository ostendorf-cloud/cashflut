// SPDX-License-Identifier: Elastic-2.0

package suggestion

import (
	"fmt"
	"math"
	"testing"
)

func TestAdjusted(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		raw    int
		counts evidence
		want   int
	}{
		{99, evidence{10, 9, 10, 1}, 80},
		{100, evidence{3, 2, 4, 1}, 50},
		{100, evidence{math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64, 1}, 99},
		{95, evidence{}, 95},
		{0, evidence{}, 0},
		{100, evidence{automatic: 1, corrected: 1}, 0},
		{-1, evidence{}, -1},
		{101, evidence{}, -1},
		{95, evidence{matching: 1}, -1},
		{95, evidence{corrected: 1}, -1},
	} {
		got, ok := tc.counts.adjusted(tc.raw)
		if ok != (tc.want >= 0) || ok && got != tc.want {
			t.Errorf("%+v got %d valid %t", tc, got, ok)
		}
	}
}

// Fixed answers exercise the policy. They do not measure a provider's accuracy.
func TestLabeledAnswers(t *testing.T) {
	t.Parallel()
	fixtures := []struct {
		locale, payment, truth, answer string
		raw                            int
		counts                         evidence
		ambiguous                      bool
	}{
		{"en-US", "Weekly supermarket", "Groceries", "Groceries", 95, evidence{}, false},
		{"de-DE", "Monatskarte", "Verkehr", "Verkehr", 100, evidence{manual: 3, matching: 3}, false},
		{"en-US", "School lunch", "Food", "Education", 99, evidence{10, 9, 10, 1}, false},
		{"de-DE", "Fahrradwerkstatt", "Verkehr", "Freizeit", 100, evidence{automatic: 10, corrected: 1}, false},
		{"en-US", "Payment service", "Books", "Food", 100, evidence{}, true},
		{"de-DE", "Unbekannt", "-", "-", 100, evidence{}, false},
		{"en-US", "Cinema", "Leisure", "Leisure", 94, evidence{}, false},
		{"de-DE", "Blumen", "Geschenke", "Garten", 98, evidence{}, false},
	}
	type result struct{ automatic, wrong int }
	rate := func(n, d int) string {
		if d == 0 {
			return "undefined"
		}
		return fmt.Sprintf("%d/%d", n, d)
	}
	if rate(0, 0) != "undefined" {
		t.Fatal("empty sample")
	}
	var results [2]result
	for _, f := range fixtures {
		score, ok := f.counts.adjusted(f.raw)
		if !ok {
			t.Fatalf("invalid fixture %s %s", f.locale, f.payment)
		}
		for i, s := range []int{f.raw, score} {
			if f.ambiguous || f.answer == none || s < 95 {
				continue
			}
			results[i].automatic++
			if f.answer != f.truth {
				results[i].wrong++
			}
		}
	}
	for i, r := range results {
		t.Logf("%s total=%d automatic=%d coverage=%s wrong=%d wrong/automatic=%s", []string{"raw", "adjusted"}[i], len(fixtures), r.automatic, rate(r.automatic, len(fixtures)), r.wrong, rate(r.wrong, r.automatic))
	}
	if results != [2]result{{5, 3}, {3, 1}} {
		t.Fatalf("unexpected results %v", results)
	}
}
