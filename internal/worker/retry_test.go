// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
)

func TestRetryDeadline(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("local", 3600))
	for hint, want := range map[time.Duration]time.Duration{-time.Second: 6 * time.Hour, 0: 6 * time.Hour, 15 * time.Minute: 15 * time.Minute, 25 * time.Hour: 6 * time.Hour} {
		got := retryDeadline(now, fromBank(&bank.RateLimit{RetryAfter: hint}))
		if got.Location() != time.UTC || !got.Equal(now.Add(want)) {
			t.Errorf("hint %v gave %v", hint, got)
		}
	}
}
