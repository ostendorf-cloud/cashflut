// SPDX-License-Identifier: Elastic-2.0

package enablebanking_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

// transport answers without a network.
type transport func(*http.Request) *http.Response

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func TestLogoAddresses(t *testing.T) {
	t.Parallel()

	const production, local = "https://api.enablebanking.com", "http://bank-stub:8091"
	for name, tc := range map[string]struct {
		api, address string
		ok           bool
	}{
		"production":        {"", "https://enablebanking.com/brands/DE/Bank/", true},
		"explicit port":     {production, "https://enablebanking.com:443/brands/DE/Bank/", true},
		"a space":           {production, "https://enablebanking.com/brands/DE/The Bank/", true},
		"the API itself":    {production, "https://api.enablebanking.com/brands/DE/Bank/", false},
		"a service":         {local, "http://bank-stub:8091/brands/DE/Bank/", true},
		"not a service":     {local, "https://enablebanking.com/brands/DE/Bank/", false},
		"localhost":         {local, "http://localhost:8091/brands/DE/Bank/", false},
		"other host":        {"", "https://example.com/brands/DE/Bank/", false},
		"longer host":       {"", "https://enablebanking.com.example.com/brands/DE/Bank/", false},
		"other port":        {"", "https://enablebanking.com:8443/brands/DE/Bank/", false},
		"http":              {"", "http://enablebanking.com/brands/DE/Bank/", false},
		"other scheme":      {"", "file:///brands/DE/Bank/", false},
		"user":              {"", "https://a@enablebanking.com/brands/DE/Bank/", false},
		"query":             {"", "https://enablebanking.com/brands/DE/Bank/?a=b", false},
		"empty query":       {"", "https://enablebanking.com/brands/DE/Bank/?", false},
		"fragment":          {"", "https://enablebanking.com/brands/DE/Bank/#a", false},
		"parent":            {"", "https://enablebanking.com/brands/../admin", false},
		"encoded parent":    {"", "https://enablebanking.com/brands/%2e%2e/admin", false},
		"other path":        {"", "https://enablebanking.com/admin/", false},
		"relative":          {"", "/brands/DE/Bank/", false},
		"no address at all": {"", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			called := ""
			h := &http.Client{Transport: transport(func(r *http.Request) *http.Response {
				rec := httptest.NewRecorder()
				if r.URL.Path == "/aspsps" {
					rec.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(rec).Encode(map[string]any{"aspsps": []map[string]any{{"name": "Bank", "country": "DE", "logo": tc.address}}})

					return rec.Result()
				}
				called = r.URL.String()
				_, _ = rec.Write(pngOf(t, 1, 1))

				return rec.Result()
			})}
			banks, err := newClient(t, tc.api, h).Banks(t.Context(), "DE")
			if err != nil || len(banks) != 1 {
				t.Fatalf("banks = %v, %v", banks, err)
			}
			if got := banks[0].LogoURL != ""; got != tc.ok {
				t.Errorf("passed on = %t", got)
			}
			_, err = enablebanking.New(tc.api, h).Logo(t.Context(), tc.address)
			if (err == nil) != tc.ok || (called != "") != tc.ok {
				t.Errorf("called %q, %v", called, err)
			}
			if tc.ok && !strings.HasSuffix(called, "/-/format/png/-/resize/x96/") {
				t.Errorf("called %q", called)
			}
		})
	}
}

func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()

	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestLogoRefusesBadAnswers(t *testing.T) {
	t.Parallel()

	small := pngOf(t, 4, 2)
	answer := func(content []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(content) }
	}
	for name, tc := range map[string]struct {
		handler http.HandlerFunc
		ok      bool
	}{
		"a PNG":      {answer(small), true},
		"4096 wide":  {answer(pngOf(t, 4096, 1)), true},
		"256 KiB":    {answer(append(bytes.Clone(small), make([]byte, 256<<10-len(small))...)), true},
		"a redirect": {func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", http.StatusFound) }, false},
		"missing":    {http.NotFound, false},
		"too large":  {answer(append(bytes.Clone(small), make([]byte, 256<<10-len(small)+1)...)), false},
		"no PNG":     {answer([]byte("GIF89a")), false},
		"nothing":    {answer(nil), false},
		"a cut PNG":  {answer(small[:len(small)-20]), false},
		"too wide":   {answer(pngOf(t, 4097, 1)), false},
		"too high":   {answer(pngOf(t, 1, 4097)), false},
		"no answer":  {func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, false},
		"a cut answer": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			_, _ = w.Write(small)
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			mux := http.NewServeMux()
			mux.HandleFunc("/brands/", tc.handler)
			mux.HandleFunc("/elsewhere", answer(small))
			base := serve(t, mux)
			got, err := enablebanking.New(base, nil).Logo(t.Context(), base+"/brands/DE/Secret%20Bank/")
			if (err == nil) != tc.ok || (len(got) > 0) != tc.ok {
				t.Fatalf("%d bytes, %v", len(got), err)
			}
			if err != nil {
				checkClean(t, err, base, "Secret", "/brands/", "127.0.0.1")
			}
		})
	}
}

func TestLogosOfTheStub(t *testing.T) {
	t.Parallel()

	base := serve(t, bankstub.New(bankstub.Options{}))
	banks, err := newClient(t, base, nil).Banks(t.Context(), bankstub.BankCountry)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range banks {
		_, err := enablebanking.New(base, nil).Logo(t.Context(), b.LogoURL)
		if (err == nil) != (b.Name == bankstub.BankName) {
			t.Errorf("%s: %v", b.Name, err)
		}
	}
}
