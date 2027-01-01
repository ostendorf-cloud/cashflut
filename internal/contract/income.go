// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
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
	// IncludeOpen counts the payments still to come. Nil in a change keeps the stored value.
	IncludeOpen *bool
	Choices     []sqlcgen.ListOverviewChoicesRow
}

// ReadPreferences reads personal overrides under the caller's policies.
func ReadPreferences(ctx context.Context, q *sqlcgen.Queries, params sqlcgen.GetOverviewSettingsParams) (Preferences, error) {
	row, err := q.GetOverviewSettings(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		row.Horizon, row.IncludeOpen = "month_end", true
	} else if err != nil {
		return Preferences{}, err
	}
	choices, err := q.ListOverviewChoices(ctx, params.UserID)
	return Preferences{Horizon: row.Horizon, Salary: row.SalaryIncomeID, IncludeOpen: &row.IncludeOpen, Choices: choices}, err
}

// Preferences returns the visible personal settings.
func (s *Service) Preferences(ctx context.Context, user uuid.UUID) (out Preferences, err error) {
	err = db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		out, err = ReadPreferences(ctx, q, sqlcgen.GetOverviewSettingsParams{UserID: user})
		return err
	})
	return out, err
}

// SetPreferences replaces overrides atomically after checking access.
func (s *Service) SetPreferences(ctx context.Context, user uuid.UUID, p Preferences) error {
	if (p.Horizon != "salary" && p.Horizon != "month_end") || (p.Horizon == "salary") != (p.Salary != nil) || len(p.Choices) > 5000 {
		return fault.Invalid
	}
	return s.write(ctx, user, func(q *sqlcgen.Queries) error {
		if p.Salary != nil {
			rows, err := q.ListRecurringIncomes(ctx, sqlcgen.ListRecurringIncomesParams{UserID: user})
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(rows, func(row sqlcgen.ListRecurringIncomesRow) bool {
				return row.ID == *p.Salary && rat(row.MySharePercent).Sign() > 0
			}) {
				return fault.NotFound
			}
		}
		if err := q.SetOverviewSettings(ctx, sqlcgen.SetOverviewSettingsParams{ID: uuid.Must(uuid.NewV7()), UserID: user, Horizon: p.Horizon, SalaryIncomeID: p.Salary, IncludeOpen: p.IncludeOpen}); err != nil {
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

// history says how far back readIncome reads bookings.
type history bool

const (
	recentYears history = false
	// allYears keeps old periods and carried amounts the same as time passes. It leaves out what
	// the contributions of household people settled.
	allYears history = true
)

func readIncome(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, today time.Time, scope Scope, since time.Time, years history) (in input, dismissed []sqlcgen.ListIncomeRejectionsRow, err error) {
	rows, err := q.ListRecurringIncomes(ctx, sqlcgen.ListRecurringIncomesParams{UserID: user})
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
			SavedCategory: r.CategoryID, CategoryName: r.CategoryName, CategoryKind: r.CategoryKind, AccountID: r.AccountID, Name: r.Name, Amount: r.Amount, Currency: r.Currency,
			Interval: Interval(r.BillingInterval), IntervalUnit: value(r.IntervalUnit),
			IntervalCount: value(r.IntervalCount), Due: due, Party: Party{
				Name: r.CounterpartyName,
				IBAN: r.CounterpartyIban,
			},
		}
		if r.StartsOn != "" {
			t.Starts, err = parseDay(r.StartsOn)
			if err != nil {
				return in, nil, err
			}
		}
		if r.EndsOn != "" {
			t.Ends, err = parseDay(r.EndsOn)
			if err != nil {
				return in, nil, err
			}
		}
		c := Contract{
			ID: r.ID, SpaceID: r.SpaceID, Household: r.SpaceKind == "household",
			Share: new(big.Rat).Quo(rat(r.MySharePercent), big.NewRat(100, 1)), Terms: t,
		}
		if r.PersonID != nil {
			in.contributions = append(in.contributions, State{Contract: c, anchor: due, PersonID: r.PersonID, MemberID: r.MemberID, Outstanding: new(big.Rat), Arrears: new(big.Rat)})
			continue
		}
		in.contracts = append(in.contracts, c)
		if first := t.step(due, -1).AddDate(0, 0, -t.window()); first.Before(from) {
			from = first
		}
	}
	if len(in.contributions) > 0 && years == recentYears {
		if err := settleContributions(ctx, q, in.contributions, user, today, scope, since); err != nil {
			return in, nil, err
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
	from, err = in.loadChoices(ctx, q, user, true, from)
	if err != nil {
		return in, nil, err
	}
	if years == allYears {
		from = time.Time{}
	}
	in.charges, err = incomes(ctx, q, user, from, scope)
	return in, dismissed, err
}

func pending(v view, today time.Time) []*Series {
	return slices.DeleteFunc(v.offered, func(x *Series) bool {
		return len(x.Charges) < minIncomes || days(x.last().Date, today) > intervalRules[x.Interval].maxDays
	})
}

func (s *Service) matchIncome(ctx context.Context, q *sqlcgen.Queries, user, id uuid.UUID) (sqlcgen.InsertIncomeRejectionParams, error) {
	var match sqlcgen.InsertIncomeRejectionParams
	in, _, err := readIncome(ctx, q, user, s.today(), Person, time.Time{}, recentYears)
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
func (s *Service) SaveIncome(ctx context.Context, user uuid.UUID, id, suggestionID, person, member *uuid.UUID, t Terms) error {
	today := s.today()
	t, err := t.check(today)
	if err != nil {
		return err
	}
	return s.write(ctx, user, func(q *sqlcgen.Queries) error {
		space, err := lockAccount(ctx, q, user, t.AccountID)
		if err != nil {
			return err
		}
		target, err := db.ContributionTarget(ctx, q, space, person, member)
		if err != nil {
			return err
		}
		if target != nil && (len(t.Changes) != 0 || value(t.StartEdit) != "" || value(t.EndEdit) != "" || t.Booking != nil || t.Interval != Monthly || t.Party.Name != "" || t.Party.IBAN != "" || suggestionID != nil) {
			return fault.Invalid
		}
		if err := validateCategory(ctx, q, space, t); err != nil {
			return err
		}
		if id != nil {
			if suggestionID != nil || t.Booking != nil {
				return fault.Invalid
			}
			if err := prepareIncome(ctx, q, *id, space, &t, today, target != nil); err != nil {
				return err
			}
			if err := changed(q.UpdateRecurringIncome(ctx, sqlcgen.UpdateRecurringIncomeParams{
				CategoryID: t.SavedCategory, ClearCategory: t.ClearCategory, ID: *id, SpaceID: space, AccountID: t.AccountID, Name: t.Name, Amount: t.Amount,
				Currency: t.Currency, BillingInterval: string(t.Interval),
				IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit),
				DueOn: t.Due.Format(time.DateOnly), CounterpartyName: t.Party.Name,
				PersonID: target, CounterpartyIban: t.Party.IBAN,
			})); err != nil {
				return err
			}
			return saveDates(ctx, q, *id, space, &t, today)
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
			CategoryID: t.SavedCategory, ID: key, SpaceID: space, AccountID: t.AccountID, Name: t.Name, Amount: t.Amount,
			Currency: t.Currency, BillingInterval: string(t.Interval),
			IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit),
			DueOn: t.Due.Format(time.DateOnly), CounterpartyName: t.Party.Name,
			PersonID: target, CounterpartyIban: t.Party.IBAN,
		})
		if err == nil {
			err = saveDates(ctx, q, key, space, &t, today)
		}
		if err == nil {
			err = linkNew(ctx, q, user, key, space, t, true)
		}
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

type receiptBooking struct {
	date, amount, sourceIBAN string
}

func settleContributions(ctx context.Context, q *sqlcgen.Queries, states []State, user uuid.UUID, today time.Time, scope Scope, since time.Time) error {
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	detail := month
	if scope == Household {
		detail = month.AddDate(0, 1, 0)
	}
	if !since.IsZero() && since.Before(detail) {
		detail = since
	}
	params := sqlcgen.ContributionReceiptsParams{
		UserID: user, Household: scope == Household,
		CurrentMonth: month.Format(time.DateOnly), DetailFrom: detail.Format(time.DateOnly),
	}
	dues := contributionDues(states, today)
	if len(dues) > 0 {
		current := month.Format("2006-01")
		err := q.StreamContributionReceipts(ctx, params, func(row sqlcgen.ContributionReceiptsRow) bool {
			dues.apply(row, current)
			return len(dues) > 0
		})
		if err != nil {
			return fmt.Errorf("read contribution receipts: %w", err)
		}
	}
	dues.finish(states, today)
	return nil
}

type receiptKey struct {
	person, account uuid.UUID
	currency        string
}

type contributionDue struct {
	state     *State
	date      time.Time
	remaining *big.Rat
}

type openContributions map[receiptKey][]contributionDue

func contributionDues(states []State, today time.Time) openContributions {
	groups := openContributions{}
	current := today.Format("2006-01")
	for i := range states {
		s := &states[i]
		k := receiptKey{*s.PersonID, s.AccountID, s.Currency}
		for n := 0; ; n++ {
			d := s.step(s.Due, n)
			if d.Format("2006-01") > current {
				break
			}
			s.steps = n
			groups[k] = append(groups[k], contributionDue{s, d, rat(s.Amount)})
		}
	}
	for _, items := range groups {
		slices.SortStableFunc(items, func(a, b contributionDue) int { return a.date.Compare(b.date) })
	}
	return groups
}

// Apply each month's credits to the oldest open dues. A surplus does not pay a future month.
func (groups openContributions) apply(r sqlcgen.ContributionReceiptsRow, current string) {
	if r.Month > current {
		return
	}
	k := receiptKey{r.PersonID, r.AccountID, r.Currency}
	left := rat(r.Received)
	items := groups[k]
	if len(items) > 0 && items[0].date.Format("2006-01") <= r.Month {
		s := items[0].state
		if r.TransactionID != uuid.Nil {
			s.settledReceipts = append(s.settledReceipts, r.TransactionID)
		}
		if r.Month == current && r.TransactionID != uuid.Nil {
			s.currentReceipts = append(s.currentReceipts, receiptBooking{r.BookingDate, left.RatString(), r.SourceIban})
		}
	}
	for len(items) > 0 && left.Sign() > 0 && items[0].date.Format("2006-01") <= r.Month {
		d := items[0]
		if left.Cmp(d.remaining) < 0 {
			d.remaining.Sub(d.remaining, left)
			break
		}
		left.Sub(left, d.remaining)
		items = items[1:]
	}
	if len(items) == 0 {
		delete(groups, k)
	} else {
		groups[k] = items
	}
}

func (groups openContributions) finish(states []State, today time.Time) {
	current := today.Format("2006-01")
	for _, items := range groups {
		for _, d := range items {
			s := d.state
			if d.date.Format("2006-01") == current {
				s.Outstanding.Set(d.remaining)
			} else {
				s.Arrears.Add(s.Arrears, d.remaining)
			}
			s.Late = s.Late || d.date.Before(today)
		}
	}
	for i := range states {
		s := &states[i]
		if s.Outstanding.Sign() == 0 && s.NextDue().Format("2006-01") == current {
			s.steps++
		}
	}
}

// prepareIncome edits the active period and keeps the latest terms for later changes.
func prepareIncome(ctx context.Context, q *sqlcgen.Queries, id, space uuid.UUID, t *Terms, today time.Time, contribution bool) error {
	old, err := q.IncomeBounds(ctx, id)
	if db.IsNoRows(err) {
		return fault.NotFound
	}
	if err != nil {
		return err
	}
	if t.StartEdit == nil {
		t.StartEdit = &old.StartsOn
	}
	if t.EndEdit == nil {
		t.EndEdit = &old.EndsOn
	}
	periods, err := q.IncomePeriods(ctx, &id)
	if err != nil {
		return err
	}
	if contribution && (len(periods) > 0 || value(t.StartEdit) != "" || value(t.EndEdit) != "") {
		return fault.Invalid
	}
	for _, p := range periods {
		if p.UntilOn > today.Format(time.DateOnly) {
			if err := changed(q.UpdateIncomePeriod(ctx, sqlcgen.UpdateIncomePeriodParams{
				ID: p.ID, SpaceID: space, AccountID: t.AccountID, Amount: t.Amount, Currency: t.Currency,
				BillingInterval: string(t.Interval), IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit),
				DueOn: t.Due.Format(time.DateOnly), CounterpartyName: t.Party.Name, CounterpartyIban: t.Party.IBAN,
			})); err != nil {
				return err
			}
			t.AccountID, t.Amount, t.Currency = old.AccountID, old.Amount, old.Currency
			t.Interval, t.IntervalCount, t.IntervalUnit = Interval(old.BillingInterval), value(old.IntervalCount), value(old.IntervalUnit)
			t.Party = Party{Name: old.CounterpartyName, IBAN: old.CounterpartyIban}
			t.Due, err = parseDay(old.DueOn)
			return err
		}
	}
	return nil
}

const (
	maxFutureYears  = 20
	maxPeriods      = 2000
	maxSpacePeriods = maxContracts * 120
)

// The caller holds the space lock across the count and the inserts.
func historyRoom(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, added int) error {
	if added == 0 {
		return nil
	}
	count, err := q.CountPatternHistory(ctx, space)
	if err != nil {
		return fmt.Errorf("count previous terms: %w", err)
	}
	if count+int64(added) > maxSpacePeriods {
		return fault.LimitReached
	}
	return nil
}

func saveDates(ctx context.Context, q *sqlcgen.Queries, id, space uuid.UUID, t *Terms, today time.Time) error {
	latest := AddMonths(today, 12*maxFutureYears)
	start, end := value(t.StartEdit), value(t.EndEdit)
	for i, date := range []string{start, end} {
		if date != "" {
			day, err := parseDay(date)
			if err != nil || !validDay(day) || day.After(latest) {
				return fault.Invalid
			}
			if i == 0 {
				t.Starts = day
			} else {
				t.Ends = day
			}
		}
	}
	if end != "" && start > end || len(t.Changes) > 120 {
		return fault.Invalid
	}
	if err := q.SetIncomeBounds(ctx, sqlcgen.SetIncomeBoundsParams{ID: id, StartsOn: start, EndsOn: end}); err != nil {
		return err
	}
	if len(t.Changes) == 0 {
		return nil
	}
	periods, err := q.IncomePeriods(ctx, &id)
	if err != nil {
		return err
	}
	added := 0
	for _, change := range t.Changes {
		if _, exists := slices.BinarySearchFunc(periods, change.Effective.Format(time.DateOnly), comparePeriod); !exists {
			added++
		}
	}
	if len(periods)+added > maxPeriods {
		return fault.LimitReached
	}
	if err := historyRoom(ctx, q, space, added); err != nil {
		return err
	}
	slices.SortFunc(t.Changes, func(a, b AmountChange) int { return a.Effective.Compare(b.Effective) })
	for i, change := range t.Changes {
		if !validDay(change.Effective) || change.Effective.After(latest) || i > 0 && change.Effective.Equal(t.Changes[i-1].Effective) || !amountPattern.MatchString(change.Amount) || rat(change.Amount).Sign() <= 0 {
			return fault.Invalid
		}
		day := change.Effective.Format(time.DateOnly)
		index, boundary := slices.BinarySearchFunc(periods, day, comparePeriod)
		if boundary {
			index++
		}
		if index < len(periods) {
			p := periods[index]
			if !boundary {
				if err := q.SplitIncomePeriod(ctx, sqlcgen.SplitIncomePeriodParams{Target: id, ID: p.ID, Boundary: day}); err != nil {
					return err
				}
			}
			if err := q.SetPeriodAmount(ctx, sqlcgen.SetPeriodAmountParams{ID: p.ID, Amount: change.Amount}); err != nil {
				return err
			}
			continue
		}
		if !boundary {
			if err := q.SavePattern(ctx, sqlcgen.SavePatternParams{SpaceID: space, RecurringIncomeID: &id, UntilOn: day, AccountID: t.AccountID, Amount: t.Amount, Currency: t.Currency, CounterpartyName: t.Party.Name, CounterpartyIban: t.Party.IBAN, DueOn: t.Due.Format(time.DateOnly), BillingInterval: string(t.Interval), IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit)}); err != nil {
				return err
			}
		}
		t.Amount = change.Amount
		if err := q.SetLastAmount(ctx, sqlcgen.SetLastAmountParams{ID: id, Amount: t.Amount}); err != nil {
			return err
		}
	}
	return nil
}

func comparePeriod(p sqlcgen.IncomePeriodsRow, d string) int { return strings.Compare(p.UntilOn, d) }
