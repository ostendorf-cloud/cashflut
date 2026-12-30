// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ostendorf-cloud/accounts-go"
	"golang.org/x/oauth2"

	"github.com/ostendorf-cloud/cashflut/internal/token"
)

const (
	// picturesAtOnce bounds the memory that decoding pictures takes.
	picturesAtOnce  = 2
	pictureDeadline = 2 * time.Minute
	maxInputBytes   = 8192
)

// routes adds the provider to the operations of accounts-go. The library has a provider of its own,
// but it does not ask whether an address is verified, and it needs another callback address and
// HTTPS for a local provider. Paths, bodies and answers are those of the library.
func (s *Service) routes(library http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", library)
	mux.HandleFunc("POST /v1/accounts/current/deletion", func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), warningKey{}, r.Header.Get("X-Document-Set"))
		library.ServeHTTP(w, r.WithContext(ctx))
	})
	mux.HandleFunc("GET /callback", s.callback)
	mux.HandleFunc("GET /v1/sign-in-methods", s.offeredMethods)
	mux.HandleFunc("GET /v1/accounts/current/sign-in-methods", s.accountMethods)
	mux.HandleFunc("POST /v1/sessions/oidc/start", s.post(s.start("login")))
	mux.HandleFunc("POST /v1/accounts/current/oidc/start", s.post(s.start("link")))
	mux.HandleFunc("POST /v1/accounts/current/deletion/oidc/start", s.post(s.start("deletion")))
	mux.HandleFunc("POST /v1/accounts/current/credential-changes/oidc/start", s.post(s.start("credential")))
	mux.HandleFunc("POST /v1/accounts/current/oidc/unlink", s.post(s.unlink))
	mux.HandleFunc("POST /v1/oidc/results", s.post(s.redeem))
	mux.HandleFunc("PUT /v1/accounts/current/profile/picture", s.picture(library))
	return mux
}

func respond(w http.ResponseWriter, status int, v any) {
	kind := "application/json"
	if status >= 400 {
		kind = "application/problem+json"
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", kind)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func refuse(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]any{"status": status, "code": code, "detail": http.StatusText(status)})
}

// cause names an error without the values that a database or a provider puts into it.
func cause(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return "SQLSTATE " + pgErr.Code
	}
	return err.Error()
}

func (s *Service) log(r *http.Request, what string, err error) {
	s.o.Logger.WarnContext(r.Context(), what, "error", cause(err))
}

func (s *Service) fail(w http.ResponseWriter, r *http.Request, what string, err error) {
	switch {
	case errors.Is(err, accounts.ErrInvalid):
		refuse(w, http.StatusBadRequest, "invalid")
	case errors.Is(err, accounts.ErrUnauthorized):
		refuse(w, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, accounts.ErrFreshAuthenticationRequired):
		refuse(w, http.StatusForbidden, "fresh_authentication_required")
	case errors.Is(err, accounts.ErrForbidden), errors.Is(err, errNotAdmitted):
		refuse(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, accounts.ErrConflict):
		refuse(w, http.StatusConflict, "conflict")
	case errors.Is(err, accounts.ErrLimited):
		refuse(w, http.StatusTooManyRequests, "limited")
	default:
		s.o.Logger.ErrorContext(r.Context(), what, "error", cause(err))
		refuse(w, http.StatusInternalServerError, "internal")
	}
}

// input is the body of every operation of the provider. Each takes some of the fields.
type input struct {
	Provider  string                       `json:"provider"`
	Redirect  bool                         `json:"redirect"`
	Operation accounts.CredentialOperation `json:"operation"`
	Issuer    *string                      `json:"issuer"`
	Subject   string                       `json:"subject"`
	Attempt   uuid.UUID                    `json:"attempt_id"`
	Password  string                       `json:"current_password"`
	Challenge string                       `json:"challenge"`
	Code      string                       `json:"totp_code"`
	Recovery  string                       `json:"recovery_code"`
}

func (in input) proof() accounts.CredentialProof {
	return accounts.CredentialProof{Password: in.Password, Challenge: in.Challenge, Factor: accounts.Proof{TOTPCode: in.Code, RecoveryCode: in.Recovery}}
}

func (s *Service) post(next func(http.ResponseWriter, *http.Request, input)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if origins := r.Header.Values("Origin"); len(origins) != 1 || origins[0] != s.o.Origin {
			refuse(w, http.StatusForbidden, "forbidden")
			return
		}
		if !s.allow(r.Context(), "oidc") {
			refuse(w, http.StatusTooManyRequests, "limited")
			return
		}
		var in input
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxInputBytes))
		d.DisallowUnknownFields()
		if r.URL.RawQuery != "" || len(r.CookiesNamed(s.SessionCookieName())) > 1 || d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF { //nolint:errorlint // The decoder returns io.EOF itself.
			refuse(w, http.StatusBadRequest, "invalid")
			return
		}
		next(w, r, in)
	}
}

func value(r *http.Request, name string) string {
	if c := r.CookiesNamed(name); len(c) == 1 {
		return c[0].Value
	}
	return ""
}

// current finds the account of the session and checks the CSRF value.
func (s *Service) current(r *http.Request) (accounts.Credential, [32]byte, error) {
	session, ok := digest(r, s.SessionCookieName())
	if !ok {
		return accounts.Credential{}, session, accounts.ErrUnauthorized
	}
	c, csrf, err := s.store.Active(r.Context(), session, s.o.Now())
	if err != nil {
		return accounts.Credential{}, session, err
	}
	if !s.CheckCSRF(r, User{csrf: csrf}) {
		return accounts.Credential{}, session, accounts.ErrForbidden
	}
	return c, session, nil
}

// start begins the way to the provider: a sign-in, a new link, or the proof for a deletion or
// another sensitive change. Everything but the sign-in belongs to the current session.
func (s *Service) start(kind string) func(http.ResponseWriter, *http.Request, input) {
	return func(w http.ResponseWriter, r *http.Request, in input) {
		ctx := r.Context()
		if in.Provider != providerID || !in.Redirect || in.Attempt != uuid.Nil || (kind == "credential") != (in.Operation != "") {
			refuse(w, http.StatusBadRequest, "invalid")
			return
		}
		id, err := uuid.NewV7()
		if err != nil {
			s.fail(w, r, "starting at the provider failed", err)
			return
		}
		state, nonce, browser, verifier := token.New(), token.New(), token.New(), oauth2.GenerateVerifier()
		now := s.o.Now().UTC()
		attempt := accounts.OIDCAttempt{
			State: hash(state), Nonce: hash(nonce), Browser: hash(browser), Config: s.binding(), Kind: kind,
			Provider: providerID, Issuer: s.o.Issuer, ClientID: s.o.ClientID, RedirectURI: s.o.Origin + CallbackPath,
			Method: "S256", Verifier: &verifier, CreatedAt: now, ExpiresAt: now.Add(attemptTTL),
		}
		back := accounts.OIDCReturn{ID: id, Path: returnPath, Phase: "pending"}
		back.SessionHash, _ = digest(r, s.SessionCookieName())
		var (
			account   accounts.Credential
			operation accounts.CredentialOperation
			proof     accounts.Authorization
		)
		options := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
		if kind != "login" {
			if account, _, err = s.current(r); err != nil {
				s.fail(w, r, "reading the session failed", err)
				return
			}
			attempt.AccountID = account.ID
			options = append(options, oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
		}
		switch kind {
		case "link":
			operation = accounts.LinkOIDC
			if proof, err = s.authorize(ctx, value(r, s.SessionCookieName()), r.Header.Get(CSRFHeader), in.proof()); err != nil {
				s.fail(w, r, "checking the proof failed", err)
				return
			}
		case "credential":
			if !s.offers(in.Operation) {
				refuse(w, http.StatusForbidden, "forbidden")
				return
			}
			operation, back.Operation = in.Operation, in.Operation
		}
		provider, err := s.discover(ctx)
		if err != nil {
			s.log(r, "the provider does not answer", err)
			refuse(w, http.StatusBadGateway, "oidc_failed")
			return
		}
		back.Attempt = attempt
		if err := s.store.SaveReturn(ctx, back, account, s.clock, operation, proof); err != nil {
			s.fail(w, r, "storing the way to the provider failed", err)
			return
		}
		http.SetCookie(w, s.cookie(s.cookieName("oidc"), browser, attemptTTL))
		respond(w, http.StatusOK, map[string]any{"authorization_url": s.oauth(provider).AuthCodeURL(state, options...), "attempt_id": id})
	}
}

// offers reports whether a change that a proof can be for exists here. Cashflut has no API keys.
func (s *Service) offers(op accounts.CredentialOperation) bool {
	switch op {
	case accounts.LinkOIDC, accounts.UnlinkOIDC, accounts.ChangePassword, accounts.SetupTOTP, accounts.DisableTOTP, accounts.RegenerateCodes:
		return true
	case accounts.RegisterPasskey, accounts.RemovePasskey:
		return s.passkeys
	case accounts.CreateAPIKey:
	}
	return false
}

// callback is where the provider sends the browser back. It checks the answer and keeps the result
// for the page of the app, which redeems it. The address of that page is fixed.
func (s *Service) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	defer http.Redirect(w, r, s.o.Origin+returnPath, http.StatusSeeOther) //nolint:gosec // The configured web app.
	ctx, q := r.Context(), r.URL.Query()
	browser, ok := digest(r, s.cookieName("oidc"))
	if !ok || len(q["state"]) != 1 {
		s.log(r, "a return from the provider was refused", errors.New("it belongs to no attempt of this browser"))
		return
	}
	if !s.allow(ctx, "oidc") {
		s.log(r, "a return from the provider was refused", accounts.ErrLimited)
		return
	}
	back, err := s.store.ClaimReturn(ctx, providerID, hash(q.Get("state")), browser, s.o.Now())
	if err != nil {
		s.log(r, "a return from the provider was refused", err)
		return
	}
	a := back.Attempt
	back.Phase = "refused"
	switch {
	case q.Has("error"):
		s.log(r, "a sign-in was canceled", errors.New("the provider answered with an error"))
	case len(q["code"]) != 1 || q.Get("code") == "":
		s.log(r, "a return from the provider was refused", errors.New("it has no code"))
	case a.Config != s.binding() || a.Method != "S256" || a.Verifier == nil:
		s.log(r, "a return from the provider was refused", errors.New("the configuration changed"))
	case q.Has("iss") && (len(q["iss"]) != 1 || q.Get("iss") != s.o.Issuer):
		s.log(r, "a return from the provider was refused", errors.New("it names another issuer"))
	default:
		var since time.Time
		if a.Kind != "login" {
			since = a.CreatedAt
		}
		i, err := s.exchange(ctx, a, q.Get("code"), since)
		if err != nil {
			s.log(r, "a sign-in at the provider failed", err)
			back.Phase = "failed"
			break
		}
		back.Phase, back.Identity, back.Email = "ready", i.Identity, i.email
		if a.Kind == "login" && i.email != "" {
			http.SetCookie(w, s.cookie(s.cookieName("name"), nameOf(back.ID, i.name), attemptTTL))
		}
	}
	if err := s.store.FinishReturn(ctx, back, s.o.Now()); err != nil {
		s.log(r, "storing the answer of the provider failed", err)
	}
}

// redeem ends what the callback confirmed, once, in the browser and the session that started it.
func (s *Service) redeem(w http.ResponseWriter, r *http.Request, in input) {
	ctx := r.Context()
	w.Header().Set("Referrer-Policy", "no-referrer")
	if in.Attempt.Version() != 7 || in.Provider != "" || in.Redirect {
		refuse(w, http.StatusBadRequest, "invalid")
		return
	}
	stale := func() { refuse(w, http.StatusGone, "oidc_stale") }
	browser, ok := digest(r, s.cookieName("oidc"))
	if !ok {
		stale()
		return
	}
	back, err := s.store.FindReturn(ctx, in.Attempt, browser, s.o.Now())
	if errors.Is(err, accounts.ErrUnauthorized) {
		stale()
		return
	}
	if err != nil {
		s.fail(w, r, "finding the answer of the provider failed", err)
		return
	}
	session, _ := digest(r, s.SessionCookieName())
	if back.Path != returnPath || back.Attempt.Config != s.binding() || back.SessionHash != session {
		stale()
		return
	}
	var account accounts.Credential
	if back.Attempt.Kind != "login" {
		account, _, err = s.current(r)
		if errors.Is(err, accounts.ErrUnauthorized) || err == nil && account.ID != back.Attempt.AccountID {
			stale()
			return
		}
		if err != nil {
			s.fail(w, r, "reading the session failed", err)
			return
		}
	}
	if err := s.store.TakeReturn(ctx, back, s.o.Now()); err != nil {
		if errors.Is(err, accounts.ErrUnauthorized) {
			stale()
			return
		}
		s.fail(w, r, "redeeming the answer of the provider failed", err)
		return
	}
	http.SetCookie(w, s.cookie(s.cookieName("oidc"), "", 0))
	http.SetCookie(w, s.cookie(s.cookieName("name"), "", 0))
	switch {
	case back.Phase == "failed":
		refuse(w, http.StatusBadGateway, "oidc_failed")
	case back.Phase != "ready" || back.Identity.Issuer != s.o.Issuer:
		refuse(w, http.StatusForbidden, "oidc_refused")
	case back.Attempt.Kind == "login":
		s.finishSignIn(w, r, back)
	default:
		s.finishChange(w, r, back, account)
	}
}

// nameOf keeps the name of the provider in the browser until the result is redeemed, because the
// storage of accounts-go has no place for it. It becomes the display name of a new person, who may
// choose any other, so nobody gains by changing it.
func nameOf(attempt uuid.UUID, name string) string {
	return attempt.String() + "." + base64.RawURLEncoding.EncodeToString([]byte(name))
}

// nameFrom gives an empty name for the value of another attempt or an invalid one.
func nameFrom(value string, attempt uuid.UUID) string {
	id, encoded, _ := strings.Cut(value, ".")
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || id != attempt.String() {
		return ""
	}
	name, err := accounts.ValidateDisplayName(string(raw))
	if err != nil {
		return ""
	}
	return name
}

func (s *Service) finishSignIn(w http.ResponseWriter, r *http.Request, back accounts.OIDCReturn) {
	result, err := s.signIn(r.Context(), identity{Identity: back.Identity, email: back.Email, name: nameFrom(value(r, s.cookieName("name")), back.ID)}, back.Attempt.ExpiresAt)
	if err != nil {
		if errors.Is(err, errNotAdmitted) || errors.Is(err, accounts.ErrConflict) {
			s.log(r, "a sign-in was refused", err)
		}
		s.fail(w, r, "a sign-in failed", err)
		return
	}
	if result.challenge != "" {
		respond(w, http.StatusAccepted, map[string]any{"kind": "login", "challenge": result.challenge, "expires_at": result.challengeUntil})
		return
	}
	http.SetCookie(w, s.cookie(s.SessionCookieName(), result.session, s.o.SessionTTL))
	csrf := s.cookie(s.csrfCookieName(), result.csrf, s.o.SessionTTL) //nolint:gosec // cookie sets the attributes.
	// The app sends the value back in a header.
	csrf.HttpOnly = false
	http.SetCookie(w, csrf)
	respond(w, http.StatusOK, map[string]any{"id": result.account.ID, "email": result.account.Email})
}

func (s *Service) finishChange(w http.ResponseWriter, r *http.Request, back accounts.OIDCReturn, account accounts.Credential) {
	ctx, a := r.Context(), back.Attempt
	if a.Kind == "link" {
		if back.Email == "" {
			s.fail(w, r, "linking an identity failed", errNotAdmitted)
			return
		}
		if err := s.store.LinkIdentity(ctx, account, a, back.Identity, back.Email, s.clock); err != nil {
			if errors.Is(err, accounts.ErrUnauthorized) {
				// The identity has an account, or the proof is too old. Both need another start.
				err = accounts.ErrConflict
			}
			s.fail(w, r, "linking an identity failed", err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	challenge := token.New()
	out := map[string]any{"kind": a.Kind, "challenge": challenge, "expires_at": a.ExpiresAt}
	verify := s.store.VerifyDeletionIdentity
	if a.Kind == "credential" {
		out["operation"] = back.Operation
		verify = s.store.VerifyCredentialIdentity
	}
	if err := verify(ctx, account, s.clock, a, back.Identity, hash(challenge)); err != nil {
		s.fail(w, r, "confirming a change failed", err)
		return
	}
	respond(w, http.StatusAccepted, out)
}

func (s *Service) unlink(w http.ResponseWriter, r *http.Request, in input) {
	if in.Provider != providerID || strings.TrimSpace(in.Subject) == "" || in.Issuer != nil && *in.Issuer != s.o.Issuer {
		refuse(w, http.StatusBadRequest, "invalid")
		return
	}
	account, session, err := s.current(r)
	if err != nil {
		s.fail(w, r, "reading the session failed", err)
		return
	}
	proof, err := s.authorize(r.Context(), value(r, s.SessionCookieName()), r.Header.Get(CSRFHeader), in.proof())
	if err == nil {
		i := accounts.Identity{Issuer: s.o.Issuer, Subject: in.Subject}
		err = s.store.UnlinkIdentity(r.Context(), account, session, s.clock, i, accounts.FirstFactors{Password: true, Passkey: s.passkeys}, proof)
	}
	if err != nil {
		s.fail(w, r, "removing an identity failed", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

type providerLabel struct {
	Kind        string `json:"kind,omitempty"`
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

func (s *Service) offeredMethods(w http.ResponseWriter, _ *http.Request) {
	respond(w, http.StatusOK, struct {
		accounts.OfferedMethods
		Providers []providerLabel `json:"providers"`
	}{s.accounts.SignInMethods(), []providerLabel{{s.o.ProviderKind, providerID, s.providerName()}}})
}

// accountMethods lists the credentials and one page of the linked identities.
func (s *Service) accountMethods(w http.ResponseWriter, r *http.Request) {
	session, ok := digest(r, s.SessionCookieName())
	if !ok {
		refuse(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	account, _, err := s.store.Active(r.Context(), session, s.o.Now())
	if err != nil {
		s.fail(w, r, "reading the session failed", err)
		return
	}
	limit, after, err := page(r)
	if err != nil {
		refuse(w, http.StatusBadRequest, "invalid")
		return
	}
	m, err := s.store.SignInSnapshot(r.Context(), account.ID, session, s.clock, accounts.FirstFactors{Password: true, Passkey: s.passkeys}, limit, after)
	if err != nil {
		s.fail(w, r, "listing the credentials failed", err)
		return
	}
	type linked struct {
		Provider  *providerLabel `json:"provider"`
		Subject   string         `json:"subject"`
		Email     *string        `json:"email"`
		LinkedAt  time.Time      `json:"linked_at"`
		Removable bool           `json:"removable"`
	}
	items := make([]linked, 0, len(m.Links))
	for _, l := range m.Links {
		item := linked{Subject: l.Subject, Email: l.Email, LinkedAt: l.LinkedAt.UTC()}
		if l.Issuer == s.o.Issuer {
			item.Provider = &providerLabel{s.o.ProviderKind, providerID, s.providerName()}
			item.Removable = m.Remains(true)
		}
		items = append(items, item)
	}
	respond(w, http.StatusOK, map[string]any{
		"password_set": m.PasswordSet, "totp_enabled": m.TOTPEnabled, "recovery_codes_remaining": m.RecoveryCodesRemaining,
		"identities": map[string]any{"items": items, "next_cursor": hex.EncodeToString(m.Next)},
	})
}

const maxPage = 64

func page(r *http.Request) (int32, []byte, error) {
	q, limit := r.URL.Query(), int64(maxPage)
	if q.Has("limit") {
		n, err := strconv.ParseInt(q.Get("limit"), 10, 32)
		if err != nil || n < 1 || n > maxPage {
			return 0, nil, fmt.Errorf("limit: %w", accounts.ErrInvalid)
		}
		limit = n
	}
	cursor := q.Get("cursor")
	after, err := hex.DecodeString(cursor)
	if err != nil || cursor != strings.ToLower(cursor) || len(after) != 0 && len(after) != 32 {
		return 0, nil, fmt.Errorf("cursor: %w", accounts.ErrInvalid)
	}
	return int32(limit), after, nil
}

// picture lets a few uploads of signed-in people run at once: each is decoded in memory.
func (s *Service) picture(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, _, err := s.current(r); err != nil {
			s.fail(w, r, "reading the session failed", err)
			return
		}
		select {
		case s.pictures <- struct{}{}:
			defer func() { <-s.pictures }()
		default:
			refuse(w, http.StatusTooManyRequests, "limited")
			return
		}
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(pictureDeadline))
		_ = rc.SetWriteDeadline(time.Now().Add(pictureDeadline))
		next.ServeHTTP(w, r)
	}
}
