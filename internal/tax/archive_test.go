// SPDX-License-Identifier: Elastic-2.0

package tax

import (
	"path"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

func TestEntryName(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ in, want string }{
		"plain":           {"invoice.PDF", "receipts/7-invoice.pdf"},
		"refused":         {`a<b>:c?.pdf`, "receipts/7-a_b__c_.pdf"},
		"nothing left":    {" .. ", "receipts/7-receipt.pdf"},
		"long":            {strings.Repeat("a", 300), "receipts/7-" + strings.Repeat("a", 200) + ".pdf"},
		"long wide runes": {strings.Repeat("領", 100) + ".pdf", "receipts/7-" + strings.Repeat("領", 66) + ".pdf"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := entryName(7, tc.in, filestore.TypePDF)
			if got != tc.want {
				t.Errorf("entryName(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if n := len(path.Base(got)); n > 255 || !utf8.ValidString(got) {
				t.Errorf("%d bytes in %q", n, got)
			}
		})
	}
}
