// SPDX-License-Identifier: Elastic-2.0

package connection

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

func (s *Service) reserve(ctx context.Context, user, id, app uuid.UUID) (uuid.UUID, error) {
	var work uuid.UUID
	err := s.tx(ctx, user, func(q *sqlcgen.Queries) error {
		if _, err := q.LockActivePerson(ctx, user); err != nil {
			return fmt.Errorf("check active person: %w", err)
		}
		row, err := lockConnection(ctx, q, user, id)
		if err != nil {
			return err
		}
		if row.BankApplicationID == nil || *row.BankApplicationID != app {
			return fault.ApplicationMissing
		}
		work, err = q.ReserveBankSession(ctx, sqlcgen.ReserveBankSessionParams{UserID: user, BankApplicationID: app, BankConnectionID: id})
		if db.IsNoRows(err) {
			return ErrRevocation
		}
		return err
	})
	return work, err
}

func (s *Service) release(ctx context.Context, user, work uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.tx(ctx, user, func(q *sqlcgen.Queries) error { return q.ReleaseBankReservation(ctx, work) }); err != nil {
		s.o.Logger.WarnContext(ctx, "bank reservation awaits expiry")
	}
}

func (s *Service) stage(ctx context.Context, user, id, work uuid.UUID, session secret.String) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	sealed, key, err := s.o.Cipher.Seal(session, SessionContext(id))
	if err != nil {
		return fmt.Errorf("seal bank consent: %w", err)
	}
	return s.tx(ctx, user, func(q *sqlcgen.Queries) error {
		n, err := q.StageBankSession(ctx, sqlcgen.StageBankSessionParams{ID: work, SessionID: sealed, KeyID: &key})
		if err != nil {
			return fmt.Errorf("stage bank consent: %w", err)
		}
		if n != 1 {
			return ErrRevocation
		}
		return nil
	})
}

// safeToEnd checks the current connection even after an uncertain activation.
func (s *Service) safeToEnd(ctx context.Context, q *sqlcgen.Queries, user, id uuid.UUID, session secret.String) (bool, error) {
	row, err := q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: user, ID: id})
	if db.IsNoRows(err) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if row.SessionID != nil {
		active := s.openSession(id, row.SessionID, row.KeyID)
		if active == "" {
			return false, ErrConsentUnreadable
		}
		if active == session {
			return false, nil
		}
	}
	// The connection lock orders this fence with both reservation and activation.
	// The live claim prevents new exchanges until the bank has answered.
	if err := q.SupersedeBankReservations(ctx, id); err != nil {
		return false, fmt.Errorf("supersede bank reservations: %w", err)
	}
	return true, nil
}

// The provider may already have created a session even if its first durable write failed.
func (s *Service) discardUnstaged(ctx context.Context, user, id uuid.UUID, client bank.Client, session secret.String) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var safe bool
	err := s.tx(ctx, user, func(q *sqlcgen.Queries) (err error) {
		safe, err = s.safeToEnd(ctx, q, user, id, session)
		return err
	})
	if err != nil || safe && terminate(ctx, client, session) != nil {
		s.o.Logger.WarnContext(ctx, "unstaged consent cleanup unconfirmed")
	}
}

func terminate(ctx context.Context, client bank.Client, session secret.String) error {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	err := client.EndSession(ctx, session)
	if err == nil || errors.Is(err, bank.ErrConsentExpired) || errors.Is(err, bank.ErrConsentRevoked) {
		return nil
	}
	return ErrRevocation
}

func (s *Service) cleanupNow(ctx context.Context, user, id uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	if err := s.claimAndEnd(ctx, user, id); err != nil {
		s.o.Logger.WarnContext(ctx, "bank session cleanup deferred")
	}
}

// A suspended user's erasure and the callback can take sealed work immediately.
// Neither can take a live claim or an unexpired empty reservation.
func (s *Service) claimAndEnd(ctx context.Context, user, id uuid.UUID) error {
	claim := sqlcgen.ClaimBankSessionsRow{UserID: user, ID: id}
	err := s.tx(ctx, user, func(q *sqlcgen.Queries) (err error) {
		claim.DueAt, err = q.ClaimBankSession(ctx, id)
		return err
	})
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("claim pending consent: %w", err)
	}
	return s.endClaim(ctx, claim)
}

// CleanupSessions retries one bounded batch. Each confirmation commits separately.
func (s *Service) CleanupSessions(ctx context.Context) error {
	claims, err := sqlcgen.New(s.o.Pool).ClaimBankSessions(ctx, 10)
	if err != nil {
		return fmt.Errorf("claim bank sessions: %w", err)
	}
	var failed error
	for _, claim := range claims {
		if err := s.endClaim(ctx, claim); err != nil {
			failed = err
		}
	}
	return failed
}

func (s *Service) endClaim(ctx context.Context, c sqlcgen.ClaimBankSessionsRow) error {
	ctx, cancel := context.WithDeadline(ctx, c.DueAt)
	defer cancel()
	var session secret.String
	var app uuid.UUID
	err := s.tx(ctx, c.UserID, func(q *sqlcgen.Queries) error {
		row, err := q.LockClaimedBankSession(ctx, sqlcgen.LockClaimedBankSessionParams{ID: c.ID, DueAt: c.DueAt})
		if err != nil {
			return err
		}
		if row.SessionID == nil {
			return nil
		}
		app = row.BankApplicationID
		value := s.openSession(row.BankConnectionID, row.SessionID, row.KeyID)
		if value == "" {
			return ErrConsentUnreadable
		}
		safe, err := s.safeToEnd(ctx, q, c.UserID, row.BankConnectionID, value)
		if safe {
			session = value
		}
		return err
	})
	if err == nil && session != "" {
		err = s.endRegistered(ctx, c.UserID, app, session)
	}
	// A failed claim becomes due again but never becomes eligible for activation.
	finish := s.tx(ctx, c.UserID, func(q *sqlcgen.Queries) error {
		if err != nil {
			return q.RetryBankClaim(ctx, sqlcgen.RetryBankClaimParams{ID: c.ID, DueAt: c.DueAt})
		}
		n, e := q.FinishBankClaim(ctx, sqlcgen.FinishBankClaimParams{ID: c.ID, DueAt: c.DueAt})
		if e != nil {
			return e
		}
		if n != 1 {
			return ErrRevocation
		}
		return nil
	})
	return errors.Join(err, finish)
}

func (s *Service) endRegistered(ctx context.Context, user, app uuid.UUID, session secret.String) error {
	client, id, err := s.Client(ctx, user, &app)
	if err != nil {
		return err
	}
	if id != app {
		return fault.ApplicationMissing
	}
	return terminate(ctx, client, session)
}

// EndAll runs after suspension has excluded new reservations and activations.
// A reservation may still become sealed while we page, so check again at the end.
func (s *Service) EndAll(ctx context.Context, user uuid.UUID) error {
	var failed error
	var after uuid.UUID
	for {
		var rows []sqlcgen.StoredBankSessionsRow
		if err := s.tx(ctx, user, func(q *sqlcgen.Queries) (err error) {
			rows, err = q.StoredBankSessions(ctx, sqlcgen.StoredBankSessionsParams{UserID: user, AfterID: after})
			return err
		}); err != nil {
			return fmt.Errorf("list consents: %w", err)
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			after = row.ID
			session := s.openSession(row.ID, row.SessionID, row.KeyID)
			switch {
			case session == "":
				failed = ErrConsentUnreadable
			case row.BankApplicationID == nil:
				failed = fault.ApplicationMissing
			default:
				if err := s.endRegistered(ctx, user, *row.BankApplicationID, session); err != nil {
					failed = err
				}
			}
		}
	}
	after = uuid.Nil
	for {
		var ids []uuid.UUID
		if err := s.tx(ctx, user, func(q *sqlcgen.Queries) (err error) {
			ids, err = q.PendingBankSessions(ctx, sqlcgen.PendingBankSessionsParams{UserID: user, AfterID: after})
			return err
		}); err != nil {
			return fmt.Errorf("list pending consents: %w", err)
		}
		if len(ids) == 0 {
			break
		}
		for _, id := range ids {
			after = id
			if err := s.claimAndEnd(ctx, user, id); err != nil {
				failed = err
			}
		}
	}
	return s.tx(ctx, user, func(q *sqlcgen.Queries) error {
		pending, err := q.HasPendingBankSessions(ctx, sqlcgen.HasPendingBankSessionsParams{UserID: user})
		if err != nil {
			return err
		}
		if pending {
			return errors.Join(failed, ErrRevocation)
		}
		return failed
	})
}
