// SPDX-License-Identifier: Elastic-2.0

package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// The numbers of days after which a value is old. ListBalanceCourse counts with the same ones.
const (
	// missedAfter is how many days old the last complete read may be.
	missedAfter = 1
	// oldAfter leaves room for a weekend, when no price changes.
	oldAfter = 3
)

// Where the value of an account comes from.
const (
	SourceStored = "stored"
	SourceDepot  = "depot"
)

// How far a value can be relied on.
const (
	Available   = "available"
	Stale       = "stale"
	Unavailable = "unavailable"
)

// Why a value is stale.
const (
	StaleFailed = "read_failed"
	StaleMissed = "read_missed"
	StaleQuote  = "quote_old"
	StaleBroker = "broker_old"
)

// Valuation says where a value comes from and how old it is.
type Valuation struct {
	Source, Availability string
	// Linked is true while a depot link is active.
	Linked bool
	// AsOf is the day of the value, empty without one.
	AsOf string
	// FetchedAt is when Cashflut read the value, BrokerAt when the provider read the broker and
	// QuotedAt the oldest price in it. Nil is unknown.
	FetchedAt, BrokerAt, QuotedAt *time.Time
	Reasons                       []string
}

// ValuationInput is what the queries say about a value.
type ValuationInput struct {
	Known, FromDepot, Linked, Failed bool
	ValuedOn                         string
	FetchedAt, BrokerAt, QuotedAt    *time.Time
}

// Judge says how a value stands on a day.
func Judge(in ValuationInput, day time.Time) Valuation {
	out := Valuation{Source: SourceStored, Availability: Available, Linked: in.Linked, AsOf: in.ValuedOn, Reasons: []string{}}
	if in.FromDepot {
		out.Source, out.FetchedAt, out.BrokerAt, out.QuotedAt = SourceDepot, in.FetchedAt, in.BrokerAt, in.QuotedAt
	}
	if !in.Known {
		out.Availability, out.AsOf = Unavailable, ""
		return out
	}
	// After the end of a link the value stands with its day, as one entered by hand does.
	if !in.FromDepot || !in.Linked {
		return out
	}
	older := func(t *time.Time, days int) bool {
		return t != nil && t.UTC().Truncate(24*time.Hour).Before(day.AddDate(0, 0, -days))
	}
	valued, err := time.Parse(time.DateOnly, in.ValuedOn)
	for _, reason := range []struct {
		name  string
		holds bool
	}{
		{StaleFailed, in.Failed},
		{StaleMissed, err == nil && older(&valued, missedAfter)},
		{StaleQuote, older(in.QuotedAt, oldAfter)},
		{StaleBroker, older(in.BrokerAt, oldAfter)},
	} {
		if reason.holds {
			out.Availability = Stale
			out.Reasons = append(out.Reasons, reason.name)
		}
	}
	return out
}

func (s *Service) judge(all []Account) {
	for i := range all {
		a := &all[i]
		known := true
		for _, b := range a.Balances {
			known = known && b.Balance != ""
		}
		a.Valuation = Judge(ValuationInput{
			Known: known, FromDepot: a.FromDepot, Linked: a.DepotLinked, Failed: a.DepotFailed, ValuedOn: a.ValuedOn,
			FetchedAt: a.FetchedAt, BrokerAt: a.BrokerAt, QuotedAt: a.QuotedAt,
		}, s.today())
	}
}

// Positions returns an account with the positions of the snapshot its value comes from. An account
// without one has none.
func (s *Service) Positions(ctx context.Context, userID, id uuid.UUID) (a Account, rows []sqlcgen.ListDepotPositionsRow, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if a, err = s.one(ctx, q, userID, id); err != nil {
			return err
		}
		if a.ValuationID == nil {
			return nil
		}
		if rows, err = q.ListDepotPositions(ctx, *a.ValuationID); err != nil {
			return fmt.Errorf("list the positions: %w", err)
		}
		return nil
	})
	return a, rows, err
}

// The parts of a depot that an account can stand for.
const (
	PartSecurities = "securities"
	PartClearing   = "clearing"
	PartSavings    = "savings"
)

// FitsPart reports whether an account of this kind can take its value from a part of a depot.
func FitsPart(kind, part string) bool {
	switch part {
	case PartSecurities:
		return kind == "depot"
	case PartClearing:
		return kind == "current" || kind == "cash" || kind == "other"
	case PartSavings:
		return kind == "savings" || kind == "fixed_term" || kind == "other"
	}
	return false
}

// refuseLinked refuses a change that a depot link would override.
func refuseLinked(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	linked, err := q.IsDepotLinked(ctx, id)
	if err != nil {
		return fmt.Errorf("look for a depot link: %w", err)
	}
	if linked {
		return fault.AccountDepotLinked
	}
	return nil
}

// LockForBank locks an account that a bank consent names, and refuses one that takes its value from
// a depot. The caller holds the locks of the spaces.
func LockForBank(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	if _, err := q.LockAccountSpace(ctx, id); err != nil {
		return fmt.Errorf("lock the account: %w", err)
	}
	return refuseLinked(ctx, q, id)
}

// LockForDepot locks an account of the manager for a link to a part of a depot. The account needs
// the currency and a kind of the part, and no bank connection. The caller holds the locks of the
// spaces.
func LockForDepot(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID, part, currency string) (sqlcgen.LockAccountRow, error) {
	row, err := LockManaged(ctx, q, userID, id)
	if err != nil {
		return row, err
	}
	linked, err := connected(ctx, q, userID, id)
	switch {
	case err != nil:
		return row, err
	case linked:
		return row, fault.AccountConnected
	case !FitsPart(row.Kind, part):
		return row, fault.DepotKindMismatch
	}
	own, err := chooseCurrency(ctx, q, row, nil)
	if errors.Is(err, fault.Invalid) || err == nil && own != currency {
		return row, fault.DepotCurrencyMismatch
	}
	return row, err
}
