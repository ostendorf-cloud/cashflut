// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"context"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"

	"github.com/google/uuid"
)

// Scope says whose contracts are summed up.
type Scope string

// The scopes.
const (
	// Person counts the own contracts in full and the own part of the household ones.
	Person Scope = "person"
	// Household counts the household contracts in full.
	Household Scope = "household"
)

// Total is the sums of one currency, as decimals with two digits.
type Total struct {
	Currency                                                   string
	FixedPerMonth, FixedPerYear, SavingPerMonth, SavingPerYear string
	Expected                                                   string
}

// Expected is a payment expected until the end of the month.
type Expected struct {
	ContractID             uuid.UUID
	Name, Amount, Currency string
	Due                    time.Time
	Saving                 bool
}

// Summary is what the contracts cost.
type Summary struct {
	MissingRate bool
	Until       time.Time
	Totals      []Total
	Expected    []Expected
}

// round2 rounds half away from zero to two decimals.
func round2(r *big.Rat) *big.Rat { return rat(r.FloatString(2)) }

// Summarize adds up the contracts that have not ended. Each contract is rounded on its own, the
// sum per month once.
func Summarize(states []State, scope Scope, today time.Time) Summary {
	return summarize(states, scope, today, nativePayments)
}

func summarize(states []State, scope Scope, today time.Time, mode paymentMode) Summary {
	out := Summary{
		Until:  time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC),
		Totals: []Total{}, Expected: []Expected{},
	}
	type sums struct{ fixed, saving, expected *big.Rat }
	totals := map[string]sums{}
	for _, s := range states {
		if s.Ended || (scope == Household && !s.Household) {
			continue
		}
		factor := big.NewRat(1, 1)
		if scope == Person {
			factor = s.Share
		}
		if factor.Sign() == 0 {
			continue
		}
		part := new(big.Rat).Mul(rat(s.Amount), factor)
		total, ok := totals[s.Currency]
		if !ok {
			total = sums{new(big.Rat), new(big.Rat), new(big.Rat)}
			totals[s.Currency] = total
		}
		perYear := s.perYear()
		year := round2(new(big.Rat).Mul(part, perYear))
		if s.Saving {
			total.saving.Add(total.saving, year)
		} else {
			total.fixed.Add(total.fixed, year)
		}
		once, dues := s.expected(scope, out.Until, mode)
		for _, due := range dues {
			dueAmount := s.dueAmount(due, once, mode)
			total.expected.Add(total.expected, dueAmount)
			out.Expected = append(out.Expected, Expected{
				ContractID: s.ID, Name: s.Name, Amount: dueAmount.FloatString(2), Currency: s.Currency, Due: due, Saving: s.Saving,
			})
		}
	}
	month := func(year *big.Rat) string { return new(big.Rat).Quo(year, big.NewRat(12, 1)).FloatString(2) }
	for _, currency := range slices.Sorted(maps.Keys(totals)) {
		t := totals[currency]
		out.Totals = append(out.Totals, Total{
			Currency:      currency,
			FixedPerMonth: month(t.fixed), FixedPerYear: t.fixed.FloatString(2),
			SavingPerMonth: month(t.saving), SavingPerYear: t.saving.FloatString(2),
			Expected: t.expected.FloatString(2),
		})
	}
	slices.SortFunc(out.Expected, func(a, b Expected) int {
		return cmp.Or(a.Due.Compare(b.Due), cmp.Compare(a.Name, b.Name), slices.Compare(a.ContractID[:], b.ContractID[:]))
	})
	return out
}

// EuroSummary values each contract's attributed cost before adding it to the report.
func (s *Service) EuroSummary(ctx context.Context, states []State, scope Scope) (Summary, error) {
	today := s.today()
	out := summarize(states, scope, today, euroPayments)
	out.Totals = []Total{}
	var batch euro.Batch
	var fixed, saving, fixedMonth, savingMonth, expected big.Rat
	available := false
	add := func(target *big.Rat) func(string) {
		return func(amount string) {
			if amount == "" {
				out.MissingRate = true
				return
			}
			available = true
			target.Add(target, rat(amount))
		}
	}
	amounts := make(map[uuid.UUID]State)
	for _, state := range states {
		if state.Ended || scope == Household && !state.Household || state.final(state.NextDue()) {
			continue
		}
		part, monthly, annual, day := state.valuation(scope, today)
		if part.Sign() == 0 {
			continue
		}
		amounts[state.ID] = state
		month, year := &fixedMonth, &fixed
		if state.Saving {
			month, year = &savingMonth, &saving
		}
		batch.Add(monthly.FloatString(18), state.Currency, day, add(month))
		batch.Add(annual.FloatString(18), state.Currency, day, add(year))
	}
	for i := range out.Expected {
		row := &out.Expected[i]
		day := row.Due
		if day.After(today) {
			day = today
		}
		amount := row.Amount
		if state, ok := amounts[row.ContractID]; ok {
			part, _, _, _ := state.valuation(scope, today)
			amount = state.dueAmount(row.Due, part, euroPayments).FloatString(18)
		}
		batch.Add(amount, row.Currency, day, func(value string) {
			add(&expected)(value)
			if value != "" {
				row.Amount = value
				row.Currency = "EUR"
			}
		})
	}
	if err := batch.Value(ctx, sqlcgen.New(s.pool)); err != nil {
		return Summary{}, err
	}
	if available {
		out.Totals = append(out.Totals, Total{Currency: "EUR", FixedPerMonth: fixedMonth.FloatString(2), SavingPerMonth: savingMonth.FloatString(2), FixedPerYear: fixed.FloatString(2), SavingPerYear: saving.FloatString(2), Expected: expected.FloatString(2)})
	}
	return out, nil
}
