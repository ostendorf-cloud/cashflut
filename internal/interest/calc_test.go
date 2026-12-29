// SPDX-License-Identifier: Elastic-2.0

package interest

import (
	"math/big"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
)

func mustDay(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatalf("parse day %q: %v", s, err)
	}
	return d
}

func dayPtr(t *testing.T, s string) *time.Time {
	t.Helper()
	d := mustDay(t, s)
	return &d
}

func mustRat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("parse rat %q", s)
	}
	return r
}

func constBalances(from, to time.Time, amount *big.Rat) map[time.Time]*big.Rat {
	m := map[time.Time]*big.Rat{}
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		m[d] = cloneRat(amount)
	}
	return m
}

func paymentStrings(payments []Payment) []string {
	out := make([]string, len(payments))
	for i, p := range payments {
		s := p.Day.Format(time.DateOnly) + ":" + p.Interest.FloatString(2)
		if p.Principal != nil {
			s += "+" + p.Principal.FloatString(2)
		}
		out[i] = s
	}
	return out
}

func TestPaymentsTable(t *testing.T) {
	t.Parallel()
	tenK := mustRat(t, "10000.00")

	cases := []struct {
		name         string
		kind         string
		terms        []Term
		daily        map[time.Time]*big.Rat
		todayBalance *big.Rat
		today        string
		until        string
		want         []string
	}{
		{
			name: "Jan Feb Mar 2027 monthly 2%",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), tenK),
			todayBalance: tenK,
			today:        "2027-01-01",
			until:        "2027-03-31",
			want:         []string{"2027-01-31:16.99", "2027-02-28:15.37", "2027-03-31:17.04"},
		},
		{
			name: "Jan Feb Mar 2028 leap year monthly 2%",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2028-01-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
			},
			daily:        constBalances(mustDay(t, "2028-01-01"), mustDay(t, "2028-01-01"), tenK),
			todayBalance: tenK,
			today:        "2028-01-01",
			until:        "2028-03-31",
			want:         []string{"2028-01-31:16.94", "2028-02-29:15.87", "2028-03-31:17.00"},
		},
		{
			name: "March 2027 rate changes on 16 March to 1.5%",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-03-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-03-16"), Rate: mustRat(t, "1.5"), Payout: PayoutMonthly},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-03-01"), tenK),
			todayBalance: tenK,
			today:        "2027-03-01",
			until:        "2027-03-31",
			want:         []string{"2027-03-31:14.79"},
		},
		{
			name: "January 2027 3% up to 5000 above 1%",
			kind: KindSavings,
			terms: []Term{
				{
					ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"),
					Rate: mustRat(t, "3"), Payout: PayoutMonthly,
					AmountLimit: mustRat(t, "5000.00"), BaseRate: mustRat(t, "1"),
				},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), tenK),
			todayBalance: tenK,
			today:        "2027-01-01",
			until:        "2027-01-31",
			want:         []string{"2027-01-31:16.99"},
		},
		{
			name: "January 2027 rate 0",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "0"), Payout: PayoutMonthly},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), tenK),
			todayBalance: tenK,
			today:        "2027-01-01",
			until:        "2027-01-31",
			want:         []string{"2027-01-31:0.00"},
		},
		{
			name: "January 2027 rate -0.5%",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "-0.5"), Payout: PayoutMonthly},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), tenK),
			todayBalance: tenK,
			today:        "2027-01-01",
			until:        "2027-01-31",
			want:         []string{"2027-01-31:-4.25"},
		},
		{
			name: "2027 paid yearly",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "2"), Payout: PayoutYearly},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), tenK),
			todayBalance: tenK,
			today:        "2027-01-01",
			until:        "2027-12-31",
			want:         []string{"2027-12-31:200.00"},
		},
		{
			name: "Deposit 3% 1 July 2027 to 1 July 2029 yearly",
			kind: KindFixedTerm,
			terms: []Term{
				{ID: uuid.New(), Kind: KindFixedTerm, ValidFrom: mustDay(t, "2027-07-01"), Rate: mustRat(t, "3"), Payout: PayoutYearly, EndsOn: dayPtr(t, "2029-07-01")},
			},
			todayBalance: tenK,
			today:        "2027-07-01",
			until:        "2029-12-31",
			want:         []string{"2028-07-01:300.00", "2029-07-01:300.00+10000.00"},
		},
		{
			name: "Deposit 3% 1 July 2027 to 1 January 2028 at end",
			kind: KindFixedTerm,
			terms: []Term{
				{ID: uuid.New(), Kind: KindFixedTerm, ValidFrom: mustDay(t, "2027-07-01"), Rate: mustRat(t, "3"), Payout: PayoutAtEnd, EndsOn: dayPtr(t, "2028-01-01")},
			},
			todayBalance: tenK,
			today:        "2027-07-01",
			until:        "2028-12-31",
			want:         []string{"2028-01-01:150.82+10000.00"},
		},
		{
			name: "Offer ending mid-month without base_rate",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "3"), Payout: PayoutMonthly, EndsOn: dayPtr(t, "2027-01-15")},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), tenK),
			todayBalance: tenK,
			today:        "2027-01-01",
			until:        "2027-02-28",
			// 10000 * 0.03 * 15 / 365 = 12.3287... -> 12.33; Feb earns nothing and emits nothing.
			want: []string{"2027-01-31:12.33"},
		},
		{
			name: "Offer ending mid-month with base_rate 1%",
			kind: KindSavings,
			terms: []Term{
				{
					ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "3"),
					Payout: PayoutMonthly, EndsOn: dayPtr(t, "2027-01-15"), BaseRate: mustRat(t, "1"),
				},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), tenK),
			todayBalance: tenK,
			today:        "2027-01-01",
			until:        "2027-02-28",
			// Jan: (15*3 + 16*1) * 100 / 365 = 6100/365 = 16.7123 -> 16.71.
			// Feb: 10016.71 * 0.01 * 28 / 365 = 7.684 -> 7.68.
			want: []string{"2027-01-31:16.71", "2027-02-28:7.68"},
		},
		{
			name: "Deposit from 29 February",
			kind: KindFixedTerm,
			terms: []Term{
				{ID: uuid.New(), Kind: KindFixedTerm, ValidFrom: mustDay(t, "2028-02-29"), Rate: mustRat(t, "3"), Payout: PayoutYearly, EndsOn: dayPtr(t, "2030-02-28")},
			},
			todayBalance: tenK,
			today:        "2028-02-29",
			until:        "2030-12-31",
			want:         []string{"2029-02-28:300.00", "2030-02-28:300.00+10000.00"},
		},
		{
			name: "Renewed deposit keeps principal invested on first end date",
			kind: KindFixedTerm,
			terms: []Term{
				{ID: uuid.New(), Kind: KindFixedTerm, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "3"), Payout: PayoutAtEnd, EndsOn: dayPtr(t, "2028-01-01")},
				{ID: uuid.New(), Kind: KindFixedTerm, ValidFrom: mustDay(t, "2028-01-01"), Rate: mustRat(t, "2.5"), Payout: PayoutAtEnd, EndsOn: dayPtr(t, "2029-01-01")},
			},
			todayBalance: tenK,
			today:        "2027-06-01",
			until:        "2029-12-31",
			want:         []string{"2028-01-01:300.00", "2029-01-01:250.00+10000.00"},
		},
		{
			name: "Negative balance earns nothing",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-01"), mustRat(t, "-500.00")),
			todayBalance: mustRat(t, "-500.00"),
			today:        "2027-01-01",
			until:        "2027-01-31",
			want:         []string{"2027-01-31:0.00"},
		},
		{
			name: "Unknown balance at start of year only earns from known day",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
			},
			// Balance known from 16 Jan onward (16 days in Jan: 16..31).
			daily:        constBalances(mustDay(t, "2027-01-16"), mustDay(t, "2027-01-20"), tenK),
			todayBalance: tenK,
			today:        "2027-01-20",
			until:        "2027-01-31",
			// 10000 * 0.02 * 16 / 365 = 8.7671... -> 8.77.
			want: []string{"2027-01-31:8.77"},
		},
		{
			name: "Payment on today counts as booked and is not returned",
			kind: KindSavings,
			terms: []Term{
				{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
			},
			daily:        constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-31"), tenK),
			todayBalance: tenK,
			today:        "2027-01-31",
			until:        "2027-02-28",
			// Feb earns on 10000 (not 10016.99): 10000 * 0.02 * 28 / 365 = 15.342 -> 15.34.
			want: []string{"2027-02-28:15.34"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := paymentStrings(Payments(tc.kind, tc.terms, tc.daily, tc.todayBalance, mustDay(t, tc.today), mustDay(t, tc.until)))
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("payments mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestYearEstimateUnknownStart(t *testing.T) {
	t.Parallel()
	tenK := mustRat(t, "10000.00")
	terms := []Term{
		{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
	}
	daily := constBalances(mustDay(t, "2027-01-16"), mustDay(t, "2027-01-20"), tenK)
	yr := YearEstimate(KindSavings, terms, daily, tenK, mustDay(t, "2027-01-20"))
	if yr == nil {
		t.Fatal("expected year estimate")
	}
	if got := yr.From.Format(time.DateOnly); got != "2027-01-16" {
		t.Errorf("from = %s, want 2027-01-16", got)
	}
	// Jan 16..20 = 5 days: 10000 * 0.02 * 5 / 365 = 2.7397 -> 2.74.
	if got := yr.Earned.FloatString(2); got != "2.74" {
		t.Errorf("earned = %s, want 2.74", got)
	}
}

func TestLongHorizonPerformance(t *testing.T) {
	t.Parallel()
	tenK := mustRat(t, "10000.00")
	terms := []Term{
		{ID: uuid.New(), Kind: KindSavings, ValidFrom: mustDay(t, "2027-01-01"), Rate: mustRat(t, "2"), Payout: PayoutMonthly},
	}
	p := Payments(KindSavings, terms, constBalances(mustDay(t, "2027-01-01"), mustDay(t, "2027-01-15"), tenK), tenK, mustDay(t, "2027-01-15"), mustDay(t, "2200-12-31"))
	if len(p) != (2200-2027+1)*12 {
		t.Fatalf("got %d monthly payments, want %d", len(p), (2200-2027+1)*12)
	}
}

func TestSuggest(t *testing.T) {
	t.Parallel()
	tenK := mustRat(t, "10000.00")
	bal2026to2028 := constBalances(mustDay(t, "2025-01-01"), mustDay(t, "2028-12-31"), tenK)

	t.Run("January 2027 gives 2.00 monthly", func(t *testing.T) {
		t.Parallel()
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "16.99")},
			{Day: mustDay(t, "2027-01-31"), Amount: mustRat(t, "16.99")},
		}
		s := Suggest(bookings, bal2026to2028, nil, mustDay(t, "2027-02-05"))
		if s == nil {
			t.Fatal("want suggestion, got nil")
		}
		if got := s.Rate.FloatString(2); got != "2.00" {
			t.Errorf("rate = %s, want 2.00", got)
		}
		if s.Payout != PayoutMonthly || s.Payments != 2 || s.ValidFrom.Format(time.DateOnly) != "2027-01-01" {
			t.Errorf("got %+v", s)
		}
	})

	t.Run("Quarterly payments", func(t *testing.T) {
		t.Parallel()
		// Q1 2027: 90 days at 2.5%: 10000 * 0.025 * 90 / 365 = 61.64.
		// Q2 2027: 91 days at 2.5%: 10000 * 0.025 * 91 / 365 = 62.33.
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "63.01")},
			{Day: mustDay(t, "2027-03-31"), Amount: mustRat(t, "61.64")},
			{Day: mustDay(t, "2027-06-30"), Amount: mustRat(t, "62.33")},
		}
		s := Suggest(bookings, bal2026to2028, nil, mustDay(t, "2027-07-05"))
		if s == nil || s.Rate.FloatString(2) != "2.50" || s.Payout != PayoutQuarterly || s.Payments != 3 || s.ValidFrom.Format(time.DateOnly) != "2027-01-01" {
			t.Fatalf("got %+v", s)
		}
	})

	t.Run("Yearly payments", func(t *testing.T) {
		t.Parallel()
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "200.00")},
			{Day: mustDay(t, "2027-12-31"), Amount: mustRat(t, "200.00")},
		}
		s := Suggest(bookings, bal2026to2028, nil, mustDay(t, "2028-01-10"))
		if s == nil || s.Rate.FloatString(2) != "2.00" || s.Payout != PayoutYearly || s.Payments != 2 || s.ValidFrom.Format(time.DateOnly) != "2027-01-01" {
			t.Fatalf("got %+v", s)
		}
	})

	t.Run("Bank counting 360 days snaps to 0.05", func(t *testing.T) {
		t.Parallel()
		// 1.50% actual/360 in January 2027 (31 days): 10000 * 0.015 * 31 / 360 = 12.92.
		// Under 365 days rawRate = 1.5212%, nearest 0.05 is 1.50%, diff is 1.39% <= 1.5%.
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "12.92")},
			{Day: mustDay(t, "2027-01-31"), Amount: mustRat(t, "12.92")},
		}
		s := Suggest(bookings, bal2026to2028, nil, mustDay(t, "2027-02-05"))
		if s == nil || s.Rate.FloatString(2) != "1.50" {
			t.Fatalf("got %+v, want 1.50", s)
		}
	})

	t.Run("Booking on first working day of next month", func(t *testing.T) {
		t.Parallel()
		bookings := []Booking{
			{Day: mustDay(t, "2027-01-02"), Amount: mustRat(t, "16.99")},
			{Day: mustDay(t, "2027-02-01"), Amount: mustRat(t, "16.99")},
		}
		s := Suggest(bookings, bal2026to2028, nil, mustDay(t, "2027-02-05"))
		if s == nil || s.Rate.FloatString(2) != "2.00" || s.ValidFrom.Format(time.DateOnly) != "2027-01-01" {
			t.Fatalf("got %+v", s)
		}
	})

	t.Run("Rate changed stops lookback at new rate", func(t *testing.T) {
		t.Parallel()
		// Jan 2027 at 3% (25.48), Feb 2027 at 2% (15.34), Mar 2027 at 2% (16.99).
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "25.48")},
			{Day: mustDay(t, "2027-01-31"), Amount: mustRat(t, "25.48")},
			{Day: mustDay(t, "2027-02-28"), Amount: mustRat(t, "15.34")},
			{Day: mustDay(t, "2027-03-31"), Amount: mustRat(t, "16.99")},
		}
		s := Suggest(bookings, bal2026to2028, nil, mustDay(t, "2027-04-05"))
		if s == nil || s.Rate.FloatString(2) != "2.00" || s.Payments != 3 || s.ValidFrom.Format(time.DateOnly) != "2027-02-01" {
			t.Fatalf("got %+v", s)
		}
	})

	t.Run("Too few balances returns nil", func(t *testing.T) {
		t.Parallel()
		partial := constBalances(mustDay(t, "2027-01-10"), mustDay(t, "2027-01-31"), tenK)
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "16.99")},
			{Day: mustDay(t, "2027-01-31"), Amount: mustRat(t, "16.99")},
		}
		if s := Suggest(bookings, partial, nil, mustDay(t, "2027-02-05")); s != nil {
			t.Fatalf("want nil, got %+v", s)
		}
	})

	t.Run("One booking only returns nil", func(t *testing.T) {
		t.Parallel()
		bookings := []Booking{{Day: mustDay(t, "2027-01-31"), Amount: mustRat(t, "16.99")}}
		if s := Suggest(bookings, bal2026to2028, nil, mustDay(t, "2027-02-05")); s != nil {
			t.Fatalf("want nil, got %+v", s)
		}
	})

	t.Run("Amounts too small returns nil", func(t *testing.T) {
		t.Parallel()
		smallBal := constBalances(mustDay(t, "2026-12-01"), mustDay(t, "2027-02-05"), mustRat(t, "100.00"))
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "0.17")},
			{Day: mustDay(t, "2027-01-31"), Amount: mustRat(t, "0.17")},
		}
		if s := Suggest(bookings, smallBal, nil, mustDay(t, "2027-02-05")); s != nil {
			t.Fatalf("want nil for small balance, got %+v", s)
		}
	})

	t.Run("Same rate already in force returns nil", func(t *testing.T) {
		t.Parallel()
		bookings := []Booking{
			{Day: mustDay(t, "2026-12-31"), Amount: mustRat(t, "16.99")},
			{Day: mustDay(t, "2027-01-31"), Amount: mustRat(t, "16.99")},
		}
		cur := &Current{Rate: mustRat(t, "2"), Payout: PayoutMonthly}
		if s := Suggest(bookings, bal2026to2028, cur, mustDay(t, "2027-02-05")); s != nil {
			t.Fatalf("want nil when current rate matches, got %+v", s)
		}
	})
}

func TestScopedPayouts(t *testing.T) {
	t.Parallel()
	today := mustDay(t, "2026-01-01")
	end := endOfYear(today)
	a, b := uuid.New(), uuid.New()
	for _, tc := range []struct{ rate, left, net, tax, other string }{
		{"25", "20", "48.00", "12.00", "32.00"}, {"0", "0", "60.00", "0.00", "40.00"}, {"100", "100", "60.00", "0.00", "40.00"}, {"100", "0", "0.00", "60.00", "0.00"},
	} {
		t.Run(tc.rate+"-"+tc.left, func(t *testing.T) {
			t.Parallel()
			l := FromSnapshots(nil, today)
			l.settings = map[string]TaxSettings{"personal": {Enabled: true, Rate: tc.rate, RemainingAllowance: tc.left, AnnualAllowance: "1000"}}
			for id, amount := range map[uuid.UUID]int64{a: 6000, b: 4000, uuid.New(): 5000, uuid.New(): 8000} {
				bal := big.NewRat(amount, 1)
				e := &accountEntry{balance: bal, terms: []Term{{Kind: KindSavings, ValidFrom: today, Rate: big.NewRat(1, 1), Payout: PayoutYearly}}, daily: constBalances(today, today, bal)}
				e.row.Kind, e.row.Currency, e.row.MySharePercent = KindSavings, "EUR", "100"
				if amount == 5000 {
					e.row.MySharePercent = "0"
				}
				if amount == 8000 {
					e.row.Currency = "USD"
				}
				l.accounts[id] = e
			}
			p, ok := l.NetPayments("personal", a, end)
			if !ok || len(p) != 1 || p[0].Interest.FloatString(2) != tc.net || p[0].Tax.FloatString(2) != tc.tax {
				t.Fatal("wrong personal deduction")
			}
			other, _ := l.NetPayments("personal", b, end.AddDate(1, 0, 0))
			if len(other) != 2 || other[0].Interest.FloatString(2) != tc.other || other[1].Tax.Sign() != 0 {
				t.Fatal("wrong allocation or reset")
			}
			again, _ := l.NetPayments("personal", a, end)
			if len(again) != 1 || again[0].Interest.Cmp(p[0].Interest) != 0 {
				t.Fatal("later horizon changed earlier estimate")
			}
			if _, ok := l.NetPayments("household", a, end); ok {
				t.Fatal("disabled scope")
			}
		})
	}
}

func TestNetCompounding(t *testing.T) {
	t.Parallel()
	today := mustDay(t, "2026-01-01")
	id := uuid.New()
	bal := big.NewRat(10000, 1)
	l := FromSnapshots([]AccountSnapshot{{AccountID: id, Kind: KindSavings, Balance: bal, Daily: constBalances(today, today, bal), Terms: []Term{{Kind: KindSavings, ValidFrom: today, Rate: big.NewRat(365, 10), Payout: PayoutMonthly, AmountLimit: big.NewRat(10100, 1), BaseRate: big.NewRat(1, 1)}}}}, today)
	e := l.accounts[id]
	e.row.Currency, e.row.MySharePercent, e.row.SpaceKind = "EUR", "50", "household"
	l.settings = map[string]TaxSettings{"personal": {Enabled: true, Rate: "100", AnnualAllowance: "0", RemainingAllowance: "0"}}
	payments, _ := l.NetPayments("personal", id, endOfYear(today))
	if len(payments) != 12 || payments[0].Tax.FloatString(2) != "155.00" || payments[1].Tax.FloatString(2) != "140.00" {
		t.Fatal("tax was reinvested")
	}
}

func TestMaturityUsesPaymentYear(t *testing.T) {
	t.Parallel()
	today := mustDay(t, "2026-01-01")
	end := mustDay(t, "2028-01-01")
	id := uuid.New()
	l := FromSnapshots([]AccountSnapshot{{AccountID: id, Kind: KindFixedTerm, Balance: big.NewRat(10000, 1), Terms: []Term{{Kind: KindFixedTerm, ValidFrom: today, EndsOn: &end, Rate: big.NewRat(1, 1), Payout: PayoutAtEnd}}}}, today)
	e := l.accounts[id]
	e.row.Currency, e.row.MySharePercent, e.row.SpaceKind = "EUR", "50", "household"
	l.settings = map[string]TaxSettings{
		"personal":  {Enabled: true, Rate: "25", AnnualAllowance: "20", RemainingAllowance: "0"},
		"household": {Enabled: true, Rate: "50", AnnualAllowance: "100", RemainingAllowance: "0"},
	}
	for _, tc := range []struct{ scope, net, tax string }{{"personal", "80.00", "20.00"}, {"household", "150.00", "50.00"}} {
		early, ok := l.NetPayments(tc.scope, id, endOfYear(today))
		if !ok || len(early) != 0 {
			t.Fatal("interest paid before maturity")
		}
		p, _ := l.NetPayments(tc.scope, id, end)
		if len(p) != 1 || p[0].Interest.FloatString(2) != tc.net || p[0].Tax.FloatString(2) != tc.tax || p[0].Principal.Cmp(e.balance) != 0 {
			t.Fatal("wrong maturity amount", tc.scope)
		}
	}
}
