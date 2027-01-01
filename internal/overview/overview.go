// SPDX-License-Identifier: Elastic-2.0

// Package overview reconciles the personal remainder with the low money alert.
package overview

import (
	"bytes"
	"cmp"
	"errors"
	"maps"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
)

// Availability records the status of each visible account and currency.
type Availability map[goal.AccountKey]sqlcgen.ListOverviewAccountsRow

// Line is a signed contribution or an explanation for a missing balance.
type Line struct {
	OriginalAmount, OriginalCurrency string
	MissingRate                      bool
	raw                              string
	balanceDate                      string
	Late                             bool
	AccountID                        uuid.UUID
	Name, Kind, Amount               string
	Due                              time.Time
}

// Currency holds the breakdown even when no reliable total is available.
type Currency struct {
	Code        string
	Remaining   *big.Rat
	Lines       []Line
	unavailable bool
}

var errNumber = errors.New("a stored number does not read")

func (c *Currency) add(line Line, amount *big.Rat) {
	line.raw = amount.FloatString(18)
	line.Amount = amount.FloatString(2)
	rounded, _ := new(big.Rat).SetString(line.Amount)
	if c.Remaining == nil {
		c.Remaining = new(big.Rat)
	}
	c.Remaining.Add(c.Remaining, rounded)
	c.Lines = append(c.Lines, line)
}

// Calculate counts only occurrences backed by a selected balance.
func Calculate(accounts map[goal.AccountKey]sqlcgen.ListAccountsRow, status Availability, signals contract.Signals) ([]Currency, error) {
	choices := map[uuid.UUID]bool{}
	for _, choice := range signals.Preferences.Choices {
		choices[choice.AccountID] = choice.Included
	}
	totals := map[string]*Currency{}
	counted := map[goal.AccountKey]string{}
	keys := slices.SortedFunc(maps.Keys(accounts), func(a, b goal.AccountKey) int {
		return cmp.Or(bytes.Compare(a.ID[:], b.ID[:]), cmp.Compare(a.Currency, b.Currency))
	})
	for _, key := range keys {
		a := accounts[key]
		state := status[key]
		included, overridden := choices[key.ID]
		if !overridden {
			included = Default(a, state)
		}
		if !included {
			continue
		}
		share, ok := new(big.Rat).SetString(a.MySharePercent)
		if !ok {
			return nil, errNumber
		}
		if share.Sign() == 0 {
			continue
		}
		c := totals[key.Currency]
		if c == nil {
			c = &Currency{Code: key.Currency}
			totals[key.Currency] = c
		}
		kind := state.Availability
		if a.DepotFailed {
			kind = "incomplete"
		}
		if kind == "" || (a.MyBalance == "" && (kind == "manual" || kind == "current")) {
			kind = "missing"
		}
		line := Line{AccountID: key.ID, Name: a.Name, Kind: kind}
		if kind != "manual" && kind != "current" {
			c.Lines = append(c.Lines, line)
			if kind != "unknown_source" {
				c.unavailable = true
			}
			continue
		}
		balance, ok := new(big.Rat).SetString(a.MyBalance)
		if !ok {
			return nil, errNumber
		}
		line.Kind = "balance"
		line.balanceDate = a.BalanceAsOf
		c.add(line, balance)
		counted[key] = a.Name
	}
	add := func(p contract.Payment, kind string, amount *big.Rat) {
		name, ok := counted[goal.AccountKey{ID: p.AccountID, Currency: p.Currency}]
		if !ok && (!p.ReceiptOnly || totals[p.Currency] == nil) {
			return
		}
		totals[p.Currency].add(Line{AccountID: p.AccountID, Name: cmp.Or(p.Name, name), Kind: kind, Due: p.Due, Late: p.Late}, amount)
	}
	for _, p := range signals.Income {
		kind := "income"
		if p.Estimate {
			kind = "estimate"
		}
		add(p, kind, p.Amount)
	}
	for _, p := range signals.Payments {
		kind := "payment"
		if p.Saving {
			kind = "saving"
		}
		add(p, kind, new(big.Rat).Neg(p.Amount))
	}
	var out []Currency
	for _, code := range slices.Sorted(maps.Keys(totals)) {
		c := totals[code]
		if c.unavailable {
			c.Remaining = nil
		}
		out = append(out, *c)
	}
	return out, nil
}

// Status indexes availability by account and currency.
func Status(signals contract.Signals) Availability {
	status := Availability{}
	for _, r := range signals.Availability {
		status[goal.AccountKey{ID: r.ID, Currency: r.Currency}] = r
	}
	return status
}

// Default keeps earmarked balances out of liquid money.
func Default(a sqlcgen.ListAccountsRow, state sqlcgen.ListOverviewAccountsRow) bool {
	return !a.DepotLinked && !a.FromDepot && !state.Earmarked && slices.Contains([]string{"current", "card", "cash"}, a.Kind)
}

// Next merges the two directions of the forecast without changing the personal alert cutoff.
func Next(outlook contract.Outlook, today time.Time, account *uuid.UUID) []contract.Payment {
	var next []contract.Payment
	for _, payment := range outlook.Payments {
		payment.Amount = new(big.Rat).Neg(payment.Amount)
		next = append(next, payment)
	}
	next = append(next, outlook.Receipts...)
	next = slices.DeleteFunc(next, func(p contract.Payment) bool { return p.Due.Before(today) || account != nil && p.AccountID != *account })
	slices.SortStableFunc(next, func(a, b contract.Payment) int {
		return cmp.Or(a.Due.Compare(b.Due), bytes.Compare(a.Target[:], b.Target[:]))
	})
	return next[:min(4, len(next))]
}
