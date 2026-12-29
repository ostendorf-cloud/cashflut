// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/overview"
)

func (a *api) GetOverview(ctx context.Context, _ gen.GetOverviewRequestObject) (gen.GetOverviewResponseObject, error) {
	id := userFrom(ctx).ID
	leave, err := a.compute(ctx, id)
	if err != nil {
		return nil, err
	}
	defer leave()
	y, m, _ := a.Now().UTC().Date()
	until := time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC)
	signals, err := a.Contracts.Signals(ctx, id, until)
	if err != nil {
		return nil, err
	}
	var totals []overview.Currency
	err = db.InUserTx(ctx, a.Pool, id, func(q *sqlcgen.Queries) error {
		rows, err := q.ListAccounts(ctx, sqlcgen.ListAccountsParams{UserID: id})
		if err != nil {
			return err
		}
		state, err := overview.Load(ctx, q, id)
		if err != nil {
			return err
		}
		totals, err = overview.Calculate(goal.IndexAccounts(rows), state, signals)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := gen.GetOverview200JSONResponse{Cutoff: until.Format(time.DateOnly), Currencies: []gen.OverviewCurrency{}}
	for _, c := range totals {
		x := gen.OverviewCurrency{Currency: c.Code}
		if c.Remaining != nil {
			x.Remaining = optional(c.Remaining.FloatString(2))
		}
		for _, l := range c.Lines {
			x.Lines = append(x.Lines, gen.OverviewLine{AccountId: l.AccountID, Name: l.Name, Kind: gen.OverviewLineKind(l.Kind), Amount: optional(l.Amount), Due: contractDay(l.Due)})
		}
		out.Currencies = append(out.Currencies, x)
	}
	return out, nil
}
