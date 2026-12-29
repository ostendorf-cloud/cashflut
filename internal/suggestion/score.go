// SPDX-License-Identifier: Elastic-2.0

package suggestion

import "math/big"

// evidence holds counts from the recipient and from previous runs in this space.
type evidence struct {
	manual, matching     int64
	automatic, corrected int64
}

// adjusted rounds only the final result. Products of three counts can overflow int64.
func (e evidence) adjusted(raw int) (int, bool) {
	if raw < 0 || raw > 100 || e.matching < 0 || e.matching > e.manual ||
		e.corrected < 0 || e.corrected > e.automatic {
		return 0, false
	}
	score := big.NewRat(int64(raw), 1)
	if e.manual > 0 {
		score.Mul(score, big.NewRat(e.matching, e.manual))
	}
	if e.automatic > 0 {
		score.Mul(score, big.NewRat(e.automatic-e.corrected, e.automatic))
	}
	return int(new(big.Int).Quo(score.Num(), score.Denom()).Int64()), true
}
