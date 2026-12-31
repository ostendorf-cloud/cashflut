// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"math/big"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
)

func valueField(batch *euro.Batch, source *string, unit string, day time.Time, target **string) {
	if source != nil && *source != "" {
		batch.Add(*source, unit, day, func(value string) { *target = optional(value) })
	}
}

func (a *api) valueAccounts(ctx context.Context, accounts []gen.Account) error {
	var batch euro.Batch
	for i := range accounts {
		acc := &accounts[i]
		for j := range acc.Balances {
			entry := &acc.Balances[j]
			if entry.Balance == nil {
				continue
			}
			day, err := time.Parse(time.DateOnly, entry.Balance.AsOf)
			if err != nil {
				return err
			}
			valueField(&batch, &entry.Balance.Amount, entry.Currency, day, &entry.Balance.AmountEur)
			valueField(&batch, entry.MyBalance, entry.Currency, day, &entry.MyBalanceEur)
		}
	}
	if err := batch.Value(ctx, sqlcgen.New(a.Pool)); err != nil {
		return err
	}
	for i := range accounts {
		acc := &accounts[i]
		for _, entry := range acc.Balances {
			if entry.Currency == acc.Currency && entry.Balance != nil && acc.Balance != nil {
				acc.Balance.AmountEur = entry.Balance.AmountEur
				acc.MyBalanceEur = entry.MyBalanceEur
			}
		}
	}
	return nil
}

func (a *api) valueGoals(ctx context.Context, goals []gen.Goal) error {
	var batch euro.Batch
	today := a.Now().UTC()
	for i := range goals {
		g := &goals[i]
		valueField(&batch, &g.Amount, g.Currency, today, &g.AmountEur)
		valueField(&batch, g.Saved, g.Currency, today, &g.SavedEur)
		valueField(&batch, g.PerMonth, g.Currency, today, &g.PerMonthEur)
		valueField(&batch, g.Interest, g.Currency, today, &g.InterestEur)
		valueField(&batch, &g.EstimatedTax, g.Currency, today, &g.EstimatedTaxEur)
	}
	if err := batch.Value(ctx, sqlcgen.New(a.Pool)); err != nil {
		return err
	}
	for i := range goals {
		g := &goals[i]
		missing := g.AmountEur == nil
		g.MissingRate = &missing
		if missing || g.SavedEur == nil {
			continue
		}
		target, _ := new(big.Rat).SetString(*g.AmountEur)
		saved, _ := new(big.Rat).SetString(*g.SavedEur)
		target.Sub(target, saved)
		if target.Sign() < 0 {
			target.SetInt64(0)
		}
		g.MissingEur = optional(target.FloatString(2))
	}
	return nil
}
