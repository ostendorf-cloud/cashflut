// SPDX-License-Identifier: Elastic-2.0

// Package overview reconciles the personal remainder with the low money alert.
package overview

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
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

// Load reads membership-checked freshness and goal links.
func Load(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (Availability, error) {
	rows, err := q.ListOverviewAccounts(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("read account availability: %w", err)
	}
	out := Availability{}
	for _, row := range rows {
		out[goal.AccountKey{ID: row.ID, Currency: row.Currency}] = row
	}
	return out, nil
}

// Line is a signed contribution or an explanation for a missing balance.
type Line struct {
	AccountID          uuid.UUID
	Name, Kind, Amount string
	Due                time.Time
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
	totals := map[string]*Currency{}
	counted := map[goal.AccountKey]string{}
	keys := slices.SortedFunc(maps.Keys(accounts), func(a, b goal.AccountKey) int {
		return cmp.Or(bytes.Compare(a.ID[:], b.ID[:]), cmp.Compare(a.Currency, b.Currency))
	})
	for _, key := range keys {
		a := accounts[key]
		state := status[key]
		if state.Earmarked || !slices.Contains([]string{"current", "card", "cash"}, a.Kind) {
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
		if status == nil {
			kind = "manual"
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
		c.add(line, balance)
		counted[key] = a.Name
	}
	add := func(p contract.Payment, kind string, amount *big.Rat) {
		name, ok := counted[goal.AccountKey{ID: p.AccountID, Currency: p.Currency}]
		if !ok {
			return
		}
		totals[p.Currency].add(Line{AccountID: p.AccountID, Name: cmp.Or(p.Name, name), Kind: kind, Due: p.Due}, amount)
	}
	for _, p := range signals.Income {
		add(p, "estimate", p.Amount)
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
