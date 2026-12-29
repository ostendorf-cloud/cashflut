// SPDX-License-Identifier: Elastic-2.0

// Package erasure deletes everything Cashflut holds of a person who gave up their account.
package erasure

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/household"
)

// New returns the function that erases a person. It can run again after it stopped anywhere, and
// it succeeds for a person who is gone.
func New(pool *pgxpool.Pool, connections *connection.Service, households *household.Service) func(context.Context, uuid.UUID) error {
	return func(ctx context.Context, userID uuid.UUID) error {
		// No job works for the person any more, also while a bank does not answer.
		if err := sqlcgen.New(pool).SuspendUser(ctx, userID); err != nil {
			return fmt.Errorf("stop the jobs of the person: %w", err)
		}
		// The consents end before their sessions are deleted: nobody could end them later.
		if err := connections.EndAll(ctx, userID); err != nil {
			return fmt.Errorf("end the consents: %w", err)
		}
		if err := households.DeletePerson(ctx, userID); err != nil {
			return fmt.Errorf("delete the person: %w", err)
		}
		return nil
	}
}
