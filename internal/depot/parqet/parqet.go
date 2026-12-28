// SPDX-License-Identifier: Elastic-2.0

// Package parqet reads portfolios from Parqet Connect. No error of this package holds a token, a
// code or a part of an answer.
package parqet

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/ostendorf-cloud/cashflut/internal/depot"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

const (
	// Issuer is the authorization server and the address of the API.
	Issuer = "https://connect.parqet.com"
	// scope is the only right Cashflut asks for.
	scope = "portfolio:read"

	httpTimeout = 20 * time.Second
	// maxBytes is the largest answer that is read.
	maxBytes = 16 << 20
)

var _ depot.Provider = (*Provider)(nil)

// Provider is the depot.Provider on top of Parqet Connect.
type Provider struct {
	base string
	http *http.Client
	now  func() time.Time
}

// New returns a Provider. A test gives the address of its stub, a client and a clock. The zero
// values mean Parqet, a client with a timeout and time.Now. Redirects are never followed, so that no
// token reaches another host.
func New(base string, client *http.Client, now func() time.Time) *Provider {
	if base == "" {
		base = Issuer
	}
	h := http.Client{Timeout: httpTimeout}
	if client != nil {
		h = *client
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if now == nil {
		now = time.Now
	}
	return &Provider{base: strings.TrimSuffix(base, "/"), http: &h, now: now}
}

// ConsentURL implements depot.Provider.
func (p *Provider) ConsentURL(clientID, redirectURL, state, verifier string) string {
	return p.base + "/oauth2/authorize?" + url.Values{
		"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectURL}, "scope": {scope}, "state": {state},
		"code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}, "code_challenge_method": {"S256"},
	}.Encode()
}

// Exchange implements depot.Provider.
func (p *Provider) Exchange(ctx context.Context, clientID, redirectURL, code, verifier string) (depot.Tokens, error) {
	return p.tokens(ctx, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "redirect_uri": {redirectURL}, "code": {code},
		"code_verifier": {verifier},
	})
}

// Refresh implements depot.Provider.
func (p *Provider) Refresh(ctx context.Context, clientID string, refresh secret.String) (depot.Tokens, error) {
	t, err := p.tokens(ctx, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refresh.Reveal()},
	})
	if err == nil && t.Refresh == "" {
		// Without a new one, the old one stays.
		t.Refresh = refresh
	}
	return t, err
}

func (p *Provider) tokens(ctx context.Context, form url.Values) (depot.Tokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return depot.Tokens{}, errors.New("parqet: build a request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, header, body, err := p.send(req)
	if err != nil {
		return depot.Tokens{}, err
	}
	if status != http.StatusOK {
		var refusal struct {
			Error string `json:"error"`
		}
		// A body of another form leaves the code empty.
		_ = json.Unmarshal(body, &refusal)
		switch refusal.Error {
		case "invalid_grant", "invalid_client", "unauthorized_client", "invalid_scope":
			return depot.Tokens{}, depot.ErrReconnect
		}
		return depot.Tokens{}, p.failure(status, header, nil)
	}
	var answer struct {
		Access    string `json:"access_token"`
		Refresh   string `json:"refresh_token"`
		Type      string `json:"token_type"`
		ExpiresIn int64  `json:"expires_in"`
		Scope     string `json:"scope"`
	}
	if json.Unmarshal(body, &answer) != nil || answer.Access == "" || !strings.EqualFold(answer.Type, "bearer") {
		return depot.Tokens{}, depot.ErrUnreadable
	}
	// An absent scope means the one that was asked for.
	if answer.Scope != "" && !slices.Contains(strings.Fields(answer.Scope), scope) {
		return depot.Tokens{}, depot.ErrReconnect
	}
	t := depot.Tokens{Access: secret.String(answer.Access), Refresh: secret.String(answer.Refresh)}
	if answer.ExpiresIn > 0 && answer.ExpiresIn < int64(10*365*24*time.Hour/time.Second) {
		t.ExpiresAt = p.now().Add(time.Duration(answer.ExpiresIn) * time.Second).UTC()
	}
	return t, nil
}

// send returns the answer to a request. The error of net/http names the address and is not kept.
func (p *Provider) send(req *http.Request) (status int, header http.Header, body []byte, err error) {
	req.Header.Set("Accept", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		if cause := req.Context().Err(); cause != nil {
			return 0, nil, nil, fmt.Errorf("%w: %w", depot.ErrUnavailable, cause)
		}
		return 0, nil, nil, depot.ErrUnavailable
	}
	defer func() { _ = resp.Body.Close() }()
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return 0, nil, nil, depot.ErrUnavailable
	}
	if len(body) > maxBytes {
		return 0, nil, nil, depot.ErrUnreadable
	}
	return resp.StatusCode, resp.Header, body, nil
}

// failure names what a status says.
func (p *Provider) failure(status int, header http.Header, body []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return depot.ErrExpired
	case http.StatusForbidden:
		var refusal struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(body, &refusal)
		switch refusal.Code {
		case "account_unavailable":
			return depot.ErrSuspended
		case "insufficient_permissions":
			return depot.ErrReconnect
		}
	case http.StatusBadRequest, http.StatusNotFound:
		return depot.ErrNotFound
	case http.StatusTooManyRequests:
		return &depot.RateLimit{RetryAfter: p.retryAfter(header.Get("Retry-After"))}
	}
	return fmt.Errorf("%w: status %d", depot.ErrUnavailable, status)
}

func (p *Provider) retryAfter(value string) time.Duration {
	if seconds, err := strconv.ParseInt(value, 10, 32); err == nil {
		return max(time.Duration(seconds)*time.Second, 0)
	}
	if at, err := http.ParseTime(value); err == nil {
		return max(at.Sub(p.now()), 0)
	}
	return 0
}

// call sends a request to the API and reads the answer into out.
func (p *Provider) call(ctx context.Context, access secret.String, method, path string, in, out any) error {
	var payload io.Reader = http.NoBody
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return errors.New("parqet: encode a request")
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.base+path, payload)
	if err != nil {
		return errors.New("parqet: build a request")
	}
	req.Header.Set("Authorization", "Bearer "+access.Reveal())
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, header, body, err := p.send(req)
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return p.failure(status, header, body)
	}
	if json.Unmarshal(body, out) != nil {
		return depot.ErrUnreadable
	}
	return nil
}
