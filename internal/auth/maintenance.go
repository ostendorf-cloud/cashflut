// SPDX-License-Identifier: Elastic-2.0

package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/cashflut/internal/db/accountsql"
)

// maintenanceInterval is how often a deletion that failed runs again and expired rows go.
const maintenanceInterval = 5 * time.Minute

// Run finishes the deletions that are open, at the start, after each request and again until they
// succeed, and removes expired sessions.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(maintenanceInterval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := s.Maintain(ctx); err != nil && ctx.Err() == nil {
			s.o.Logger.ErrorContext(ctx, "account maintenance incomplete, retry scheduled")
		}
		select {
		case <-ctx.Done():
		case <-s.due:
		case <-ticker.C:
		}
	}
}

// Maintain does the work of Run once.
func (s *Service) Maintain(ctx context.Context) error {
	return errors.Join(s.accounts.RunPendingDeletions(ctx), s.prune(ctx, s.o.Now()))
}

func (s *Service) prune(ctx context.Context, now time.Time) error {
	return pgx.BeginFunc(ctx, s.o.AccountPool, func(tx pgx.Tx) error {
		q := accountsql.New(tx)
		for _, step := range []func(context.Context, time.Time) error{
			q.PruneAuthorizations, q.PruneThrottles, q.PruneChallenges, q.PruneEnrollments, q.DeleteExpiredSessions,
		} {
			if err := step(ctx, now); err != nil {
				return fmt.Errorf("remove expired sessions: %w", err)
			}
		}
		return nil
	})
}
