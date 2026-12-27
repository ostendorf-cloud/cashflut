// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCountryCache(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := New(Options{Now: func() time.Time { return now }})
	key := countryKey{uuid.UUID{1}, uuid.UUID{2}}
	s.countries[key] = countryEntry{[]string{"DE"}, now.Add(24 * time.Hour)}
	now = now.Add(24*time.Hour - time.Second)
	if len(s.cachedCountries(countryKey{uuid.UUID{3}, key.registration})) != 0 {
		t.Fatal("shared coverage between people")
	}
	codes := s.cachedCountries(key)
	if len(codes) != 1 {
		t.Fatal("expired too soon")
	}
	codes[0] = "AT"
	if s.cachedCountries(key)[0] != "DE" {
		t.Fatal("caller mutated cache")
	}
	now = now.Add(time.Second)
	if len(s.cachedCountries(countryKey{})) != 0 || len(s.countries) != 0 {
		t.Fatal("expired coverage retained")
	}
}
