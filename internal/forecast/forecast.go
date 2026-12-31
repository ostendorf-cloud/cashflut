// SPDX-License-Identifier: Elastic-2.0

// Package forecast estimates how the liquid money of a person or a household develops over the next
// months, and whether what usually remains is enough for the savings goals. Nothing is stored.
package forecast

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/interest"
)

// The views.
const (
	Person    = "person"
	Household = "household"
)

const (
	// history is how many full months the averages cover at most, and minMonths the fewest.
	history   = 12
	minMonths = 3
)

// kinds are the accounts of liquid money.
var kinds = []string{"current", "savings", "cash", "card"}

var errNumber = errors.New("read a number")

// Service computes forecasts.
type Service struct {
	pool      *pgxpool.Pool
	contracts *contract.Service
	now       func() time.Time
}

// New builds a Service. now is the clock, time.Now when nil.
func New(pool *pgxpool.Pool, contracts *contract.Service, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, contracts: contracts, now: now}
}

// Forecast is the one of a view. Every amount is a decimal with two digits.
type Forecast struct {
	Excluded      int64
	MissingInputs bool
	View          string
	Today         time.Time
	Currencies    []Currency
}

// Currency is the forecast of one currency.
type Currency struct {
	Receipts, Payments []contract.Payment
	SuggestIncome      bool
	ReceiptsPerMonth   string
	AfterTax           bool
	EstimatedTax       string
	Currency           string
	// Balance is empty when no account has a known balance.
	Balance                     string
	AccountsMissing, FullMonths int
	// Usual is nil and Months is empty without enough history.
	Usual  *Usual
	Months []Month
	// Interest is the sum over the shown months, or empty when no counted account has a rate.
	Interest string
	// LeftPerMonth, GoalsPerMonth and GoalsState are empty without enough history, the last two also
	// without a goal that needs an amount per month.
	LeftPerMonth, GoalsPerMonth, GoalsState string
}

// Usual is what usually changes the balance per month.
type Usual struct{ Income, Spending, Saved, Moved, Contracts, Costs string }

// Month is the balance expected at the end of a month, as "2006-01".
type Month struct {
	Receipts                                                string
	EstimatedTax                                            string
	Month, Amount, Low, High, Contracts, Interest, Deposits string
}

// counted are the accounts of one currency.
type counted struct {
	balance *big.Rat
	missing int
}

// data is what one read of the database returns.
type data struct {
	incomplete  bool
	interestIDs []uuid.UUID
	afterTax    bool
	currencies  map[string]*counted
	// eligible holds the accounts with known balances for each currency.
	eligible map[goal.AccountKey]bool
	flows    map[string]sqlcgen.ListUsualFlowsRow
	// needs are the amounts per month of the goals, by currency.
	needs map[string]*big.Rat
	// interestEvents are projected interest and returning deposits per currency.
	interestEvents map[string][]interestEvent
	// hasRate marks currencies with at least one counted account that has an active or paying rate.
	hasRate map[string]bool
}

func number(text string) (*big.Rat, error) {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, errNumber
	}
	return r, nil
}

// numbers reads several decimals.
func numbers(texts ...string) ([]*big.Rat, error) {
	out := make([]*big.Rat, len(texts))
	for i, text := range texts {
		var err error
		if out[i], err = number(text); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// accounts picks the ones of liquid money in a view and adds up their balances. It returns the IDs of
// those with a known balance.
func accounts(view string, all map[goal.AccountKey]sqlcgen.ListAccountsRow, eligible map[goal.AccountKey]bool) (map[string]*counted, []string, error) {
	// Never nil: the database reads a missing list as one that matches nothing.
	units := []string{}
	out := map[string]*counted{}
	for _, id := range slices.SortedFunc(maps.Keys(all), func(a, b goal.AccountKey) int { return slices.Compare(a.ID[:], b.ID[:]) }) {
		a := all[id]
		if !slices.Contains(kinds, a.Kind) || view == Household && a.SpaceKind != Household {
			continue
		}
		balance := a.Balance
		if view == Person {
			share, err := number(a.MySharePercent)
			if err != nil {
				return nil, nil, err
			}
			if share.Sign() == 0 {
				continue
			}
			balance = a.MyBalance
		}
		c := out[a.Currency]
		if c == nil {
			c = &counted{}
			out[a.Currency] = c
		}
		if balance == "" {
			c.missing++
			continue
		}
		amount, err := number(balance)
		if err != nil {
			return nil, nil, err
		}
		if c.balance == nil {
			c.balance = new(big.Rat)
		}
		c.balance.Add(c.balance, amount)
		eligible[id] = true
		units = append(units, id.ID.String()+"/"+id.Currency)
	}
	return out, units, nil
}

func (s *Service) read(ctx context.Context, userID uuid.UUID, view string, today time.Time, paidIDs []uuid.UUID, reportEUR bool) (out data, err error) {
	until := firstOfMonth(today).AddDate(0, horizon+1, -1)
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		accountRows, err := db.ReportAccounts(ctx, q, userID)
		if err != nil {
			return fmt.Errorf("list the accounts: %w", err)
		}
		all := goal.IndexAccounts(accountRows)
		eligible := map[goal.AccountKey]bool{}
		currencies, units, err := accounts(view, all, eligible)
		if err != nil {
			return err
		}
		rates, err := interest.Load(ctx, q, userID, accountRows, today)
		if err != nil {
			return err
		}

		out = data{
			currencies:     currencies,
			eligible:       eligible,
			flows:          map[string]sqlcgen.ListUsualFlowsRow{},
			needs:          map[string]*big.Rat{},
			interestEvents: map[string][]interestEvent{},
			hasRate:        map[string]bool{},
		}

		// Collect interest events and accounts whose past interest bookings should be excluded.
		interestAcctIDs := []uuid.UUID{}
		depositCurrencies := map[string]bool{}
		hundred := big.NewRat(100, 1)

		for _, key := range slices.SortedFunc(maps.Keys(all), func(a, b goal.AccountKey) int { return slices.Compare(a.ID[:], b.ID[:]) }) {
			a := all[key]
			if view == Household && a.SpaceKind != Household {
				continue
			}
			share := hundred
			if view == Person {
				var err error
				share, err = number(a.MySharePercent)
				if err != nil {
					return err
				}
				if share.Sign() == 0 {
					continue
				}
			}
			isLiquidSavings := a.Kind == interest.KindSavings && eligible[key]
			isVisibleDeposit := a.Kind == interest.KindFixedTerm && a.Balance != "" && currencies[a.Currency] != nil
			if isLiquidSavings && rates.Current(a.ID) != nil {
				interestAcctIDs = append(interestAcctIDs, a.ID)
			}
			if isVisibleDeposit && rates.DepositStillPays(a.ID) {
				depositCurrencies[a.Currency] = true
			}
			if !isLiquidSavings && !isVisibleDeposit {
				continue
			}
			if !rates.HasRateForHorizon(a.ID, until) {
				continue
			}
			out.hasRate[a.Currency] = true
			scope := "personal"
			if view == Household {
				scope = Household
			}
			scoped, enabled := rates.NetPayments(scope, a.ID, until)
			if enabled {
				out.afterTax = true
			} else {
				for _, p := range rates.Payments(a.ID, until) {
					p.Interest = interest.Round2(new(big.Rat).Quo(new(big.Rat).Mul(p.Interest, share), hundred))
					scoped = append(scoped, interest.ScopedPayment{Payment: p})
				}
			}
			for _, p := range scoped {
				ev := interestEvent{
					day:      p.Day,
					interest: p.Interest, tax: p.Tax,
				}
				if p.Principal != nil {
					ev.deposit = interest.Round2(new(big.Rat).Quo(new(big.Rat).Mul(p.Principal, share), hundred))
				}
				out.interestEvents[a.Currency] = append(out.interestEvents[a.Currency], ev)
			}
		}

		// When a deposit in a currency still pays interest, exclude interest bookings on current
		// accounts in that currency as well, because fixed-term deposits pay there.
		if len(depositCurrencies) > 0 {
			for key := range eligible {
				a := all[key]
				if a.Kind == "current" && depositCurrencies[a.Currency] {
					interestAcctIDs = append(interestAcctIDs, a.ID)
				}
			}
		}

		excludedIDs := append([]uuid.UUID{}, paidIDs...)
		if len(interestAcctIDs) > 0 {
			slices.SortFunc(interestAcctIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
			interestAcctIDs = slices.Compact(interestAcctIDs)
			since := firstOfMonth(today).AddDate(0, -history, 0)
			bookings, err := q.ListInterestBookings(ctx, sqlcgen.ListInterestBookingsParams{
				AccountIds: interestAcctIDs,
				Since:      since.Format(time.DateOnly),
			})
			if err != nil {
				return fmt.Errorf("read the interest bookings: %w", err)
			}
			for _, b := range bookings {
				account := all[goal.AccountKey{ID: b.AccountID, Currency: b.Currency}]
				if account.Kind == "current" && !depositCurrencies[b.Currency] {
					continue
				}
				out.interestIDs = append(out.interestIDs, b.ID)
				excludedIDs = append(excludedIDs, b.ID)
			}
		}

		slices.SortFunc(excludedIDs, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		excludedIDs = slices.Compact(excludedIDs)
		flows, err := q.ListUsualFlows(ctx, sqlcgen.ListUsualFlowsParams{
			ReportEur: reportEUR, Today: today.Format(time.DateOnly), View: view, UserID: userID, AccountUnits: units, ExcludedIds: excludedIDs,
		})
		if err != nil {
			return fmt.Errorf("read the usual flows: %w", err)
		}
		for _, row := range flows {
			out.flows[row.Currency] = row
		}
		goals, err := q.ListGoals(ctx, sqlcgen.ListGoalsParams{UserID: userID, MaxRows: goal.MaxRows})
		if err != nil {
			return fmt.Errorf("read the goals: %w", err)
		}
		needs := map[string][]string{}
		for _, row := range goals {
			// The view of a person counts the goals of the personal space only.
			if (row.SpaceKind == Household) != (view == Household) {
				continue
			}
			g := goal.Figures(row, all, rates, today)
			if g.PerMonth == "" {
				continue
			}
			amount, err := number(g.PerMonth)
			if err != nil {
				return err
			}
			if amount.Sign() == 0 {
				continue
			}
			if reportEUR {
				needs[g.Currency] = append(needs[g.Currency], g.PerMonth)
				continue
			}
			if out.needs[g.Currency] == nil {
				out.needs[g.Currency] = new(big.Rat)
			}
			out.needs[g.Currency].Add(out.needs[g.Currency], amount)
		}
		if reportEUR {
			return out.combine(ctx, q, today, view, all, needs)
		}
		return nil
	})
	return out, err
}

// currency puts the forecast of one currency together.
func (d data) currency(code string, today time.Time, payments, receipts []contract.Payment) (Currency, error) {
	c := d.currencies[code]
	out := Currency{EstimatedTax: "0.00", Currency: code, AccountsMissing: c.missing, Months: []Month{}}
	if c.balance == nil {
		return out, nil
	}
	out.Balance = c.balance.FloatString(2)
	flow, ok := d.flows[code]
	if !ok {
		return out, nil
	}
	out.FullMonths = int(flow.FullMonths)
	if out.FullMonths < minMonths {
		return out, nil
	}
	n, err := numbers(flow.Net, flow.Rest, flow.Variance, flow.Income, flow.Spending, flow.Saved, flow.Moved)
	if err != nil {
		return out, err
	}
	net, rest, variance, income, spending, saved, moved := n[0], n[1], n[2], n[3], n[4], n[5], n[6]
	average := perMonth(receipts, today, true)
	out.Receipts, out.Payments = receipts, payments
	out.ReceiptsPerMonth = average.FloatString(2)
	costs := perMonth(payments, today, false)
	out.Usual = &Usual{
		Costs:  costs.FloatString(2),
		Income: income.FloatString(2), Spending: spending.FloatString(2), Saved: saved.FloatString(2),
		Moved: moved.FloatString(2), Contracts: perMonth(payments, today, true).FloatString(2),
	}
	totalTax := new(big.Rat)
	totalInterest := new(big.Rat)
	for _, p := range (course{
		today: today, balance: c.balance, net: net, rest: rest, variance: variance,
		payments: payments, receipts: receipts, interest: d.interestEvents[code],
	}).points() {
		totalTax.Add(totalTax, p.tax)
		totalInterest.Add(totalInterest, p.interest)
		out.Months = append(out.Months, Month{
			Receipts: p.receipts.FloatString(2), Month: p.month.Format("2006-01"), Amount: p.amount.FloatString(2), Low: p.low.FloatString(2),
			High: p.high.FloatString(2), Contracts: p.contracts.FloatString(2),
			EstimatedTax: p.tax.FloatString(2), Interest: p.interest.FloatString(2), Deposits: p.deposits.FloatString(2),
		})
	}
	if d.hasRate[code] {
		out.AfterTax = code == "EUR" && d.afterTax
		out.EstimatedTax = totalTax.FloatString(2)
		out.Interest = totalInterest.FloatString(2)
	}
	remains := left(new(big.Rat).Add(income, average), spending, moved, costs)
	out.LeftPerMonth = remains.FloatString(2)
	if need := d.needs[code]; need != nil {
		out.GoalsPerMonth, out.GoalsState = need.FloatString(2), verdict(need, remains)
	}
	return out, nil
}

// Get returns the forecast of a view. A person without a household has none of the household.
func (s *Service) Get(ctx context.Context, userID uuid.UUID, view string) (out Forecast, err error) {
	return s.Report(ctx, userID, view, false)
}

// Report retains native matching and combines only eligible accounts and open payments.
func (s *Service) Report(ctx context.Context, userID uuid.UUID, view string, reportEUR bool) (out Forecast, err error) {
	if view != Person && view != Household {
		return out, fault.Invalid
	}
	y, m, d := s.now().UTC().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	month := firstOfMonth(today)
	outlook, err := s.contracts.Outlook(ctx, userID, contract.Scope(view),
		month.AddDate(0, -history, 0), month.AddDate(0, horizon+1, -1))
	if err != nil {
		return out, err
	}
	paidIDs := append([]uuid.UUID{}, outlook.Paid...)
	got, err := s.read(ctx, userID, view, today, paidIDs, reportEUR)
	if err != nil {
		return out, err
	}
	// A confirmed series of interest bookings is already projected from the rate.
	interestTargets := map[uuid.UUID]bool{}
	for _, id := range got.interestIDs {
		if target, ok := outlook.Targets[id]; ok {
			interestTargets[target] = true
		}
	}
	eligible := func(items []contract.Payment) map[string][]contract.Payment {
		payments := map[string][]contract.Payment{}
		for _, p := range items {
			if !interestTargets[p.Target] && (p.ReceiptOnly || got.eligible[goal.AccountKey{ID: p.AccountID, Currency: p.Currency}]) {
				payments[p.Currency] = append(payments[p.Currency], p)
			}
		}
		return payments
	}
	payments, receipts, hints := eligible(outlook.Payments), eligible(outlook.Receipts), eligible(outlook.Suggestions)
	out = Forecast{View: view, Today: today, Currencies: []Currency{}}
	if reportEUR {
		if err := got.schedule(ctx, sqlcgen.New(s.pool), today, payments, receipts, hints); err != nil {
			return out, err
		}
		out.MissingInputs = got.incomplete
		out.Excluded = got.flows["EUR"].ExcludedBookings
	}
	for _, code := range slices.Sorted(maps.Keys(got.currencies)) {
		c, err := got.currency(code, today, payments[code], receipts[code])
		c.SuggestIncome = len(hints[code]) > 0 && len(receipts[code]) == 0
		if err != nil {
			return out, err
		}
		out.Currencies = append(out.Currencies, c)
	}
	return out, nil
}
