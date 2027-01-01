// SPDX-License-Identifier: Elastic-2.0

package forecast

import (
	"context"
	"math/big"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
)

func (d *data) combine(ctx context.Context, q *sqlcgen.Queries, today time.Time, view string, all map[goal.AccountKey]sqlcgen.ListAccountsRow, needs map[string][]string) error {
	if len(d.currencies) == 0 {
		return nil
	}
	c := &counted{}
	for _, native := range d.currencies {
		c.missing += native.missing
	}
	d.currencies = map[string]*counted{"EUR": c}
	var batch euro.Batch
	for key := range d.eligible {
		a := all[key]
		amount := a.Balance
		if view == Person {
			amount = a.MyBalance
		}
		batch.AddBalance(amount, key.Currency, a.BalanceAsOf, today, func(value string) {
			if value == "" {
				c.missing++
				d.incomplete = true
				delete(d.eligible, key)
				return
			}
			if c.balance == nil {
				c.balance = new(big.Rat)
			}
			n, _ := new(big.Rat).SetString(value)
			c.balance.Add(c.balance, n)
		})
	}
	d.needs = map[string]*big.Rat{}
	for code, amounts := range needs {
		for _, amount := range amounts {
			batch.Add(amount, code, today, func(value string) {
				if value == "" {
					d.incomplete = true
					return
				}
				if d.needs["EUR"] == nil {
					d.needs["EUR"] = new(big.Rat)
				}
				n, _ := new(big.Rat).SetString(value)
				d.needs["EUR"].Add(d.needs["EUR"], n)
			})
		}
	}
	size := 0
	for _, items := range d.interestEvents {
		size += len(items)
	}
	events := make([]interestEvent, 0, size)
	for code, items := range d.interestEvents {
		for _, ev := range items {
			index := len(events)
			events = append(events, ev)
			dest := &events[index]
			for _, part := range []**big.Rat{&dest.interest, &dest.tax, &dest.deposit} {
				if *part == nil {
					continue
				}
				batch.Add((*part).FloatString(18), code, today, func(value string) {
					if value == "" {
						d.incomplete = true
						*part = nil
						return
					}
					*part, _ = new(big.Rat).SetString(value)
				})
			}
		}
	}
	d.interestEvents = map[string][]interestEvent{"EUR": events}
	d.hasRate = map[string]bool{"EUR": len(d.hasRate) > 0}
	return batch.Value(ctx, q)
}

func (d *data) schedule(ctx context.Context, q *sqlcgen.Queries, today time.Time, groups ...map[string][]contract.Payment) error {
	var batch euro.Batch
	for _, group := range groups {
		for code, payments := range group {
			delete(group, code)
			for _, p := range payments {
				day := today
				if p.Due.Before(today) {
					day = p.Due
				}
				batch.Add(p.Amount.FloatString(18), code, day, func(value string) {
					if value == "" {
						d.incomplete = true
						return
					}
					p.Currency = "EUR"
					p.Amount, _ = new(big.Rat).SetString(value)
					group["EUR"] = append(group["EUR"], p)
				})
			}
		}
	}
	return batch.Value(ctx, q)
}
