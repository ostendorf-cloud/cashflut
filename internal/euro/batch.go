// SPDX-License-Identifier: Elastic-2.0

// Package euro values dated reporting inputs in a single database snapshot.
package euro

import (
	"context"
	"fmt"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// Batch keeps each result paired with the contribution that requested it.
type Batch struct {
	inputs sqlcgen.ValueAmountsParams
	apply  []func(string)
}

// Add registers one decimal. An empty result means no quote covered the date.
func (b *Batch) Add(amount, unit string, day time.Time, apply func(string)) {
	b.inputs.Amounts = append(b.inputs.Amounts, amount)
	b.inputs.Currencies = append(b.inputs.Currencies, unit)
	b.inputs.Days = append(b.inputs.Days, day.Format(time.DateOnly))
	b.apply = append(b.apply, apply)
}

// Value invokes callbacks in input order after all values have been read.
func (b *Batch) Value(ctx context.Context, q *sqlcgen.Queries) error {
	if len(b.apply) == 0 {
		return nil
	}
	values, err := q.ValueAmounts(ctx, b.inputs)
	if err != nil {
		return fmt.Errorf("value dated amounts: %w", err)
	}
	if len(b.apply) != len(values) {
		return fmt.Errorf("incomplete valuation result")
	}
	for i, row := range values {
		b.apply[i](row)
	}
	return nil
}

// AddBalance keeps the balance date even when a newer quote is available today.
func (b *Batch) AddBalance(amount, unit, asOf string, today time.Time, apply func(string)) {
	day, err := time.Parse(time.DateOnly, asOf)
	if err != nil || day.After(today) {
		day = today
	}
	b.Add(amount, unit, day, apply)
}
