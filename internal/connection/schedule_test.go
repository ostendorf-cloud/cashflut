// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

var start = time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)

func hours(n int) time.Time { return start.Add(time.Duration(n) * time.Hour) }

type kind int

const (
	manual kind = iota
	scheduled
	consent
)

func ran(at int, k kind) sqlcgen.ListRecentRunsRow {
	finished := hours(at).Add(time.Minute)
	return sqlcgen.ListRecentRunsRow{CreatedAt: hours(at), Attended: k == manual, Scheduled: k == scheduled, State: "succeeded", FinishedAt: &finished}
}

func limited(at int, k kind) sqlcgen.ListRecentRunsRow {
	r, code := ran(at, k), CodeRateLimited
	r.State, r.ErrorCode = "failed", &code
	return r
}

func TestSchedule(t *testing.T) {
	t.Parallel()
	minute := time.Minute
	for name, tc := range map[string]struct {
		// runs are newest first.
		runs                     []sqlcgen.ListRecentRunsRow
		limit, manual, scheduled time.Time
	}{
		"no run": {},
		// The sync after a consent is a run like one that a person asked for.
		"after a sync of a person or a consent": {
			runs: []sqlcgen.ListRecentRunsRow{ran(0, manual)}, scheduled: hours(8),
		},
		"after a scheduled sync": {
			runs: []sqlcgen.ListRecentRunsRow{ran(0, scheduled)}, scheduled: hours(8),
		},
		"after a rate limit": {
			runs:      []sqlcgen.ListRecentRunsRow{limited(0, scheduled)},
			scheduled: hours(6).Add(minute),
		},
		"an older rate limit counts no more": {
			runs: []sqlcgen.ListRecentRunsRow{ran(7, manual), limited(0, scheduled)}, scheduled: hours(15),
		},
		"three scheduled leave one for renewal": {
			runs:      []sqlcgen.ListRecentRunsRow{ran(16, scheduled), ran(8, scheduled), ran(0, scheduled)},
			scheduled: hours(24),
		},
		"manual refusal leaves schedule free": {runs: []sqlcgen.ListRecentRunsRow{limited(1, manual)}, manual: hours(7).Add(minute)},
		"independent refusals":                {runs: []sqlcgen.ListRecentRunsRow{limited(2, scheduled), limited(1, manual)}, manual: hours(7).Add(minute), scheduled: hours(8).Add(minute)},
		"four unattended including consent":   {runs: []sqlcgen.ListRecentRunsRow{ran(17, scheduled), ran(10, manual), ran(9, scheduled), ran(1, scheduled), ran(0, consent)}, limit: hours(24), scheduled: hours(25)},
		"four manual reads":                   {runs: []sqlcgen.ListRecentRunsRow{ran(3, manual), ran(2, manual), ran(1, manual), ran(0, manual)}, scheduled: hours(11)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := limitFrees(tc.runs); !got.Equal(tc.limit) {
				t.Errorf("limit %v, want %v", got, tc.limit)
			}
			if got := manualAt(tc.runs); !got.Equal(tc.manual) {
				t.Errorf("manual %v, want %v", got, tc.manual)
			}
			if got := scheduledAt(tc.runs); !got.Equal(tc.scheduled) {
				t.Errorf("scheduled %v, want %v", got, tc.scheduled)
			}
		})
	}
}
