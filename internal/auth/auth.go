// SPDX-License-Identifier: Elastic-2.0

// Package auth signs people in. accounts-go keeps the accounts, the sessions and the credentials.
// This package decides who is admitted, talks to the OpenID provider and gives every account its
// person in the financial tables. No error or log line of it holds an address, a claim, a code or a
// token.
package auth

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/db/accountsql"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/household"
	"github.com/ostendorf-cloud/cashflut/internal/seal"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
	"github.com/ostendorf-cloud/cashflut/internal/token"
)

const (
	// Mount is where the account operations of accounts-go are. The finances keep /v1/accounts.
	Mount = "/v1/auth"
	// CallbackPath is the path of the redirect address at the provider.
	CallbackPath = Mount + "/callback"
	// CSRFHeader carries the value of the CSRF cookie in every writing request.
	CSRFHeader = "X-CSRF-Token"

	// httpTimeout bounds every call to the provider.
	httpTimeout = 10 * time.Second
	// factorKeyInfo separates the key of the second factors from the other uses of the key of the
	// installation. Another text makes every second factor unreadable.
	factorKeyInfo    = "cashflut second factor v1"
	factorKeyVersion = "1"
)

// ErrUnauthenticated says that there is no valid session.
var ErrUnauthenticated = errors.New("not signed in")

// Options are the inputs of a Service.
type Options struct {
	// Pool reaches the finances, AccountPool only the tables of accounts-go.
	Pool, AccountPool          *pgxpool.Pool
	Issuer                     string
	ProviderName, ProviderKind string
	ClientID                   string
	ClientSecret               secret.String
	// AllowedEmails are the verified addresses that may use the service.
	AllowedEmails []string
	// Origin is the address of the web app. It sends every writing request and has the passkeys.
	Origin string
	// PublicURL is the address of the API, where the provider leads back to. Empty means Origin.
	PublicURL string
	// EncryptionKey is the key of the installation. The key of the second factors comes from it.
	EncryptionKey []byte
	SessionTTL    time.Duration
	Mail          *accounts.MailConfig
	// Erase ends the bank access of a person and deletes their data. It runs again until it succeeds.
	Erase func(ctx context.Context, userID uuid.UUID) error
	// TrustedProxyHeader names the header with the address of the client, set by a proxy.
	TrustedProxyHeader string
	Logger             *slog.Logger
	Now                func() time.Time
	Client             *http.Client
}

type clock func() time.Time

func (c clock) Now() time.Time { return c() }

// Service holds the sign-in, the sessions and the accounts.
type Service struct {
	o        Options
	clock    clock
	allowed  []string
	secure   bool
	store    *store
	accounts *accounts.Service
	// proofs is a copy of accounts whose store only records what a proof authorizes.
	proofs   *accounts.Service
	passkeys bool
	handler  http.Handler

	perClient, perAddress *Limiter
	pictures              chan struct{}
	// due wakes the job after a person asked for the deletion of their account.
	due chan struct{}

	mu       sync.Mutex
	provider *oidc.Provider
}

// New builds a Service. It does not call the provider: the first sign-in does.
func New(o Options) (*Service, error) {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Client == nil {
		o.Client = &http.Client{
			Timeout: httpTimeout,
			// A redirect of the token endpoint would carry the client secret to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	if o.PublicURL == "" {
		o.PublicURL = o.Origin
	}
	if o.Erase == nil {
		return nil, errors.New("the accounts need a way to erase a person")
	}
	origin, err := url.Parse(o.Origin)
	if err != nil {
		return nil, fmt.Errorf("read the origin: %w", err)
	}
	s := &Service{
		o: o, clock: o.Now, secure: origin.Scheme == "https",
		perClient: NewLimiter(30, time.Minute, o.Now), perAddress: NewLimiter(20, 10*time.Minute, o.Now),
		pictures: make(chan struct{}, picturesAtOnce), due: make(chan struct{}, 1),
	}
	for _, e := range o.AllowedEmails {
		s.allowed = append(s.allowed, db.EmailKey(e))
	}
	if err := s.configure(origin); err != nil {
		return nil, fmt.Errorf("configure the accounts: %w", err)
	}
	return s, nil
}

func (s *Service) configure(origin *url.URL) error {
	raw, err := db.AccountStorage.NewPostgres(s.o.AccountPool)
	if err != nil {
		return fmt.Errorf("open the storage: %w", err)
	}
	tables, ok := raw.(backend)
	if !ok {
		return errors.New("the storage of accounts-go is incomplete")
	}
	s.store = &store{backend: tables, service: s}
	key, err := hkdf.Key(sha256.New, s.o.EncryptionKey, nil, factorKeyInfo, 32)
	if err != nil {
		return fmt.Errorf("derive the key of the second factors: %w", err)
	}
	build := func(storage accounts.Store) (*accounts.Service, error) {
		return accounts.NewWithTOTP(accounts.Config{
			Store: storage, Clock: s.clock, Lifetime: s.o.SessionTTL, Allow: s.allow,
			Admit: func(_ context.Context, a accounts.Account) bool { return s.Allowed(a.Email) },
		}, accounts.TOTPConfig{Issuer: "Cashflut", CurrentVersion: factorKeyVersion, Key: func(version string) []byte {
			if version != factorKeyVersion {
				return nil
			}
			return key
		}})
	}
	if s.proofs, err = build(proofStore{s.store}); err != nil {
		return fmt.Errorf("set up the proofs: %w", err)
	}
	service, err := build(s.store)
	if err != nil {
		return fmt.Errorf("set up the second factor: %w", err)
	}
	// People join with a verified address of the provider only.
	if service, err = service.WithSignInPolicy(accounts.SignInPolicy{DisableSignup: true}); err != nil {
		return fmt.Errorf("close the sign-up: %w", err)
	}
	if s.secure {
		// A browser has no passkeys for an IP address or a public suffix. Everything else works there.
		with, err := service.WithPasskeys(accounts.PasskeyConfig{
			RPID: origin.Hostname(), DisplayName: "Cashflut", CookieName: s.cookieName("passkey"), Origins: []string{s.o.Origin},
		})
		if err == nil {
			service, s.passkeys = with, true
		}
	}
	// A person reads their own picture. Nobody else in the household does.
	if service, err = service.WithProfiles(func(_ context.Context, a accounts.Account, target uuid.UUID) bool { return a.ID == target }); err != nil {
		return fmt.Errorf("set up the profiles: %w", err)
	}
	if s.o.Mail != nil {
		if !s.secure {
			return errors.New("mail needs an HTTPS origin")
		}
		if service, err = service.WithMail(*s.o.Mail); err != nil {
			return fmt.Errorf("configure mail: %w", err)
		}
	}
	if service, err = service.WithDeletion(accounts.DeletionConfig{Check: s.checkDeletion, Cleanup: func(ctx context.Context, id uuid.UUID, _ time.Time) (bool, error) {
		if err := s.o.Erase(ctx, id); err != nil {
			s.o.Logger.WarnContext(ctx, "account cleanup pending", "reason", cleanupReason(err))
			return false, err
		}
		return true, nil
	}}); err != nil {
		return fmt.Errorf("set up the deletion: %w", err)
	}
	s.accounts = service
	routes, err := service.Handler(s.o.Origin, s.SessionCookieName(), s.csrfCookieName())
	if err != nil {
		return fmt.Errorf("build the routes: %w", err)
	}
	s.handler = s.routes(routes)
	return nil
}

// MailEnabled reports whether the installation requires confirmation by mail.
func (s *Service) MailEnabled() bool { return s.o.Mail != nil }

func (s *Service) checkDeletion(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	if s.MailEnabled() {
		n, err := accountsql.New(tx).VerifiedForDeletion(ctx, id)
		if err != nil {
			return fmt.Errorf("read verification: %w", err)
		}
		if n != 1 {
			return accounts.DeletionRefusal("verify_address")
		}
	}
	expected, _ := ctx.Value(warningKey{}).(string)
	link, _ := ctx.Value(linkKey{}).(deletionLink)
	err := household.ConfirmDocuments(ctx, s.o.Pool, id, expected, link.binding, link.confirm)
	if errors.Is(err, fault.DocumentsChanged) {
		return accounts.DeletionRefusal("documents_changed")
	}
	if errors.Is(err, household.ErrDependentRecords) {
		return accounts.DeletionRefusal("dependent_records")
	}
	return err
}

// Allowed reports whether an address is on the list.
func (s *Service) Allowed(email string) bool {
	return email != "" && slices.Contains(s.allowed, db.EmailKey(email))
}

type requestKey struct{}

// allow limits the attempts of a client and, over all clients, those for one address.
func (s *Service) allow(ctx context.Context, key string) bool {
	r, ok := ctx.Value(requestKey{}).(*http.Request)
	if !ok {
		return false
	}
	if ok, _ := s.perClient.Allow(ClientKey(r, s.o.TrustedProxyHeader)); !ok {
		return false
	}
	if !strings.Contains(key, "@") {
		return true
	}
	ok, _ = s.perAddress.Allow(key)
	return ok
}

func (s *Service) cookieName(name string) string {
	if s.secure {
		return "__Host-cashflut_" + name
	}
	return "cashflut_" + name
}

// SessionCookieName is the name of the session cookie. It differs from the one before accounts-go,
// whose values are worth nothing now.
func (s *Service) SessionCookieName() string { return s.cookieName("account") }

func (s *Service) csrfCookieName() string { return s.cookieName("csrf") }

// PresentedCSRF is the CSRF value that the browser keeps for the API, empty without a usable one.
func (s *Service) PresentedCSRF(r *http.Request) string {
	if _, ok := digest(r, s.csrfCookieName()); !ok {
		return ""
	}
	return value(r, s.csrfCookieName())
}

// IssuedCSRF is the CSRF value that an answer stores in the browser. It is empty when the answer
// removes the value, and ok is false when the answer leaves it alone.
func (s *Service) IssuedCSRF(answer http.Header) (issued string, ok bool) {
	for _, c := range (&http.Response{Header: answer}).Cookies() {
		if c.Name == s.csrfCookieName() {
			issued, ok = c.Value, true
			if c.MaxAge < 0 {
				issued = ""
			}
		}
	}
	return issued, ok
}

// cookie builds a cookie with the attributes every cookie of the service has. A maxAge of zero or
// less removes the cookie.
func (s *Service) cookie(name, value string, maxAge time.Duration) *http.Cookie {
	c := &http.Cookie{ //nolint:gosec // Secure is off only for plain HTTP on a loopback address, which the configuration checks.
		Name: name, Value: value, Path: "/", HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	}
	if maxAge <= 0 {
		c.MaxAge = -1
	} else {
		c.MaxAge = int(maxAge / time.Second)
	}
	return c
}

// ExpireOldCookies removes the cookies of the sign-in before accounts-go. Nothing reads them.
func (s *Service) ExpireOldCookies(w http.ResponseWriter, r *http.Request) {
	for _, c := range r.Cookies() {
		name := strings.TrimPrefix(c.Name, "__Host-")
		if name == "cashflut_session" || strings.HasPrefix(name, "cashflut_login_") {
			old := s.cookie(c.Name, "", 0) //nolint:gosec // cookie sets the attributes.
			// A browser ignores a change of such a cookie without this attribute.
			old.Secure = old.Secure || name != c.Name
			http.SetCookie(w, old)
		}
	}
}

// User is a signed-in person.
type User struct {
	ID    uuid.UUID
	Email string
	// csrf is the hash of the value that a writing request has to present.
	csrf [32]byte
}

// digest hashes the only cookie of this name. A missing, repeated or malformed one gives false.
func digest(r *http.Request, name string) ([32]byte, bool) {
	values := r.CookiesNamed(name)
	if len(values) != 1 || len(values[0].Value) != 43 {
		return [32]byte{}, false
	}
	return hash(values[0].Value), true
}

func hash(value string) [32]byte { return [32]byte(token.Hash(value)) }

// Authenticate finds the person of the session cookie. The list of allowed addresses is checked
// every time, so a person taken off it is out at once.
func (s *Service) Authenticate(ctx context.Context, r *http.Request) (User, error) {
	session, ok := digest(r, s.SessionCookieName())
	if !ok {
		return User{}, ErrUnauthenticated
	}
	c, csrf, err := s.store.Active(ctx, session, s.o.Now())
	if errors.Is(err, accounts.ErrUnauthorized) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("find the session: %w", err)
	}
	return User{ID: c.ID, Email: c.Email, csrf: csrf}, nil
}

// CheckCSRF reports whether a request presents the CSRF value of the session of this person, in the
// header and in the cookie.
func (s *Service) CheckCSRF(r *http.Request, u User) bool {
	sent := r.Header.Values(CSRFHeader)
	kept, ok := digest(r, s.csrfCookieName())
	if !ok || len(sent) != 1 {
		return false
	}
	got := hash(sent[0])
	return subtle.ConstantTimeCompare(got[:], u.csrf[:]) == 1 && subtle.ConstantTimeCompare(kept[:], u.csrf[:]) == 1
}

// Profile is what a person can export of their profile.
type Profile struct {
	DisplayName *string
	// Picture is a JPEG, nil without one.
	Picture []byte
}

// ExportProfile reads the profile of a person who the caller has authenticated.
func (s *Service) ExportProfile(ctx context.Context, userID uuid.UUID) (Profile, error) {
	p, err := s.accounts.ExportProfile(ctx, userID)
	if err != nil {
		return Profile{}, fmt.Errorf("read the profile: %w", err)
	}
	return Profile{DisplayName: p.DisplayName, Picture: p.JPEG}, nil
}

// Handler serves the callback of the provider and the account operations below Mount.
func (s *Service) Handler() http.Handler {
	return http.StripPrefix(Mount, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestKey{}, r)))
	}))
}

// provision writes the person of an account and their space. It gives the same result when it runs
// twice or in two requests at once, and it repairs one that stopped half way. The account is
// locked, so a deletion that starts meanwhile finds everything to delete.
func (s *Service) provision(ctx context.Context, c *accounts.Credential, email, name string) error {
	tx, err := s.o.AccountPool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin the change of the account: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	created, err := lockAccount(ctx, tx, c, email, s.o.Now())
	if err != nil {
		return err
	}
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		return q.ProvisionUser(ctx, sqlcgen.ProvisionUserParams{ID: c.ID, Subject: c.ID.String(), Email: c.Email, Name: name, CreatedAt: created})
	})
	if err != nil {
		return fmt.Errorf("write the person: %w", err)
	}
	if err := s.personalSpace(ctx, c.ID, spaceName(name, c.Email)); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit the change of the account: %w", err)
	}
	return nil
}

// personalSpace gives a person their space, if they have none yet.
func (s *Service) personalSpace(ctx context.Context, userID uuid.UUID, name string) error {
	err := db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		_, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
		if !db.IsNoRows(err) {
			return err
		}
		return q.CreateSpace(ctx, sqlcgen.CreateSpaceParams{
			SpaceID: uuid.Must(uuid.NewV7()), MemberID: uuid.Must(uuid.NewV7()), Kind: "personal", Name: name,
		})
	})
	// A second sign-in of the same person at the same time created it.
	if err != nil && !db.IsUniqueViolation(err) {
		return fmt.Errorf("create the personal space: %w", err)
	}
	return nil
}

func spaceName(name, email string) string {
	if name != "" {
		return name
	}
	local, _, _ := strings.Cut(email, "@")
	return local
}

func cleanupReason(err error) string {
	switch {
	case errors.Is(err, household.ErrDependentRecords):
		return "shared accounts or dependent tax records"
	case errors.Is(err, connection.ErrConsentUnreadable):
		return "stored consent unreadable"
	case errors.Is(err, seal.ErrKeyID), errors.Is(err, seal.ErrDecrypt):
		return "bank credentials unreadable"
	case errors.Is(err, fault.ApplicationMissing):
		return "bank application missing"
	case errors.Is(err, bank.ErrRejected), errors.Is(err, fault.ApplicationRejected):
		return "bank application rejected"
	case errors.Is(err, connection.ErrRevocation), errors.Is(err, fault.BankUnavailable):
		return "bank revocation unconfirmed"
	default:
		return "database erasure failed"
	}
}
