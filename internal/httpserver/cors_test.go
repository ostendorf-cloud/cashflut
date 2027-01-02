// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/token"
)

const (
	sessionCookie = "__Host-cashflut_account"
	csrfCookie    = "__Host-cashflut_csrf"
)

func newSplitFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixtureOn(t, time.Time{}, apiURL)
}

// fetch reads with the origin of the web app, which a browser names on a request to another host.
func (p *person) fetch(path string) *httptest.ResponseRecorder {
	p.t.Helper()
	rec := p.f.send(p.t, call{method: http.MethodGet, path: path, cookie: p.cookies, origin: appURL})
	p.keep(rec.Result().Cookies())
	return rec
}

// readable expects the headers that let the web app read an answer.
func readable(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	h := rec.Header()
	if got := h.Values("Access-Control-Allow-Origin"); len(got) != 1 || got[0] != appURL {
		t.Errorf("%d allows the origins %q", rec.Code, got)
	}
	if h.Get("Access-Control-Allow-Credentials") != "true" || !strings.Contains(h.Get("Access-Control-Expose-Headers"), auth.CSRFHeader) {
		t.Errorf("%d has the headers %v", rec.Code, h)
	}
	if !strings.Contains(strings.Join(h.Values("Vary"), ","), "Origin") {
		t.Errorf("%d varies by %q", rec.Code, h.Values("Vary"))
	}
}

// unreadable expects that no page can read an answer.
func unreadable(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	for name := range rec.Header() {
		if strings.HasPrefix(name, "Access-Control-") || name == http.CanonicalHeaderKey(auth.CSRFHeader) {
			t.Errorf("%d has the header %s", rec.Code, name)
		}
	}
}

// proof expects the one value that the answer gives the web app.
func proof(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := rec.Header().Values(auth.CSRFHeader); len(got) != 1 || got[0] != want {
		t.Errorf("%d: another CSRF value than expected, %d values", rec.Code, len(got))
	}
}

func TestSplitOriginsShareOnlyWithTheApp(t *testing.T) {
	t.Parallel()
	f := newSplitFixture(t)
	p := f.signIn(t, ada)

	for path, status := range map[string]int{
		"/v1/me":                            http.StatusOK,
		"/v1/accounts/none":                 http.StatusBadRequest,
		"/v1/missing":                       http.StatusNotFound,
		current + "/profile":                http.StatusOK,
		auth.Mount + "/v1/missing":          http.StatusNotFound,
		auth.Mount + "/v1/sign-in-methods":  http.StatusOK,
		"/v1/accounts?cursor=not-a-cursor!": http.StatusBadRequest,
	} {
		rec := p.fetch(path)
		if rec.Code != status {
			t.Errorf("%s = %d: %s", path, rec.Code, rec.Body)
		}
		readable(t, rec)
		proof(t, rec, p.cookie(csrfCookie))
	}
	for _, path := range []string{"/v1/me", current + "/profile"} {
		rec := f.send(t, call{method: http.MethodGet, path: path, origin: appURL})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a session = %d", path, rec.Code)
		}
		readable(t, rec)
		proof(t, rec, "")
	}

	// A host of the same site gets the cookies of the person sent along.
	for _, origins := range [][]string{{"https://www.example.com"}, {"https://evil.example.org"}, {"null"}, {apiURL}, {"http://app.example.com"}, {appURL + ":8443"}, {appURL, "https://www.example.com"}, {appURL, appURL}} {
		for _, path := range []string{"/v1/me", current + "/profile", "/v1/events"} {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, apiURL+path, nil)
			for _, origin := range origins {
				req.Header.Add("Origin", origin)
			}
			for _, c := range p.cookies {
				req.AddCookie(c)
			}
			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Errorf("%s from %q = %d", path, origins, rec.Code)
			}
			unreadable(t, rec)
		}
	}
	// An image has no origin, and its answer is for the image alone.
	if rec := f.send(t, call{method: http.MethodGet, path: "/v1/me", cookie: p.cookies}); rec.Code != http.StatusOK {
		t.Errorf("without an origin = %d", rec.Code)
	} else {
		unreadable(t, rec)
	}
	if rec := f.send(t, call{method: http.MethodPost, path: "/v1/households", cookie: p.cookies, csrf: p.cookie(csrfCookie), body: map[string]any{"name": "Home"}}); rec.Code != http.StatusForbidden {
		t.Errorf("a write without an origin = %d", rec.Code)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, appURL+"/v1/me", nil)
	req.Header.Set("Origin", appURL)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Errorf("the host of the app = %d", rec.Code)
	}
	unreadable(t, rec)
}

func TestPreflight(t *testing.T) {
	t.Parallel()
	ask := func(f *fixture, path, origin, method, headers string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, f.publicURL+path, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", method)
		if headers != "" {
			req.Header.Set("Access-Control-Request-Headers", headers)
		}
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		return rec
	}
	f := newSplitFixture(t)
	for _, path := range []string{"/v1/households", auth.Mount + "/v1/sessions", current + "/deletion"} {
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			rec := ask(f, path, appURL, method, "content-type,x-csrf-token, x-document-set")
			if rec.Code != http.StatusNoContent || !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), method) {
				t.Errorf("%s %s = %d %v", method, path, rec.Code, rec.Header())
			}
			for _, name := range []string{"Content-Type", auth.CSRFHeader, "X-Document-Set"} {
				if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), name) {
					t.Errorf("%s is not allowed", name)
				}
			}
			readable(t, rec)
		}
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"a method":         ask(f, "/v1/me", appURL, "TRACE", ""),
		"a header":         ask(f, "/v1/me", appURL, "GET", "content-type,authorization"),
		"a foreign origin": ask(f, "/v1/me", "https://www.example.com", "GET", ""),
		"no origin":        ask(f, "/v1/me", "null", "GET", ""),
	} {
		if rec.Code != http.StatusForbidden || rec.Header().Get("Access-Control-Allow-Methods") != "" {
			t.Errorf("%s = %d %v", name, rec.Code, rec.Header())
		}
	}

	one := newFixture(t)
	rec := ask(one, "/v1/households", appURL, "POST", "content-type")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("one origin = %d", rec.Code)
	}
	unreadable(t, rec)
}

func TestOneOriginHasNoCORS(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	for _, path := range []string{"/v1/me", "/v1/missing", current + "/profile"} {
		rec := p.fetch(path)
		unreadable(t, rec)
		if strings.Contains(strings.Join(rec.Header().Values("Vary"), ","), "Origin") {
			t.Errorf("%s varies by the origin", path)
		}
	}
	unreadable(t, f.send(t, call{method: http.MethodGet, path: "/v1/me", origin: appURL}))
	p.signOut()
}

func TestTheAppFollowsTheCSRFValue(t *testing.T) {
	t.Parallel()
	f := newSplitFixture(t)
	p := f.signIn(t, ada)
	write := func(csrf string) int {
		t.Helper()
		return f.send(t, call{method: http.MethodPut, path: current + "/profile", body: map[string]any{"display_name": "Ada"}, cookie: p.cookies, origin: appURL, csrf: csrf}).Code
	}

	// The provider led back to the API and the page loaded anew: the read gives the value back.
	first := p.fetch("/v1/me").Header().Get(auth.CSRFHeader)
	if got := write(first); got != http.StatusOK {
		t.Errorf("a write after a reload = %d", got)
	}
	for name, csrf := range map[string]string{"no value": "", "another value": token.New()} {
		if got := write(csrf); got != http.StatusForbidden {
			t.Errorf("a write with %s = %d", name, got)
		}
	}
	for _, c := range p.cookies {
		if c.Domain != "" || !c.Secure || c.Path != "/" || c.SameSite != http.SameSiteLaxMode || c.HttpOnly != (c.Name != csrfCookie) {
			t.Errorf("the cookie %s has other attributes", c.Name)
		}
	}

	// The first password ends the session, and the sign-in with it has a new value.
	rec := p.send(http.MethodPost, current+"/password", map[string]any{"new_password": password})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("password = %d: %s", rec.Code, rec.Body)
	}
	readable(t, rec)
	proof(t, rec, p.cookie(csrfCookie))
	rec = p.login(ada, password)
	next := p.cookie(csrfCookie)
	if rec.Code != http.StatusOK || next == "" || next == first {
		t.Fatalf("sign in = %d", rec.Code)
	}
	proof(t, rec, next)
	if got := write(first); got != http.StatusForbidden {
		t.Errorf("a write with the old value = %d", got)
	}
	if got := write(next); got != http.StatusOK {
		t.Errorf("a write with the new value = %d", got)
	}
	// A wrong password answers 401 and ends nothing.
	rec = p.send(http.MethodPost, current+"/password", map[string]any{"current_password": "a wrong password", "new_password": password + "!"})
	if rec.Code < 400 {
		t.Errorf("a wrong password = %d", rec.Code)
	}
	proof(t, rec, next)

	cookies := slices.Clone(p.cookies)
	rec = p.send(http.MethodDelete, auth.Mount+"/v1/sessions/current", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("sign out = %d: %s", rec.Code, rec.Body)
	}
	proof(t, rec, "")
	// Another tab that still sends the cookies of the ended session hears that it is over.
	rec = f.send(t, call{method: http.MethodGet, path: "/v1/me", cookie: cookies, origin: appURL})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("after the sign-out = %d", rec.Code)
	}
	proof(t, rec, "")
}

func TestPasskeysStayWithTheApp(t *testing.T) {
	t.Parallel()
	for _, f := range []*fixture{newFixture(t), newSplitFixture(t)} {
		rec := f.send(t, call{method: http.MethodPost, path: auth.Mount + "/v1/sessions/passkeys/begin", origin: appURL})
		var options struct {
			PublicKey struct {
				RPID string `json:"rpId"`
			} `json:"publicKey"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &options); err != nil || rec.Code != http.StatusOK || options.PublicKey.RPID != "app.example.com" {
			t.Errorf("the passkeys of %s = %d: %s", f.publicURL, rec.Code, rec.Body)
		}
	}
}

func TestProvidersLeadBackToTheAPI(t *testing.T) {
	t.Parallel()
	f := newSplitFixture(t)
	p := f.signIn(t, ada)
	id := p.connect().Id.String()
	var applications gen.BankApplicationList
	p.get("/v1/bank-applications", &applications)
	var depots gen.DepotConnectionList
	p.get("/v1/depot-connections", &depots)
	if applications.RedirectUrl != apiURL+"/v1/bank-callback" || depots.RedirectUrl != apiURL+"/v1/depot-callback" {
		t.Errorf("redirects to %s and %s", applications.RedirectUrl, depots.RedirectUrl)
	}
	back := p.authorizeDepot(p.addDepot("client"))
	if got := back.Scheme + "://" + back.Host; got != apiURL {
		t.Errorf("the depot provider leads back to %s", got)
	}
	for _, rec := range []*httptest.ResponseRecorder{
		f.send(t, call{method: http.MethodGet, path: back.RequestURI(), cookie: p.cookies}),
		f.send(t, call{method: http.MethodGet, path: p.authorize(id).RequestURI(), cookie: p.cookies, origin: "null"}),
	} {
		if got := rec.Header().Get("Location"); rec.Code != http.StatusFound || !strings.HasPrefix(got, appURL+"/de-DE/connections?") {
			t.Errorf("a callback = %d to %s", rec.Code, got)
		}
		unreadable(t, rec)
	}
}

func TestAttendedSyncNamesTheApp(t *testing.T) {
	t.Parallel()
	f := newSplitFixture(t)
	p := f.signIn(t, ada)
	path := "/v1/bank-connections/" + p.connect().Id.String() + "/sync"
	f.bank.SetRequiredHeaders("PSU-Referer")
	for _, tc := range []struct {
		name, want string
		referer    []string
	}{
		{"no Referer", appURL + "/", nil},
		{"a page of the app", appURL + "/en-US/connections", []string{appURL + "/en-US/connections"}},
		{"a foreign page", "", []string{"https://www.example.com/"}},
		{"two values", "", []string{appURL + "/", appURL + "/"}},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, apiURL+path, nil)
		req.Header.Set("User-Agent", "CashflutTestBrowser")
		req.Header.Set("Origin", appURL)
		req.Header.Set(auth.CSRFHeader, p.cookie(csrfCookie))
		for _, value := range tc.referer {
			req.Header.Add("Referer", value)
		}
		for _, c := range p.cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s = %d: %s", tc.name, rec.Code, rec.Body)
		}
		var reads atomic.Int32
		inspect := func(r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, "/accounts/") {
				return
			}
			reads.Add(1)
			if got := r.Header.Get("Psu-Referer"); got != tc.want {
				t.Errorf("%s: the bank gets %q", tc.name, got)
			}
		}
		f.hold.Store(&inspect)
		f.run(t)
		// A value that is not from the app is dropped, never replaced.
		run := p.connection().LastRun
		if refused := run.ErrorCode != nil && *run.ErrorCode == "bank_request_data_missing"; refused != (tc.want == "") || refused != (reads.Load() == 0) {
			t.Errorf("%s: %s after %d reads", tc.name, run.State, reads.Load())
		}
	}
}

func TestTheStreamReachesTheAppAtOnce(t *testing.T) {
	t.Parallel()
	f := newSplitFixture(t)
	p := f.signIn(t, ada)
	server := httptest.NewServer(f.handler)
	defer server.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "api.example.com"
	req.Header.Set("Origin", appURL)
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Access-Control-Allow-Origin") != appURL || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("stream = %d %v", resp.StatusCode, resp.Header)
	}
	// A comment line arrives while the answer is still open.
	if line, err := bufio.NewReader(resp.Body).ReadString('\n'); err != nil || line != ": connected\n" {
		t.Errorf("%q, %v", line, err)
	}
}
