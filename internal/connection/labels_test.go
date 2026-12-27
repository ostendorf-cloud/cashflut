// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
)

func TestAccountLabels(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("ä", 110)
	labels := []accountLabel{
		{uuid.UUID{0: 1, 15: 1}, long},
		{uuid.UUID{0: 2, 15: 1}, long},
		{uuid.UUID{15: 3}, ""},
		{uuid.UUID{15: 4}, "Bank 000003"},
	}
	resolve := func() map[uuid.UUID]string {
		got := map[uuid.UUID]string{}
		for _, l := range labels {
			got[l.id] = l.name
		}
		for _, l := range suffixedLabels("Bank", slices.Clone(labels)) {
			got[l.id] = l.name
		}
		return got
	}
	first := resolve()
	seen := map[string]bool{}
	for _, l := range labels {
		name := first[l.id]
		if seen[name] || utf8.RuneCountInString(name) > 100 || name == "" || l.name == "" && !strings.HasPrefix(name, "Bank ") {
			t.Error("missing, duplicate or long bank label")
		}
		seen[name] = true
	}
	slices.Reverse(labels)
	if !cmp.Equal(first, resolve()) {
		t.Error("bank labels changed with consent order")
	}
}
