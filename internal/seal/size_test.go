// SPDX-License-Identifier: Elastic-2.0

package seal

import (
	"crypto/cipher"
	"math"
	"testing"
)

type oversizedAEAD struct{ cipher.AEAD }

func (oversizedAEAD) NonceSize() int { return 12 }
func (oversizedAEAD) Overhead() int  { return math.MaxInt - 12 }

func TestSealBytesRejectsOversizedResult(t *testing.T) {
	t.Parallel()
	c := Cipher{aead: oversizedAEAD{}}
	sealed, id, err := c.SealBytes([]byte{1}, "record")
	if err == nil || err.Error() != "value too large to seal" || sealed != nil || id != "" {
		t.Fatal("expected a size error and no output")
	}
}
