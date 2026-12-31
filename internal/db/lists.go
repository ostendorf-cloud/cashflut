// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

// ListBankApplications reads all accesses for export in bounded pages.
func ListBankApplications(ctx context.Context, q *sqlcgen.Queries, params sqlcgen.ListBankApplicationsParams) ([]sqlcgen.ListBankApplicationsRow, error) {
	var out []sqlcgen.ListBankApplicationsRow
	params.MaxRows = 200
	for {
		rows, err := q.ListBankApplications(ctx, params)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < 200 {
			return out, nil
		}
		params.AfterID = &rows[len(rows)-1].ID
	}
}

// ListConnections reads all bank connections for export in bounded pages.
func ListConnections(ctx context.Context, q *sqlcgen.Queries, params sqlcgen.ListConnectionsParams) ([]sqlcgen.ListConnectionsRow, error) {
	var out []sqlcgen.ListConnectionsRow
	params.MaxRows = 200
	for {
		rows, err := q.ListConnections(ctx, params)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < 200 {
			return out, nil
		}
		params.AfterID = &rows[len(rows)-1].ID
	}
}

// ListDepotConnections reads all depot connections for export in bounded pages.
func ListDepotConnections(ctx context.Context, q *sqlcgen.Queries, params sqlcgen.ListDepotConnectionsParams) ([]sqlcgen.ListDepotConnectionsRow, error) {
	var out []sqlcgen.ListDepotConnectionsRow
	params.MaxRows = 200
	for {
		rows, err := q.ListDepotConnections(ctx, params)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < 200 {
			return out, nil
		}
		params.AfterID = &rows[len(rows)-1].ID
	}
}

// ListDepotMappings reads all links for the selected depot connections in bounded pages.
func ListDepotMappings(ctx context.Context, q *sqlcgen.Queries, params sqlcgen.ListDepotMappingsParams) ([]sqlcgen.ListDepotMappingsRow, error) {
	var out []sqlcgen.ListDepotMappingsRow

	for {
		rows, err := q.ListDepotMappings(ctx, params)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if len(rows) < 200 {
			return out, nil
		}
		params.AfterID = &rows[len(rows)-1].AccountID
	}
}

// ListAccounts reads all accounts for calculations and export, keeping currencies together in bounded pages.
func ListAccounts(ctx context.Context, q *sqlcgen.Queries, params sqlcgen.ListAccountsParams) ([]sqlcgen.ListAccountsRow, error) {
	var out []sqlcgen.ListAccountsRow
	params.MaxRows = 200
	for {
		rows, err := q.ListAccounts(ctx, params)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		var count int
		var previous uuid.UUID
		for _, row := range rows {
			if row.ID != previous {
				count++
				previous = row.ID
			}
		}
		if count < 200 {
			return out, nil
		}
		params.AfterID = &previous
	}
}

// ReportAccounts keeps the full balances for household reports and the saved links for goals.
func ReportAccounts(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID) ([]sqlcgen.ListAccountsRow, error) {
	mode, err := q.GetHouseholdMode(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := ListAccounts(ctx, q, sqlcgen.ListAccountsParams{UserID: user})
	if mode == "contributions" {
		ExcludeHouseholdBalances(rows)
	}
	return rows, err
}

// ExcludeHouseholdBalances removes only the personal projection.
func ExcludeHouseholdBalances(rows []sqlcgen.ListAccountsRow) {
	for i, a := range rows {
		if a.SpaceKind == "household" {
			rows[i].MySharePercent = "0"
			rows[i].MyBalance = ""
		}
	}
}
