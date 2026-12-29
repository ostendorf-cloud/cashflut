// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/token"
)

const (
	current  = auth.Mount + "/v1/accounts/current"
	password = "a long enough password"
)

// code expects a refusal of the account operations.
func code(t *testing.T, rec *httptest.ResponseRecorder, status int, want string) {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil || rec.Code != status || problem.Code != want {
		t.Errorf("= %d %s, want %d %s", rec.Code, rec.Body, status, want)
	}
}

func (p *person) signOut() {
	p.t.Helper()
	p.do(http.MethodDelete, auth.Mount+"/v1/sessions/current", nil, http.StatusNoContent, nil)
}

// login uses the password.
func (p *person) login(email, secret string) *httptest.ResponseRecorder {
	p.t.Helper()
	return p.send(http.MethodPost, auth.Mount+"/v1/sessions", map[string]any{"email": email, "password": secret})
}

// setPassword sets the first password right after a full sign-in. That ends every session, so the
// person signs in with it.
func (p *person) setPassword() {
	p.t.Helper()
	p.do(http.MethodPost, current+"/password", map[string]any{"new_password": password}, http.StatusNoContent, nil)
	if rec := p.login(p.me.Email, password); rec.Code != http.StatusOK {
		p.t.Fatalf("sign in with the password = %d: %s", rec.Code, rec.Body)
	}
}

func TestTheFirstVisitCreatesOnePerson(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.claims(ada)
	var wait sync.WaitGroup
	visitors := make([]*person, 4)
	answers := make([]*httptest.ResponseRecorder, len(visitors))
	for i := range visitors {
		visitors[i] = &person{f: f, t: t}
		wait.Go(func() { answers[i] = visitors[i].visit("/v1/sessions/oidc/start", map[string]any{}) })
	}
	wait.Wait()
	ids := map[string]bool{}
	for i, p := range visitors {
		if answers[i].Code != http.StatusOK {
			t.Fatalf("visit = %d: %s", answers[i].Code, answers[i].Body)
		}
		p.get("/v1/me", &p.me)
		ids[p.me.Id.String()] = true
		if p.me.Name != "ada" || p.me.Email != ada {
			t.Errorf("me = %+v", p.me)
		}
	}
	for _, table := range []string{"users", "spaces", "space_members", "accounts_go.accounts", "accounts_go.oidc_identities", "accounts_go.account_profiles"} {
		if n := f.count(t, "SELECT count(*) FROM "+table); n != 1 || len(ids) != 1 {
			t.Errorf("%s: %d rows for %d ids", table, n, len(ids))
		}
	}
}

func TestOnlyAVerifiedAllowedAddressSignsIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	known := f.signIn(t, ada)
	for name, change := range map[string]map[string]any{
		"another address":           {"sub": "new", "email": "mallory@example.com"},
		"not verified":              {"sub": "new", "email_verified": false},
		"verified is missing":       {"sub": "new", "email_verified": nil},
		"no address":                {"sub": "new", "email": ""},
		"a known one, not verified": {"email_verified": false},
		"a known one, not allowed":  {"email": "mallory@example.com"},
	} {
		claims := map[string]any{"sub": "sub-" + ada, "email": ada, "email_verified": true}
		maps.Copy(claims, change)
		f.stub.SetClaims(claims)
		p := &person{f: f, t: t}
		code(t, p.visit("/v1/sessions/oidc/start", map[string]any{}), http.StatusForbidden, "forbidden")
		if p.cookie("__Host-cashflut_account") != "" {
			t.Errorf("%s: a session", name)
		}
	}
	// The address of somebody else gives no access to their account.
	f.stub.SetClaims(map[string]any{"sub": "new", "email": ada, "email_verified": true})
	code(t, (&person{f: f, t: t}).visit("/v1/sessions/oidc/start", map[string]any{}), http.StatusConflict, "conflict")
	// Some providers send the flag as text, and the case of an address does not matter.
	f.stub.SetClaims(map[string]any{"sub": "sub-" + ada, "email": "Ada@Example.com", "email_verified": "true"})
	again := &person{f: f, t: t}
	if rec := again.visit("/v1/sessions/oidc/start", map[string]any{}); rec.Code != http.StatusOK {
		t.Fatalf("= %d: %s", rec.Code, rec.Body)
	}
	again.get("/v1/me", &again.me)
	if again.me.Id != known.me.Id || f.count(t, "SELECT count(*) FROM users") != 1 {
		t.Error("another person")
	}
	for _, value := range []string{"mallory", "Ada@", ada} {
		if strings.Contains(f.log.String(), value) {
			t.Errorf("the log holds %q", value)
		}
	}
}

func TestTheProviderChangesTheAddress(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna := f.signIn(t, ada)
	f.signIn(t, grace)
	f.stub.SetClaims(map[string]any{"sub": "sub-" + ada, "email": eve, "email_verified": true, "name": "Other"})
	p := &person{f: f, t: t}
	if rec := p.visit("/v1/sessions/oidc/start", map[string]any{}); rec.Code != http.StatusOK {
		t.Fatalf("= %d: %s", rec.Code, rec.Body)
	}
	p.get("/v1/me", &p.me)
	if p.me.Id != anna.me.Id || p.me.Email != eve || p.me.Name != "ada" {
		t.Errorf("me = %+v", p.me)
	}
	if n := f.count(t, "SELECT count(*) FROM users u JOIN accounts_go.accounts a ON a.id = u.id AND a.email = u.email AND a.created_at = u.created_at"); n != 2 {
		t.Errorf("%d people agree with their account", n)
	}
	// The address of another account is refused and changes nothing.
	f.stub.SetClaims(map[string]any{"sub": "sub-" + ada, "email": grace, "email_verified": true})
	code(t, (&person{f: f, t: t}).visit("/v1/sessions/oidc/start", map[string]any{}), http.StatusConflict, "conflict")
	if n := f.count(t, "SELECT count(*) FROM users WHERE email = $1", eve); n != 1 {
		t.Error("the refused address changed the person")
	}
}

func TestAResultBelongsToItsBrowserAndIsRedeemedOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.claims(ada)
	start := func(p *person) (string, string) {
		var started struct {
			URL     string `json:"authorization_url"`
			Attempt string `json:"attempt_id"`
		}
		p.do(http.MethodPost, auth.Mount+"/v1/sessions/oidc/start", map[string]any{"provider": "oidc", "redirect": true}, http.StatusOK, &started)
		return redirect(t, started.URL).RequestURI(), started.Attempt
	}
	redeem := func(p *person, attempt string) *httptest.ResponseRecorder {
		return p.send(http.MethodPost, auth.Mount+"/v1/oidc/results", map[string]any{"attempt_id": attempt})
	}

	victim, other := &person{f: f, t: t}, &person{f: f, t: t}
	back, attempt := start(victim)
	// Another browser cannot finish it, also with a sign-in of its own.
	start(other)
	other.send(http.MethodGet, back, nil)
	code(t, redeem(other, attempt), http.StatusGone, "oidc_stale")
	victim.send(http.MethodGet, back, nil)
	kept := slices.Clone(victim.cookies)
	if rec := redeem(victim, attempt); rec.Code != http.StatusOK {
		t.Fatalf("= %d: %s", rec.Code, rec.Body)
	}
	again := &person{f: f, t: t, cookies: kept}
	code(t, redeem(again, attempt), http.StatusGone, "oidc_stale")

	// A return that the provider refused, and one that took too long.
	canceled := &person{f: f, t: t}
	back, attempt = start(canceled)
	returned, err := url.Parse(back)
	if err != nil {
		t.Fatal(err)
	}
	canceled.send(http.MethodGet, auth.CallbackPath+"?"+url.Values{"error": {"access_denied"}, "state": {returned.Query().Get("state")}}.Encode(), nil)
	code(t, redeem(canceled, attempt), http.StatusForbidden, "oidc_refused")
	late := &person{f: f, t: t}
	back, attempt = start(late)
	f.clock.Advance(6 * time.Minute)
	late.send(http.MethodGet, back, nil)
	code(t, redeem(late, attempt), http.StatusGone, "oidc_stale")
}

func TestAccountOperationsNeedTheOriginAndTheCSRFValue(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	id := "01970000-0000-7000-8000-000000000001"
	checked := 0
	for _, r := range routes(t) {
		if !strings.HasPrefix(r.path, current) || r.method == http.MethodGet {
			continue
		}
		checked++
		path := strings.NewReplacer("{credentialId}", "AQID", "{account_id}", id, "{picture_version}", id).Replace(r.path)
		body := map[string]any{"provider": "oidc", "redirect": true}
		for name, c := range map[string]call{
			"a foreign origin": {origin: "https://evil.example.com", csrf: p.cookie("__Host-cashflut_csrf")},
			"no origin":        {csrf: p.cookie("__Host-cashflut_csrf")},
			"another value":    {origin: appURL, csrf: token.New()},
			"no value":         {origin: appURL},
		} {
			c.method, c.path, c.cookie, c.body = r.method, path, p.cookies, body
			// The limit of the attempts is another test.
			f.clock.Advance(time.Minute)
			rec := f.send(t, c)
			// These look for the cookie of the passkey request first, and there is none.
			if strings.HasSuffix(path, "/finish") && rec.Code == http.StatusUnauthorized {
				continue
			}
			if rec.Code != http.StatusForbidden && rec.Code != http.StatusBadRequest {
				t.Errorf("%s %s with %s = %d: %s", r.method, path, name, rec.Code, rec.Body)
			}
		}
	}
	if checked < 15 {
		t.Errorf("only %d operations", checked)
	}
	if rec := p.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusOK {
		t.Errorf("the session ended: %d", rec.Code)
	}
}

func TestNoOtherWayIn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := &person{f: f, t: t}
	code(t, p.send(http.MethodPost, auth.Mount+"/v1/accounts", map[string]any{"email": ada, "password": password}), http.StatusForbidden, "forbidden")
	var offered struct {
		Signup, Password, Passkey bool
		Reset                     bool `json:"password_reset"`
		Mail                      bool `json:"email_sign_in"`
		Providers                 []map[string]string
	}
	p.get(auth.Mount+"/v1/sign-in-methods", &offered)
	if offered.Signup || offered.Reset || offered.Mail || !offered.Password || !offered.Passkey || len(offered.Providers) != 1 {
		t.Errorf("offered: %+v", offered)
	}
	anna := f.signIn(t, ada)
	for _, path := range []string{current + "/api-keys", auth.Mount + "/v1/invitations", auth.Mount + "/v1/oidc/oidc/callback"} {
		if rec := anna.send(http.MethodGet, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
	code(t, anna.send(http.MethodPost, current+"/credential-changes/oidc/start", map[string]any{"provider": "oidc", "redirect": true, "operation": "create_api_key"}), http.StatusForbidden, "forbidden")
	if n := f.count(t, "SELECT count(*) FROM accounts_go.accounts"); n != 1 {
		t.Errorf("%d accounts", n)
	}
}

func TestPasswordAndSecondFactor(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.setPassword()
	var setup struct {
		URI string `json:"provisioning_uri"`
	}
	p.do(http.MethodPost, current+"/totp-enrollments", map[string]any{}, http.StatusCreated, &setup)
	uri, err := url.Parse(setup.URI)
	if err != nil {
		t.Fatal(err)
	}
	secret := uri.Query().Get("secret")
	now := func() string {
		value, err := totp.GenerateCode(secret, f.clock.Now())
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	var codes struct {
		Codes []string `json:"recovery_codes"`
	}
	p.do(http.MethodPost, current+"/totp-enrollments/confirm", map[string]any{"totp_code": now()}, http.StatusOK, &codes)
	if len(codes.Codes) != 10 {
		t.Fatalf("%d recovery codes", len(codes.Codes))
	}
	p.signOut()
	if rec := p.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", rec.Code)
	}
	code(t, p.login(ada, "a wrong password here"), http.StatusUnauthorized, "unauthorized")

	// The second factor follows the password and the provider.
	complete := func(rec *httptest.ResponseRecorder, proof map[string]any, status int) {
		t.Helper()
		var c struct {
			Challenge string `json:"challenge"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusAccepted || p.cookie("__Host-cashflut_account") != "" {
			t.Fatalf("first factor = %d: %s", rec.Code, rec.Body)
		}
		proof["challenge"] = c.Challenge
		p.do(http.MethodPost, auth.Mount+"/v1/sessions/complete", proof, status, nil)
	}
	complete(p.login(ada, password), map[string]any{"totp_code": "000000"}, http.StatusUnauthorized)
	f.clock.Advance(time.Minute)
	complete(p.login(strings.ToUpper(ada), password), map[string]any{"totp_code": now()}, http.StatusOK)
	p.signOut()
	f.claims(ada)
	complete(p.visit("/v1/sessions/oidc/start", map[string]any{}), map[string]any{"recovery_code": codes.Codes[0]}, http.StatusOK)
	p.get("/v1/me", &p.me)
	p.signOut()
	f.clock.Advance(time.Minute)
	complete(p.login(ada, password), map[string]any{"recovery_code": codes.Codes[0]}, http.StatusUnauthorized)
	for _, value := range append(codes.Codes, password, secret, ada) {
		if strings.Contains(f.log.String(), value) {
			t.Error("the log holds a secret or an address")
		}
	}
}

func TestARemovedAddressIsOutEverywhere(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.setPassword()
	signedOut := &person{f: f, t: t}
	f.handler = f.build(t, connection.New(connection.Options{Pool: f.pool}), grace)
	code(t, p.send(http.MethodGet, current+"/profile", nil), http.StatusUnauthorized, "unauthorized")
	if rec := signedOut.login(ada, password); rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
		t.Errorf("the password = %d: %s", rec.Code, rec.Body)
	}
	f.claims(ada)
	code(t, signedOut.visit("/v1/sessions/oidc/start", map[string]any{}), http.StatusForbidden, "forbidden")
	// The session does not come back with the address.
	f.handler = f.build(t, connection.New(connection.Options{Pool: f.pool}), ada)
	if rec := p.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("the old session = %d", rec.Code)
	}
}

func TestLinkedIdentities(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	// The only way in stays.
	unlink := func(subject string, proof map[string]any) *httptest.ResponseRecorder {
		proof["provider"], proof["subject"] = "oidc", subject
		return p.send(http.MethodPost, current+"/oidc/unlink", proof)
	}
	code(t, unlink("sub-"+ada, map[string]any{}), http.StatusConflict, "conflict")

	f.stub.SetClaims(map[string]any{"sub": "second", "email": "mallory@example.com", "email_verified": true})
	code(t, p.visit("/v1/accounts/current/oidc/start", map[string]any{}), http.StatusForbidden, "forbidden")
	f.stub.SetClaims(map[string]any{"sub": "second", "email": ada, "email_verified": true})
	if rec := p.visit("/v1/accounts/current/oidc/start", map[string]any{}); rec.Code != http.StatusNoContent {
		t.Fatalf("link = %d: %s", rec.Code, rec.Body)
	}
	p.setPassword()
	// Some time after the sign-in a change needs a proof.
	f.clock.Advance(11 * time.Minute)
	code(t, unlink("sub-"+ada, map[string]any{}), http.StatusForbidden, "fresh_authentication_required")
	code(t, unlink("sub-"+ada, map[string]any{"current_password": "a wrong password here"}), http.StatusUnauthorized, "unauthorized")
	if rec := unlink("sub-"+ada, map[string]any{"current_password": password}); rec.Code != http.StatusNoContent {
		t.Fatalf("unlink = %d: %s", rec.Code, rec.Body)
	}
	var methods struct {
		PasswordSet bool `json:"password_set"`
		Identities  struct {
			Items []struct {
				Subject   string `json:"subject"`
				Removable bool   `json:"removable"`
			} `json:"items"`
		} `json:"identities"`
	}
	p.get(current+"/sign-in-methods", &methods)
	if len(methods.Identities.Items) != 1 || methods.Identities.Items[0].Subject != "second" || !methods.Identities.Items[0].Removable || !methods.PasswordSet {
		t.Errorf("methods: %+v", methods)
	}
	// The removed identity has the address of an account, and that gives it nothing.
	f.claims(ada)
	code(t, (&person{f: f, t: t}).visit("/v1/sessions/oidc/start", map[string]any{}), http.StatusConflict, "conflict")
}

func TestAProofCountsOnceAndForItsOperation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	f.clock.Advance(11 * time.Minute)
	set := func(challenge string) *httptest.ResponseRecorder {
		body := map[string]any{"new_password": password}
		if challenge != "" {
			body["challenge"] = challenge
		}
		return p.send(http.MethodPost, current+"/password", body)
	}
	code(t, set(""), http.StatusForbidden, "fresh_authentication_required")
	prove := func(operation string) string {
		t.Helper()
		f.claims(ada)
		rec := p.visit("/v1/accounts/current/credential-changes/oidc/start", map[string]any{"operation": operation})
		var c struct {
			Challenge string `json:"challenge"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil || rec.Code != http.StatusAccepted {
			t.Fatalf("proof = %d: %s", rec.Code, rec.Body)
		}
		return c.Challenge
	}
	code(t, set(prove("setup_totp")), http.StatusUnauthorized, "unauthorized")
	challenge := prove("change_password")
	if rec := set(challenge); rec.Code != http.StatusNoContent {
		t.Fatalf("= %d: %s", rec.Code, rec.Body)
	}
	if rec := p.login(ada, password); rec.Code != http.StatusOK {
		t.Fatalf("= %d: %s", rec.Code, rec.Body)
	}
	code(t, set(challenge), http.StatusUnauthorized, "unauthorized")
	// A sign-in at the provider from before the request proves nothing.
	f.stub.SetClaims(map[string]any{"sub": "sub-" + ada, "email": ada, "email_verified": true, "auth_time": f.clock.Now().Add(-time.Hour).Unix(), "iat": f.clock.Now().Unix(), "exp": f.clock.Now().Add(time.Hour).Unix()})
	code(t, p.visit("/v1/accounts/current/credential-changes/oidc/start", map[string]any{"operation": "change_password"}), http.StatusBadGateway, "oidc_failed")
}

func TestProfile(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	makeHousehold(t, anna, ben)
	type profile struct {
		ID      string  `json:"account_id"`
		Name    *string `json:"display_name"`
		Version *string `json:"picture_version"`
	}
	var p profile
	anna.do(http.MethodPut, current+"/profile", map[string]any{"display_name": "  Ada L. "}, http.StatusOK, &p)
	anna.get("/v1/me", &anna.me)
	if p.Name == nil || *p.Name != "Ada L." || anna.me.Name != "Ada L." {
		t.Errorf("profile %+v, me %+v", p, anna.me)
	}
	code(t, anna.send(http.MethodPut, current+"/profile", map[string]any{"display_name": "a\u0007"}), http.StatusBadRequest, "invalid")

	var raw bytes.Buffer
	if err := png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 200, 100))); err != nil {
		t.Fatal(err)
	}
	put := func(data []byte, media string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, appURL+current+"/profile/picture", bytes.NewReader(data))
		req.Header.Set("Content-Type", media)
		req.Header.Set("Origin", appURL)
		req.Header.Set(auth.CSRFHeader, anna.cookie("__Host-cashflut_csrf"))
		for _, c := range anna.cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)
		return rec
	}
	code(t, put([]byte("no image"), "image/png"), http.StatusBadRequest, "invalid")
	// Larger than the limit of other bodies.
	code(t, put(make([]byte, 6<<20), "image/png"), http.StatusRequestEntityTooLarge, "large")
	rec := put(raw.Bytes(), "image/png")
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusOK || p.Version == nil {
		t.Fatalf("picture = %d: %s", rec.Code, rec.Body)
	}
	address := auth.Mount + "/v1/accounts/" + p.ID + "/pictures/" + *p.Version
	picture := anna.send(http.MethodGet, address, nil)
	if picture.Code != http.StatusOK || picture.Header().Get("Content-Type") != "image/jpeg" || picture.Header().Get("Cache-Control") != "private, no-cache" {
		t.Errorf("picture = %d %v", picture.Code, picture.Header())
	}
	// Also a member of the household gets no picture.
	code(t, ben.send(http.MethodGet, address, nil), http.StatusNotFound, "missing")

	var export gen.DataExport
	anna.get("/v1/exports/data", &export)
	if export.Person.DisplayName == nil || *export.Person.DisplayName != "Ada L." || export.Person.Picture == nil ||
		*export.Person.Picture != base64.StdEncoding.EncodeToString(picture.Body.Bytes()) {
		t.Error("the export differs from the profile")
	}
	anna.do(http.MethodDelete, current+"/profile/picture", nil, http.StatusOK, nil)
	anna.do(http.MethodPut, current+"/profile", map[string]any{"display_name": nil}, http.StatusOK, nil)
	code(t, anna.send(http.MethodGet, address, nil), http.StatusNotFound, "missing")
	export = gen.DataExport{}
	anna.get("/v1/exports/data", &export)
	if export.Person.DisplayName != nil || export.Person.Picture != nil || export.Person.Name != "" {
		t.Errorf("export after clearing: %+v", export.Person)
	}
}

func TestADeletionWaitsForTheBank(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	down := func(r *http.Request) {
		if r.Method == http.MethodDelete {
			panic(http.ErrAbortHandler)
		}
	}
	f.hold.Store(&down)
	p.requestDeletion()
	if err := f.auth.Maintain(t.Context()); err == nil {
		t.Fatal("the deletion does not report the open consent")
	}
	// The person is out at once, and what ends the consent later is still there.
	if rec := p.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("= %d", rec.Code)
	}
	if n := f.count(t, "SELECT count(*) FROM bank_connections WHERE session_id IS NOT NULL"); n != 1 || f.bank.EndedSessions() != 0 {
		t.Errorf("%d consents to end, %d ended", n, f.bank.EndedSessions())
	}
	if n := f.count(t, "SELECT count(*) FROM users WHERE email = ''"); n != 1 {
		t.Error("the jobs still work for the person")
	}
	f.hold.Store(nil)
	for range 2 {
		if err := f.auth.Maintain(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if f.bank.EndedSessions() != 1 {
		t.Errorf("%d consents ended", f.bank.EndedSessions())
	}
	for _, table := range []string{"users", "spaces", "accounts", "bank_connections", "accounts_go.accounts", "accounts_go.oidc_identities", "accounts_go.account_profiles", "accounts_go.sessions"} {
		if n := f.count(t, "SELECT count(*) FROM "+table); n != 0 {
			t.Errorf("%s: %d rows stay", table, n)
		}
	}
	// The same person can join again and starts empty.
	again := f.signIn(t, ada)
	if again.me.Id == p.me.Id || len(again.accounts()) != 0 {
		t.Error("the deleted person is back")
	}
}

func TestOldCookiesGo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	old := []*http.Cookie{{Name: "__Host-cashflut_session", Value: token.New()}, {Name: "__Host-cashflut_login_0a0b0c0d", Value: "x"}} //nolint:gosec // What a browser sends has no attributes.
	rec := f.send(t, call{method: http.MethodGet, path: "/v1/me", cookie: old})
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("an old session = %d", rec.Code)
	}
	gone := 0
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 && c.Secure && c.Path == "/" {
			gone++
		}
	}
	if gone != len(old) {
		t.Errorf("%d of %d cookies expire", gone, len(old))
	}
}

func TestSignInIsLimited(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := &person{f: f, t: t}
	limited := false
	for range 25 {
		if limited = p.login(ada, "a wrong password here").Code == http.StatusTooManyRequests; limited {
			break
		}
	}
	if !limited {
		t.Error("guessing has no limit")
	}
}

func TestAnOpenStreamEndsWithTheSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	server := httptest.NewServer(f.handler)
	defer server.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "app.example.com"
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	stream := bufio.NewReader(resp.Body)
	// The stream stays open over a check of the session.
	for line := ""; line != ": keep-alive\n"; {
		if line, err = stream.ReadString('\n'); err != nil {
			t.Fatal(err)
		}
	}
	p.signOut()
	// The end of the test ends a stream that stays open.
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Errorf("the stream broke: %v", err)
	}
}
