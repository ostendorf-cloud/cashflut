// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"github.com/ostendorf-cloud/accounts-go"
	"golang.org/x/oauth2"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/token"
)

const (
	// providerID names the only provider in the account operations.
	providerID = "oidc"
	// returnPath is the page of the web app that finishes what the provider confirmed.
	returnPath = "/account/return"
	// attemptTTL is how long the way to the provider and back may take. accounts-go allows no more.
	attemptTTL = 5 * time.Minute
)

// errNotAdmitted says that the address is not verified or not on the list.
var errNotAdmitted = errors.New("this address may not sign in")

func (s *Service) discover(ctx context.Context) (*oidc.Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.provider != nil {
		return s.provider, nil
	}
	// The provider outlives the request, and it keeps the context for its keys.
	p, err := oidc.NewProvider(oidc.ClientContext(context.WithoutCancel(ctx), s.o.Client), s.o.Issuer)
	if err != nil {
		return nil, fmt.Errorf("read the configuration of the OpenID provider: %w", err)
	}
	s.provider = p
	return p, nil
}

// redirectURI is the address that the provider leads back to.
func (s *Service) redirectURI() string { return s.o.PublicURL + CallbackPath }

func (s *Service) oauth(p *oidc.Provider) *oauth2.Config {
	return &oauth2.Config{
		ClientID: s.o.ClientID, ClientSecret: s.o.ClientSecret.Reveal(), Endpoint: p.Endpoint(),
		RedirectURL: s.redirectURI(), Scopes: []string{oidc.ScopeOpenID, "profile", "email"},
	}
}

// providerName is what a person reads on the button: the host of the provider.
func (s *Service) providerName() string {
	if s.o.ProviderName != "" {
		return s.o.ProviderName
	}
	if u, err := url.Parse(s.o.Issuer); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "OpenID Connect"
}

// binding ties an attempt to the configuration it started with.
func (s *Service) binding() [32]byte {
	return sha256.Sum256([]byte(strings.Join([]string{s.o.Issuer, s.o.ClientID, s.redirectURI(), returnPath}, "\x00")))
}

type identity struct {
	accounts.Identity
	// email is empty unless the provider verified the address and it is on the list.
	email string
	name  string
}

// exchange redeems a code and checks the ID token. With since, the person must have proved to the
// provider who they are after it.
func (s *Service) exchange(ctx context.Context, a accounts.OIDCAttempt, code string, since time.Time) (identity, error) {
	p, err := s.discover(ctx)
	if err != nil {
		return identity{}, err
	}
	ctx = oidc.ClientContext(ctx, s.o.Client)
	tokens, err := s.oauth(p).Exchange(ctx, code, oauth2.VerifierOption(*a.Verifier))
	if err != nil {
		// The error of the exchange can hold the answer of the provider.
		return identity{}, errors.New("the provider refused the code")
	}
	raw, _ := tokens.Extra("id_token").(string)
	id, err := p.Verifier(&oidc.Config{ClientID: s.o.ClientID, Now: s.o.Now}).Verify(ctx, raw)
	if err != nil {
		return identity{}, errors.New("the ID token is not valid")
	}
	nonce := hash(id.Nonce)
	if id.Nonce == "" || subtle.ConstantTimeCompare(nonce[:], a.Nonce[:]) != 1 {
		return identity{}, errors.New("the nonce does not match")
	}
	// The subject is half of the key of an identity. Without it, two people would share one.
	if strings.TrimSpace(id.Subject) == "" {
		return identity{}, errors.New("the ID token has no subject")
	}
	var claims struct {
		Email         string  `json:"email"`
		EmailVerified any     `json:"email_verified"`
		Name          string  `json:"name"`
		Party         *string `json:"azp"`
		AuthTime      int64   `json:"auth_time"`
	}
	if err := id.Claims(&claims); err != nil {
		return identity{}, errors.New("the claims cannot be read")
	}
	if claims.Party != nil && *claims.Party != s.o.ClientID || len(id.Audience) > 1 && claims.Party == nil {
		return identity{}, errors.New("the ID token is for another client")
	}
	if !since.IsZero() && (claims.AuthTime < since.Unix() || claims.AuthTime > s.o.Now().Unix()) {
		return identity{}, errors.New("the provider did not ask the person again")
	}
	out := identity{Identity: accounts.Identity{Issuer: id.Issuer, Subject: id.Subject}}
	email := strings.TrimSpace(claims.Email)
	// Some providers send the flag as text.
	verified := claims.EmailVerified == true || claims.EmailVerified == "true"
	if verified && db.ValidEmail(email) && s.Allowed(email) {
		out.email = email
	}
	if name, err := accounts.ValidateDisplayName(claims.Name); err == nil {
		out.name = name
	}
	return out, nil
}

// signedIn is the end of a sign-in: a session, or the challenge of a second factor.
type signedIn struct {
	account        accounts.Account
	session, csrf  string
	challenge      string
	challengeUntil time.Time
}

// signIn opens a session for the owner of an identity. The first visit of an admitted address
// creates the account. An identity that a person removed from an account is unknown like any other.
func (s *Service) signIn(ctx context.Context, i identity, until time.Time) (signedIn, error) {
	if i.email == "" {
		return signedIn{}, errNotAdmitted
	}
	c, err := s.store.Owner(ctx, i.Identity)
	if errors.Is(err, accounts.ErrUnauthorized) {
		result, err := s.join(ctx, i)
		if !errors.Is(err, accounts.ErrUnauthorized) {
			return result, err
		}
		// Another request created the account, or another account has the address.
		c, err = s.store.Owner(ctx, i.Identity)
		if errors.Is(err, accounts.ErrUnauthorized) {
			return signedIn{}, accounts.ErrConflict
		}
		if err != nil {
			return signedIn{}, fmt.Errorf("find the account again: %w", err)
		}
	} else if err != nil {
		return signedIn{}, fmt.Errorf("find the account: %w", err)
	}
	if err := s.provision(ctx, &c, i.email, i.name); err != nil {
		return signedIn{}, err
	}
	out, grant, err := s.newSession(c.Account)
	if err != nil {
		return signedIn{}, err
	}
	challenge := token.New()
	digest := hash(challenge)
	pending, err := s.store.LoginReturnIdentity(ctx, c, i.Identity, s.clock, &digest, grant, until)
	if err != nil {
		return signedIn{}, fmt.Errorf("open the session: %w", err)
	}
	if pending {
		return signedIn{account: c.Account, challenge: challenge, challengeUntil: until}, nil
	}
	return out, nil
}

// join creates the account of a new person. It returns ErrUnauthorized when the identity or the
// address has an account.
func (s *Service) join(ctx context.Context, i identity) (signedIn, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return signedIn{}, fmt.Errorf("make an id: %w", err)
	}
	c := accounts.Credential{Account: accounts.Account{ID: id, Email: i.email}, EmailKey: db.EmailKey(i.email)}
	out, grant, err := s.newSession(c.Account)
	if err != nil {
		return signedIn{}, err
	}
	var name *string
	if i.name != "" {
		name = &i.name
	}
	if err := s.store.CreateIdentityWithProfile(ctx, c, i.Identity, i.email, grant, name); err != nil {
		return signedIn{}, err
	}
	if err := s.provision(ctx, &c, i.email, i.name); err != nil {
		// Nobody holds the session yet. The next sign-in writes the person.
		return signedIn{}, errors.Join(err, s.store.Revoke(context.WithoutCancel(ctx), grant.TokenHash, s.o.Now()))
	}
	return out, nil
}

func (s *Service) newSession(a accounts.Account) (signedIn, accounts.Session, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return signedIn{}, accounts.Session{}, fmt.Errorf("make an id: %w", err)
	}
	out := signedIn{account: a, session: token.New(), csrf: token.New()}
	now := s.o.Now().UTC()
	return out, accounts.Session{ID: id, CreatedAt: now, ExpiresAt: now.Add(s.o.SessionTTL), TokenHash: hash(out.session), CSRFHash: hash(out.csrf)}, nil
}
