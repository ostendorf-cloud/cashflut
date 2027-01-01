// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"fmt"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPaidBy(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		entries []string
		// today is 2026-02-10 when empty.
		today string
		// want are the positions of the paying entries, from 1.
		want []int
	}{
		{
			name:    "a contract entered late",
			entries: []string{"2025-09-05 10", "2025-10-05 10", "2025-11-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{1, 2, 3, 4, 5, 6},
		},
		{
			name:    "before a price change",
			entries: []string{"2025-11-05 8", "2025-12-05 8", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{1, 2, 3, 4},
		},
		{
			name: "after the price fell a lot",
			entries: []string{
				"2025-09-05 10", "2025-10-05 10", "2025-11-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10",
				"2026-03-05 6", "2026-04-05 6",
			},
			today: "2026-04-10",
			want:  []int{1, 2, 3, 4, 5, 6, 7, 8},
		},
		{
			name: "after the price rose a lot",
			entries: []string{
				"2025-09-05 10", "2025-10-05 10", "2025-11-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10",
				"2026-03-05 15", "2026-04-05 22",
			},
			today: "2026-04-10",
			want:  []int{1, 2, 3, 4, 5, 6, 7, 8},
		},
		{
			name:    "after a missing month",
			entries: []string{"2025-10-05 10", "2025-12-05 10", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{1, 2, 3, 4},
		},
		{
			name:    "another amount and another counterparty",
			entries: []string{"2025-10-05 40", "2025-11-05 10 Shop", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{3, 4},
		},
		{
			name:    "nothing before since",
			entries: []string{"2024-10-05 10", "2026-01-05 10", "2026-02-05 10"},
			want:    []int{2, 3},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			charges := payments(t, tc.entries...)
			today := date(t, cmp.Or(tc.today, "2026-02-10"))
			states, claimed := Follow([]Contract{monthlyContract(t, 1, "10", "2026-02-05")}, charges, nil, today)
			paid := paidBy(states, charges, claimed, date(t, "2025-02-01"))
			var got []int
			for i, c := range charges {
				if slices.Contains(paid, c.ID) {
					got = append(got, i+1)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("paid %v, want %v", got, tc.want)
			}
		})
	}
}

func TestExpected(t *testing.T) {
	t.Parallel()
	today, until := "2026-06-15", "2027-06-30"
	for _, tc := range []struct {
		name     string
		change   func(*Contract)
		scope    Scope
		amount   string
		count    int
		first    string
		lastWant string
	}{
		{name: "monthly", scope: Person, amount: "10.00", count: 13, first: "2026-06-20", lastWant: "2027-06-20"},
		{
			name: "quarterly", scope: Person, amount: "10.00", count: 5, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Interval = Quarterly },
		},
		{
			name: "yearly", scope: Person, amount: "10.00", count: 1, first: "2026-09-01", lastWant: "2026-09-01",
			change: func(c *Contract) { c.Interval, c.Due = Yearly, date(t, "2026-09-01") },
		},
		{
			name: "a final end", scope: Person, amount: "10.00", count: 3, first: "2026-06-20", lastWant: "2026-08-20",
			change: func(c *Contract) { c.Ends = date(t, "2026-08-31") },
		},
		{
			name: "a renewal", scope: Person, amount: "10.00", count: 13, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Ends, c.RenewalMonths = date(t, "2026-08-31"), 12 },
		},
		{
			name: "overdue", scope: Person, amount: "10.00", count: 13, first: "2026-06-10", lastWant: "2027-06-10",
			change: func(c *Contract) { c.Due = date(t, "2026-06-10") },
		},
		{
			name: "a share", scope: Person, amount: "3.33", count: 13, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Household, c.Share = true, big.NewRat(3333, 10000) },
		},
		{
			name: "the household in full", scope: Household, amount: "10.00", count: 13, first: "2026-06-20", lastWant: "2027-06-20",
			change: func(c *Contract) { c.Household, c.Share = true, big.NewRat(3333, 10000) },
		},
		{name: "no own contract of the household", scope: Household, amount: "0.00"},
		{
			name: "no share", scope: Person, amount: "0.00",
			change: func(c *Contract) { c.Household, c.Share = true, new(big.Rat) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := monthlyContract(t, 1, "10", "2026-06-20")
			if tc.change != nil {
				tc.change(&c)
			}
			states, _, _ := follow(t, today, nil, c)
			amount, dues := states[0].expected(tc.scope, date(t, until), nativePayments)
			first, last := "", ""
			if len(dues) > 0 {
				first, last = dayText(dues[0]), dayText(dues[len(dues)-1])
			}
			if amount.FloatString(2) != tc.amount || len(dues) != tc.count || first != tc.first || last != tc.lastWant {
				t.Errorf("%s, %d from %s to %s", amount.FloatString(2), len(dues), first, last)
			}
		})
	}
}

// Many contracts and payments must not make a forecast slow.
func TestPaidByStaysFast(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-30")
	charges := make([]*Charge, 100000)
	for i := range charges {
		text := fmt.Sprintf("%d.%02d", 1+i*7919%9973, i%100)
		charges[i] = &Charge{
			ID: uuid.Must(uuid.NewV7()), AccountID: testAccount, Currency: "EUR", Text: text, Amount: rat(text),
			Date: today.AddDate(0, 0, -(i % 400)), Party: Party{Name: "Streaming"},
		}
	}
	contracts := make([]Contract, 200)
	for i := range contracts {
		contracts[i] = monthlyContract(t, i, fmt.Sprintf("%d", 10+i), "2026-06-15")
	}
	states, claimed := Follow(contracts, charges, nil, today)
	start := time.Now()
	paid := paidBy(states, charges, claimed, date(t, "2025-06-01"))
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("took %s", took)
	}
	if len(paid) <= len(claimed) {
		t.Errorf("%d paid, %d claimed", len(paid), len(claimed))
	}
}

func TestResolveLateIncomePeriods(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-30")
	in := input{income: true, through: AddMonths(today, 13), patterns: map[uuid.UUID][]pattern{}}
	for i := range maxContracts {
		c := monthlyContract(t, i, "10", "2016-06-30")
		c.Interval, c.IntervalUnit, c.IntervalCount = Custom, "week", 1
		c.Starts = date(t, "2199-01-01")
		in.contracts = append(in.contracts, c)
		for j := range maxSpacePeriods / maxContracts {
			in.patterns[c.ID] = append(in.patterns[c.ID], pattern{until: c.Starts.AddDate(0, 0, j+1), terms: c.Terms, share: c.Share})
		}
	}
	start := time.Now()
	v := in.resolve(t.Context(), today)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("resolution took %s", took)
	}
	if len(v.states) != maxContracts {
		t.Fatal("missing schedules")
	}
	for _, s := range v.states {
		if len(s.Changes) != maxSpacePeriods/maxContracts || len(s.schedule) != 1 || s.NextDue().Before(s.Starts) || days(s.Starts, s.NextDue()) >= 7 {
			t.Fatal("lost changes, followed distant periods or missed first weekly due date")
		}
	}
}

func TestResolveSharedCounterparty(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"different", "equal", "outside window"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			same, distant := name != "different", name == "outside window"
			today := date(t, "2026-06-15")
			in := input{patterns: map[uuid.UUID][]pattern{}, income: true}
			for i := range maxContracts {
				amount := fmt.Sprint(i + 1)
				if same {
					amount = "1"
				}
				c := monthlyContract(t, i, amount, "2026-06-15")
				if distant {
					c.Interval, c.Due, c.Party.IBAN = Yearly, date(t, "2026-12-15"), "shared"
				}
				in.contracts = append(in.contracts, c)
				for j := range maxSpacePeriods / maxContracts {
					until := AddMonths(today, j+1)
					if distant {
						until = today.AddDate(0, 0, j-60)
					}
					in.patterns[c.ID] = append(in.patterns[c.ID], pattern{until: until, terms: c.Terms, share: c.Share})
				}
			}
			for i := range 100000 {
				amount := fmt.Sprint(i + 1)
				if same {
					amount = "1.00"
				}
				party := Party{Name: "Streaming"}
				day := today.AddDate(0, 0, i/250-399)
				if distant {
					party = Party{Name: fmt.Sprintf("Sender %d", i), IBAN: "shared"}
					day = today.AddDate(0, 0, i/10000-9)
				}
				in.charges = append(in.charges, &Charge{ID: uuid.MustParse(fmt.Sprintf("01970000-0000-7000-8001-%012d", i)), AccountID: testAccount, Currency: "EUR", Amount: rat(amount), Text: amount, Party: party, Date: day, Restricted: true})
			}
			start := time.Now()
			v := in.resolve(t.Context(), today)
			if took := time.Since(start); took > 30*time.Second {
				t.Errorf("resolution took %s", took)
			}
			if same && len(v.claimed) != 0 || !same && len(v.claimed) == 0 {
				t.Errorf("unexpected claim count %d", len(v.claimed))
			}
		})
	}
}

func TestAmbiguousPaymentContestsAllOccurrences(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-15")
	in := input{charges: payments(t, "2026-06-15 10", "2026-06-16 10")}
	for i := range 3 {
		c := monthlyContract(t, i, "10", "2026-06-15")
		c.Party.IBAN = fmt.Sprint(i + 1)
		in.contracts = append(in.contracts, c)
	}
	for _, p := range in.charges {
		p.Restricted = true
	}
	in.charges[1].Party.IBAN = "3"
	if v := in.resolve(t.Context(), today); len(v.claimed) != 0 {
		t.Fatal("ambiguous payment left a contested occurrence available")
	}
}

func TestExactMatchingUsesNameForTermsWithoutIBAN(t *testing.T) {
	t.Parallel()
	today := date(t, "2026-06-15")
	c := monthlyContract(t, 0, "10", "2026-06-15")
	in := input{contracts: []Contract{c}, charges: payments(t, "2026-06-15 10 Other", "2026-06-15 10 Streaming")}
	for _, p := range in.charges {
		p.Restricted = true
		p.Party.IBAN = "shared"
	}
	v := in.resolve(t.Context(), today)
	if len(v.claimed) != 1 || v.links[in.charges[1].ID].Target != c.ID {
		t.Fatal("only the booking with the matching name should settle the occurrence")
	}
}

func TestInfrequentTerms(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		interval Interval
		unit     string
		count    int32
		want     bool
	}{
		{Monthly, "", 0, false}, {Quarterly, "", 0, true}, {Yearly, "", 0, true}, {Custom, "week", 4, false}, {Custom, "week", 5, true}, {Custom, "month", 1, false}, {Custom, "month", 2, true},
	} {
		var state State
		state.Interval, state.IntervalUnit, state.IntervalCount = tc.interval, tc.unit, tc.count
		if state.infrequent() != tc.want {
			t.Errorf("wrong cadence for %v", tc)
		}
	}
}

func TestReceiptCadenceAtTheDueDate(t *testing.T) {
	t.Parallel()
	c := monthlyContract(t, 1, "1000", "2026-01-15")
	old := pattern{until: date(t, "2026-03-01"), terms: c.Terms, share: c.Share}
	c.Interval, c.Due = Quarterly, date(t, "2026-03-15")
	in := input{
		income: true, contracts: []Contract{c}, through: date(t, "2026-06-30"),
		patterns: map[uuid.UUID][]pattern{c.ID: {old}},
	}
	v := in.resolve(t.Context(), date(t, "2026-01-10"))
	got := expectedPayments(v.states, Person, in.through)
	want := []string{"2026-01-15", "2026-02-15", "2026-03-15", "2026-06-15"}
	if len(got) != len(want) {
		t.Fatalf("got %d receipts, want %d", len(got), len(want))
	}
	for i, due := range want {
		if got[i].Due != date(t, due) || got[i].Infrequent != (i >= 2) {
			t.Errorf("wrong due date or cadence for receipt %d", i)
		}
	}
}

// expectedPayments lists what the contracts still expect until a day, as the scope counts it.
func expectedPayments(states []State, scope Scope, until time.Time) (out []Payment) {
	return nativePayments.payments(states, scope, until)
}
