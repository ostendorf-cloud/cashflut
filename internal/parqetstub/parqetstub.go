// SPDX-License-Identifier: Elastic-2.0

// Package parqetstub is a fake of Parqet Connect for tests. It grants every consent, rotates the
// refresh token on each use and answers with the portfolios a test sets. It says what Cashflut does
// with an answer of this form, not how Parqet behaves.
package parqetstub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

// Scope is the only right the stub grants.
const Scope = "portfolio:read"

// Portfolio is a portfolio with the holdings that /performance answers.
type Portfolio struct {
	ID, Name, Currency, Broker string
	// SubAccounts holds the names by ID.
	SubAccounts map[string]string
	Holdings    []Holding
}

// Holding is one holding. The numbers are JSON as Parqet sends them. An empty one is left out.
type Holding struct {
	ID, Type, Name, ISIN, SubAccount, Currency, QuotedAt, OriginalCurrency string
	Shares, PurchasePrice, Price, Value, Gain                              string
	Sold, Locked                                                           bool
}

type grant struct{ client, redirect, challenge string }

// Stub is the fake.
type Stub struct {
	mu         sync.Mutex
	now        func() time.Time
	portfolios map[string][]Portfolio
	codes      map[string]grant
	access     map[string]string
	expires    map[string]time.Time
	refresh    map[string]string
	n          int
	lifetime   time.Duration
	fail       func(http.ResponseWriter, *http.Request) bool
	requests   []string
	refreshed  int
}

// New builds a stub on the clock of the test.
func New(now func() time.Time) *Stub {
	return &Stub{
		now: now, portfolios: map[string][]Portfolio{}, codes: map[string]grant{}, access: map[string]string{},
		expires: map[string]time.Time{}, refresh: map[string]string{}, lifetime: time.Hour,
	}
}

// Set replaces the portfolios behind a client.
func (s *Stub) Set(client string, portfolios ...Portfolio) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.portfolios[client] = portfolios
}

// Fail lets a test answer a request itself. fn reports whether it did. Nil ends it.
func (s *Stub) Fail(fn func(http.ResponseWriter, *http.Request) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fn
}

// Forget makes every access token invalid, and with all also every refresh token.
func (s *Stub) Forget(all bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.access)
	if all {
		clear(s.refresh)
	}
}

// Requests returns the method and path of every request so far.
func (s *Stub) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

// Refreshed is how often a refresh token was used.
func (s *Stub) Refreshed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.refreshed
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Status answers with a status and the code of a refusal.
func Status(w http.ResponseWriter, status int, code string) {
	answer(w, status, map[string]any{"statusCode": status, "code": code, "message": "secret-body"})
}

// ServeHTTP implements http.Handler.
func (s *Stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, r.Method+" "+r.URL.Path)
	fail := s.fail
	s.mu.Unlock()
	// Without the lock, so that a test can hold a request.
	if fail != nil && fail(w, r) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch r.Method + " " + r.URL.Path {
	case "GET /oauth2/authorize":
		s.authorize(w, r)
	case "POST /oauth2/token":
		s.token(w, r)
	case "GET /portfolios":
		if client, ok := s.client(w, r); ok {
			s.list(w, client)
		}
	case "POST /performance":
		if client, ok := s.client(w, r); ok {
			s.performance(w, r, client)
		}
	default:
		http.NotFound(w, r)
	}
}

func (s *Stub) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("response_type") != "code" || q.Get("scope") != Scope || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Has("client_secret") {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.n++
	code := "secret-code-" + strconv.Itoa(s.n)
	s.codes[code] = grant{q.Get("client_id"), q.Get("redirect_uri"), q.Get("code_challenge")}
	http.Redirect(w, r, q.Get("redirect_uri")+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusFound) //nolint:gosec // A fake for tests sends the browser where the client asks.
}

func (s *Stub) token(w http.ResponseWriter, r *http.Request) {
	refuse := func() { answer(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"}) }
	client := r.PostFormValue("client_id")
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		g, ok := s.codes[r.PostFormValue("code")]
		delete(s.codes, r.PostFormValue("code"))
		if !ok || g != (grant{client, r.PostFormValue("redirect_uri"), oauth2.S256ChallengeFromVerifier(r.PostFormValue("code_verifier"))}) {
			refuse()
			return
		}
	case "refresh_token":
		old := r.PostFormValue("refresh_token")
		if s.refresh[old] != client || client == "" {
			refuse()
			return
		}
		// It works once.
		delete(s.refresh, old)
		s.refreshed++
	default:
		refuse()
		return
	}
	s.n++
	access, refresh := "secret-access-"+strconv.Itoa(s.n), "secret-refresh-"+strconv.Itoa(s.n)
	s.access[access], s.refresh[refresh] = client, client
	s.expires[access] = s.now().Add(s.lifetime)
	answer(w, http.StatusOK, map[string]any{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer", "expires_in": int(s.lifetime / time.Second), "scope": Scope,
	})
}

func (s *Stub) client(w http.ResponseWriter, r *http.Request) (string, bool) {
	var token string
	_, _ = fmt.Sscanf(r.Header.Get("Authorization"), "Bearer %s", &token)
	client, ok := s.access[token]
	if !ok || !s.now().Before(s.expires[token]) {
		Status(w, http.StatusUnauthorized, "")
		return "", false
	}
	return client, true
}

func (s *Stub) list(w http.ResponseWriter, client string) {
	items := []any{}
	for _, p := range s.portfolios[client] {
		subs := []any{}
		for id, name := range p.SubAccounts {
			subs = append(subs, map[string]any{"id": id, "name": name, "isDefault": false})
		}
		items = append(items, map[string]any{
			"id": p.ID, "name": p.Name, "currency": p.Currency, "createdAt": "2026-01-01T00:00:00.000Z", "calculationMethod": "fifo",
			"distinctBrokers": []string{p.Broker}, "subAccounts": subs,
		})
	}
	answer(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Stub) performance(w http.ResponseWriter, r *http.Request, client string) {
	var in struct {
		PortfolioIDs []string `json:"portfolioIds"`
		Currency     string   `json:"currency"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || len(in.PortfolioIDs) != 1 {
		Status(w, http.StatusBadRequest, "")
		return
	}
	for _, p := range s.portfolios[client] {
		if p.ID != in.PortfolioIDs[0] {
			continue
		}
		holdings := []any{}
		for _, h := range p.Holdings {
			holdings = append(holdings, h.document(in.Currency))
		}
		answer(w, http.StatusOK, map[string]any{"holdings": holdings, "performance": map[string]any{}, "interval": map[string]any{}, "charts": []any{}})
		return
	}
	Status(w, http.StatusNotFound, "")
}

func (h Holding) document(currency string) map[string]any {
	position := map[string]any{"isSold": h.Sold}
	for name, value := range map[string]string{
		"shares": h.Shares, "purchasePrice": h.PurchasePrice, "currentPrice": h.Price, "currentValue": h.Value,
	} {
		if value != "" {
			position[name] = json.RawMessage(value)
		}
	}
	gains := map[string]any{}
	if h.Gain != "" {
		gains["gainGross"] = json.RawMessage(h.Gain)
	}
	asset := map[string]any{"type": h.Type}
	if h.ISIN != "" {
		asset["isin"] = h.ISIN
	}
	if h.Type != "cash" {
		asset["name"] = h.Name
	}
	unit := h.Currency
	if unit == "" {
		unit = currency
	}
	out := map[string]any{
		"id": h.ID, "nickname": nil, "asset": asset, "subAccount": h.SubAccount, "currency": unit, "isLocked": h.Locked,
		"position": position, "performance": map[string]any{"unrealizedGains": map[string]any{"inInterval": gains}}, "quote": nil,
	}
	if h.Type == "cash" && h.Name != "" {
		out["nickname"] = h.Name
	}
	if h.QuotedAt != "" {
		quote := map[string]any{"currency": unit, "exchange": "X", "datetime": h.QuotedAt, "price": 1, "fx": nil}
		if h.OriginalCurrency != "" {
			quote["fx"] = map[string]any{"rate": 1.1, "originalCurrency": h.OriginalCurrency}
		}
		out["quote"] = quote
	}
	return out
}
