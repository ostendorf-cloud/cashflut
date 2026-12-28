// SPDX-License-Identifier: Elastic-2.0

package parqet_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/ostendorf-cloud/cashflut/internal/depot"
	"github.com/ostendorf-cloud/cashflut/internal/depot/parqet"
)

var now = time.Date(2026, 1, 15, 8, 0, 0, 0, time.UTC)

// provider answers every request with a status and a body.
func provider(t *testing.T, status int, header map[string]string, body string) *parqet.Provider {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return parqet.New(server.URL, nil, func() time.Time { return now })
}

// cut is a part without what each case does not look at.
type cut struct {
	ID, Name, Currency, Amount string
	Positions                  int
}

func open(id, kind, value string) string {
	return `{"id":"` + id + `","nickname":null,"asset":{"type":"` + kind + `"},"subAccount":"a::b","currency":"EUR","isLocked":false,"quote":null,` +
		`"position":{"shares":1,"purchasePrice":1,"purchaseValue":1,"currentPrice":1,"currentValue":` + value + `,"isSold":false}}`
}

func TestParts(t *testing.T) {
	t.Parallel()
	securities := func(amount string, positions int) cut {
		return cut{ID: "securities", Currency: "EUR", Amount: amount, Positions: positions}
	}
	stock := open("a", "security", "0.1")
	for _, c := range []struct {
		name, holdings string
		want           []cut
		err            error
	}{
		{"nothing", ``, []cut{securities("0.0000", 0)}, nil},
		{"exact sum", stock + "," + open("b", "crypto", "0.2"), []cut{securities("0.3000", 2)}, nil},
		{"rounded once", open("a", "security", "0.00005") + "," + open("b", "security", "-0.00001"), []cut{securities("0.0000", 2)}, nil},
		{"an exponent", open("a", "security", "1.5e3"), []cut{securities("1500.0000", 1)}, nil},
		{"cash stays apart", stock + "," + open("z", "cash", "7") + "," + open("c", "cash", "5"), []cut{
			securities("0.1000", 1), {ID: "cash:c", Currency: "EUR", Amount: "5.0000"}, {ID: "cash:z", Currency: "EUR", Amount: "7.0000"},
		}, nil},
		{"sold", strings.Replace(stock, `"isSold":false`, `"isSold":true`, 1), []cut{securities("0.0000", 0)}, nil},
		{"locked and sold", strings.NewReplacer(`"isSold":false`, `"isSold":true`, `"isLocked":false`, `"isLocked":true`).Replace(stock), []cut{securities("", 0)}, nil},
		{"locked", stock + "," + strings.Replace(open("b", "security", "1"), `"isLocked":false`, `"isLocked":true`, 1), []cut{securities("", 0)}, nil},
		{"locked is unknown", strings.Replace(stock, `"isLocked":false,`, ``, 1), []cut{securities("", 0)}, nil},
		{"sold is unknown", strings.Replace(stock, `,"isSold":false`, ``, 1), []cut{securities("", 0)}, nil},
		{"no value", open("a", "security", "null"), []cut{securities("", 0)}, nil},
		{"a value as text", open("a", "security", `"1"`), []cut{securities("", 0)}, nil},
		{"a value without end", open("a", "security", "1e999"), []cut{securities("", 0)}, nil},
		{"too large to store", open("a", "security", "1e15"), []cut{securities("", 0)}, nil},
		{"another currency", strings.Replace(stock, `"currency":"EUR"`, `"currency":"USD"`, 1), []cut{securities("", 0)}, nil},
		{"cash in another currency", strings.Replace(open("c", "cash", "5"), `"currency":"EUR"`, `"currency":"USD"`, 1), []cut{
			securities("0.0000", 0), {ID: "cash:c", Currency: "USD"},
		}, nil},
		{"cash without a value", open("c", "cash", "null"), []cut{securities("0.0000", 0), {ID: "cash:c", Currency: "EUR"}}, nil},
		{"one ID twice", stock + "," + stock, nil, depot.ErrUnreadable},
		{"no ID", open("", "security", "1"), nil, depot.ErrUnreadable},
		{"no kind", open("a", "", "1"), nil, depot.ErrUnreadable},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := provider(t, 200, nil, `{"holdings":[`+c.holdings+`]}`).Parts(t.Context(), "x", "p", "EUR")
			if !errors.Is(err, c.err) {
				t.Fatalf("%v, want %v", err, c.err)
			}
			var parts []cut
			for _, p := range got {
				parts = append(parts, cut{p.ID, p.Name, p.Currency, p.Amount, len(p.Positions)})
			}
			if diff := cmp.Diff(c.want, parts); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestErrorsSayNothingOfTheAnswer(t *testing.T) {
	t.Parallel()
	wait := map[string]string{"Retry-After": "90"}
	for _, c := range []struct {
		name   string
		status int
		header map[string]string
		body   string
		want   error
		wait   time.Duration
	}{
		{"token", 401, nil, `{"message":"secret"}`, depot.ErrExpired, 0},
		{"suspended", 403, nil, `{"code":"account_unavailable","message":"secret"}`, depot.ErrSuspended, 0},
		{"right", 403, nil, `{"code":"insufficient_permissions","message":"secret"}`, depot.ErrReconnect, 0},
		{"unknown refusal", 403, nil, `secret`, depot.ErrUnavailable, 0},
		{"unknown portfolio", 404, nil, `secret`, depot.ErrNotFound, 0},
		{"limit", 429, wait, `secret`, depot.ErrRateLimited, 90 * time.Second},
		{"limit with a date", 429, map[string]string{"Retry-After": now.Add(time.Minute).Format(http.TimeFormat)}, ``, depot.ErrRateLimited, time.Minute},
		{"limit without a time", 429, nil, ``, depot.ErrRateLimited, 0},
		{"fault", 502, nil, `secret`, depot.ErrUnavailable, 0},
		{"redirect", 302, map[string]string{"Location": "https://secret.example.com"}, ``, depot.ErrUnavailable, 0},
		{"no JSON", 200, nil, `secret`, depot.ErrUnreadable, 0},
		{"no list", 200, nil, `{"secret":1}`, depot.ErrUnreadable, 0},
		{"no currency", 200, nil, `{"items":[{"id":"secret"}]}`, depot.ErrUnreadable, 0},
	} {
		_, err := provider(t, c.status, c.header, c.body).Portfolios(t.Context(), "secret-token")
		if !errors.Is(err, c.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
		var limited *depot.RateLimit
		if errors.As(err, &limited) && limited.RetryAfter != c.wait {
			t.Errorf("%s: wait %s, want %s", c.name, limited.RetryAfter, c.wait)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := provider(t, 200, nil, ``).Portfolios(ctx, "x"); !errors.Is(err, depot.ErrUnavailable) || !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("a canceled request: %v", err)
	}
}

func TestTokens(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"granted", 200, `{"access_token":"a","token_type":"Bearer","expires_in":60}`, nil},
		{"more rights", 200, `{"access_token":"a","token_type":"bearer","scope":"portfolio:read x"}`, nil},
		{"without the right", 200, `{"access_token":"a","token_type":"Bearer","scope":"x"}`, depot.ErrReconnect},
		{"no token", 200, `{"token_type":"Bearer"}`, depot.ErrUnreadable},
		{"ended", 400, `{"error":"invalid_grant","error_description":"secret"}`, depot.ErrReconnect},
		{"another refusal", 400, `{"error":"invalid_request"}`, depot.ErrNotFound},
		{"fault", 500, `secret`, depot.ErrUnavailable},
	} {
		got, err := provider(t, c.status, nil, c.body).Refresh(t.Context(), "client", "old")
		if !errors.Is(err, c.want) || (err != nil && strings.Contains(err.Error(), "secret")) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
		// Without a new refresh token the old one stays.
		if err == nil && (got.Access.Reveal() != "a" || got.Refresh.Reveal() != "old") {
			t.Errorf("%s: wrong tokens", c.name)
		}
		if c.name == "granted" && !got.ExpiresAt.Equal(now.Add(time.Minute)) {
			t.Errorf("the end is %s", got.ExpiresAt)
		}
	}
}

func TestConsentURL(t *testing.T) {
	t.Parallel()
	target, err := url.Parse(parqet.New("", nil, nil).ConsentURL("client", "https://api.example.com/v1/depot-callback", "state", "verifier"))
	if err != nil {
		t.Fatal(err)
	}
	if target.Scheme+"://"+target.Host+target.Path != "https://connect.parqet.com/oauth2/authorize" {
		t.Error(target)
	}
	want := url.Values{
		"response_type": {"code"}, "client_id": {"client"}, "redirect_uri": {"https://api.example.com/v1/depot-callback"},
		"scope": {"portfolio:read"}, "state": {"state"}, "code_challenge_method": {"S256"},
		"code_challenge": {"iMnq5o6zALKXGivsnlom_0F5_WYda32GHkxlV7mq7hQ"},
	}
	if diff := cmp.Diff(want, target.Query()); diff != "" {
		t.Error(diff)
	}
}
