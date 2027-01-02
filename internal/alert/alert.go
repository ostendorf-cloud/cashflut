// SPDX-License-Identifier: Elastic-2.0

// Package alert holds the rules of the notifications about money: a charge far above the usual
// ones, a charge that may be booked twice, little money left in the period and a contract whose
// last day for notice is near. Every threshold is a constant of this file.
//
// The rules compute subjects, which hold only IDs, dates and currencies. No error of this package
// holds a name, an amount or a subject.
package alert

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/interest"
	"github.com/ostendorf-cloud/cashflut/internal/overview"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

// The kinds of an alert. They are also the kinds of the messages and of the stored marks.
const (
	UnusualCharge = "unusual_charge"
	DoubleCharge  = "double_charge"
	LowLeftover   = "low_leftover"
	NoticeDate    = "notice_date"
	DepositEnding = "deposit_ending"
	OfferEnding   = "offer_ending"
)

const (
	// unusualFactor is how many times the largest earlier charge a charge has to exceed.
	unusualFactor = 2
	// unusualEarlier is how many earlier charges it takes to know what is usual.
	unusualEarlier = 3
	// historyMonths is how far before a charge the earlier ones and earlier doubles count.
	historyMonths = 12
	// newsDays is how long after its booking date a charge is still announced.
	newsDays = 7
	// doubleDays is how far apart two equal charges are still a double.
	doubleDays = 1
	// noticeDays is how long before the last day for notice it is announced.
	noticeDays = 14
)

// Wanted says which alerts a person wants.
type Wanted struct {
	// Unusual and Double are nil when the kind is off, else only charges stored after that moment
	// are announced.
	Unusual, Double *time.Time
	// LeftoverBelow is nil when the kind is off, else less than this amount left is announced.
	LeftoverBelow              *big.Rat
	Notice                     bool
	DepositEnding, OfferEnding bool
}

// Alert is one kind with what is due of it.
type Alert struct {
	Kind     string
	Subjects []string
}

// Input is what the rules are computed from.
type Input struct {
	// Overview is the running period of the person in euros. Only the leftover reads it.
	Overview     overview.Report
	Availability overview.Availability
	Signals      contract.Signals
	// Accounts are the ones the person sees. Only the leftover reads them.
	Accounts map[goal.AccountKey]sqlcgen.ListAccountsRow
	// Interest holds loaded interest terms of the visible accounts.
	Interest *interest.Loaded
	// Today is the UTC day.
	Today time.Time
}

// Evaluate applies the wanted rules. A kind with nothing due is not part of the result. It stops
// between two rules when ctx ends, and the rule for double charges also between two charges.
func Evaluate(ctx context.Context, in Input, wanted Wanted) ([]Alert, error) {
	var out []Alert
	add := func(kind string, subjects []string) {
		if len(subjects) > 0 {
			out = append(out, Alert{Kind: kind, Subjects: subjects})
		}
	}
	var parties parties
	steps := []func() error{
		func() error {
			if wanted.Unusual != nil || wanted.Double != nil {
				parties = byCounterparty(in.Signals.Charges)
			}
			return nil
		},
		func() error {
			if wanted.Unusual != nil {
				add(UnusualCharge, unusual(parties, in.Today, *wanted.Unusual))
			}
			return nil
		},
		func() error {
			if wanted.Double == nil {
				return nil
			}
			subjects, err := double(ctx, parties, in.Today, *wanted.Double)
			add(DoubleCharge, subjects)
			return err
		},
		func() error {
			if wanted.LeftoverBelow == nil {
				return nil
			}
			add(LowLeftover, leftover(in, wanted.LeftoverBelow))
			return nil
		},
		func() error {
			if wanted.Notice {
				add(NoticeDate, notice(in.Signals.States, in.Today))
			}
			return nil
		},
		func() error {
			if !wanted.DepositEnding && !wanted.OfferEnding {
				return nil
			}
			deposits, offers := in.Interest.Expiring(noticeDays)
			if wanted.DepositEnding {
				add(DepositEnding, deposits)
			}
			if wanted.OfferEnding {
				add(OfferEnding, offers)
			}
			return nil
		},
	}
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("apply the rules: %w", err)
		}
		if err := step(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Service reads what the rules need.
type Service struct {
	pool      *pgxpool.Pool
	contracts *contract.Service
	now       func() time.Time
}

// New builds a Service. contracts should run on the same clock. now is time.Now when nil.
func New(pool *pgxpool.Pool, contracts *contract.Service, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, contracts: contracts, now: now}
}

// Due returns the wanted alerts of a person as of today. It does not know what was announced.
func (s *Service) Due(ctx context.Context, userID uuid.UUID, wanted Wanted) ([]Alert, error) {
	y, m, d := s.now().UTC().Date()
	in := Input{Today: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
	var err error
	needSignals := wanted.Unusual != nil || wanted.Double != nil || wanted.LeftoverBelow != nil || wanted.Notice
	if needSignals {
		if in.Signals, err = s.contracts.SignalsAt(ctx, userID, in.Today); err != nil {
			return nil, fmt.Errorf("read what the alerts need: %w", err)
		}
	}
	if wanted.LeftoverBelow != nil {
		in.Accounts = goal.IndexAccounts(in.Signals.Accounts)
		in.Availability = overview.Status(in.Signals)
		// The same day for every rule, even when the clock passes midnight.
		contracts := contract.New(s.pool, func() time.Time { return in.Today })
		in.Overview, err = overview.Load(ctx, s.pool, contracts, userID, in.Today, overview.Query{View: statistics.Person, ReportEUR: true, Own: true})
		if err != nil {
			return nil, fmt.Errorf("read what is left: %w", err)
		}
	}
	if wanted.DepositEnding || wanted.OfferEnding {
		err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
			rows := in.Signals.Accounts
			if !needSignals {
				rows, err = db.ReportAccounts(ctx, q, userID)
				if err != nil {
					return fmt.Errorf("list the accounts: %w", err)
				}
			}
			rows = slices.DeleteFunc(slices.Clone(rows), func(a sqlcgen.ListAccountsRow) bool {
				return a.SpaceKind == "household" && a.MySharePercent == "0"
			})
			in.Interest, err = interest.LoadTerms(ctx, q, userID, rows, in.Today)
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("read the balances: %w", err)
		}
	}
	return Evaluate(ctx, in, wanted)
}
