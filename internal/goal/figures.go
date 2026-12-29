// SPDX-License-Identifier: Elastic-2.0

package goal

import (
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/interest"
)

// The states of a goal.
const (
	Open     = "open"
	Reached  = "reached"
	Overdue  = "overdue"
	Unlinked = "unlinked"
	Unknown  = "unknown"
)

const personal = "personal"

// Goal is a goal with what of it is saved.
type Goal struct {
	AfterTax                      bool
	EstimatedTax                  string
	ID, SpaceID                   uuid.UUID
	SpaceKind                     string
	Name, Amount, Currency, DueOn string
	// AccountID is nil when the amount is entered by hand, and when the goal is unlinked.
	AccountID *uuid.UUID
	// Saved and Missing are empty when unlinked or unknown.
	Saved, Missing string
	// PerMonth is only set for an open goal with a date.
	PerMonth, Interest, State string
}

// Counts says whether a goal may count an account: it has the currency of the goal and is no loan,
// and a goal of the household counts only accounts of the household.
func Counts(row sqlcgen.ListGoalsRow, a sqlcgen.ListAccountsRow) bool {
	return counts(row.SpaceKind, row.SpaceID, row.Currency, a)
}

func counts(spaceKind string, spaceID uuid.UUID, currency string, a sqlcgen.ListAccountsRow) bool {
	return a.Currency == currency && a.Kind != "loan" && (spaceKind == personal || a.SpaceID == spaceID)
}

// Figures computes a goal from its row, the accounts that the person sees and any interest rates.
func Figures(row sqlcgen.ListGoalsRow, accounts map[AccountKey]sqlcgen.ListAccountsRow, rates *interest.Loaded, today time.Time) Goal {
	g := Goal{
		EstimatedTax: "0.00",
		ID:           row.ID, SpaceID: row.SpaceID, SpaceKind: row.SpaceKind, Name: row.Name, Amount: row.Amount,
		Currency: row.Currency, DueOn: row.DueOn,
	}
	saved := row.SavedAmount
	var linked sqlcgen.ListAccountsRow
	// A goal without both lost its account.
	if saved == "" {
		ok := false
		if row.AccountID != nil {
			linked, ok = accounts[AccountKey{ID: *row.AccountID, Currency: row.Currency}]
		}
		if !ok || !Counts(row, linked) {
			g.State = Unlinked
			return g
		}
		g.AccountID = row.AccountID
		if row.SpaceKind == personal {
			saved = linked.MyBalance
		} else {
			saved = linked.Balance
		}
	}
	have, ok := new(big.Rat).SetString(saved)
	amount, valid := new(big.Rat).SetString(row.Amount)
	if !ok || !valid {
		g.State = Unknown
		return g
	}
	missing := new(big.Rat).Sub(amount, have)
	if missing.Sign() < 0 {
		missing = new(big.Rat)
	}
	g.Saved, g.Missing = have.FloatString(4), missing.FloatString(4)
	due, err := time.Parse(time.DateOnly, row.DueOn)
	switch {
	case missing.Sign() == 0:
		g.State = Reached
	case err != nil:
		g.State = Open
	case due.Before(today):
		g.State = Overdue
	default:
		g.State = Open
		need := missing
		if g.AccountID != nil && rates != nil {
			share := big.NewRat(100, 1)
			if row.SpaceKind == personal {
				if parsed, ok := new(big.Rat).SetString(linked.MySharePercent); ok {
					share = parsed
				}
			}
			if expected, ok := rates.GoalInterest(*g.AccountID, due, share); ok {
				if payments, enabled := rates.NetPayments(row.SpaceKind, *g.AccountID, due); enabled {
					g.AfterTax = true
					expected = new(big.Rat)
					tax := new(big.Rat)
					for _, p := range payments {
						if p.StaysOnAccount {
							expected.Add(expected, p.Interest)
							tax.Add(tax, p.Tax)
						}
					}
					g.EstimatedTax = tax.FloatString(2)
				}
				g.Interest = expected.FloatString(2)
				need = new(big.Rat).Sub(missing, expected)
				if need.Sign() < 0 {
					need = new(big.Rat)
				}
			}
		}
		g.PerMonth = perMonth(need, fullMonths(today, due)).FloatString(2)
	}
	return g
}

// fullMonths are the whole months from a day to a later one, at least 1. A month from the 31st ends
// on the last day of a shorter month.
func fullMonths(from, to time.Time) int64 {
	n := (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
	lastDay := to.AddDate(0, 0, 1).Day() == 1
	if to.Day() < from.Day() && !lastDay {
		n--
	}
	return int64(max(n, 1))
}

// perMonth is missing divided by the months, rounded up to a cent.
func perMonth(missing *big.Rat, months int64) *big.Rat {
	cents := new(big.Rat).Mul(missing, big.NewRat(100, months))
	up, rest := new(big.Int).QuoRem(cents.Num(), cents.Denom(), new(big.Int))
	if rest.Sign() > 0 {
		up.Add(up, big.NewInt(1))
	}
	return new(big.Rat).SetFrac(up, big.NewInt(100))
}
