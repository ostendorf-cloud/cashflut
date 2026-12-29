// SPDX-License-Identifier: Elastic-2.0

package alert_test

import (
	"fmt"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/alert"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/interest"
	"github.com/ostendorf-cloud/cashflut/internal/overview"
)

const today = "2026-06-20"

var (
	giro, other = id(100), id(101)
	// before is a moment before every row was stored.
	before = day("2026-01-01")
)

func id(n int) uuid.UUID { return uuid.MustParse(fmt.Sprintf("01970000-0000-7000-8000-%012d", n)) }

func day(text string) time.Time {
	d, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return d
}

func rat(text string) *big.Rat {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		panic("no number: " + text)
	}
	return r
}

// row is a charge of the bank at Shop on the account giro, stored on its booking date.
type row struct {
	date, amount, party, iban, currency, origin, stored string
	account                                             uuid.UUID
}

func charges(rows []row) []*contract.Charge {
	out := make([]*contract.Charge, len(rows))
	for i, r := range rows {
		c := &contract.Charge{
			ID: id(i + 1), AccountID: giro, Date: day(r.date), Amount: rat(r.amount), Currency: "EUR",
			Party: contract.Party{Name: "Shop", IBAN: r.iban}, Origin: "bank", Stored: day(r.date).Add(time.Hour),
		}
		if r.party != "" {
			c.Party.Name = strings.TrimPrefix(r.party, "-")
		}
		if r.currency != "" {
			c.Currency = r.currency
		}
		if r.origin != "" {
			c.Origin = r.origin
		}
		if r.stored != "" {
			c.Stored = day(r.stored)
		}
		if r.account != uuid.Nil {
			c.AccountID = r.account
		}
		out[i] = c
	}
	return out
}

func evaluate(t *testing.T, in alert.Input, wanted alert.Wanted) []alert.Alert {
	t.Helper()
	in.Today = day(today)
	out, err := alert.Evaluate(t.Context(), in, wanted)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// due lists the positions, from 1, of the rows whose ID is a subject.
func due(t *testing.T, rows []row, wanted alert.Wanted) (out []int) {
	t.Helper()
	for _, a := range evaluate(t, alert.Input{Signals: contract.Signals{Charges: charges(rows)}}, wanted) {
		for _, subject := range a.Subjects {
			for i := range rows {
				if subject == id(i+1).String() {
					out = append(out, i+1)
				}
			}
		}
	}
	return out
}

func TestUnusualCharge(t *testing.T) {
	t.Parallel()
	usual := []row{{date: "2026-03-15", amount: "10"}, {date: "2026-04-15", amount: "20"}, {date: "2026-05-15", amount: "15"}}
	with := func(more ...row) []row { return append(append([]row{}, usual...), more...) }
	for name, tc := range map[string]struct {
		rows []row
		want []int
	}{
		"a cent above twice the largest":            {with(row{date: "2026-06-19", amount: "40.01"}), []int{4}},
		"exactly twice the largest":                 {with(row{date: "2026-06-19", amount: "40"}), nil},
		"two earlier charges":                       {append(with()[1:], row{date: "2026-06-19", amount: "99"}), nil},
		"one earlier charge is too old":             {[]row{{date: "2025-06-18", amount: "10"}, usual[1], usual[2], {date: "2026-06-19", amount: "99"}}, nil},
		"a charge 12 months old counts":             {[]row{{date: "2025-06-19", amount: "10"}, usual[1], usual[2], {date: "2026-06-19", amount: "99"}}, []int{4}},
		"another account":                           {with(row{date: "2026-06-19", amount: "99", account: other}), nil},
		"another currency":                          {with(row{date: "2026-06-19", amount: "99", currency: "USD"}), nil},
		"another counterparty":                      {with(row{date: "2026-06-19", amount: "99", party: "Other"}), nil},
		"the name of another case":                  {with(row{date: "2026-06-19", amount: "99", party: "SHOP"}), []int{4}},
		"no counterparty":                           {[]row{{date: "2026-03-15", amount: "1", party: "-"}, {date: "2026-04-15", amount: "1", party: "-"}, {date: "2026-05-15", amount: "1", party: "-"}, {date: "2026-06-19", amount: "9", party: "-"}}, nil},
		"a charge with an IBAN, by name":            {with(row{date: "2026-06-19", amount: "99", iban: "DE89370400440532013000"}), []int{4}},
		"booked 7 days ago":                         {with(row{date: "2026-06-13", amount: "99"}), []int{4}},
		"booked 8 days ago":                         {with(row{date: "2026-06-12", amount: "99"}), nil},
		"stored before the kind was active":         {with(row{date: "2026-06-19", amount: "99", stored: "2025-12-31"}), nil},
		"entered by hand":                           {with(row{date: "2026-06-19", amount: "99", origin: "manual"}), nil},
		"earlier rows entered by hand do not count": {[]row{usual[0], usual[1], {date: "2026-05-15", amount: "15", origin: "manual"}, {date: "2026-06-19", amount: "99"}}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tc.want, due(t, tc.rows, alert.Wanted{Unusual: &before})); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestDoubleCharge(t *testing.T) {
	t.Parallel()
	pair := func(first, second row) []row {
		for _, r := range []*row{&first, &second} {
			if r.amount == "" {
				r.amount = "4.50"
			}
		}
		if first.date == "" {
			first.date = "2026-06-18"
		}
		if second.date == "" {
			second.date = "2026-06-18"
		}
		return []row{first, second}
	}
	for name, tc := range map[string]struct {
		rows []row
		want []int
	}{
		"on one day":                      {pair(row{}, row{}), []int{2}},
		"a day apart":                     {pair(row{date: "2026-06-17"}, row{}), []int{2}},
		"two days apart":                  {pair(row{date: "2026-06-16"}, row{}), nil},
		"other amounts":                   {pair(row{}, row{amount: "4.51"}), nil},
		"other currencies":                {pair(row{}, row{currency: "USD"}), nil},
		"other accounts":                  {pair(row{}, row{account: other}), nil},
		"a file and the bank":             {pair(row{origin: "import-1"}, row{}), nil},
		"two files":                       {pair(row{origin: "import-1"}, row{origin: "import-2"}), nil},
		"two rows of one file":            {pair(row{origin: "import-1"}, row{origin: "import-1"}), []int{2}},
		"entered by hand":                 {pair(row{origin: "manual"}, row{origin: "manual"}), nil},
		"booked 8 days ago":               {pair(row{date: "2026-06-12"}, row{date: "2026-06-12"}), nil},
		"only the first was stored new":   {pair(row{stored: "2026-06-18"}, row{stored: "2025-12-31"}), []int{2}},
		"both stored before":              {pair(row{stored: "2025-12-31"}, row{stored: "2025-12-31"}), nil},
		"three equal charges":             {append(pair(row{}, row{}), row{date: "2026-06-18", amount: "4.50"}), []int{2}},
		"a habit":                         {append([]row{{date: "2026-03-01", amount: "3"}, {date: "2026-03-02", amount: "3"}}, pair(row{}, row{})...), nil},
		"a habit of more than 12 months":  {append([]row{{date: "2025-06-17", amount: "3"}, {date: "2025-06-17", amount: "3"}}, pair(row{}, row{})...), []int{4}},
		"a pair with and without IBAN":    {pair(row{}, row{iban: "DE89370400440532013000"}), []int{2}},
		"a habit with and without IBAN":   {append([]row{{date: "2026-03-01", amount: "3"}, {date: "2026-03-02", amount: "3", iban: "DE89370400440532013000"}}, pair(row{iban: "DE89370400440532013000"}, row{iban: "DE89370400440532013000"})...), nil},
		"a file and the bank is no habit": {append([]row{{date: "2026-03-01", amount: "3", origin: "import-1"}, {date: "2026-03-01", amount: "3"}}, pair(row{}, row{})...), []int{4}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tc.want, due(t, tc.rows, alert.Wanted{Double: &before})); diff != "" {
				t.Error(diff)
			}
		})
	}
}

// account has the balance and the share of the person.
func account(kind, currency, balance, share string) sqlcgen.ListAccountsRow {
	return sqlcgen.ListAccountsRow{Kind: kind, Currency: currency, MyBalance: balance, MySharePercent: share}
}

func payment(account int, amount string) contract.Payment {
	return contract.Payment{AccountID: id(account), Currency: "EUR", Amount: rat(amount)}
}

func TestLowLeftover(t *testing.T) {
	t.Parallel()
	euro := []string{"EUR:2026-06"}
	for name, tc := range map[string]struct {
		accounts         []sqlcgen.ListAccountsRow
		income, payments []contract.Payment
		below            string
		want             []string
	}{
		"exactly the amount":                             {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "100", "100")}, below: "100"},
		"a cent less":                                    {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "99.99", "100")}, below: "100", want: euro},
		"payments and income":                            {accounts: []sqlcgen.ListAccountsRow{account("card", "EUR", "50", "100")}, income: []contract.Payment{payment(0, "100")}, payments: []contract.Payment{payment(0, "150.01")}, below: "0", want: euro},
		"income keeps it at 0":                           {accounts: []sqlcgen.ListAccountsRow{account("cash", "EUR", "50", "100")}, income: []contract.Payment{payment(0, "100")}, payments: []contract.Payment{payment(0, "150")}, below: "0"},
		"savings do not count":                           {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "1", "100"), account("savings", "EUR", "1000", "100")}, payments: []contract.Payment{payment(0, "2"), payment(1, "0")}, income: []contract.Payment{payment(1, "1000")}, below: "0", want: euro},
		"fixed term excludes income and balance":         {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "1", "100"), account("fixed_term", "EUR", "100", "100")}, income: []contract.Payment{payment(1, "100")}, below: "2", want: euro},
		"fixed term excludes payments":                   {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "1", "100"), account("fixed_term", "EUR", "0", "100")}, payments: []contract.Payment{payment(1, "100")}, below: "0"},
		"a share of nothing":                             {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "", "0")}, below: "100"},
		"a missing balance":                              {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "1", "100"), account("card", "EUR", "", "50"), account("current", "USD", "1", "100")}, below: "100", want: []string{"USD:2026-06"}},
		"payment in another currency of another account": {accounts: []sqlcgen.ListAccountsRow{account("current", "USD", "50", "100"), account("current", "EUR", "5", "100")}, payments: []contract.Payment{payment(0, "10")}, below: "0"},
		"two currencies, one below":                      {accounts: []sqlcgen.ListAccountsRow{account("current", "EUR", "500", "100"), account("current", "USD", "50", "100")}, below: "100", want: []string{"USD:2026-06"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := alert.Input{Accounts: map[goal.AccountKey]sqlcgen.ListAccountsRow{}, Signals: contract.Signals{Income: tc.income, Payments: tc.payments}}
			in.Availability = overview.Availability{}
			for i, a := range tc.accounts {
				key := goal.AccountKey{ID: id(i), Currency: a.Currency}
				in.Accounts[key] = a
				in.Availability[key] = sqlcgen.ListOverviewAccountsRow{Availability: "manual"}
			}
			var got []string
			for _, a := range evaluate(t, in, alert.Wanted{LeftoverBelow: rat(tc.below)}) {
				got = append(got, a.Subjects...)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestNoticeDate(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cancelBy string
		renewal  int
		ended    bool
		want     bool
	}{
		"today":                  {cancelBy: today, renewal: 12, want: true},
		"in 14 days":             {cancelBy: "2026-07-04", renewal: 12, want: true},
		"in 15 days":             {cancelBy: "2026-07-05", renewal: 12},
		"yesterday":              {cancelBy: "2026-06-19", renewal: 12},
		"ended":                  {cancelBy: today, renewal: 12, ended: true},
		"an end that is final":   {cancelBy: today},
		"no date to give notice": {renewal: 12},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			state := contract.State{Contract: contract.Contract{ID: id(7), Terms: contract.Terms{RenewalMonths: tc.renewal}}, Ended: tc.ended}
			if tc.cancelBy != "" {
				state.CancelBy = day(tc.cancelBy)
			}
			got := evaluate(t, alert.Input{Signals: contract.Signals{States: []contract.State{state}}}, alert.Wanted{Notice: true})
			var want []alert.Alert
			if tc.want {
				want = []alert.Alert{{Kind: alert.NoticeDate, Subjects: []string{id(7).String() + ":" + tc.cancelBy}}}
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestDepositAndOfferEnding(t *testing.T) {
	t.Parallel()
	termID := id(11)
	nextID := id(12)
	for name, tc := range map[string]struct {
		kind      string
		endsOn    string
		hasLater  bool
		wantDep   bool
		wantOffer bool
	}{
		"deposit today":         {kind: interest.KindFixedTerm, endsOn: today, wantDep: true},
		"deposit in 14 days":    {kind: interest.KindFixedTerm, endsOn: "2026-07-04", wantDep: true},
		"deposit in 15 days":    {kind: interest.KindFixedTerm, endsOn: "2026-07-05"},
		"deposit yesterday":     {kind: interest.KindFixedTerm, endsOn: "2026-06-19"},
		"deposit renewed":       {kind: interest.KindFixedTerm, endsOn: "2026-07-01", hasLater: true},
		"offer today":           {kind: interest.KindSavings, endsOn: today, wantOffer: true},
		"offer in 14 days":      {kind: interest.KindSavings, endsOn: "2026-07-04", wantOffer: true},
		"offer in 15 days":      {kind: interest.KindSavings, endsOn: "2026-07-05"},
		"offer yesterday":       {kind: interest.KindSavings, endsOn: "2026-06-19"},
		"offer with later term": {kind: interest.KindSavings, endsOn: "2026-07-01", hasLater: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			endDay := day(tc.endsOn)
			payout := interest.PayoutAtEnd
			if tc.kind == interest.KindSavings {
				payout = interest.PayoutMonthly
			}
			terms := []interest.Term{
				{ID: termID, Kind: tc.kind, ValidFrom: day("2026-01-01"), Rate: rat("3"), Payout: payout, EndsOn: &endDay},
			}
			if tc.hasLater {
				laterEnd := day("2027-07-01")
				terms = append(terms, interest.Term{
					ID: nextID, Kind: tc.kind, ValidFrom: endDay, Rate: rat("2.5"), Payout: payout, EndsOn: &laterEnd,
				})
			}
			loaded := interest.FromSnapshots([]interest.AccountSnapshot{
				{AccountID: giro, Kind: tc.kind, Balance: rat("10000"), Terms: terms},
			}, day(today))
			got := evaluate(t, alert.Input{Interest: loaded}, alert.Wanted{DepositEnding: true, OfferEnding: true})
			var want []alert.Alert
			if tc.wantDep {
				want = append(want, alert.Alert{Kind: alert.DepositEnding, Subjects: []string{termID.String() + ":" + tc.endsOn}})
			}
			if tc.wantOffer {
				want = append(want, alert.Alert{Kind: alert.OfferEnding, Subjects: []string{termID.String() + ":" + tc.endsOn}})
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Error(diff)
			}
			// Each switch alone only emits its own kind.
			if tc.wantDep {
				onlyOffer := evaluate(t, alert.Input{Interest: loaded}, alert.Wanted{OfferEnding: true})
				if len(onlyOffer) != 0 {
					t.Errorf("offer-only switch emitted deposit alert: %+v", onlyOffer)
				}
			}
			if tc.wantOffer {
				onlyDep := evaluate(t, alert.Input{Interest: loaded}, alert.Wanted{DepositEnding: true})
				if len(onlyDep) != 0 {
					t.Errorf("deposit-only switch emitted offer alert: %+v", onlyDep)
				}
			}
		})
	}
}
