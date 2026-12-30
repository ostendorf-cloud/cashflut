// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/accountsql"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// backend is the part of the storage of accounts-go that Cashflut uses. API keys and invitations are not in it.
type backend interface {
	accounts.TOTPStore
	accounts.PasskeyStore
	accounts.OIDCReturnStore
	accounts.DeletionStore
	accounts.MailStore
	accounts.ProfileStore
	accounts.ProfileIdentityStore
}

// store adds the rules of Cashflut to the storage. Every operation of accounts-go passes through it.
type store struct {
	backend
	service *Service
}

// Active also asks whether the person is still admitted. A session of somebody else ends.
func (s *store) Active(ctx context.Context, session [32]byte, now time.Time) (accounts.Credential, [32]byte, error) {
	c, csrf, err := s.backend.Active(ctx, session, now)
	if err != nil {
		return c, csrf, err
	}
	if s.service.Allowed(c.Email) {
		return c, csrf, nil
	}
	if err := s.Revoke(ctx, session, now); err != nil {
		return accounts.Credential{}, [32]byte{}, fmt.Errorf("end the session: %w", err)
	}
	return accounts.Credential{}, [32]byte{}, accounts.ErrUnauthorized
}

// factors adds the provider, which accounts-go does not know, to the ways a person can sign in.
// Without it the last other credential could not be removed.
func (s *store) factors(f accounts.FirstFactors) accounts.FirstFactors {
	f.Issuers = func(time.Time) []string { return []string{s.service.o.Issuer} }
	return f
}

func (s *store) SignInSnapshot(ctx context.Context, id uuid.UUID, session [32]byte, c accounts.Clock, f accounts.FirstFactors, limit int32, after []byte) (accounts.MethodSnapshot, error) {
	return s.backend.SignInSnapshot(ctx, id, session, c, s.factors(f), limit, after)
}

func (s *store) RemovePasskey(ctx context.Context, c accounts.Credential, session [32]byte, now accounts.Clock, id []byte, f accounts.FirstFactors, a accounts.Authorization) error {
	return s.backend.RemovePasskey(ctx, c, session, now, id, s.factors(f), a)
}

func (s *store) UnlinkIdentity(ctx context.Context, c accounts.Credential, session [32]byte, now accounts.Clock, i accounts.Identity, f accounts.FirstFactors, a accounts.Authorization) error {
	return s.backend.UnlinkIdentity(ctx, c, session, now, i, s.factors(f), a)
}

// SaveDisplayName also changes the name that the household sees.
func (s *store) SaveDisplayName(ctx context.Context, c accounts.Credential, session [32]byte, now accounts.Clock, name *string) (accounts.Profile, error) {
	p, err := s.backend.SaveDisplayName(ctx, c, session, now, name)
	if err != nil {
		return p, err
	}
	var shown string
	if p.DisplayName != nil {
		shown = *p.DisplayName
	}
	if err := sqlcgen.New(s.service.o.Pool).SetUserName(ctx, sqlcgen.SetUserNameParams{ID: c.ID, Name: shown}); err != nil {
		return accounts.Profile{}, fmt.Errorf("change the name in the household: %w", err)
	}
	return p, nil
}

type (
	warningKey   struct{}
	linkKey      struct{}
	deletionLink struct {
		binding []byte
		confirm bool
	}
)

func (s *store) RequestDeletion(ctx context.Context, c accounts.Credential, h [32]byte, clock accounts.Clock, v accounts.DeletionIntent) (bool, error) {
	if v.Link != nil {
		binding := sha256.Sum256(v.Link.Digest[:])
		ctx = context.WithValue(ctx, linkKey{}, deletionLink{binding: binding[:]})
	}
	pending, err := s.backend.RequestDeletion(ctx, c, h, clock, v)
	if err == nil && !pending {
		s.wake(ctx, c.ID)
	}
	return pending, err
}

func (s *store) ConfirmDeletion(ctx context.Context, c accounts.Credential, h [32]byte, clock accounts.Clock, check accounts.DeletionCheck) error {
	binding := sha256.Sum256(h[:])
	ctx = context.WithValue(ctx, linkKey{}, deletionLink{binding: binding[:], confirm: true})
	if err := s.backend.ConfirmDeletion(ctx, c, h, clock, check); err != nil {
		return err
	}
	s.wake(ctx, c.ID)
	return nil
}

func (s *store) wake(ctx context.Context, id uuid.UUID) {
	if err := sqlcgen.New(s.service.o.Pool).SuspendUser(ctx, id); err != nil {
		s.service.o.Logger.WarnContext(ctx, "stopping jobs deferred to cleanup")
	}
	select {
	case s.service.due <- struct{}{}:
	default:
	}
}

type proofKey struct{}

// proofStore records what a password, a challenge and a second factor authorize, instead of changing
// anything. accounts-go checks them and offers no other way to the result. The storage still
// spends the proof together with the change.
type proofStore struct{ *store }

func (proofStore) DisableEnrollment(ctx context.Context, _ accounts.Credential, _ [32]byte, _ accounts.Clock, a accounts.Authorization) error {
	target, ok := ctx.Value(proofKey{}).(*accounts.Authorization)
	if !ok {
		return accounts.ErrInvalid
	}
	*target = a
	return nil
}

// authorize checks the session, the CSRF value and the proof of a change of the linked identities.
func (s *Service) authorize(ctx context.Context, session, csrf string, p accounts.CredentialProof) (accounts.Authorization, error) {
	var a accounts.Authorization
	err := s.proofs.DisableTOTP(context.WithValue(ctx, proofKey{}, &a), session, csrf, p)
	return a, err
}

// lockAccount locks the account and moves it to the address of the provider. It returns when the
// account began.
func lockAccount(ctx context.Context, tx pgx.Tx, c *accounts.Credential, email string, now time.Time) (time.Time, error) {
	q := accountsql.New(tx)
	row, err := q.LockAccount(ctx, c.ID)
	if db.IsNoRows(err) {
		return time.Time{}, accounts.ErrUnauthorized
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("lock the account: %w", err)
	}
	c.Email, c.EmailKey = row.Email, db.EmailKey(row.Email)
	if email == row.Email {
		return row.CreatedAt, nil
	}
	_, err = q.ChangeAddress(ctx, accountsql.ChangeAddressParams{ID: c.ID, Email: email, EmailKey: db.EmailKey(email), Now: now})
	if db.IsUniqueViolation(err) {
		return time.Time{}, accounts.ErrConflict
	}
	if err != nil {
		return time.Time{}, errors.New("change the address of the account")
	}
	c.Email, c.EmailKey = email, db.EmailKey(email)
	return row.CreatedAt, nil
}
