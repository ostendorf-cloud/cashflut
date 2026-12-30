// SPDX-License-Identifier: Elastic-2.0

package forecast

import (
	"math/big"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func rat(n int64) *big.Rat { return big.NewRat(n, 1) }

func payment(due time.Time, amount int64) contract.Payment {
	return contract.Payment{Due: due, Amount: rat(amount)}
}

func text(p point) string {
	return p.month.Format("2006-01") + " " + p.amount.FloatString(2) + " " + p.low.FloatString(2) + " " + p.high.FloatString(2)
}

func TestPoints(t *testing.T) {
	t.Parallel()
	c := course{
		today: day(2026, time.June, 15), balance: rat(1000), net: rat(200), rest: rat(50), variance: rat(10000),
		payments: []contract.Payment{
			payment(day(2026, time.June, 10), 10), payment(day(2026, time.June, 20), 10), payment(day(2026, time.September, 1), 600),
		},
	}
	got := c.points()
	if len(got) != 13 {
		t.Fatalf("%d points", len(got))
	}
	for i, want := range map[int]string{
		0:  "2026-06 1030.00 959.29 1100.71",
		3:  "2026-09 1030.00 842.92 1217.08",
		4:  "2026-10 1230.00 1017.87 1442.13",
		12: "2027-06 2830.00 2476.45 3183.55",
	} {
		if text(got[i]) != want {
			t.Errorf("point %d: %s, want %s", i, text(got[i]), want)
		}
	}
	if got[0].contracts.FloatString(2) != "20.00" || got[3].contracts.FloatString(2) != "600.00" {
		t.Errorf("contracts %s %s", got[0].contracts.FloatString(2), got[3].contracts.FloatString(2))
	}
}

// On the last day of a month nothing of it is left, and a variance of 0 gives no range.
func TestPointsWithoutRange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		variance *big.Rat
		first    string
		second   string
	}{
		{"the last day", rat(10000), "2026-06 1000.00 1000.00 1000.00", "2026-07 1200.00 1100.00 1300.00"},
		{"no variance", rat(0), "2026-06 1000.00 1000.00 1000.00", "2026-07 1200.00 1200.00 1200.00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := course{today: day(2026, time.June, 30), balance: rat(1000), net: rat(200), rest: rat(0), variance: tc.variance}.points()
			if text(got[0]) != tc.first || text(got[1]) != tc.second {
				t.Errorf("%s, %s", text(got[0]), text(got[1]))
			}
		})
	}
}

func TestLeftAndVerdict(t *testing.T) {
	t.Parallel()
	saving := payment(day(2026, time.August, 1), 1200)
	saving.Saving = true
	payments := []contract.Payment{
		// The running month and the thirteenth are not part of the average.
		payment(day(2026, time.June, 20), 999), payment(day(2026, time.July, 1), 600), payment(day(2027, time.June, 30), 600),
		payment(day(2027, time.July, 1), 999), saving,
	}
	today := day(2026, time.June, 15)
	if fixed, all := perMonth(payments, today, false), perMonth(payments, today, true); fixed.Cmp(rat(100)) != 0 || all.Cmp(rat(200)) != 0 {
		t.Fatalf("contracts per month %s and %s", fixed.FloatString(2), all.FloatString(2))
	}
	remains := left(rat(3000), rat(2000), rat(-380), rat(100))
	if remains.Cmp(rat(520)) != 0 {
		t.Fatalf("left %s", remains.FloatString(2))
	}
	for _, tc := range []struct {
		goals *big.Rat
		want  string
	}{{rat(400), Enough}, {rat(520), Enough}, {big.NewRat(52001, 100), Short}} {
		if got := verdict(tc.goals, remains); got != tc.want {
			t.Errorf("%s: %s", tc.goals.FloatString(2), got)
		}
	}
}

func TestPointsWithInterestAndDeposits(t *testing.T) {
	t.Parallel()
	c := course{
		today: day(2026, time.June, 15), balance: rat(1000), net: rat(200), rest: rat(50), variance: rat(0),
		interest: []interestEvent{
			{day: day(2026, time.June, 30), interest: big.NewRat(1699, 100)},
			{day: day(2026, time.September, 1), interest: rat(150), deposit: rat(5000)},
		},
	}
	got := c.points()
	if got[0].interest.FloatString(2) != "16.99" || got[0].deposits.FloatString(2) != "0.00" || got[0].amount.FloatString(2) != "1066.99" {
		t.Errorf("month 0: int=%s dep=%s amt=%s", got[0].interest.FloatString(2), got[0].deposits.FloatString(2), got[0].amount.FloatString(2))
	}
	if got[3].interest.FloatString(2) != "150.00" || got[3].deposits.FloatString(2) != "5000.00" || got[3].amount.FloatString(2) != "6816.99" {
		t.Errorf("month 3: int=%s dep=%s amt=%s", got[3].interest.FloatString(2), got[3].deposits.FloatString(2), got[3].amount.FloatString(2))
	}
}

func TestNetInterestRange(t *testing.T) {
	t.Parallel()
	c := course{today: day(2026, time.June, 15), balance: rat(1000), net: rat(0), rest: rat(0), variance: rat(0), interest: []interestEvent{
		{day: day(2026, time.June, 30), interest: rat(48), tax: rat(12)},
		{day: day(2026, time.June, 30), interest: rat(32), tax: rat(8)},
	}}
	points := c.points()
	if text(points[0]) != "2026-06 1080.00 1080.00 1080.00" || points[0].tax.Cmp(rat(20)) != 0 || points[1].tax.Sign() != 0 {
		t.Fatal("net interest must affect the whole range once")
	}
}

func TestScheduledBonus(t *testing.T) {
	t.Parallel()
	c := course{
		today: day(2026, time.June, 15), balance: rat(100), net: rat(-10), rest: rat(0), variance: rat(0),
		receipts: []contract.Payment{payment(day(2026, time.June, 10), 100), payment(day(2027, time.February, 28), 1200)},
	}
	points := c.points()
	if points[0].amount.Cmp(rat(200)) != 0 || points[8].low.Cmp(rat(1320)) != 0 || points[12].high.Cmp(rat(1280)) != 0 || perMonth(c.receipts, c.today, true).Cmp(rat(100)) != 0 {
		t.Fatal("incorrect overdue or annual payment")
	}
}

func TestReceiptChangesGoalVerdict(t *testing.T) {
	t.Parallel()
	d := data{currencies: map[string]*counted{"EUR": {balance: rat(100)}}, needs: map[string]*big.Rat{"EUR": rat(90)}, flows: map[string]sqlcgen.ListUsualFlowsRow{"EUR": {FullMonths: 3, Net: "-10", Rest: "0", Income: "0", Spending: "10", Variance: "0", Saved: "0", Moved: "0"}}}
	today := day(2026, time.June, 15)
	before, err := d.currency("EUR", today, nil, nil)
	if err != nil || before.GoalsState != Short {
		t.Fatal("expected shortfall", err)
	}
	after, err := d.currency("EUR", today, nil, []contract.Payment{payment(day(2027, time.February, 28), 1200)})
	if err != nil || after.GoalsState != Enough || after.LeftPerMonth != "90.00" || after.Months[12].Low != "1180.00" || after.Months[12].High != "1180.00" {
		t.Fatal("wrong range or goal verdict", err)
	}
}
