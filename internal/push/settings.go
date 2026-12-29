// SPDX-License-Identifier: Elastic-2.0

package push

import (
	"context"
	"fmt"
	"regexp"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

var amountPattern = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)

// Settings is what a person wants to hear about, on all devices.
type Settings struct {
	ConsentEnding, SyncFailing, UnusualCharge, DoubleCharge, LowLeftover, NoticeDate, DepositEnding, OfferEnding bool
	// LowLeftoverBelow is a decimal: less than this left for the month is announced.
	LowLeftoverBelow string
}

// Change are the settings to change. A nil field stays as it is.
type Change struct {
	ConsentEnding, SyncFailing, UnusualCharge, DoubleCharge, LowLeftover, NoticeDate, DepositEnding, OfferEnding *bool
	LowLeftoverBelow                                                                                             *string
}

func ensureSettings(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) error {
	if err := q.EnsureNotificationSettings(ctx, sqlcgen.EnsureNotificationSettingsParams{ID: uuid.Must(uuid.NewV7()), UserID: userID}); err != nil {
		return fmt.Errorf("store the settings: %w", err)
	}
	return nil
}

// ReadSettings reads the settings of a person within a transaction. Without stored ones they are
// the presets: every kind on and the amount 0.
func ReadSettings(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (Settings, error) {
	row, err := q.GetNotificationSettings(ctx, userID)
	if db.IsNoRows(err) {
		return Settings{
			ConsentEnding: true, SyncFailing: true, UnusualCharge: true, DoubleCharge: true, LowLeftover: true,
			NoticeDate: true, DepositEnding: true, OfferEnding: true, LowLeftoverBelow: "0",
		}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("read the settings: %w", err)
	}
	return Settings{
		ConsentEnding: row.ConsentEnding, SyncFailing: row.SyncFailing, UnusualCharge: row.UnusualCharge,
		DoubleCharge: row.DoubleCharge, LowLeftover: row.LowLeftover, NoticeDate: row.NoticeDate,
		DepositEnding: row.DepositEnding, OfferEnding: row.OfferEnding, LowLeftoverBelow: row.LowLeftoverBelow,
	}, nil
}

// Settings returns what a person wants to hear about.
func (s *Service) Settings(ctx context.Context, userID uuid.UUID) (out Settings, err error) {
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		out, err = ReadSettings(ctx, q, userID)
		return err
	})
	return out, err
}

// SaveSettings changes what a person wants to hear about, also while push is off.
func (s *Service) SaveSettings(ctx context.Context, userID uuid.UUID, c Change) (out Settings, err error) {
	if c.LowLeftoverBelow != nil && !amountPattern.MatchString(*c.LowLeftoverBelow) {
		return out, fault.Invalid
	}
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if err := ensureSettings(ctx, q, userID); err != nil {
			return err
		}
		if err := q.UpdateNotificationSettings(ctx, sqlcgen.UpdateNotificationSettingsParams{
			UserID: userID, ConsentEnding: c.ConsentEnding, SyncFailing: c.SyncFailing, UnusualCharge: c.UnusualCharge,
			DoubleCharge: c.DoubleCharge, LowLeftover: c.LowLeftover, NoticeDate: c.NoticeDate,
			DepositEnding: c.DepositEnding, OfferEnding: c.OfferEnding, LowLeftoverBelow: c.LowLeftoverBelow,
		}); err != nil {
			return fmt.Errorf("change the settings: %w", err)
		}
		out, err = ReadSettings(ctx, q, userID)
		return err
	})
	return out, err
}
