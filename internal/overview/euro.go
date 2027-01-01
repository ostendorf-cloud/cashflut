// SPDX-License-Identifier: Elastic-2.0

package overview

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// Euro values all selected lines in one statement so a concurrent import cannot split a projection.
func Euro(ctx context.Context, pool *pgxpool.Pool, today time.Time, native []Currency) ([]Currency, error) {
	if len(native) == 0 {
		return nil, nil
	}
	total := Currency{Code: "EUR"}
	var batch sqlcgen.ValueAmountsParams
	var positions []int
	for _, c := range native {
		total.unavailable = total.unavailable || c.unavailable
		for _, line := range c.Lines {
			if line.Amount != "" {
				if c.Code != "EUR" {
					line.OriginalAmount, line.OriginalCurrency = line.Amount, c.Code
				}
				day := today.Format(time.DateOnly)
				if line.balanceDate != "" && line.balanceDate < day {
					day = line.balanceDate
				} else if !line.Due.IsZero() && line.Due.Before(today) {
					day = line.Due.Format(time.DateOnly)
				}
				positions = append(positions, len(total.Lines))
				batch.Amounts = append(batch.Amounts, line.raw)
				batch.Currencies = append(batch.Currencies, c.Code)
				batch.Days = append(batch.Days, day)
			}
			total.Lines = append(total.Lines, line)
		}
	}
	values, err := sqlcgen.New(pool).ValueAmounts(ctx, batch)
	if err != nil {
		return nil, fmt.Errorf("value overview: %w", err)
	}
	sum := new(big.Rat)
	for i, v := range values {
		line := &total.Lines[positions[i]]
		line.Amount = v
		if v == "" {
			line.MissingRate = true
			total.unavailable = true
			continue
		}
		amount, ok := new(big.Rat).SetString(v)
		if !ok {
			return nil, errNumber
		}
		sum.Add(sum, amount)
	}
	if !total.unavailable && len(values) > 0 {
		total.Remaining = sum
	}
	return []Currency{total}, nil
}
