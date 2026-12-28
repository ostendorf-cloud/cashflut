// SPDX-License-Identifier: Elastic-2.0

package auth_test

import (
	"net/http/httptest"
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/auth"
)

func TestClientAddress(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	r.RemoteAddr = "192.0.2.1:123"
	const header = "X-Forwarded-For"
	r.Header.Add(header, "192.0.2.2")
	r.Header.Add(header, "192.0.2.3, 2001:db8::42")
	if auth.ClientAddress(r, header).String() != "2001:db8::42" || auth.ClientKey(r, header) != "2001:db8::/64" {
		t.Error("wrong proxy address or login group")
	}
	if auth.ClientAddress(r, "").String() != "192.0.2.1" {
		t.Error("trusted an unconfigured header")
	}
	r.Header.Add(header, "192.0.2.3, bad")
	if auth.ClientAddress(r, header).String() != "192.0.2.1" {
		t.Error("malformed entry did not fall back to peer")
	}
	r.RemoteAddr = "bad"
	if auth.ClientAddress(r, header).IsValid() {
		t.Error("invalid peer accepted")
	}
}
