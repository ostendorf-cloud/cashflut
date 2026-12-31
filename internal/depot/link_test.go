// SPDX-License-Identifier: Elastic-2.0

package depot

import "testing"

func TestPortfolioInstitution(t *testing.T) {
	t.Parallel()
	for _, brokers := range [][]string{nil, {"unknown"}, {"Scalable Capital", "Trade Republic"}} {
		if name, country := portfolioInstitution(brokers); name != nil || country != nil {
			t.Error("guessed a broker")
		}
	}
}
