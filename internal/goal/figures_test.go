// SPDX-License-Identifier: Elastic-2.0

package goal_test

import (
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/interest"
)

func TestFigures(t *testing.T) {
	t.Parallel()
	own, household, id := uuid.New(), uuid.New(), uuid.New()
	today := time.Date(2026, time.January, 31, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, due, entered, balance string
		household                   bool
		kind                        string
		want                        goal.Goal
	}{
		{name: "rounded up", due: "2026-04-30", entered: "0", want: goal.Goal{State: "open", Saved: "0.0000", Missing: "1000.0000", PerMonth: "333.34"}},
		{name: "a day short of a month", due: "2026-03-30", entered: "0", want: goal.Goal{State: "open", Saved: "0.0000", Missing: "1000.0000", PerMonth: "1000.00"}},
		{name: "less than a month left", due: "2026-02-01", entered: "400", want: goal.Goal{State: "open", Saved: "400.0000", Missing: "600.0000", PerMonth: "600.00"}},
		{name: "today", due: "2026-01-31", entered: "0", want: goal.Goal{State: "open", Saved: "0.0000", Missing: "1000.0000", PerMonth: "1000.00"}},
		{name: "no date", entered: "1", want: goal.Goal{State: "open", Saved: "1.0000", Missing: "999.0000"}},
		{name: "reached", due: "2025-01-01", entered: "1200", want: goal.Goal{State: "reached", Saved: "1200.0000", Missing: "0.0000"}},
		{name: "overdue", due: "2026-01-30", entered: "1", want: goal.Goal{State: "overdue", Saved: "1.0000", Missing: "999.0000"}},
		{name: "the own share", balance: "200.00", want: goal.Goal{State: "open", Saved: "100.0000", Missing: "900.0000"}},
		{name: "the household in full", balance: "200.00", household: true, want: goal.Goal{State: "open", Saved: "200.0000", Missing: "800.0000"}},
		{name: "a negative balance", balance: "-50.00", household: true, want: goal.Goal{State: "open", Saved: "-50.0000", Missing: "1050.0000"}},
		{name: "no balance", balance: "none", want: goal.Goal{State: "unknown"}},
		{name: "a deleted account", want: goal.Goal{State: "unlinked"}},
		{name: "a loan", balance: "1", kind: "loan", want: goal.Goal{State: "unlinked"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			row := sqlcgen.ListGoalsRow{
				SpaceID: own, SpaceKind: "personal", Amount: "1000.0000", Currency: "EUR", DueOn: tc.due, SavedAmount: tc.entered,
			}
			account := sqlcgen.ListAccountsRow{ID: id, SpaceID: household, Currency: "EUR", Kind: "savings"}
			if tc.household {
				row.SpaceID, row.SpaceKind = household, "household"
			}
			if tc.kind != "" {
				account.Kind = tc.kind
			}
			if tc.balance != "" {
				row.AccountID = &id
				if tc.balance != "none" {
					account.Balance = tc.balance
					account.MyBalance = map[string]string{"200.00": "100.00", "-50.00": "-25.00", "1": "1"}[tc.balance]
				}
			}
			got := goal.Figures(row, map[goal.AccountKey]sqlcgen.ListAccountsRow{{ID: id, Currency: account.Currency}: account}, nil, today)
			if got.State != tc.want.State || got.Saved != tc.want.Saved || got.Missing != tc.want.Missing || got.PerMonth != tc.want.PerMonth {
				t.Errorf("%s saved %q missing %q per month %q", got.State, got.Saved, got.Missing, got.PerMonth)
			}
			if linked := got.AccountID != nil; linked != (tc.balance != "" && tc.want.State != "unlinked") {
				t.Errorf("account %v", got.AccountID)
			}
		})
	}
}

func TestFiguresWithInterest(t *testing.T) {
	t.Parallel()
	own, household, savingsID, depositID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	today := time.Date(2027, time.January, 15, 0, 0, 0, 0, time.UTC)
	tenK, _ := new(big.Rat).SetString("10000.00")
	daily := map[time.Time]*big.Rat{}
	for d := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC); !d.After(today); d = d.AddDate(0, 0, 1) {
		daily[d] = new(big.Rat).Set(tenK)
	}
	rate2, _ := new(big.Rat).SetString("2")
	rate3, _ := new(big.Rat).SetString("3")
	depEnd := time.Date(2029, time.July, 1, 0, 0, 0, 0, time.UTC)

	rates := interest.FromSnapshots([]interest.AccountSnapshot{
		{
			AccountID: savingsID,
			Kind:      interest.KindSavings,
			Balance:   tenK,
			Daily:     daily,
			Terms: []interest.Term{
				{
					ID:        uuid.New(),
					Kind:      interest.KindSavings,
					ValidFrom: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
					Rate:      rate2,
					Payout:    interest.PayoutMonthly,
				},
			},
		},
		{
			AccountID: depositID,
			Kind:      interest.KindFixedTerm,
			Balance:   tenK,
			Terms: []interest.Term{
				{
					ID:        uuid.New(),
					Kind:      interest.KindFixedTerm,
					ValidFrom: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
					Rate:      rate3,
					Payout:    interest.PayoutYearly,
					EndsOn:    &depEnd,
				},
			},
		},
	}, today)

	t.Run("savings goal lowers monthly need", func(t *testing.T) {
		t.Parallel()
		row := sqlcgen.ListGoalsRow{
			SpaceID: own, SpaceKind: "personal", Amount: "11000.0000", Currency: "EUR", DueOn: "2027-07-01", AccountID: &savingsID,
		}
		acc := sqlcgen.ListAccountsRow{ID: savingsID, SpaceID: own, Currency: "EUR", Kind: "savings", Balance: "10000.00", MyBalance: "10000.00", MySharePercent: "100.00"}
		got := goal.Figures(row, map[goal.AccountKey]sqlcgen.ListAccountsRow{{ID: savingsID, Currency: "EUR"}: acc}, rates, today)
		if got.State != goal.Open || got.Interest != "99.59" || got.PerMonth != "180.09" {
			t.Fatalf("got state=%s interest=%q perMonth=%q, want open 99.59 180.09", got.State, got.Interest, got.PerMonth)
		}
	})

	t.Run("interest alone covers goal but state stays open", func(t *testing.T) {
		t.Parallel()
		row := sqlcgen.ListGoalsRow{
			SpaceID: own, SpaceKind: "personal", Amount: "10050.0000", Currency: "EUR", DueOn: "2027-07-01", AccountID: &savingsID,
		}
		acc := sqlcgen.ListAccountsRow{ID: savingsID, SpaceID: own, Currency: "EUR", Kind: "savings", Balance: "10000.00", MyBalance: "10000.00", MySharePercent: "100.00"}
		got := goal.Figures(row, map[goal.AccountKey]sqlcgen.ListAccountsRow{{ID: savingsID, Currency: "EUR"}: acc}, rates, today)
		if got.State != goal.Open || got.Interest != "99.59" || got.PerMonth != "0.00" {
			t.Fatalf("got state=%s interest=%q perMonth=%q, want open 99.59 0.00", got.State, got.Interest, got.PerMonth)
		}
	})

	t.Run("personal goal on household account takes member share", func(t *testing.T) {
		t.Parallel()
		row := sqlcgen.ListGoalsRow{
			SpaceID: own, SpaceKind: "personal", Amount: "6000.0000", Currency: "EUR", DueOn: "2027-07-01", AccountID: &savingsID,
		}
		acc := sqlcgen.ListAccountsRow{ID: savingsID, SpaceID: household, Currency: "EUR", Kind: "savings", Balance: "10000.00", MyBalance: "5000.00", MySharePercent: "50.00"}
		got := goal.Figures(row, map[goal.AccountKey]sqlcgen.ListAccountsRow{{ID: savingsID, Currency: "EUR"}: acc}, rates, today)
		// Half of 99.59 is 49.795 -> rounds half away from zero to 49.80.
		// (1000 - 49.80) / 5 = 190.04.
		if got.AfterTax || got.EstimatedTax != "0.00" || got.State != goal.Open || got.Interest != "49.80" || got.PerMonth != "190.04" {
			t.Fatalf("got state=%s interest=%q perMonth=%q, want open 49.80 190.04", got.State, got.Interest, got.PerMonth)
		}
	})

	t.Run("fixed-term deposit only counts payment on end day", func(t *testing.T) {
		t.Parallel()
		// Due before deposit end: yearly payment on 2028-01-01 goes to another account, so goal interest is 0.00.
		row := sqlcgen.ListGoalsRow{
			SpaceID: own, SpaceKind: "personal", Amount: "11000.0000", Currency: "EUR", DueOn: "2028-06-01", AccountID: &depositID,
		}
		acc := sqlcgen.ListAccountsRow{ID: depositID, SpaceID: own, Currency: "EUR", Kind: "fixed_term", Balance: "10000.00", MyBalance: "10000.00", MySharePercent: "100.00"}
		got := goal.Figures(row, map[goal.AccountKey]sqlcgen.ListAccountsRow{{ID: depositID, Currency: "EUR"}: acc}, rates, today)
		if got.Interest != "0.00" {
			t.Fatalf("before end day: interest=%q, want 0.00", got.Interest)
		}
		// Due on or after deposit end: only final partial payment on 2029-07-01 counts (Jan 1..Jul 1 2029 = 181/365 * 300 = 148.77).
		row.DueOn = "2029-07-01"
		got = goal.Figures(row, map[goal.AccountKey]sqlcgen.ListAccountsRow{{ID: depositID, Currency: "EUR"}: acc}, rates, today)
		if got.Interest != "148.77" {
			t.Fatalf("on end day: interest=%q, want 148.77", got.Interest)
		}
	})
}
