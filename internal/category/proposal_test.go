// SPDX-License-Identifier: Elastic-2.0

package category

import "testing"

func TestSimilarName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{" Café-Abo ", "cafe abo", true},
		{"Garten", "Garden", true},
		{"Books", "Book", true},
		{"Flower", "Flowwer", true},
		{"Gas", "Gal", false},
		{"Books", "Garden", false},
	} {
		t.Run(tc.a, func(t *testing.T) {
			t.Parallel()
			if similarName(normalizedName(tc.a), normalizedName(tc.b)) != tc.want {
				t.Fatal("wrong name comparison")
			}
		})
	}
}
