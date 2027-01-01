// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func TestExpectedIncome(t *testing.T) {
	t.Parallel()
	salary := []string{"2026-03-25 2000", "2026-04-25 2000", "2026-05-25 2000.01"}
	for _, tc := range []struct {
		name    string
		entries []string
		today   string
		// share is "1" when empty.
		share string
		// want is the due date and the amount, or empty.
		want string
	}{
		{name: "due later this month", entries: salary, today: "2026-06-10", want: "2026-06-25 2000.01"},
		{name: "half a share", entries: salary, today: "2026-06-10", share: "0.5", want: "2026-06-25 1000.01"},
		{name: "already paid this month", entries: []string{"2026-04-05 2000", "2026-05-05 2000", "2026-06-05 2000"}, today: "2026-06-10"},
		{name: "overdue", entries: salary, today: "2026-06-26", want: "2026-06-25 2000.01"},
		{name: "35 days after the last one", entries: salary, today: "2026-06-29", want: "2026-06-25 2000.01"},
		{name: "given up after 36 days", entries: salary, today: "2026-06-30"},
		{name: "two payments are no series", entries: salary[1:], today: "2026-06-10"},
		{name: "due next month", entries: salary, today: "2026-05-26"},
		{name: "no share", entries: salary, today: "2026-06-10", share: "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			incoming := payments(t, tc.entries...)
			share := big.NewRat(1, 1)
			if tc.share != "" {
				share = rat(tc.share)
			}
			shares := map[uuid.UUID]*big.Rat{incoming[0].AccountID: share}
			today := date(t, tc.today)
			until := date(t, today.Format("2006-01")+"-01").AddDate(0, 1, -1)
			var got string
			for _, series := range pending(view{offered: Detect(incoming, today)}, today) {
				last := series.last()
				state := State{Contract: Contract{Terms: Terms{AccountID: last.AccountID, Amount: last.Text, Interval: series.Interval}, Share: shares[last.AccountID]}, anchor: suggestion(series).NextDue}
				for _, p := range nativePayments.payments([]State{state}, Person, until) {
					got += p.Due.Format("2006-01-02") + " " + p.Amount.FloatString(2)
				}
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestContributionArrears(t *testing.T) {
	t.Parallel()
	person, account := uuid.New(), uuid.New()
	start := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	schedule := func() State {
		return State{
			Contract: Contract{Terms: Terms{AccountID: account, Amount: "100", Currency: "EUR", Interval: Monthly, Due: start}},
			PersonID: &person, anchor: start, Outstanding: new(big.Rat), Arrears: new(big.Rat),
		}
	}
	states := []State{schedule(), schedule()}
	today := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)
	dues := contributionDues(states, today)
	for _, row := range []sqlcgen.ContributionReceiptsRow{
		{AccountID: account, PersonID: person, Currency: "EUR", Month: "2026-01", Received: "125"},
		{AccountID: account, PersonID: person, Currency: "USD", Month: "2026-02", Received: "200"},
		{AccountID: uuid.New(), PersonID: person, Currency: "EUR", Month: "2026-02", Received: "200"},
		{AccountID: account, PersonID: person, Currency: "EUR", Month: "2026-02", Received: "50"},
	} {
		dues.apply(row, "2026-02")
	}
	dues.finish(states, today)
	if states[0].Late || !states[1].Late || states[0].Arrears.Sign() != 0 || states[1].Arrears.Cmp(rat("25")) != 0 {
		t.Fatal("past dues settled twice or outside their account and currency")
	}
	for _, s := range states {
		if s.Outstanding.Cmp(rat("100")) != 0 || s.NextDue().Day() != 28 {
			t.Fatal("wrong short-month balance or due date")
		}
	}
}

func TestIncomeBoundsKeepTheAnchorAndClaims(t *testing.T) {
	t.Parallel()
	c := monthlyContract(t, 1, "1000", "2026-01-31")
	c.Starts = date(t, "2026-02-28")
	c.Ends = date(t, "2026-04-30")
	entries := payments(t, "2026-01-31 1000", "2026-02-28 1000")
	in := input{income: true, contracts: []Contract{c}, charges: entries}
	v := in.resolve(t.Context(), date(t, "2026-03-15"))
	if v.claimed[entries[0].ID] || !v.claimed[entries[1].ID] {
		t.Fatal("incorrect claims at start")
	}
	got := nativePayments.payments(v.states, Person, date(t, "2026-05-31"))
	if len(got) != 2 || got[0].Due != date(t, "2026-03-31") || got[1].Due != c.Ends {
		t.Fatal("month end anchor or inclusive end lost")
	}
	ended := in.resolve(t.Context(), date(t, "2026-05-15"))
	if !ended.claimed[entries[1].ID] || len(nativePayments.payments(ended.states, Person, date(t, "2026-07-01"))) != 0 {
		t.Fatal("ended income changed past claims")
	}
}
