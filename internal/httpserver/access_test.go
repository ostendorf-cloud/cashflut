// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/parqetstub"
	"github.com/ostendorf-cloud/cashflut/internal/token"
)

type route struct{ method, path string }

// routes reads every operation of the contract.
func routes(t *testing.T) []route {
	t.Helper()
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var out []route
	for path, operations := range doc.Paths {
		for method := range operations {
			out = append(out, route{strings.ToUpper(method), path})
		}
	}
	slices.SortFunc(out, func(a, b route) int { return strings.Compare(a.path+a.method, b.path+b.method) })
	return out
}

func TestEveryProtectedRouteNeedsASessionAndTheOrigin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	public := []string{auth.CallbackPath, "/v1/bank-callback", "/v1/depot-callback"}
	id := "01970000-0000-7000-8000-000000000001"
	for _, r := range routes(t) {
		// accounts_test.go calls the operations of the accounts.
		if slices.Contains(public, r.path) || strings.HasPrefix(r.path, auth.Mount+"/v1/") {
			continue
		}
		path := strings.NewReplacer("{id}", id, "{person_id}", id, "{invitation_id}", id, "{import_id}", id, "{transaction_id}", id, "{account_id}", id, "{term_id}", id, "{year}", "2026").Replace(r.path)
		if strings.HasPrefix(path, "/v1/recipients/") {
			path += "?view=person&currency=EUR&side=spending&from=2026-01&to=2026-01"
		}
		switch path {
		case "/v1/banks":
			path += "?country=DE"
		case "/v1/statistics":
			path += "?view=person&month=2026-01"
		case "/v1/net-worth":
			path += "?view=person&month=2026-01"
		case "/v1/forecast":
			path += "?view=person"
		case "/v1/statistics/transactions":
			path += "?view=person&currency=EUR&figure=spending&from=2026-01&to=2026-01"
		}
		if rec := f.send(t, call{method: r.method, path: path, origin: appURL}); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session = %d", r.method, path, rec.Code)
		}
		if r.method == http.MethodGet {
			continue
		}
		for _, origin := range []string{"https://evil.example.com", ""} {
			if rec := f.send(t, call{method: r.method, path: path, cookie: p.cookies, origin: origin}); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s with the origin %q = %d", r.method, path, origin, rec.Code)
			}
		}
		for _, csrf := range []string{"", token.New()} {
			rec := f.send(t, call{method: r.method, path: path, cookie: p.cookies, origin: appURL, csrf: csrf})
			if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), auth.CSRFHeader) {
				t.Errorf("%s %s with the CSRF value %q = %d: %s", r.method, path, csrf, rec.Code, rec.Body)
			}
		}
	}
}

// TestRoutesOfAnotherPerson calls every route with an id as a stranger and as a member of the
// household, for objects the owner does not share.
func TestRoutesOfAnotherPerson(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, member, stranger := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	c := anna.connect()
	h := makeHousehold(t, anna, member)
	private := anna.account(bankstub.CurrentIBAN)
	var applications gen.BankApplicationList
	anna.get("/v1/bank-applications", &applications)
	var invitation gen.Invitation
	anna.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/invitations", map[string]any{"email": "x@example.org"}, http.StatusCreated, &invitation)
	transaction := anna.transactions("&account_id=" + private.Id.String())[0].Id.String()
	category := anna.addCategory(map[string]any{"space_id": anna.me.PersonalSpaceId, "kind": "spending", "name": "Private"}).Id
	rule := anna.addRule(category, 1, map[string]any{"purpose": "x"}).Id
	member.addApplication()
	stranger.addApplication()
	file := upload{file: "Date,Amount\n2026-01-15,-1.00\n"}
	imported := anna.importFile(private.Id.String(), file)
	var manual gen.Transaction
	cash := anna.manualAccount("Cash", "cash", "1")
	anna.do(http.MethodPost, "/v1/transactions", entry(cash.Id, "-1", "x"), http.StatusCreated, &manual)
	receipt := anna.pay(cash.Id, "1", "Shop", today())
	anna.do(http.MethodPost, "/v1/repayments", gen.RepaymentInput{
		SpaceId: manual.SpaceId, PaymentId: receipt.Id, Parts: []gen.RepaymentPart{{PurchaseId: manual.Id, Amount: "1"}},
	}, http.StatusNoContent, nil)
	allocation := anna.repayment(manual).Links[0]
	push, _ := f.withPush(t)
	var device gen.PushSubscription
	anna.do(http.MethodPost, "/v1/push/subscriptions", subscription(push, "/a"), http.StatusCreated, &device)

	terms := contractBody(private.Id, "Private", "1", "monthly", today())
	var owned gen.Contract
	anna.do(http.MethodPost, "/v1/contracts", terms, http.StatusCreated, &owned)
	contractDocument := anna.addDocument(owned.Id)
	picture := anna.addPicture(cash.Id)
	// A suggestion and a rejection of the private account.
	for _, days := range []int{62, 31, 0} {
		anna.pay(cash.Id, "-7", "Club", ago(days))
		anna.pay(cash.Id, "-9", "Paper", ago(days))
	}
	suggested := anna.suggestions()
	anna.do(http.MethodPost, "/v1/contract-suggestions/"+suggested[0].Id.String()+"/reject", nil, http.StatusNoContent, nil)

	var limit gen.Budget
	anna.do(http.MethodPost, "/v1/budgets", budgetBody(category, "monthly", "10", false), http.StatusCreated, &limit)

	saving := anna.addGoal(goalBody(anna.me.PersonalSpaceId, "Private", "1", nil, "0"))

	trip := anna.addProject(projectBody(anna.me.PersonalSpaceId, "Private", ""))

	var taxKind gen.TaxKind
	anna.do(http.MethodPost, "/v1/tax-kinds", map[string]any{"name": "Private"}, http.StatusCreated, &taxKind)
	taxMark := anna.mark(manual.Id, map[string]any{"kind_id": taxKind.Id})
	taxReceipt := anna.attach(taxMark.Id, "%PDF-1.7 private")

	f.withModel(t)
	anna.switchAI(anna.me.PersonalSpaceId, true)
	asked, _ := anna.ask("Private")

	depotID, _ := anna.connectDepot("anna-client", parqetstub.Portfolio{ID: "p1", Name: "Private", Currency: "EUR"})

	anna.monthly(cash.Id, "125", "Income A")
	anna.monthly(cash.Id, "225", "Income B")
	var recurring gen.RecurringReport
	anna.get("/v1/recurring?account_id="+cash.Id.String(), &recurring)
	estimates := recurring.Groups[len(recurring.Groups)-1].Items
	anna.do(http.MethodPost, "/v1/income-suggestions/"+estimates[0].Id.String()+"/dismiss", nil, http.StatusNoContent, nil)
	income := incomeBody(cash.Id, "150", today())
	anna.do(http.MethodPost, "/v1/recurring-incomes", income, http.StatusNoContent, nil)
	var saved gen.RecurringReport
	anna.get("/v1/recurring?account_id="+cash.Id.String(), &saved)
	var group gen.RecipientGroup
	anna.do(http.MethodPost, "/v1/recipient-groups", map[string]any{"name": "Private", "add": []any{map[string]string{"kind": "name", "transaction_id": transaction}}}, 201, &group)
	ids := map[string]string{
		"/v1/recipient-groups/":     group.Id.String(),
		"/v1/recipients/":           transaction,
		"/v1/recurring-payments/":   owned.Id.String(),
		"/v1/pending-transactions/": anna.pending()[0].Id.String(),
		"/v1/recurring-incomes/":    saved.Groups[len(saved.Groups)-1].Items[0].Id.String(),
		"/v1/income-suggestions/":   estimates[1].Id.String(),
		"/v1/income-rejections/":    saved.Dismissed[0].Id.String(),
		"/v1/depot-connections/":    depotID,
		"/v1/conversations/":        asked.String(),
		"/v1/budgets/":              limit.Id.String(),
		"/v1/goals/":                saving.Id.String(),
		"/v1/projects/":             trip.Id.String(),
		"/v1/contracts/":            owned.Id.String(), "/v1/contract-suggestions/": suggested[1].Id.String(),
		"/v1/contract-rejections/": anna.rejections()[0].Id.String(),
		"/v1/repayments/":          allocation.Id.String(),
		"/v1/accounts/":            private.Id.String(), "/v1/transactions/": transaction, "/v1/bank-connections/": c.Id.String(),
		"/v1/bank-applications/": applications.Items[0].Id.String(), "/v1/households/": h.Id.String(), "/v1/invitations/": invitation.Id.String(),
		"/v1/push/subscriptions/": device.Id.String(),
		"/v1/categories/":         category.String(), "/v1/category-rules/": rule.String(),
		"/v1/spaces/":    anna.me.PersonalSpaceId.String(),
		"/v1/tax-kinds/": taxKind.Id.String(), "/v1/tax-marks/": taxMark.Id.String(), "/v1/tax-receipts/": taxReceipt.Id.String(),
		"/v1/household-people/": cash.Id.String(), "/v1/household-person-pictures/": picture.String(),
		"/v1/contract-documents/": contractDocument.Id.String(), "/v1/account-pictures/": picture.String(),
		// The logos of the banks are for everybody who is signed in, so only a missing one is not found.
		"/v1/bank-logos/": uuid.NewString(),
	}
	savings := anna.manualAccount("Private savings", "savings", "100")
	rate := map[string]any{"valid_from": today(), "rate": "2", "payout": "monthly"}
	var rates gen.AccountInterest
	anna.do(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", rate, http.StatusCreated, &rates)
	bodies := map[string]any{
		"PUT /v1/recipient-groups/{id}":                     map[string]string{"name": "Other"},
		"PUT /v1/transactions/{id}/recurrence":              gen.PaymentChoice{},
		"POST /v1/depot-connections/{id}/authorize":         map[string]any{"locale": "en-US"},
		"PUT /v1/depot-connections/{id}/links/{account_id}": map[string]any{"portfolio_id": "p1", "part_id": "securities", "kind": "securities"},
		"POST /v1/accounts/{id}/interest-terms":             rate,
		"PUT /v1/accounts/{id}/interest-terms/{term_id}":    rate,
		"PATCH /v1/bank-applications/{id}":                  map[string]any{"name": "x"},
		"PATCH /v1/accounts/{id}":                           map[string]any{"name": "x"}, "PUT /v1/accounts/{id}/assignment": map[string]any{"household_id": nil},
		"POST /v1/bank-connections/{id}/authorize": map[string]any{"locale": "en-US"}, "PATCH /v1/households/{id}": map[string]any{"name": "x"},
		"PATCH /v1/households/{id}/shares": gen.HouseholdSharesInput{Accounts: []gen.AccountSplit{{
			AccountId: private.Id, PersonShares: []gen.PersonShare{},
			Original: gen.OriginalSplit{Shares: []gen.ShareInput{{UserId: anna.me.Id, Percent: "50"}, {UserId: member.me.Id, Percent: "50"}}, PersonShares: []gen.PersonShare{}},
			Shares:   []gen.ShareInput{{UserId: anna.me.Id, Percent: "50"}, {UserId: member.me.Id, Percent: "50"}},
		}}},
		"POST /v1/households/{id}/people":                    map[string]any{"name": "Alex"},
		"PUT /v1/households/{id}/people/{person_id}":         map[string]any{"name": "Alex", "ibans": []string{}, "updated_at": "2026-01-01T00:00:00Z"},
		"POST /v1/households/{id}/people/{person_id}/remove": map[string]any{"allocations": []any{}, "updated_at": "2026-01-01T00:00:00Z"},
		"POST /v1/households/{id}/invitations":               map[string]any{"email": "y@example.org"},
		"PUT /v1/accounts/{id}/balance":                      map[string]any{"amount": "1", "date": today()},
		"PUT /v1/transactions/{id}":                          change("-2", "x"),
		"DELETE /v1/transactions/{id}":                       nil,
		"POST /v1/accounts/{id}/import-preview":              file,
		"POST /v1/accounts/{id}/imports":                     upload{file: file.file, fields: map[string]string{"digest": "x"}},
		"PATCH /v1/categories/{id}":                          map[string]any{"name": "x"},
		"PUT /v1/category-rules/{id}":                        ruleBody(category, 1, map[string]any{"purpose": "y"}),
		"PUT /v1/transactions/{id}/category":                 map[string]any{"category_id": nil},
		"PUT /v1/recurring-incomes/{id}":                     income,
		"PUT /v1/contracts/{id}":                             terms,
		"PUT /v1/budgets/{id}":                               map[string]any{"amount": "1", "carry_over": false},
		"PUT /v1/goals/{id}":                                 map[string]any{"name": "x", "amount": "1", "due_on": nil, "account_id": nil, "saved": "0"},
		"PUT /v1/projects/{id}":                              map[string]any{"name": "x", "starts_on": nil, "ends_on": nil, "budget": nil},
		"POST /v1/projects/{id}/add-transactions":            map[string]any{"transaction_ids": []string{transaction}},
		"POST /v1/projects/{id}/remove-transactions":         map[string]any{"transaction_ids": []string{transaction}},
		"PUT /v1/spaces/{id}/interest-tax-settings":          gen.InterestTaxSettings{Enabled: new(false), Rate: "25", AnnualAllowance: "0", RemainingAllowance: "0", RemainingYear: f.clock.Now().Year()},
		"PUT /v1/spaces/{id}/ai":                             map[string]any{"enabled": false},
		"POST /v1/conversations/{id}/questions":              map[string]any{"question": "x"},
		"PATCH /v1/tax-kinds/{id}":                           map[string]any{"name": "x"},
		"PATCH /v1/tax-marks/{id}":                           map[string]any{"kind_key": "work", "note": "", "tax_year": nil},
		"POST /v1/tax-marks/{id}/receipts":                   upload{file: "%PDF-1.7"},
		"POST /v1/contracts/{id}/documents":                  upload{file: "%PDF-1.7"},
		"PUT /v1/accounts/{id}/picture":                      upload{file: pictureOf(t, "png", 1, 1)},
		"PUT /v1/household-people/{id}/picture":              upload{file: pictureOf(t, "png", 1, 1)},
	}
	called := 0
	for _, op := range []string{"PUT /v1/spaces/{id}/ai/model", "POST /v1/spaces/{id}/ai/model/test"} {
		bodies[op] = map[string]any{"revision": uuid.New(), "provider": "openai", "model": "small", "action": "keep", "endpoint": "https://ai.example.com"}
	}
	bodies["PUT /v1/accounts/{id}/enabled"] = map[string]any{"enabled": true}
	bodies["PUT /v1/transactions/{id}/repayment-expectation"] = map[string]any{"space_id": manual.SpaceId, "payer": "Shop"}
	bodies["PUT /v1/spaces/{id}/ai/confirmation"] = map[string]any{"revision": uuid.New()}
	bodies["POST /v1/spaces/{id}/sorting/undo"] = map[string]any{"run_id": uuid.New()}
	bodies["POST /v1/spaces/{id}/sorting"] = map[string]any{"action": "acknowledge", "through": "2026-01-01T00:00:00Z"}
	for _, r := range routes(t) {
		if !strings.Contains(r.path, "{id}") {
			continue
		}
		prefix, _, _ := strings.Cut(r.path, "{id}")
		id, ok := ids[prefix]
		if !ok {
			t.Fatalf("no object for %s", r.path)
		}
		if strings.HasPrefix(r.path, "/v1/accounts/{id}/interest") {
			id = savings.Id.String()
		}
		path := strings.NewReplacer("{id}", id, "{person_id}", id, "{term_id}", rates.Terms[0].Id.String(), "{invitation_id}", invitation.Id.String(), "{import_id}", imported.String(), "{transaction_id}", transaction, "{account_id}", private.Id.String()).Replace(r.path)
		if prefix == "/v1/recipients/" {
			path += "?view=person&currency=EUR&side=spending&from=2026-01&to=2026-01"
		}
		if r.method == "DELETE" && strings.HasSuffix(path, "/ai/model") {
			path += "?revision=" + uuid.NewString()
		}
		callers := []*person{stranger}
		// The household is shared with the member.
		if prefix != "/v1/households/" {
			callers = append(callers, member)
		}
		for _, p := range callers {
			called++
			if rec := p.send(r.method, path, bodies[r.method+" "+r.path]); rec.Code != http.StatusNotFound {
				t.Errorf("%s %s as %s = %d: %s", r.method, r.path, p.me.Name, rec.Code, rec.Body)
			}
		}
	}
	for _, p := range []*person{stranger, member} {
		p.refused(http.MethodPut, "/v1/transactions/"+manual.Id.String(), change("-2", "x"), http.StatusNotFound, "not_found")
		p.refused(http.MethodDelete, "/v1/transactions/"+manual.Id.String(), nil, http.StatusNotFound, "not_found")
		p.refused(http.MethodPost, "/v1/transactions", entry(cash.Id, "-1", "x"), http.StatusNotFound, "not_found")
	}
	if called < 30 {
		t.Errorf("only %d calls", called)
	}
	if len(member.transactions("&account_id="+private.Id.String())) != 0 {
		t.Error("the filter shows a private account")
	}
}

func TestAnAddressTakenOffTheListIsOutAtOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	f.handler = f.build(t, connection.New(connection.Options{Pool: f.pool}), grace)
	if rec := p.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("= %d", rec.Code)
	}
}

func TestTransactionsAreFilteredAndPaged(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	all := p.transactions("")
	var got []gen.Transaction
	cursor := ""
	for {
		var page gen.TransactionList
		p.get("/v1/transactions?limit=3"+cursor, &page)
		got = append(got, page.Items...)
		if page.NextCursor == nil {
			break
		}
		cursor = "&cursor=" + *page.NextCursor
	}
	if len(got) != len(all) {
		t.Fatalf("%d paged, %d in all", len(got), len(all))
	}
	for i := range all {
		if got[i].Id != all[i].Id || (i > 0 && all[i].BookingDate > all[i-1].BookingDate) {
			t.Fatalf("the order differs at %d", i)
		}
	}
	day := all[len(all)/2].BookingDate
	for _, x := range p.transactions("&from=" + day + "&to=" + day) {
		if x.BookingDate != day {
			t.Errorf("booked %s", x.BookingDate)
		}
	}
	if found := p.transactions("&q=rent"); len(found) == 0 || len(found) == len(all) {
		t.Errorf("%d found", len(found))
	}
	if found := p.transactions("&q=%25"); len(found) != 0 {
		t.Errorf("a percent sign is a wildcard: %d", len(found))
	}
	p.refused(http.MethodGet, "/v1/transactions?cursor=nonsense", nil, 400, "invalid_request")
	p.refused(http.MethodGet, "/v1/transactions?limit=1000", nil, 400, "invalid_request")
}

func TestEmptyEuroCursorRetainsExclusions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.newAccount("Dollar", "USD", "")
	p.book(a.Id, "2026-01-02", "1", "Store")
	p.book(a.Id, "2026-01-01", "1", "Store")
	p.book(a.Id, "2026-01-01", "1", "Other")
	const path = "/v1/transactions?q=Store&limit=1&reporting=EUR"
	var first, last gen.TransactionList
	p.get(path, &first)
	if first.NextCursor == nil || first.ExcludedBookings == nil || *first.ExcludedBookings != 2 {
		t.Fatal("expected two excluded bookings before paging")
	}
	f.exec(t, "UPDATE transactions SET counterparty_name='Other' WHERE account_id=$1 AND booking_date='2026-01-01'", a.Id)
	p.get(path+"&cursor="+*first.NextCursor, &last)
	if len(last.Items) != 0 || last.NextCursor != nil || last.ExcludedBookings == nil || *last.ExcludedBookings != 1 {
		t.Fatal("empty page lost the filtered exclusion count")
	}
}

func TestDayTotalBeforeCursor(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	rows := p.transactions("")
	for i, amount := range []string{"-8.40", "-3.20", "20.00"} {
		purpose := "splitday"
		if i == 2 {
			purpose = "different"
		}
		f.exec(t, "UPDATE transactions SET booking_date='2026-12-01',purpose=$2,amount=$3,currency='EUR' WHERE id=$1", rows[i].Id, purpose, amount)
	}
	f.exec(t, "UPDATE transactions SET currency='USD',purpose='splitday' WHERE id=$1", rows[2].Id)
	var multi gen.TransactionList
	p.get("/v1/transactions?q=splitday&limit=1", &multi)
	if multi.ExcludedBookings != nil || multi.Items[0].AmountEur != nil {
		t.Fatal("unexpected valuation in native mode")
	}
	checkReport := func(excluded int, total string) {
		t.Helper()
		var result gen.TransactionList
		p.get("/v1/transactions?q=splitday&limit=1&reporting=EUR", &result)
		if result.ExcludedBookings == nil || *result.ExcludedBookings != excluded || len(result.Items) != 1 || result.Items[0].DayTotalEur == nil || *result.Items[0].DayTotalEur != total {
			t.Fatal("incorrect EUR total or exclusions")
		}
	}
	checkReport(1, "-11.60")
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2026-12-02',4)")
	checkReport(1, "-11.60")
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2026-11-30',2)")
	checkReport(0, "-1.60")
	f.exec(t, "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ('USD','2026-12-01',1.25)")
	checkReport(0, "4.40")
	sums := multi.Items[0].DayTotals
	if sums == nil || strings.TrimRight((*sums)["EUR"], "0") != "-11.6" || strings.TrimRight((*sums)["USD"], "0") != "20." {
		t.Fatal("missing currency before pagination")
	}
	f.exec(t, "UPDATE transactions SET purpose='different' WHERE id=$1", rows[2].Id)
	path := "/v1/transactions?q=splitday&limit=1"
	var first, second gen.TransactionList
	p.get(path, &first)
	if first.NextCursor == nil {
		t.Fatal("missing cursor")
	}
	p.get(path+"&cursor="+*first.NextCursor, &second)
	for _, page := range []gen.TransactionList{first, second} {
		if len(page.Items) != 1 {
			t.Fatal("wrong page size")
		}
		row := page.Items[0]
		if row.DayTotal == nil || strings.TrimRight(*row.DayTotal, "0") != "-11.6" || row.FilteredCount == nil || *row.FilteredCount != 2 {
			t.Fatal("incorrect day total or filtered count")
		}
	}
	if second.NextCursor != nil || first.Items[0].Id == second.Items[0].Id {
		t.Fatal("unstable cursor")
	}
	f.exec(t, "UPDATE transactions SET purpose='splitday',booking_date='2026-11-30' WHERE id=$1", rows[2].Id)
	var changed gen.TransactionList
	p.get(path+"&cursor="+*first.NextCursor, &changed)
	if len(changed.Items) != 1 || changed.Items[0].FilteredCount == nil || *changed.Items[0].FilteredCount != 3 || changed.NextCursor == nil {
		t.Fatal("count did not include a new match on a later day")
	}
}

func TestAccountServiceDayCurrencies(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	rows := p.transactions("")
	for i, unit := range []string{"USD", "EUR"} {
		f.exec(t, "UPDATE transactions SET booking_date='2026-12-01',purpose='same-day',amount='-5',currency=$2 WHERE id=$1", rows[i].Id, unit)
	}
	service := account.New(f.pool, f.cipher, f.clock.Now)
	search, limit := "same-day", 1
	filter := account.Filter{Search: &search, Limit: &limit}
	for i := range 2 {
		items, next, err := service.Transactions(t.Context(), p.me.Id, filter)
		if err != nil || len(items) != 1 || (next == nil) != (i == 1) {
			t.Fatal("wrong page", err)
		}
		var sums map[string]string
		if json.Unmarshal([]byte(items[0].DayTotals), &sums) != nil || len(sums) != 2 || sums["EUR"] != sums["USD"] || !strings.HasPrefix(sums["USD"], "-5") {
			t.Fatal("incomplete day")
		}
		filter.Cursor = next
	}
}
