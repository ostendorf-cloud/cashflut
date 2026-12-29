// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Preferences holds only choices still visible to this person.
type Preferences struct {
	Horizon string
	Salary  *uuid.UUID
	Choices []sqlcgen.ListOverviewChoicesRow
}

// ReadPreferences reads personal overrides under the caller's policies.
func ReadPreferences(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID) (Preferences, error) {
	row, err := q.GetOverviewSettings(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		row.Horizon = "month_end"
	} else if err != nil {
		return Preferences{}, err
	}
	choices, err := q.ListOverviewChoices(ctx, user)
	return Preferences{row.Horizon, row.SalaryIncomeID, choices}, err
}

// Preferences returns the visible personal settings.
func (s *Service) Preferences(ctx context.Context, user uuid.UUID) (out Preferences, err error) {
	err = db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error { out, err = ReadPreferences(ctx, q, user); return err })
	return out, err
}

// SetPreferences replaces overrides atomically after checking access.
func (s *Service) SetPreferences(ctx context.Context, user uuid.UUID, p Preferences) error {
	if (p.Horizon != "salary" && p.Horizon != "month_end") || (p.Horizon == "salary") != (p.Salary != nil) || len(p.Choices) > 5000 {
		return fault.Invalid
	}
	return s.write(ctx, user, func(q *sqlcgen.Queries) error {
		if p.Salary != nil {
			rows, err := q.ListRecurringIncomes(ctx, user)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(rows, func(row sqlcgen.ListRecurringIncomesRow) bool {
				return row.ID == *p.Salary && rat(row.MySharePercent).Sign() > 0
			}) {
				return fault.NotFound
			}
		}
		if err := q.SetOverviewSettings(ctx, sqlcgen.SetOverviewSettingsParams{ID: uuid.Must(uuid.NewV7()), UserID: user, Horizon: p.Horizon, SalaryIncomeID: p.Salary}); err != nil {
			return err
		}
		if err := q.ClearOverviewChoices(ctx, user); err != nil {
			return err
		}
		params := sqlcgen.AddOverviewChoicesParams{UserID: user}
		seen := map[uuid.UUID]bool{}
		for _, c := range p.Choices {
			if seen[c.AccountID] {
				return fault.Invalid
			}
			seen[c.AccountID] = true
			params.Ids = append(params.Ids, uuid.Must(uuid.NewV7()))
			params.AccountIds = append(params.AccountIds, c.AccountID)
			params.Included = append(params.Included, c.Included)
		}
		if len(p.Choices) == 0 {
			return nil
		}
		n, err := q.AddOverviewChoices(ctx, params)
		if err != nil {
			return err
		}
		if n != int64(len(p.Choices)) {
			return fault.NotFound
		}
		return nil
	})
}

func readIncome(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, today time.Time) (in input, dismissed []sqlcgen.ListIncomeRejectionsRow, err error) {
	rows, err := q.ListRecurringIncomes(ctx, user)
	if err != nil {
		return in, nil, err
	}
	from := AddMonths(today, -12*historyYears)
	for _, r := range rows {
		due, err := parseDay(r.DueOn)
		if err != nil {
			return in, nil, err
		}
		t := Terms{
			AccountID: r.AccountID, Name: r.Name, Amount: r.Amount, Currency: r.Currency,
			Interval: Interval(r.BillingInterval), IntervalUnit: value(r.IntervalUnit),
			IntervalCount: value(r.IntervalCount), Due: due, Party: Party{
				Name: r.CounterpartyName,
				IBAN: r.CounterpartyIban,
			},
		}
		in.contracts = append(in.contracts, Contract{
			ID: r.ID, SpaceID: r.SpaceID, Household: r.SpaceKind == "household",
			Share: new(big.Rat).Quo(rat(r.MySharePercent), big.NewRat(100, 1)), Terms: t,
		})
		if first := t.step(due, -1).AddDate(0, 0, -t.window()); first.Before(from) {
			from = first
		}
	}
	rejected, err := q.ListIncomeRejections(ctx, user)
	if err != nil {
		return in, nil, err
	}
	if len(rejected) >= 5000 {
		return in, nil, fault.LimitReached
	}
	for _, r := range rejected {
		day, err := parseDay(r.LastReceivedOn)
		if err != nil {
			return in, nil, err
		}
		in.rejections = append(in.rejections, Rejection{
			ID: r.ID, AccountID: r.AccountID, SpaceID: r.SpaceID, Amount: r.Amount, Currency: r.Currency,
			Interval: Interval(r.BillingInterval), Party: Party{
				Name: r.CounterpartyName,
				IBAN: r.CounterpartyIban,
			}, LastCharge: day,
		})
		if r.IncomeID == nil {
			dismissed = append(dismissed, r)
		}
	}
	in.charges, err = incomes(ctx, q, user, from)
	return in, dismissed, err
}

func pending(v view, today time.Time) []*Series {
	return slices.DeleteFunc(v.offered, func(x *Series) bool {
		return len(x.Charges) < minIncomes || days(x.last().Date, today) > intervalRules[x.Interval].maxDays
	})
}

func (s *Service) matchIncome(ctx context.Context, q *sqlcgen.Queries, user, id uuid.UUID) (sqlcgen.InsertIncomeRejectionParams, error) {
	var match sqlcgen.InsertIncomeRejectionParams
	in, _, err := readIncome(ctx, q, user, s.today())
	if err != nil {
		return match, err
	}
	v, err := s.compute(ctx, in)
	if err != nil {
		return match, err
	}
	for _, series := range pending(v, s.today()) {
		x := suggestion(series)
		if x.ID == id {
			return sqlcgen.InsertIncomeRejectionParams{
				ID: uuid.Must(uuid.NewV7()), SpaceID: x.SpaceID, AccountID: x.AccountID,
				CounterpartyName: x.Party.Name, CounterpartyIban: x.Party.IBAN, Amount: x.Amount,
				Currency: x.Currency, BillingInterval: string(x.Interval),
				LastReceivedOn: x.LastCharge.Format(time.DateOnly),
			}, nil
		}
	}
	return match, fault.NotFound
}

// SaveIncome stores a manual entry, confirmation or correction. A correction
// leaves the initial match on the account that supplied it.
func (s *Service) SaveIncome(ctx context.Context, user uuid.UUID, id, suggestionID *uuid.UUID, t Terms) error {
	t, err := t.check(s.today())
	if err != nil {
		return err
	}
	return s.write(ctx, user, func(q *sqlcgen.Queries) error {
		space, err := lockAccount(ctx, q, user, t.AccountID)
		if err != nil {
			return err
		}
		if id != nil {
			if suggestionID != nil {
				return fault.Invalid
			}
			return changed(q.UpdateRecurringIncome(ctx, sqlcgen.UpdateRecurringIncomeParams{
				ID: *id, SpaceID: space, AccountID: t.AccountID, Name: t.Name, Amount: t.Amount,
				Currency: t.Currency, BillingInterval: string(t.Interval),
				IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit),
				DueOn: t.Due.Format(time.DateOnly), CounterpartyName: t.Party.Name,
				CounterpartyIban: t.Party.IBAN,
			}))
		}
		n, err := q.CountRecurringIncomes(ctx, space)
		if err != nil {
			return err
		}
		if n >= maxContracts {
			return fault.LimitReached
		}
		key := uuid.Must(uuid.NewV7())
		var match sqlcgen.InsertIncomeRejectionParams
		if suggestionID != nil {
			match, err = s.matchIncome(ctx, q, user, *suggestionID)
			if err != nil {
				return err
			}
			if match.AccountID != t.AccountID || match.Currency != t.Currency {
				return fault.Invalid
			}
			match.IncomeID = &key
		}
		err = q.InsertRecurringIncome(ctx, sqlcgen.InsertRecurringIncomeParams{
			ID: key, SpaceID: space, AccountID: t.AccountID, Name: t.Name, Amount: t.Amount,
			Currency: t.Currency, BillingInterval: string(t.Interval),
			IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit),
			DueOn: t.Due.Format(time.DateOnly), CounterpartyName: t.Party.Name,
			CounterpartyIban: t.Party.IBAN,
		})
		if err != nil || suggestionID == nil {
			return err
		}
		return q.InsertIncomeRejection(ctx, match)
	})
}

func changed(n int64, err error) error {
	if err == nil && n == 0 {
		return fault.NotFound
	}
	return err
}

// DeleteIncome releases any associated estimate.
func (s *Service) DeleteIncome(ctx context.Context, user, id uuid.UUID) error {
	return s.write(ctx, user, func(q *sqlcgen.Queries) error { return changed(q.DeleteRecurringIncome(ctx, id)) })
}

// DismissIncome remembers a detected series.
func (s *Service) DismissIncome(ctx context.Context, user, id uuid.UUID) error {
	return s.write(ctx, user, func(q *sqlcgen.Queries) error {
		match, err := s.matchIncome(ctx, q, user, id)
		if err != nil {
			return err
		}
		return q.InsertIncomeRejection(ctx, match)
	})
}

// RestoreIncome forgets a dismissal.
func (s *Service) RestoreIncome(ctx context.Context, user, id uuid.UUID) error {
	return s.write(ctx, user, func(q *sqlcgen.Queries) error { return changed(q.DeleteIncomeRejection(ctx, id)) })
}
