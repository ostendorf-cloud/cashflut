// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
)

func TestAccountLabels(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("ä", 110)
	accounts := []bank.Account{{Name: long}, {Name: long}, {Name: ""}, {Name: "Bank 000003"}}
	var first []string
	for range 2 {
		labels := newLabels("Bank", accounts)
		seen := map[string]bool{}
		for i, a := range accounts {
			id := uuid.UUID{15: byte(i + 1)}
			got := labels.label(a.Name, id)
			if seen[got] || utf8.RuneCountInString(got) > 100 || got == "" || i == 2 && !strings.HasPrefix(got, "Bank ") {
				t.Error("missing, duplicate or long bank label")
			}
			seen[got] = true
			if len(first) == i {
				first = append(first, got)
			} else if first[i] != got {
				t.Error("unstable label")
			}
		}
	}
}
