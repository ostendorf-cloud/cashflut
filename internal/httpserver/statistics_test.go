// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

const (
	giroIBAN  = "DE89370400440532013000"
	jointIBAN = "DE02120300000000202051"
	chosen    = "2025-06"
)

func (p *person) newAccount(name, currency, iban string) gen.Account {
	p.t.Helper()
	body := map[string]any{"name": name, "kind": "current", "currency": currency, "balance": "0", "date": today()}
	if iban != "" {
		body["iban"] = iban
	}
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", body, http.StatusCreated, &a)
	return a
}

// share puts an account into the household with these shares in percent, or even ones without any.
func (p *person) share(account, household uuid.UUID, shares map[uuid.UUID]string) {
	p.t.Helper()
	body := map[string]any{"household_id": household}
	if shares != nil {
		list := []map[string]any{}
		for user, percent := range shares {
			list = append(list, map[string]any{"user_id": user, "percent": percent})
		}
		body["shares"] = list
	}
	p.do(http.MethodPut, "/v1/accounts/"+account.String()+"/assignment", body, http.StatusOK, nil)
}

// book enters a transaction and sorts it into a category, when one is given.
func (p *person) book(account uuid.UUID, date, amount, counterparty string, category ...uuid.UUID) gen.Transaction {
	p.t.Helper()
	var t gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", map[string]any{
		"account_id": account, "booking_date": date, "amount": amount, "counterparty_name": counterparty, "purpose": "x",
	}, http.StatusCreated, &t)
	if len(category) > 0 {
		p.setCategory(t, &category[0])
	}
	return t
}

func (p *person) statistics(view, month string) []gen.StatisticsCurrency {
	p.t.Helper()
	var out gen.Statistics
	p.get("/v1/statistics?view="+view+"&month="+month, &out)
	return out.Currencies
}

func (p *person) currency(view, month, currency string) gen.StatisticsCurrency {
	p.t.Helper()
	for _, c := range p.statistics(view, month) {
		if c.Currency == currency {
			return c
		}
	}
	p.t.Fatalf("no %s in the view %s", currency, view)
	return gen.StatisticsCurrency{}
}

// counted adds up what the transactions behind a figure count, over pages of one.
func (p *person) counted(view, query string) (sum string, n int) {
	p.t.Helper()
	total := new(big.Rat)
	cursor := ""
	for {
		var list gen.StatisticsTransactionList
		p.get("/v1/statistics/transactions?limit=1&view="+view+"&"+query+cursor, &list)
		for _, item := range list.Items {
			amount, ok := new(big.Rat).SetString(item.CountedAmount)
			if !ok {
				p.t.Fatalf("amount %q", item.CountedAmount)
			}
			total.Add(total, amount)
			n++
		}
		if list.NextCursor == nil {
			return total.FloatString(2), n
		}
		cursor = "&cursor=" + *list.NextCursor
	}
}

// negated is what a figure of spending or saving adds up to in the list behind it.
func negated(t *testing.T, amount string) string {
	t.Helper()
	r, ok := new(big.Rat).SetString(amount)
	if !ok {
		t.Fatalf("amount %q", amount)
	}
	return r.Neg(r).FloatString(2)
}

func span(currency, figure string) string {
	return "currency=" + currency + "&figure=" + figure + "&from=" + chosen + "&to=" + chosen
}

func ofCategories(ids []uuid.UUID) string {
	if len(ids) == 0 {
		return "&unsorted=true"
	}
	out := ""
	for _, id := range ids {
		out += "&category_id=" + id.String()
	}
	return out
}

func categoryWith(t *testing.T, c gen.StatisticsCurrency, id uuid.UUID) gen.StatisticsCategory {
	t.Helper()
	for _, x := range c.Categories {
		if slices.Contains(x.CategoryIds, id) {
			return x
		}
	}
	t.Fatalf("no category %s in %+v", id, c.Categories)
	return gen.StatisticsCategory{}
}

func unsortedOf(t *testing.T, c gen.StatisticsCurrency) gen.StatisticsCategory {
	t.Helper()
	for _, x := range c.Categories {
		if len(x.CategoryIds) == 0 {
			return x
		}
	}
	t.Fatalf("nothing unsorted in %+v", c.Categories)
	return gen.StatisticsCategory{}
}

func last(months []gen.StatisticsMonth) gen.StatisticsMonth { return months[len(months)-1] }

func text(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}

func TestStatisticsOfAPersonAndAHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	giro := anna.newAccount("Giro", "EUR", giroIBAN)
	joint := anna.newAccount("Joint", "EUR", jointIBAN)
	anna.share(joint.Id, h.Id, nil)

	own, shared := anna.me.PersonalSpaceId, h.Id
	groceries, commonGroceries := anna.category(own, "living.groceries").Id, anna.category(shared, "living.groceries").Id
	living, commonLiving := anna.category(own, "living").Id, anna.category(shared, "living").Id
	savings := anna.category(shared, "savings").Id
	market := anna.addCategory(map[string]any{"space_id": own, "name": "Market", "parent_id": living}).Id
	garden := anna.addCategory(map[string]any{"space_id": own, "kind": "spending", "name": "Garden"}).Id
	commonGarden := anna.addCategory(map[string]any{"space_id": shared, "kind": "spending", "name": "Garden"}).Id

	anna.book(giro.Id, "2025-06-01", "3000", "Employer", anna.category(own, "income.salary").Id)
	transfer := anna.book(giro.Id, "2025-06-02", "-1000", "Joint")
	anna.book(giro.Id, "2025-06-03", "-10.01", "Corner Shop", groceries)
	anna.book(giro.Id, "2025-06-04", "-2", "Stall", market)
	anna.book(giro.Id, "2025-06-04", "-5", "", garden)
	contribution := anna.book(joint.Id, "2025-06-02", "1000", "Anna")
	anna.book(joint.Id, "2025-06-05", "-10.01", "corner shop", commonGroceries)
	anna.book(joint.Id, "2025-06-06", "-10.01", "CORNER SHOP", commonGroceries)
	anna.book(joint.Id, "2025-06-07", "4", "Corner Shop", commonGroceries)
	anna.book(joint.Id, "2025-06-08", "-6", "Nursery", commonGarden)
	anna.book(joint.Id, "2025-06-09", "-200", "Broker", savings)
	anna.book(joint.Id, "2025-06-10", "50", "Broker", savings)
	anna.book(joint.Id, "2025-06-11", "7", "Someone")
	anna.book(joint.Id, "2025-06-12", "-3", "Kiosk")
	// The entry form takes no IBAN, so the two sides of the payment get theirs here.
	f.exec(t, `UPDATE transactions SET counterparty_iban = $1 WHERE id = $2`, jointIBAN, transfer.Id)
	f.exec(t, `UPDATE transactions SET source = 'bank', counterparty_iban = $1 WHERE id = $2`, giroIBAN, contribution.Id)
	anna.resort(own)
	anna.resort(shared)
	anna.sorted(transfer.Id, &[]uuid.UUID{anna.category(own, "transfers").Id}[0], "transfer")
	anna.sorted(contribution.Id, &[]uuid.UUID{anna.category(shared, "contributions").Id}[0], "transfer")

	for _, tc := range []struct {
		view string
		want gen.StatisticsMonth
	}{
		// The payment to the joint account is nothing for the person. Twice -10.01 at 50 % is 10.02.
		{"person", gen.StatisticsMonth{Month: chosen, Income: "3003.50", Spending: "29.53", Remaining: "2973.97", Saved: "75.00", SavingsRate: optionalText("99.0")}},
		{"household", gen.StatisticsMonth{Month: chosen, Income: "1007.0000", Spending: "25.0200", Remaining: "981.9800", Saved: "150.0000", SavingsRate: optionalText("97.5")}},
	} {
		c := anna.currency(tc.view, chosen, "EUR")
		if diff := cmp.Diff(tc.want, last(c.Months), cmpAmounts()); diff != "" {
			t.Errorf("%s: %s", tc.view, diff)
		}
		month := last(c.Months)
		// Every figure equals the sum of the list behind it.
		for figure, want := range map[string]string{
			"income": month.Income, "spending": negated(t, month.Spending), "remaining": month.Remaining, "saved": negated(t, month.Saved),
		} {
			if got, _ := anna.counted(tc.view, span("EUR", figure)); got != fixed(t, want) {
				t.Errorf("%s %s: list %s, figure %s", tc.view, figure, got, want)
			}
		}
		for _, category := range c.Categories {
			if got, _ := anna.counted(tc.view, span("EUR", "spending")+ofCategories(category.CategoryIds)); got != negated(t, category.Spent) {
				t.Errorf("%s category %v: list %s, figure %s", tc.view, category.CategoryIds, got, category.Spent)
			}
			for _, sub := range category.Subcategories {
				if got, _ := anna.counted(tc.view, span("EUR", "spending")+ofCategories(sub.CategoryIds)); got != negated(t, sub.Spent) {
					t.Errorf("%s subcategory %v: list %s, figure %s", tc.view, sub.CategoryIds, got, sub.Spent)
				}
			}
		}
		for _, x := range c.Counterparties {
			if got, _ := anna.counted(tc.view, span("EUR", "spending")+"&counterparty="+url.QueryEscape(x.Name)); got != negated(t, x.Spent) {
				t.Errorf("%s counterparty %s: list %s, figure %s", tc.view, x.Name, got, x.Spent)
			}
		}
	}

	person := anna.currency("person", chosen, "EUR")
	// The category of both spaces is one entry, with the refund, and the own subcategory counts in it.
	main := categoryWith(t, person, living)
	if !slices.Contains(main.CategoryIds, commonLiving) || len(main.CategoryIds) != 2 || fixed(t, main.Spent) != "20.03" || len(main.Subcategories) != 2 {
		t.Errorf("living: %+v", main)
	}
	if fixed(t, main.Subcategories[0].Spent) != "18.03" || len(main.Subcategories[0].CategoryIds) != 2 {
		t.Errorf("groceries: %+v", main.Subcategories[0])
	}
	// Own categories of the same name stay apart.
	if x, y := categoryWith(t, person, garden), categoryWith(t, person, commonGarden); fixed(t, x.Spent) != "5.00" || fixed(t, y.Spent) != "3.00" {
		t.Errorf("garden: %+v %+v", x, y)
	}
	if u := unsortedOf(t, person); fixed(t, u.Spent) != "1.50" {
		t.Errorf("unsorted: %+v", u)
	}
	// The case of a name does not count and the newest spelling is shown. A booking without a name is
	// not in the list.
	if first := person.Counterparties[0]; first.Name != "Corner Shop" || fixed(t, first.Spent) != "18.03" {
		t.Errorf("counterparties: %+v", person.Counterparties)
	}
	if slices.ContainsFunc(person.Counterparties, func(x gen.StatisticsCounterparty) bool { return x.Name == "" }) {
		t.Error("a counterparty without a name")
	}

	// A list row holds what was booked beside what counts.
	var list gen.StatisticsTransactionList
	anna.get("/v1/statistics/transactions?view=person&"+span("EUR", "income"), &list)
	if len(list.Items) != 2 || list.Items[0].Transaction.Amount != "7.0000" || fixed(t, list.Items[0].CountedAmount) != "3.50" {
		t.Errorf("income: %+v", list.Items)
	}

	// Ben has only the share of what the household spends.
	if m := last(ben.currency("person", chosen, "EUR").Months); fixed(t, m.Spending) != "12.52" || fixed(t, m.Income) != "3.50" {
		t.Errorf("ben: %+v", m)
	}
	// A share of 0 % shows nothing.
	anna.share(joint.Id, h.Id, map[uuid.UUID]string{anna.me.Id: "100", ben.me.Id: "0"})
	if got := ben.statistics("person", chosen); len(got) != 0 {
		t.Errorf("ben with 0 %%: %+v", got)
	}
	if n := len(ben.statistics("household", chosen)); n != 1 {
		t.Errorf("household of ben: %d currencies", n)
	}
	// The log holds no query, so no counterparty.
	if strings.Contains(strings.ToLower(f.log.String()), "corner") {
		t.Error("a counterparty in the log")
	}
}

func TestStatisticsComparePeriodsPerCurrency(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	health := p.category(space, "health").Id
	// The oldest transaction of each currency decides what can be compared.
	eur, usd, chf := p.newAccount("e", "EUR", ""), p.newAccount("u", "USD", ""), p.newAccount("c", "CHF", "")
	p.book(eur.Id, "2024-05-10", "-1000", "a", health)
	p.book(eur.Id, "2024-06-10", "-120", "a", health)
	p.book(eur.Id, "2025-05-10", "-60", "a", health)
	p.book(eur.Id, "2025-06-10", "-30", "a", health)
	p.book(usd.Id, "2025-03-10", "-900", "a", health)
	p.book(usd.Id, "2025-04-10", "-10", "a", health)
	p.book(usd.Id, "2025-06-10", "-1", "a", health)
	p.book(chf.Id, "2025-06-10", "-1", "a", health)

	all := p.statistics("person", chosen)
	if len(all) != 3 || all[0].Currency != "CHF" || all[1].Currency != "EUR" || all[2].Currency != "USD" {
		t.Fatalf("%+v", all)
	}
	for i, tc := range []struct {
		months                                  int
		first                                   string
		averageMonths                           int
		previous, lastYear, average, savingRate string
	}{
		{1, "2025-06", 0, "null", "null", "null", "null"},
		{13, "2024-06", 12, "60.00", "120.00", "15.00", "null"},
		{4, "2025-03", 2, "0.00", "null", "5.00", "null"},
	} {
		c := all[i]
		x := categoryWith(t, c, health)
		if len(c.Months) != tc.months || c.Months[0].Month != tc.first || c.AverageMonths != tc.averageMonths {
			t.Errorf("%s: %d months from %s, average over %d", c.Currency, len(c.Months), c.Months[0].Month, c.AverageMonths)
		}
		got := []string{rounded(t, x.PreviousMonth), rounded(t, x.SameMonthLastYear), rounded(t, x.Average), text(last(c.Months).SavingsRate)}
		if diff := cmp.Diff([]string{tc.previous, tc.lastYear, tc.average, tc.savingRate}, got); diff != "" {
			t.Errorf("%s: %s", c.Currency, diff)
		}
	}

	// More spent than came in.
	p.book(chf.Id, "2025-06-11", "10", "b", p.category(space, "income").Id)
	p.book(chf.Id, "2025-06-12", "-24", "b", health)
	if rate := last(p.currency("person", chosen, "CHF").Months).SavingsRate; text(rate) != "-150.0" {
		t.Errorf("savings rate %s", text(rate))
	}
	// The average opens the list over the months it covers.
	if got, n := p.counted("person", "currency=EUR&figure=spending&from=2024-06&to=2025-05"); got != "-180.00" || n != 2 {
		t.Errorf("list of the average: %s of %d", got, n)
	}
}

func TestStatisticsCourseOfBalances(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	first, second := p.newAccount("a", "EUR", ""), p.newAccount("b", "EUR", "")
	f.exec(t, `DELETE FROM balances`)
	stored := func(account uuid.UUID, day, amount string) {
		f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
			SELECT uuidv7(), space_id, id, $2, $3, 'EUR' FROM accounts WHERE id = $1`, account, day, amount)
	}
	stored(first.Id, "2025-03-31", "500")
	stored(first.Id, "2025-05-10", "700")
	stored(second.Id, "2025-05-31", "40")
	for day, amount := range map[string]string{"2025-02-15": "100", "2025-04-10": "-50", "2025-05-20": "-30", "2025-06-05": "10"} {
		p.book(first.Id, day, amount, "x")
	}

	point := func(month, amount string, computed bool, missing int) gen.StatisticsBalance {
		return gen.StatisticsBalance{Month: month, Amount: amount, Computed: computed, AccountsMissing: missing, AccountsStale: new(0)}
	}
	want := []gen.StatisticsBalance{
		// Before the first stored balance: computed back, and nothing before the oldest transaction.
		point("2025-02", "500.00", true, 1),
		// A stored day.
		point("2025-03", "500.00", false, 1),
		// Between two stored balances.
		point("2025-04", "700.00", false, 1),
		// Entries by hand after the last stored balance.
		point("2025-05", "710.00", false, 0),
		point("2025-06", "720.00", false, 0),
	}
	if diff := cmp.Diff(want, p.currency("person", chosen, "EUR").Balances, cmpAmounts()); diff != "" {
		t.Error(diff)
	}

	// Of the rows from a bank or a file after the last stored balance, only an imported one without a
	// bank entry counts: the others are in a bank balance already.
	batch := uuid.New()
	f.exec(t, `INSERT INTO imports (id, space_id, account_id, format, inserted)
		SELECT $2, space_id, id, 'csv', 2 FROM accounts WHERE id = $1`, first.Id, batch)
	for _, row := range []struct {
		source, amount  string
		importID, match any
	}{
		{"import", "3", batch, nil},
		{"import", "100", batch, "matched"},
		{"bank", "200", nil, nil},
	} {
		f.exec(t, `INSERT INTO transactions (id, space_id, account_id, source, source_key, import_id, matched_key,
				booking_date, amount, currency, raw_payload, key_id)
			SELECT uuidv7(), space_id, id, $2, uuidv7()::text, $3, $4, '2025-06-20', $5, 'EUR', '', ''
			FROM accounts WHERE id = $1`, first.Id, row.source, row.importID, row.match, row.amount)
	}
	want[len(want)-1] = point("2025-06", "723.00", false, 0)
	if diff := cmp.Diff(want, p.currency("person", chosen, "EUR").Balances, cmpAmounts()); diff != "" {
		t.Error(diff)
	}

	// The newest point is what the accounts say, with the share of a household account.
	other := f.signIn(t, grace)
	h := makeHousehold(t, p, other)
	p.share(second.Id, h.Id, nil)
	p.book(second.Id, today(), "-0.01", "x")
	sum := new(big.Rat)
	for _, a := range p.accounts() {
		r, ok := new(big.Rat).SetString(*a.MyBalance)
		if !ok {
			t.Fatal(*a.MyBalance)
		}
		sum.Add(sum, r)
	}
	points := p.currency("person", time.Now().UTC().Format("2006-01"), "EUR").Balances
	if got := fixed(t, points[len(points)-1].Amount); got != sum.FloatString(2) {
		t.Errorf("newest point %s, accounts %s", got, sum.FloatString(2))
	}
}

func TestStatisticsRefusals(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	if got := p.statistics("person", chosen); len(got) != 0 {
		t.Errorf("without accounts: %+v", got)
	}
	list := "/v1/statistics/transactions?view=person&" + span("EUR", "spending")
	p.refused(http.MethodGet, "/v1/statistics?view=household&month="+chosen, nil, 404, "not_found")
	p.refused(http.MethodGet, strings.Replace(list, "person", "household", 1), nil, 404, "not_found")
	eleven := strings.Repeat("&category_id="+uuid.NewString(), 11)
	for _, path := range []string{
		"/v1/statistics?view=person&period=month", "/v1/statistics?month=" + chosen, "/v1/statistics?view=all&month=" + chosen,
		"/v1/statistics?view=person&month=2025-13", "/v1/statistics?view=person&month=2025-6",
		"/v1/statistics?view=person&month=0000-01",
		"/v1/statistics/transactions?view=person&currency=EUR&figure=spending&from=2025-06",
		"/v1/statistics/transactions?view=person&currency=EUR&figure=spending&from=2025-06&to=2025-05",
		"/v1/statistics/transactions?view=person&" + span("eur", "spending"),
		"/v1/statistics/transactions?view=person&" + span("EUR", "transfers"),
		list + "&unsorted=true&category_id=" + uuid.NewString(), list + eleven, list + "&category_id=x",
		list + "&counterparty=%00", list + "&cursor=nonsense", list + "&limit=0", list + "&limit=201",
	} {
		p.refused(http.MethodGet, path, nil, 400, "invalid_request")
	}
}

func optionalText(s string) *string { return &s }

// fixed writes an amount with two decimals.
func fixed(t *testing.T, amount string) string {
	t.Helper()
	r, ok := new(big.Rat).SetString(amount)
	if !ok {
		t.Fatalf("amount %q", amount)
	}
	return r.FloatString(2)
}

func rounded(t *testing.T, amount *string) string {
	t.Helper()
	if amount == nil {
		return "null"
	}
	return fixed(t, *amount)
}

// cmpAmounts compares amounts by their value: the database keeps the scale of what it added.
func cmpAmounts() cmp.Option {
	return cmp.Comparer(func(a, b string) bool {
		x, isNumber := new(big.Rat).SetString(a)
		y, other := new(big.Rat).SetString(b)
		if isNumber && other && !strings.Contains(a, "-0") {
			return x.Cmp(y) == 0
		}
		return a == b
	})
}

func TestStatisticsRequestsOfAPersonDoNotAllRunAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)

	// A lock on the categories holds every request that reads the counted transactions.
	ctx := context.WithoutCancel(t.Context())
	lock, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Rollback(ctx) })
	if _, err := lock.Exec(ctx, "LOCK TABLE categories IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}

	const sent = 20
	paths := []string{"/v1/statistics?view=person&month=" + chosen, "/v1/statistics/transactions?view=person&" + span("EUR", "spending")}
	answers := make(chan int, sent)
	for i := range sent {
		go func() { answers <- p.send(http.MethodGet, paths[i%len(paths)], nil).Code }()
	}
	next := func() int {
		t.Helper()
		select {
		case code := <-answers:
			return code
		case <-time.After(20 * time.Second):
			t.Fatal("no answer")
			return 0
		}
	}
	// One runs and ten wait, so the others are answered while the lock is still held.
	for range sent - 11 {
		if code := next(); code != http.StatusTooManyRequests {
			t.Errorf("answered %d while one runs", code)
		}
	}
	until(t, f.waitingForLocks(t, 1))
	if n := f.count(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'"); n != 1 {
		t.Errorf("%d requests hold a connection, want 1", n)
	}
	other.accounts()
	// The contracts have turns of their own.
	contracts := make(chan int, 1)
	go func() { contracts <- p.send(http.MethodGet, "/v1/contract-summary?scope=person", nil).Code }()
	until(t, f.waitingForLocks(t, 2))

	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for range 11 {
		if code := next(); code != http.StatusOK {
			t.Errorf("a waiting request: %d", code)
		}
	}
	if code := <-contracts; code != http.StatusOK {
		t.Errorf("the contracts: %d", code)
	}
}

func TestDeliveryAndEatingOut(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	giro := a.newAccount("Giro", "EUR", giroIBAN)
	joint := a.newAccount("Joint", "EUR", jointIBAN)
	a.share(joint.Id, h.Id, nil)
	space := a.me.PersonalSpaceId
	delivery := a.category(space, "living.food_delivery").Id
	shared := a.category(h.Id, "living.food_delivery").Id
	out := a.category(space, "living.eating_out").Id
	a.book(giro.Id, "2025-06-03", "-10.01", "Delivery", delivery)
	a.book(joint.Id, "2025-06-04", "-4.00", "Delivery", shared)
	a.book(giro.Id, "2025-06-05", "-7.03", "Cafe", out)
	budget := a.budgetOn("2025-06-10", delivery, "monthly", "EUR", "100", false)
	equalAmounts(t, budget.Spent, "12.01")
	main := categoryWith(t, a.currency("person", chosen, "EUR"), a.category(space, "living").Id)
	if len(main.Subcategories) != 2 {
		t.Fatal("expected separate categories")
	}
	for _, sub := range main.Subcategories {
		if slices.Contains(sub.CategoryIds, delivery) {
			if !slices.Contains(sub.CategoryIds, shared) || fixed(t, sub.Spent) != "12.01" {
				t.Fatal("delivery total")
			}
		} else if !slices.Contains(sub.CategoryIds, out) || fixed(t, sub.Spent) != "7.03" {
			t.Fatal("eating out total")
		}
	}
}

func (p *person) recipient(id uuid.UUID, query string) gen.RecipientReport {
	p.t.Helper()
	var report gen.RecipientReport
	p.get("/v1/recipients/"+id.String()+"?"+query, &report)
	return report
}

func TestRecipientMembership(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "100")
	p.book(a.Id, "2025-01-03", "15", "Other")
	x := p.book(a.Id, "2025-02-05", "-10", "Market")
	y := p.book(a.Id, "2025-04-04", "-3", "Stall")
	z := p.book(a.Id, "2025-04-06", "-5", " MARKET ")
	bare := p.book(a.Id, "2025-04-08", "-2", "")
	f.exec(t, "UPDATE transactions SET counterparty_iban=$1 WHERE id IN ($2,$3)", giroIBAN, z.Id, bare.Id)
	p.book(a.Id, "2025-04-01", "20", "Market")
	usd := p.newAccount("Dollar", "USD", "")
	p.book(usd.Id, "2025-04-02", "-60", "Market")
	query := "view=person&currency=EUR&side=spending&from=2025-01&to=2025-04&limit=1"
	if r := p.recipient(x.Id, query); r.Count != 2 || fixed(t, r.Total) != "-15.00" || r.AverageMonths != 3 || rounded(t, r.Average) != "-5.00" || fixed(t, r.Months[2].Total) != "0.00" {
		t.Fatal("wrong name, side, currency or month selection")
	}
	if r := p.recipient(bare.Id, query); r.Count != 1 {
		t.Fatal("named booking included by bare IBAN")
	}
	seed := func(tx gen.Transaction, kind string) gen.RecipientSeed {
		return gen.RecipientSeed{TransactionId: tx.Id, Kind: gen.RecipientSeedKind(kind)}
	}
	var names, iban gen.RecipientGroup
	add := []gen.RecipientSeed{seed(x, "name"), seed(y, "name")}
	p.do(http.MethodPost, "/v1/recipient-groups", gen.RecipientGroupInput{Name: "Groceries", Add: &add}, 201, &names)
	add = []gen.RecipientSeed{seed(z, "iban")}
	p.do(http.MethodPost, "/v1/recipient-groups", gen.RecipientGroupInput{Name: "Bank", Add: &add}, 201, &iban)
	r := p.recipient(x.Id, query)
	if r.Name != "Groceries" || r.Count != 2 || fixed(t, r.Total) != "-13.00" || r.Payments.NextCursor == nil || r.Payments.Items[0].Transaction.Id != y.Id {
		t.Fatal("overlapping groups double counted")
	}
	next := p.recipient(x.Id, query+"&cursor="+url.QueryEscape(*r.Payments.NextCursor))
	if len(next.Payments.Items) != 1 || next.Payments.NextCursor != nil || next.Payments.Items[0].Transaction.Id != x.Id || fixed(t, next.Payments.Items[0].CountedAmount) != "-10.00" {
		t.Fatal("wrong counted page")
	}
	if r = p.recipient(z.Id, query); r.Name != "Bank" || r.Count != 2 || fixed(t, r.Total) != "-7.00" {
		t.Fatal("IBAN group must take priority")
	}
	c := p.currency("person", "2025-04", "EUR")
	if c.Recipients == nil || len(*c.Recipients) != 3 || len(c.Counterparties) != 2 {
		t.Fatal("missing recipient sides or legacy counterparties")
	}
	for _, group := range *c.Recipients {
		detail := p.recipient(group.TransactionId, "view=person&currency=EUR&from=2025-04&to=2025-04&side="+string(group.Side))
		if group.Count == nil || *group.Count != detail.Count || fixed(t, group.Total) != fixed(t, detail.Total) {
			t.Fatal("recipient group differs from its bookings")
		}
	}
	p.do(http.MethodDelete, "/v1/recipient-groups/"+iban.Id.String(), nil, 204, nil)
	if r = p.recipient(x.Id, query); r.Count != 3 {
		t.Fatal("name did not take over")
	}
	remove := []uuid.UUID{names.Aliases[1].Id}
	p.do(http.MethodPut, "/v1/recipient-groups/"+names.Id.String(), gen.RecipientGroupInput{Name: "New", Remove: &remove}, 200, &names)
	if r = p.recipient(x.Id, query); r.Count != 2 || r.Name != "New" {
		t.Fatal("unjoin or rename failed")
	}
}

func TestRecipientAccessEndsWithSharing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, member := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, p, member)
	a := p.manualAccount("Joint", "cash", "100")
	p.share(a.Id, h.Id, nil)
	x := p.book(a.Id, "2025-05-01", "-9.99", "Example")
	var g gen.RecipientGroup
	member.do(http.MethodPost, "/v1/recipient-groups", map[string]any{"name": "Private", "add": []any{map[string]any{"transaction_id": x.Id, "kind": "name"}}}, 201, &g)
	query := "currency=EUR&side=spending&from=2025-05&to=2025-05&view="
	r := member.recipient(x.Id, query+"person")
	if r.Count != 1 || r.Average != nil || fixed(t, r.Total) != "-5.00" || r.Payments.Items[0].CountedAmount != r.Total {
		t.Fatal("missing partial month or rounded share")
	}
	if r = p.recipient(x.Id, query+"household"); r.GroupId != nil || r.Name != "Example" || fixed(t, r.Total) != "-9.99" {
		t.Fatal("personal grouping affected another member")
	}
	p.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", map[string]any{"household_id": nil}, 200, nil)
	member.refused(http.MethodGet, "/v1/recipients/"+x.Id.String()+"?"+query+"person", nil, 404, "not_found")
	var groups gen.RecipientGroups
	member.get("/v1/recipient-groups", &groups)
	var data gen.DataExport
	member.get("/v1/exports/data", &data)
	if len(groups.Items) != 1 || len(groups.Items[0].Aliases) != 0 || data.RecipientGroups == nil || len((*data.RecipientGroups)[0].Aliases) != 0 {
		t.Fatal("alias visible after account left")
	}
}

func TestRecipientGroupLimits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	account := p.manualAccount("Cash", "cash", "100")
	const path = "/v1/recipient-groups"
	input := func(start, count int) gen.RecipientGroupInput {
		t.Helper()
		add := make([]gen.RecipientSeed, count)
		for i := range add {
			tx := p.book(account.Id, "2025-01-03", "-1", "Shop "+strconv.Itoa(start+i))
			add[i] = gen.RecipientSeed{TransactionId: tx.Id, Kind: "name"}
		}
		return gen.RecipientGroupInput{Name: "Group " + strconv.Itoa(start), Add: &add}
	}
	var group gen.RecipientGroup
	for i := range 100 {
		p.do(http.MethodPost, path, input(i, 1), 201, &group)
	}
	extra := input(100, 1)
	p.refused(http.MethodPost, path, extra, 409, "limit_reached")
	item := path + "/" + group.Id.String()
	for _, start := range []int{101, 151} {
		p.do(http.MethodPut, item, input(start, 50), 200, &group)
	}
	p.refused(http.MethodPut, item, extra, 409, "limit_reached")
	var groups gen.RecipientGroups
	p.get(path, &groups)
	if len(groups.Items) != 100 || !slices.ContainsFunc(groups.Items, func(g gen.RecipientGroup) bool {
		return g.Id == group.Id && g.Name == group.Name && len(g.Aliases) == 101
	}) {
		t.Fatal("refused edit changed the stored groups")
	}
	p.do(http.MethodPut, item, gen.RecipientGroupInput{Name: "Renamed"}, 200, &group)
	if group.Name != "Renamed" {
		t.Fatal("rename at capacity failed")
	}
	remove := []uuid.UUID{group.Aliases[0].Id}
	extra.Remove = &remove
	p.do(http.MethodPut, item, extra, 200, &group)
	if len(group.Aliases) != 101 || slices.ContainsFunc(group.Aliases, func(a gen.RecipientAlias) bool { return a.Id == remove[0] }) {
		t.Fatal("replacement at capacity failed")
	}
	p.do(http.MethodDelete, item, nil, 204, nil)
	extra.Remove = nil
	p.do(http.MethodPost, path, extra, 201, &group)
}

func TestRecipientCategory(t *testing.T) {
	t.Parallel()
	p := newFixture(t).signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "100")
	health := p.category(p.me.PersonalSpaceId, "health").Id
	p.book(a.Id, "2025-02-01", "-1", "Market", health)
	p.book(a.Id, "2025-02-02", "-1", "Market", health)
	p.book(a.Id, "2025-02-03", "-100", "Market", p.category(p.me.PersonalSpaceId, "housing").Id)
	c := p.currency("person", "2025-02", "EUR")
	if c.Recipients == nil || len(*c.Recipients) != 1 {
		t.Fatal("missing recipient")
	}
	r := (*c.Recipients)[0]
	if r.CategoryId == nil || *r.CategoryId != health || r.Count == nil || *r.Count != 3 || fixed(t, r.Total) != "-102.00" {
		t.Fatal("expected most frequent category and all counted payments")
	}
}

func TestDatedHouseholdShares(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	joint := a.manualAccount("Joint", "cash", "100")
	a.share(joint.Id, h.Id, map[uuid.UUID]string{a.me.Id: "60", b.me.Id: "40"})
	rent := a.pay(joint.Id, "-980", "Rent", today())
	late := a.pay(joint.Id, "-100", "Old", ago(60))
	a.share(joint.Id, h.Id, map[uuid.UUID]string{a.me.Id: "25", b.me.Id: "75"})
	for _, tc := range []struct {
		id       uuid.UUID
		verified bool
	}{{rent.Id, true}, {late.Id, false}} {
		if n := f.count(t, `SELECT count(*) FROM booking_attributions
			WHERE transaction_id=$1 AND account_kind='household' AND verified=$2
			  AND ((space_id=$3 AND percent=60) OR (space_id=$4 AND percent=40) OR (space_id=$5 AND percent=100))`,
			tc.id, tc.verified, a.me.PersonalSpaceId, b.me.PersonalSpaceId, h.Id); n != 3 {
			t.Fatalf("found %d original projections, want 3", n)
		}
	}
	month := today()[:7]
	query := "currency=EUR&figure=spending&from=" + month + "&to=" + month
	for _, tc := range []struct {
		who        *person
		view, want string
	}{{a, "person", "-588.00"}, {b, "person", "-392.00"}, {a, "household", "-980.00"}} {
		if sum, n := tc.who.counted(tc.view, query); sum != tc.want || n != 1 {
			t.Errorf("%s: got %s on %d rows, want %s on one row", tc.view, sum, n, tc.want)
		}
	}
	month = ago(60)[:7]
	if sum, n := a.counted("person", "currency=EUR&figure=spending&from="+month+"&to="+month); sum != "-25.00" || n != 1 {
		t.Errorf("unverified booking: got %s on %d rows, want current share", sum, n)
	}
}

func TestContributionSpending(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	own := a.newAccount("Own", "EUR", giroIBAN)
	joint := a.newAccount("Joint", "EUR", jointIBAN)
	a.share(joint.Id, h.Id, map[uuid.UUID]string{a.me.Id: "60", b.me.Id: "40"})
	a.book(joint.Id, "2025-06-02", "-980", "Rent")
	add := func(id uuid.UUID, amount, iban string) {
		t.Helper()
		x := a.book(id, "2025-06-01", amount, "Transfer")
		f.exec(t, "UPDATE transactions SET source='bank', counterparty_iban=$1 WHERE id=$2", iban, x.Id)
	}
	add(own.Id, "-800", jointIBAN)
	add(joint.Id, "800", giroIBAN)
	add(own.Id, "50", jointIBAN)
	a.resort(a.me.PersonalSpaceId)
	a.resort(h.Id)
	check := func(p *person, view, want string, rows int) {
		t.Helper()
		got, n := p.counted(view, "currency=EUR&figure=spending&from=2025-06&to=2025-06")
		if got != want || n != rows {
			t.Fatalf("%s: got %s on %d rows, want %s on %d", view, got, n, want, rows)
		}
	}
	check(a, "person", "-588.00", 1)
	a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	check(a, "person", "-750.00", 2)
	check(b, "person", "-392.00", 1)
	check(a, "household", "-980.00", 1)
	add(joint.Id, "800", giroIBAN)
	a.resort(h.Id)
	check(a, "person", "-1550.00", 3)
	add(own.Id, "-800", jointIBAN)
	a.resort(a.me.PersonalSpaceId)
	check(a, "person", "-1550.00", 3)
	a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "share"}, 204, nil)
	check(a, "person", "-588.00", 1)
}

func TestReceiptOwner(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	own := a.newAccount("Own", "EUR", giroIBAN)
	joint := a.newAccount("Joint", "EUR", jointIBAN)
	a.share(joint.Id, h.Id, nil)
	for _, p := range []*person{a, b} {
		p.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	}
	cat := a.category(h.Id, "contributions").Id
	tx := a.book(joint.Id, "2025-06-02", "800", "Transfer", cat)
	f.exec(t, "UPDATE transactions SET source='bank', counterparty_iban=$1 WHERE id=$2", giroIBAN, tx.Id)
	check := func(p *person, want int) {
		t.Helper()
		_, n := p.counted("person", "currency=EUR&figure=spending&from=2025-06&to=2025-06")
		if n != want {
			t.Fatalf("counted %d receipts, want %d", n, want)
		}
	}
	check(a, 1)
	check(b, 0)
	comparison := func() []gen.HouseholdComparison {
		t.Helper()
		var lines []gen.HouseholdComparison
		b.get("/v1/households/"+h.Id.String()+"/comparison?month=2025-06", &lines)
		return lines
	}
	before, lines := b.transaction(tx.Id), comparison()
	if before.MatchedUserId == nil || *before.MatchedUserId != a.me.Id || len(lines) == 0 {
		t.Fatal("missing shared attribution")
	}
	for _, enabled := range []bool{false, true} {
		f.exec(t, "UPDATE accounts SET enabled=$1 WHERE id=$2", enabled, own.Id)
		if !cmp.Equal(before, b.transaction(tx.Id)) || !cmp.Equal(lines, comparison()) {
			t.Fatal("shared attribution changed")
		}
		if enabled {
			check(a, 1)
		} else {
			check(a, 0)
		}
		check(b, 0)
	}
	other := b.newAccount("Other", "EUR", giroIBAN)
	check(a, 0)
	check(b, 0)
	f.exec(t, "UPDATE accounts SET enabled=false WHERE id=$1", other.Id)
	check(a, 0)
	check(b, 0)
	f.exec(t, "UPDATE accounts SET iban=NULL WHERE id=$1", other.Id)
	a.commit(joint.Id.String(), csvFile([3]string{"2025-06-04", "900", "Home"}), 1)
	f.exec(t, "UPDATE transactions SET category_source='manual',category_id=$1,counterparty_iban=$2 WHERE source='import'", cat, giroIBAN)
	check(a, 1)
}

func TestHouseholdUsualFlows(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	own := a.newAccount("Own", "EUR", giroIBAN)
	joint := a.newAccount("Joint", "EUR", jointIBAN)
	a.share(joint.Id, h.Id, map[uuid.UUID]string{a.me.Id: "25", b.me.Id: "75"})
	for _, id := range []uuid.UUID{own.Id, joint.Id} {
		a.book(id, "2025-05-01", "1", "Start")
	}
	rent := a.book(joint.Id, "2025-06-22", "-980", "Rent")
	f.exec(t, "UPDATE booking_attributions SET verified=true,percent=60 WHERE transaction_id=$1 AND space_id=$2", rent.Id, a.me.PersonalSpaceId)
	check := func(view string, id uuid.UUID, want int64) {
		t.Helper()
		err := db.InUserTx(t.Context(), f.pool, a.me.Id, func(q *sqlcgen.Queries) error {
			rows, err := q.ListUsualFlows(t.Context(), sqlcgen.ListUsualFlowsParams{Today: "2025-07-10", UserID: a.me.Id, View: view, AccountUnits: []string{id.String() + "/EUR"}, ExcludedIds: []uuid.UUID{}})
			if err != nil {
				return err
			}
			if len(rows) != 1 || rows[0].FullMonths != 1 {
				t.Errorf("coverage %+v", rows)
				return nil
			}
			r := rows[0]
			for _, field := range []struct {
				value string
				n     int64
			}{{r.Net, -want}, {r.Rest, -want}, {r.Spending, want}, {r.Moved, 0}} {
				v, ok := new(big.Rat).SetString(field.value)
				if !ok || v.Cmp(big.NewRat(field.n, 1)) != 0 {
					t.Errorf("flows %+v, want %d", r, want)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check("person", joint.Id, 588)
	check("household", joint.Id, 980)
	a.book(own.Id, "2025-06-22", "-1", "Out")

	x := a.book(joint.Id, "2025-06-23", "800", "Transfer", a.category(h.Id, "contributions").Id)
	f.exec(t, "UPDATE transactions SET source='bank',counterparty_iban=$1 WHERE id=$2", giroIBAN, x.Id)
	a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	check("person", own.Id, 801)
}

func TestRecipientWithoutQuote(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.newAccount("Dollar", "USD", "")
	p.book(a.Id, "2025-01-03", "15", "Other")
	x := p.book(a.Id, "2025-02-05", "-10", "Market")
	body := projectBody(p.me.PersonalSpaceId, "Trip", "")
	body["budget"] = map[string]string{"currency": "USD", "amount": "125"}
	project := p.addProject(body)
	p.addTo(project.Id, x)
	detail := func() gen.Project {
		t.Helper()
		var result gen.ProjectDetail
		p.get("/v1/projects/"+project.Id.String()+"?reporting=EUR", &result)
		return result.Project
	}
	if before := detail(); before.ExcludedBookings == nil || *before.ExcludedBookings != 1 || len(before.Spent) != 0 || before.BudgetLeft != nil || before.Budget == nil || before.Budget.Currency != "USD" {
		t.Fatal("missing original project budget or exclusion")
	}
	const query = "view=person&currency=EUR&side=spending&from=2025-02&to=2025-02&reporting=EUR"
	r := p.recipient(x.Id, query)
	if r.ExcludedBookings == nil || *r.ExcludedBookings != 1 || r.Total != "" || len(r.Months) != 0 || r.Average != nil || len(r.Payments.Items) != 1 {
		t.Fatal("unvalued payment shown as inactivity")
	}
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2025-02-05',1.25)")
	if after := detail(); *after.ExcludedBookings != 0 || len(after.Spent) != 1 || fixed(t, after.Spent[0].Amount) != "8.00" || fixed(t, text(after.BudgetLeft)) != "92.00" {
		t.Fatal("project did not apply the new rate")
	}
	r = p.recipient(x.Id, query)
	if *r.ExcludedBookings != 0 || fixed(t, r.Total) != "-8.00" || len(r.Months) != 1 || rounded(t, r.Average) != "-8.00" {
		t.Fatal("dated quote missing from recipient history")
	}
}

type offlineTransport struct{ t *testing.T }

func (o offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	o.t.Error("a report attempted an outbound request")
	return nil, http.ErrNotSupported
}

func TestOfflineEuroReports(t *testing.T) {
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.newAccount("Dollar", "USD", "")
	x := p.book(a.Id, "2025-06-05", "-10", "Market")
	// Keep this test sequential while replacing the process-wide transport.
	previous := http.DefaultTransport
	http.DefaultTransport = offlineTransport{t}
	t.Cleanup(func() { http.DefaultTransport = previous })
	for _, path := range []string{"accounts?", "transactions?", "transactions/" + x.Id.String() + "?", "overview?", "recurring?", "budgets?", "projects?", "statistics?view=person&month=2025-06&", "statistics/transactions?view=person&currency=EUR&figure=spending&from=2025-06&to=2025-06&", "net-worth?view=person&month=2025-06&", "forecast?view=person&", "exports/transactions?"} {
		p.get("/v1/"+path+"reporting=EUR", nil)
	}
}
