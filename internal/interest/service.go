// SPDX-License-Identifier: Elastic-2.0

package interest

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

const (
	maxTermsPerAccount = 100
	minYear            = 1900
	maxYear            = 2200
)

var (
	ratePattern   = regexp.MustCompile(`^-?[0-9]{1,2}(\.[0-9]{1,4})?$`)
	amountPattern = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,4})?$`)
)

// Service reads and changes interest terms of accounts.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// New builds a Service. now is the clock, time.Now when nil.
func New(pool *pgxpool.Pool, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, now: now}
}

func (s *Service) today() time.Time { return utcDay(s.now()) }

// Input is what a person enters for an interest term.
type Input struct {
	ValidFrom   string
	Rate        string
	Payout      string
	EndsOn      *string
	AmountLimit *string
	BaseRate    *string
}

// StoredTerm is a term formatted for the API, newest first.
type StoredTerm struct {
	ID          uuid.UUID
	ValidFrom   string
	Rate        string
	Payout      string
	EndsOn      *string
	AmountLimit *string
	BaseRate    *string
}

// ViewCurrent is the rate in force today formatted for the API.
type ViewCurrent struct {
	TermID      uuid.UUID
	Rate        string
	Payout      string
	ValidFrom   string
	EndsOn      *string
	AmountLimit *string
	BaseRate    *string
}

// ViewYear is the yearly estimate formatted for the API.
type ViewYear struct {
	From     string
	Earned   string
	Expected string
}

// ViewSuggestion is the calculated suggestion formatted for the API.
type ViewSuggestion struct {
	Rate      string
	Payout    string
	ValidFrom string
	Payments  int
}

// AccountView is the response of GET /v1/accounts/{id}/interest and of Create/Update.
type AccountView struct {
	Payouts    []PayoutEstimate
	Terms      []StoredTerm
	Current    *ViewCurrent
	Year       *ViewYear
	Suggestion *ViewSuggestion
}

// PayoutEstimate totals future payments through December for one scope.
type PayoutEstimate struct{ Scope, Gross, Tax, Net string }

type parsedInput struct {
	validFrom  time.Time
	endsOn     *time.Time
	validFromS string
	rateS      string
	payout     string
	endsOnS    *string
	amountLimS *string
	baseRateS  *string
}

func parseDay(s string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil || d.Year() < minYear || d.Year() > maxYear {
		return time.Time{}, false
	}
	return d, true
}

func checkInput(kind string, in Input) (parsedInput, error) {
	vf, ok := parseDay(in.ValidFrom)
	if !ok || !ratePattern.MatchString(in.Rate) {
		return parsedInput{}, fault.Invalid
	}
	if _, ok := new(big.Rat).SetString(in.Rate); !ok {
		return parsedInput{}, fault.Invalid
	}
	out := parsedInput{
		validFrom:  vf,
		validFromS: vf.Format(time.DateOnly),
		rateS:      in.Rate,
		payout:     in.Payout,
	}
	switch kind {
	case KindSavings:
		if in.Payout != PayoutMonthly && in.Payout != PayoutQuarterly && in.Payout != PayoutYearly {
			return parsedInput{}, fault.Invalid
		}
		if in.EndsOn != nil {
			eo, ok := parseDay(*in.EndsOn)
			if !ok || eo.Before(vf) {
				return parsedInput{}, fault.Invalid
			}
			out.endsOn = &eo
			s := eo.Format(time.DateOnly)
			out.endsOnS = &s
		}
		if in.AmountLimit != nil {
			if !amountPattern.MatchString(*in.AmountLimit) {
				return parsedInput{}, fault.Invalid
			}
			al, ok := new(big.Rat).SetString(*in.AmountLimit)
			if !ok || al.Sign() <= 0 {
				return parsedInput{}, fault.Invalid
			}
			s := *in.AmountLimit
			out.amountLimS = &s
		}
		if in.BaseRate != nil {
			if in.EndsOn == nil && in.AmountLimit == nil {
				return parsedInput{}, fault.Invalid
			}
			if !ratePattern.MatchString(*in.BaseRate) {
				return parsedInput{}, fault.Invalid
			}
			if _, ok := new(big.Rat).SetString(*in.BaseRate); !ok {
				return parsedInput{}, fault.Invalid
			}
			s := *in.BaseRate
			out.baseRateS = &s
		}
	case KindFixedTerm:
		if in.Payout != PayoutYearly && in.Payout != PayoutAtEnd {
			return parsedInput{}, fault.Invalid
		}
		if in.EndsOn == nil || in.AmountLimit != nil || in.BaseRate != nil {
			return parsedInput{}, fault.Invalid
		}
		eo, ok := parseDay(*in.EndsOn)
		if !ok || !eo.After(vf) {
			return parsedInput{}, fault.Invalid
		}
		out.endsOn = &eo
		s := eo.Format(time.DateOnly)
		out.endsOnS = &s
	default:
		return parsedInput{}, fault.Invalid
	}
	return out, nil
}

func checkOverlap(kind string, existing []Term, skipID uuid.UUID, in parsedInput) error {
	for _, t := range existing {
		if t.ID == skipID {
			continue
		}
		if kind == KindSavings {
			if t.ValidFrom.Equal(in.validFrom) {
				return fault.InterestTermOverlaps
			}
		} else if kind == KindFixedTerm && t.EndsOn != nil && in.endsOn != nil {
			// Half-open [ValidFrom, EndsOn) overlap check; touching endpoints are allowed.
			if in.validFrom.Before(*t.EndsOn) && t.ValidFrom.Before(*in.endsOn) {
				return fault.InterestTermOverlaps
			}
		}
	}
	return nil
}

// Get returns the interest view of an account visible to userID.
func (s *Service) Get(ctx context.Context, userID, accountID uuid.UUID) (out AccountView, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		out, err = s.read(ctx, q, userID, accountID)
		return err
	})
	return out, err
}

// Create adds an interest term to an account managed by userID.
func (s *Service) Create(ctx context.Context, userID, accountID uuid.UUID, in Input) (out AccountView, err error) {
	id := uuid.Must(uuid.NewV7())
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		acct, err := account.LockManaged(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		if acct.Kind != KindSavings && acct.Kind != KindFixedTerm {
			return fault.Invalid
		}
		acctRows, err := db.ListAccounts(ctx, q, sqlcgen.ListAccountsParams{UserID: userID, ID: &accountID})
		if err != nil {
			return fmt.Errorf("read the account: %w", err)
		}
		if len(acctRows) != 1 {
			return fault.Invalid
		}
		parsed, err := checkInput(acct.Kind, in)
		if err != nil {
			return err
		}
		count, err := q.CountInterestTerms(ctx, accountID)
		if err != nil {
			return fmt.Errorf("count the interest terms: %w", err)
		}
		if count >= maxTermsPerAccount {
			return fault.LimitReached
		}
		existing, err := loadTerms(ctx, q, userID, accountID, acct.Kind)
		if err != nil {
			return err
		}
		if err := checkOverlap(acct.Kind, existing, uuid.Nil, parsed); err != nil {
			return err
		}
		if err := q.InsertInterestTerm(ctx, sqlcgen.InsertInterestTermParams{
			ID: id, SpaceID: acct.SpaceID, AccountID: accountID, Kind: acct.Kind,
			ValidFrom: parsed.validFromS, Rate: parsed.rateS, Payout: parsed.payout,
			EndsOn: parsed.endsOnS, AmountLimit: parsed.amountLimS, BaseRate: parsed.baseRateS,
		}); err != nil {
			if db.IsUniqueViolation(err) {
				return fault.InterestTermOverlaps
			}
			return fmt.Errorf("insert the interest term: %w", err)
		}
		if err := events.Announce(ctx, q, userID); err != nil {
			return err
		}
		out, err = s.read(ctx, q, userID, accountID)
		return err
	})
	return out, err
}

// Update replaces a stored interest term of an account managed by userID.
func (s *Service) Update(ctx context.Context, userID, accountID, termID uuid.UUID, in Input) (out AccountView, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		acct, err := account.LockManaged(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		if acct.Kind != KindSavings && acct.Kind != KindFixedTerm {
			return fault.Invalid
		}
		acctRows, err := db.ListAccounts(ctx, q, sqlcgen.ListAccountsParams{UserID: userID, ID: &accountID})
		if err != nil {
			return fmt.Errorf("read the account: %w", err)
		}
		if len(acctRows) != 1 {
			return fault.Invalid
		}
		parsed, err := checkInput(acct.Kind, in)
		if err != nil {
			return err
		}
		existing, err := loadTerms(ctx, q, userID, accountID, acct.Kind)
		if err != nil {
			return err
		}
		found := false
		for _, t := range existing {
			if t.ID == termID {
				found = true
				break
			}
		}
		if !found {
			return fault.NotFound
		}
		if err := checkOverlap(acct.Kind, existing, termID, parsed); err != nil {
			return err
		}
		n, err := q.UpdateInterestTerm(ctx, sqlcgen.UpdateInterestTermParams{
			ID: termID, AccountID: accountID, Kind: acct.Kind,
			ValidFrom: parsed.validFromS, Rate: parsed.rateS, Payout: parsed.payout,
			EndsOn: parsed.endsOnS, AmountLimit: parsed.amountLimS, BaseRate: parsed.baseRateS,
		})
		if err != nil {
			if db.IsUniqueViolation(err) {
				return fault.InterestTermOverlaps
			}
			return fmt.Errorf("update the interest term: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		if err := events.Announce(ctx, q, userID); err != nil {
			return err
		}
		out, err = s.read(ctx, q, userID, accountID)
		return err
	})
	return out, err
}

// Delete removes a stored interest term of an account managed by userID.
func (s *Service) Delete(ctx context.Context, userID, accountID, termID uuid.UUID) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		acct, err := account.LockManaged(ctx, q, userID, accountID)
		if err != nil {
			return err
		}
		n, err := q.DeleteInterestTerm(ctx, sqlcgen.DeleteInterestTermParams{
			ID: termID, AccountID: accountID, Kind: acct.Kind,
		})
		if err != nil {
			return fmt.Errorf("delete the interest term: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Announce(ctx, q, userID)
	})
}

func loadTerms(ctx context.Context, q *sqlcgen.Queries, userID, accountID uuid.UUID, kind string) ([]Term, error) {
	rows, err := q.ListInterestTerms(ctx, sqlcgen.ListInterestTermsParams{
		UserID: userID, AccountID: &accountID, Kind: &kind,
	})
	if err != nil {
		return nil, fmt.Errorf("list the interest terms: %w", err)
	}
	out := make([]Term, 0, len(rows))
	for _, r := range rows {
		t, err := termFromRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Service) read(ctx context.Context, q *sqlcgen.Queries, userID, accountID uuid.UUID) (AccountView, error) {
	acctRows, err := db.ListAccounts(ctx, q, sqlcgen.ListAccountsParams{UserID: userID, ID: &accountID})
	if err != nil {
		return AccountView{}, fmt.Errorf("read the account: %w", err)
	}
	if len(acctRows) == 0 {
		return AccountView{}, fault.NotFound
	}
	out := AccountView{Terms: []StoredTerm{}}
	// Multi-currency or unsupported account kind returns an empty view.
	if len(acctRows) != 1 {
		return out, nil
	}
	acct := acctRows[0]
	if acct.Kind != KindSavings && acct.Kind != KindFixedTerm {
		return out, nil
	}

	termRows, err := q.ListInterestTerms(ctx, sqlcgen.ListInterestTermsParams{
		UserID: userID, AccountID: &accountID, Kind: &acct.Kind,
	})
	if err != nil {
		return AccountView{}, fmt.Errorf("list the interest terms: %w", err)
	}
	terms := make([]Term, 0, len(termRows))
	for _, r := range termRows {
		t, err := termFromRow(r)
		if err != nil {
			return AccountView{}, err
		}
		terms = append(terms, t)
		out.Terms = append(out.Terms, storedFromRow(r))
	}

	today := s.today()
	current := CurrentRate(acct.Kind, terms, today)
	if current != nil {
		out.Current = viewCurrent(current)
	}

	var todayBalance *big.Rat
	if acct.Balance != "" {
		b, ok := new(big.Rat).SetString(acct.Balance)
		if !ok {
			return AccountView{}, fmt.Errorf("parse account balance")
		}
		todayBalance = b
	}

	var dailyBalances map[time.Time]*big.Rat
	var bookings []Booking
	if acct.Kind == KindSavings {
		cutoff := contract.AddMonths(today, -40)
		bRows, err := q.ListInterestBookings(ctx, sqlcgen.ListInterestBookingsParams{
			AccountIds: []uuid.UUID{accountID},
			Since:      cutoff.Format(time.DateOnly),
		})
		if err != nil {
			return AccountView{}, fmt.Errorf("list interest bookings: %w", err)
		}
		var earliestBooking time.Time
		for _, br := range bRows {
			if br.Currency != acct.Currency {
				continue
			}
			day, err := time.Parse(time.DateOnly, br.BookingDate)
			if err != nil {
				return AccountView{}, fmt.Errorf("parse booking date: %w", err)
			}
			amt, ok := new(big.Rat).SetString(br.Amount)
			if !ok {
				return AccountView{}, fmt.Errorf("parse booking amount")
			}
			bookings = append(bookings, Booking{Day: day, Amount: amt})
			if earliestBooking.IsZero() || day.Before(earliestBooking) {
				earliestBooking = day
			}
		}

		needBalances := len(terms) > 0 || len(bookings) >= 2
		if needBalances {
			fromDay := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
			if len(bookings) >= 2 {
				bStart := periodBoundary(earliestBooking).AddDate(0, 0, 1)
				if bStart.Before(fromDay) {
					fromDay = bStart
				}
			}
			if fromDay.After(today) {
				fromDay = today
			}
			dRows, err := q.ListDailyBalances(ctx, sqlcgen.ListDailyBalancesParams{
				AccountIds: []uuid.UUID{accountID},
				FromDay:    fromDay.Format(time.DateOnly),
				ToDay:      today.Format(time.DateOnly),
			})
			if err != nil {
				return AccountView{}, fmt.Errorf("list daily balances: %w", err)
			}
			dailyBalances = make(map[time.Time]*big.Rat, len(dRows))
			for _, dr := range dRows {
				if dr.Currency != acct.Currency {
					continue
				}
				day, err := time.Parse(time.DateOnly, dr.Day)
				if err != nil {
					return AccountView{}, fmt.Errorf("parse balance day: %w", err)
				}
				bal, ok := new(big.Rat).SetString(dr.Balance)
				if !ok {
					return AccountView{}, fmt.Errorf("parse daily balance")
				}
				dailyBalances[day] = bal
			}
		}
	}

	if acct.Currency == "EUR" && len(terms) > 0 && todayBalance != nil {
		rows, err := db.ListAccounts(ctx, q, sqlcgen.ListAccountsParams{UserID: userID})
		if err != nil {
			return AccountView{}, fmt.Errorf("read accounts for interest: %w", err)
		}
		loaded, err := Load(ctx, q, userID, rows, today)
		if err != nil {
			return AccountView{}, err
		}
		for _, scope := range []string{"personal", "household"} {
			if payments, ok := loaded.NetPayments(scope, accountID, endOfYear(today)); ok {
				net, tax := new(big.Rat), new(big.Rat)
				for _, p := range payments {
					net.Add(net, p.Interest)
					tax.Add(tax, p.Tax)
				}
				out.Payouts = append(out.Payouts, PayoutEstimate{scope, new(big.Rat).Add(net, tax).FloatString(2), tax.FloatString(2), net.FloatString(2)})
			}
		}
	}
	if yr := YearEstimate(acct.Kind, terms, dailyBalances, todayBalance, today); yr != nil {
		out.Year = &ViewYear{
			From:     yr.From.Format(time.DateOnly),
			Earned:   yr.Earned.FloatString(2),
			Expected: yr.Expected.FloatString(2),
		}
	}
	if acct.Kind == KindSavings {
		if sug := Suggest(bookings, dailyBalances, current, today); sug != nil {
			out.Suggestion = &ViewSuggestion{
				Rate:      trimDecimal(sug.Rate),
				Payout:    sug.Payout,
				ValidFrom: sug.ValidFrom.Format(time.DateOnly),
				Payments:  sug.Payments,
			}
		}
	}
	return out, nil
}

func storedFromRow(r sqlcgen.ListInterestTermsRow) StoredTerm {
	st := StoredTerm{
		ID:        r.ID,
		ValidFrom: r.ValidFrom,
		Rate:      r.Rate,
		Payout:    r.Payout,
	}
	if r.EndsOn != "" {
		s := r.EndsOn
		st.EndsOn = &s
	}
	if r.AmountLimit != "" {
		s := r.AmountLimit
		st.AmountLimit = &s
	}
	if r.BaseRate != "" {
		s := r.BaseRate
		st.BaseRate = &s
	}
	return st
}

func viewCurrent(c *Current) *ViewCurrent {
	out := &ViewCurrent{
		TermID:    c.TermID,
		Rate:      trimDecimal(c.Rate),
		Payout:    c.Payout,
		ValidFrom: c.ValidFrom.Format(time.DateOnly),
	}
	if c.EndsOn != nil {
		s := c.EndsOn.Format(time.DateOnly)
		out.EndsOn = &s
	}
	if c.AmountLimit != nil {
		s := trimDecimal(c.AmountLimit)
		out.AmountLimit = &s
	}
	if c.BaseRate != nil {
		s := trimDecimal(c.BaseRate)
		out.BaseRate = &s
	}
	return out
}

// trimDecimal formats r with up to 4 decimals, trimming trailing fractional zeros.
func trimDecimal(r *big.Rat) string {
	s := r.FloatString(4)
	i := len(s)
	for i > 0 && s[i-1] == '0' {
		i--
	}
	if i > 0 && s[i-1] == '.' {
		i--
	}
	return s[:i]
}

// TaxSettings contains the values a member can change for one space.
type TaxSettings struct {
	Enabled                                   bool
	Rate, AnnualAllowance, RemainingAllowance string
	RemainingYear                             int
}

var (
	taxRate   = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,4})?$`)
	allowance = regexp.MustCompile(`^[0-9]{1,17}(\.[0-9]{1,2})?$`)
)

func decimal(s string) *big.Rat {
	r, _ := new(big.Rat).SetString(s)
	return r
}

func (v TaxSettings) valid(year int) bool {
	return v.RemainingYear == year && taxRate.MatchString(v.Rate) && decimal(v.Rate).Cmp(big.NewRat(100, 1)) <= 0 &&
		allowance.MatchString(v.AnnualAllowance) && allowance.MatchString(v.RemainingAllowance) &&
		decimal(v.RemainingAllowance).Cmp(decimal(v.AnnualAllowance)) <= 0
}

func effective(row sqlcgen.ListInterestTaxSettingsRow, year int) TaxSettings {
	if int(row.RemainingYear) != year {
		row.RemainingAllowance = row.AnnualAllowance
	}
	return TaxSettings{row.Enabled, row.Rate, row.AnnualAllowance, row.RemainingAllowance, year}
}

// Tax reads or replaces a member's settings. The membership query includes spaces with no saved settings.
func (s *Service) Tax(ctx context.Context, userID, spaceID uuid.UUID, input *TaxSettings) (out TaxSettings, err error) {
	year := s.today().Year()
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := q.ListInterestTaxSettings(ctx, userID)
		if err != nil {
			return fmt.Errorf("read interest tax settings: %w", err)
		}
		for _, row := range rows {
			if row.SpaceID != spaceID {
				continue
			}
			out = effective(row, year)
			if input == nil {
				return nil
			}
			if year < 1 || year > 9999 || !input.valid(year) {
				return fault.Invalid
			}
			out = *input
			if err := q.SetInterestTaxSettings(ctx, sqlcgen.SetInterestTaxSettingsParams{
				ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, Enabled: out.Enabled, Rate: out.Rate, AnnualAllowance: out.AnnualAllowance, RemainingAllowance: out.RemainingAllowance, RemainingYear: int32(year),
			}); err != nil {
				return fmt.Errorf("save interest tax settings: %w", err)
			}
			return nil
		}
		return fault.NotFound
	})
	return out, err
}
