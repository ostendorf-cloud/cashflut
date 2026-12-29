// SPDX-License-Identifier: Elastic-2.0

package repayment

import (
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

func TestExact(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		amounts []string
		want    int
	}{
		"decimal sum":       {[]string{"0.1", "0.2"}, 2},
		"two ways":          {[]string{"0.1", "0.2", "0.30"}, 0},
		"no exact match":    {[]string{"0.1001", "0.2"}, 0},
		"incomplete search": {append([]string{"0.3"}, make([]string, 14)...), 0},
	} {
		t.Run(name, func(t *testing.T) {
			var parts []gen.RepaymentPart
			for _, v := range tc.amounts {
				parts = append(parts, gen.RepaymentPart{Amount: v})
			}
			if got := len(exact("0.3000", parts)); got != tc.want {
				t.Errorf("got %d parts, want %d", got, tc.want)
			}
		})
	}
}
