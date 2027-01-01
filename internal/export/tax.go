// SPDX-License-Identifier: Elastic-2.0

package export

import (
	"context"
	"fmt"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/euro"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// The most own kinds of a person, and the most receipts of one mark.
const (
	MaxTaxKinds    = 50
	MaxTaxReceipts = 20
)

// TaxMark is a tax mark of a person with its receipts, oldest first.
type TaxMark struct {
	AmountEUR, PersonalEUR, RepaidEUR, RemainingEUR string
	sqlcgen.ListTaxMarksRow
	Receipts []sqlcgen.ListTaxReceiptsRow
}

// TaxReceipts puts the receipts to marks of the person.
func TaxReceipts(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, rows []sqlcgen.ListTaxMarksRow) ([]TaxMark, error) {
	out := make([]TaxMark, len(rows))
	ids := make([]uuid.UUID, len(rows))
	byID := map[uuid.UUID]*TaxMark{}
	for i, row := range rows {
		out[i].ListTaxMarksRow = row
		ids[i] = row.ID
		byID[row.ID] = &out[i]
	}
	if len(rows) == 0 {
		return out, nil
	}
	receipts, err := q.ListTaxReceipts(ctx, sqlcgen.ListTaxReceiptsParams{
		UserID: userID, MarkIds: ids, MaxRows: int32(len(ids) * MaxTaxReceipts), //nolint:gosec // At most pageRows marks.
	})
	if err != nil {
		return nil, fmt.Errorf("list the receipts: %w", err)
	}
	for _, r := range receipts {
		m := byID[r.TaxMarkID]
		m.Receipts = append(m.Receipts, r)
	}
	return out, nil
}

// TaxMarks reads every mark of the person, of one year or of all, the newest booking first.
func TaxMarks(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, year *int32) ([]TaxMark, error) {
	params := sqlcgen.ListTaxMarksParams{IncludeDisabled: year == nil, UserID: userID, Year: year, MaxRows: pageRows}
	var out []TaxMark
	for {
		rows, err := q.ListTaxMarks(ctx, params)
		if err != nil {
			return nil, fmt.Errorf("list the tax marks: %w", err)
		}
		marks, err := TaxReceipts(ctx, q, userID, rows)
		if err != nil {
			return nil, err
		}
		out = append(out, marks...)
		if len(rows) < pageRows {
			return out, nil
		}
		last := rows[len(rows)-1]
		params.AfterDate, params.AfterID = &last.BookingDate, &last.ID
	}
}

// ValueTaxMarks adds reporting amounts without changing tax records or receipts.
func ValueTaxMarks(ctx context.Context, q *sqlcgen.Queries, marks []TaxMark) error {
	var batch euro.Batch
	for i := range marks {
		m := &marks[i]
		day, err := time.Parse(time.DateOnly, m.BookingDate)
		if err != nil {
			return err
		}
		for dest, raw := range map[*string]string{&m.AmountEUR: m.Amount, &m.PersonalEUR: m.Personal, &m.RepaidEUR: m.Repaid, &m.RemainingEUR: m.Remaining} {
			if raw != "" {
				batch.Add(raw, m.Currency, day, func(value string) { *dest = value })
			}
		}
	}
	return batch.Value(ctx, q)
}
