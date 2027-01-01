// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
)

// periods returns the periods that a request counts by: those of the person when it asks for them,
// else nil for calendar months.
func periods[P interface {
	~string
	Valid() bool
}](ctx context.Context, a *api, period *P) (*contract.Timeline, error) {
	if period == nil {
		return nil, nil
	}
	if !(*period).Valid() {
		return nil, fault.Invalid
	}
	line, _, err := a.Contracts.Periods(ctx, userFrom(ctx).ID, false)
	return &line, err
}

// choose returns the period with a month name, or the running one.
func (a *api) choose(own *contract.Timeline, month *string) (out statistics.Select, err error) {
	out.Periods = contract.Calendar(a.Now())
	if own != nil {
		out.Periods = *own
	}
	if month == nil {
		out.Chosen = out.Periods.Running()
		return out, nil
	}
	out.Chosen, err = out.Periods.At(*month)
	return out, err
}

func toPeriod(in statistics.Select) *gen.ReportPeriod {
	line, p := in.Periods, in.Chosen
	out := gen.ReportPeriod{
		Kind: "month", Month: p.Month, RunningMonth: line.Running().Month,
		From: p.From.Format(time.DateOnly), To: p.To.Format(time.DateOnly), Fallback: line.Fallback,
		Late: line.Late && p.Month == line.Running().Month,
	}
	if line.Salary != nil {
		out.Kind = "salary"
	}
	if n := line.DaysLeft(p); n > 0 {
		out.DaysLeft = &n
	}
	return &out
}
