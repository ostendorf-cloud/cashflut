// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

func (f *fixture) enrich(t *testing.T) {
	t.Helper()
	for range 10 {
		if err := f.worker.EnrichOnce(context.WithoutCancel(t.Context())); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) add(t *testing.T, account int, e bankstub.Entry) {
	t.Helper()
	if err := f.bank.AddTransaction(account, e); err != nil {
		t.Fatal(err)
	}
}

// balances replaces what the bank reports for the current account. None means an empty answer.
func (f *fixture) balances(t *testing.T, balances ...bankstub.Balance) {
	t.Helper()
	if err := f.bank.SetBalances(bankstub.CurrentAccount, append([]bankstub.Balance{}, balances...)); err != nil {
		t.Fatal(err)
	}
}

func shownTitle(text *string, key *gen.TitleKey) string {
	switch {
	case text != nil && key != nil:
		return "both"
	case text != nil:
		return *text
	case key != nil:
		return "key " + string(*key)
	}
	return "none"
}

// titles returns the title of each booking of an account by its amount.
func (p *person) titles(account uuid.UUID) map[string]string {
	p.t.Helper()
	out := map[string]string{}
	for _, x := range p.transactions("&account_id=" + account.String()) {
		out[strings.TrimRight(x.Amount, "0")] = shownTitle(x.Title, x.TitleKey)
	}
	return out
}

// syncReports returns the lines of the log about a read of an account.
func (f *fixture) syncReports(t *testing.T) []map[string]any {
	t.Helper()
	var out []map[string]any
	dec := json.NewDecoder(strings.NewReader(f.log.String()))
	for dec.More() {
		var line map[string]any
		if err := dec.Decode(&line); err != nil {
			t.Fatal(err)
		}
		if line["msg"] == "read a bank account" {
			for key := range line {
				if !slices.Contains([]string{"time", "level", "msg", "bank", "bank_country", "complete", "balances", "balance_types", "pages", "entries", "booked", "pending", "unreadable", "fields"}, key) {
					t.Errorf("unexpected summary field %q", key)
				}
			}
			out = append(out, line)
		}
	}
	return out
}

func TestSparseEntriesHaveATitle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.SetSparse(true)
	for _, e := range []bankstub.Entry{
		{Amount: "0.11", Code: "MCOP", SubCode: "INTR"},
		{Amount: "-0.12", CodeText: " Card at the kiosk "},
		{Amount: "-0.13", Note: "Bread", Code: "PMNT-CCRD-POSD"},
		{Amount: "-0.14", Code: "CCRD", SubCode: "POSD"},
		{Amount: "-0.15", Code: "PMNT", Pending: true},
	} {
		e.DaysAgo = 1
		f.add(t, bankstub.SavingsAccount, e)
	}
	p := f.signIn(t, ada)
	c := p.connect()
	savings := p.account(bankstub.SavingsIBAN)
	want := map[string]string{
		"0.11": "key interest", "-0.12": "Card at the kiosk", "-0.13": "Bread", "-0.14": "key card_payment",
		bankstub.InterestAmount: "key income", strings.TrimRight(bankstub.SavingAmount, "0"): "key income",
	}
	got := p.titles(savings.Id)
	for amount, title := range want {
		if got[strings.TrimRight(amount, ".")] != title && got[amount] != title {
			t.Errorf("%s: %q, want %q", amount, got[amount], title)
		}
	}
	for _, x := range booked(t, p) {
		if x.CounterpartyName != "" || x.Purpose != "" {
			t.Error("a title must not become a counterparty or a purpose")
		}
	}
	for _, x := range p.pending() {
		if shownTitle(x.Title, x.TitleKey) != "key expense" {
			t.Errorf("pending: %q", shownTitle(x.Title, x.TitleKey))
		}
	}

	// A search and a rule compare the title in both languages, and the preview says what the rule does.
	for text, amount := range map[string]string{"zinsen": "0.11", "Interest": "0.11", "KIOSK": "-0.12", "bread": "-0.13"} {
		items := p.transactions("&q=" + url.QueryEscape(text))
		if len(items) != 1 || strings.TrimRight(items[0].Amount, "0") != amount {
			t.Errorf("search %q: %d items", text, len(items))
		}
	}
	category := p.category(p.me.PersonalSpaceId, "living").Id
	conditions := map[string]any{"counterparty": "Kartenzahlung"}
	preview := p.previewRule(ruleBody(category, 1, conditions))
	p.addRule(category, 1, conditions)
	sorted := p.transactions("&category_id=" + category.String())
	if len(sorted) != 1 || strings.TrimRight(sorted[0].Amount, "0") != "-0.14" || len(preview.Items) != 1 || preview.Items[0].Transaction.Id != sorted[0].Id {
		t.Fatalf("%d sorted, %d in the preview", len(sorted), len(preview.Items))
	}
	if shownTitle(preview.Items[0].Transaction.Title, preview.Items[0].Transaction.TitleKey) != "key card_payment" {
		t.Error("the preview has no title")
	}

	// A second read keeps the entries. Each read of an account leaves one line.
	before := len(booked(t, p))
	syncNow(p, c.Id.String())
	if after := len(booked(t, p)); after != before {
		t.Errorf("%d entries after a second read, before %d", after, before)
	}
	reports := f.syncReports(t)
	if len(reports) != 4 {
		t.Fatalf("%d lines for two reads of two accounts", len(reports))
	}
	for _, line := range reports {
		if line["complete"] != true || line["bank"] != bankstub.BankName || line["bank_country"] != bankstub.BankCountry || line["entries"] == 0.0 || line["fields"] == nil {
			t.Errorf("%v", line)
		}
	}
	for _, private := range append(bankstub.Sensitive(), "kiosk", "Bread", "0.12") {
		for _, line := range reports {
			delete(line, "time")
			out, err := json.Marshal(line)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(out), private) {
				t.Errorf("the line holds %q", private)
			}
		}
	}
}

func TestAFailedReadLeavesOneLineAndAState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.balances(t)
	f.bank.FailPage(2)
	p := f.signIn(t, ada)
	c := p.connect()
	if c.LastRun.State != "failed" {
		t.Fatal(c.LastRun.State)
	}
	reports := f.syncReports(t)
	if len(reports) != 1 || reports[0]["complete"] != false || reports[0]["pages"] != 1.0 || reports[0]["balances"] != 0.0 {
		t.Fatalf("%v", reports)
	}
	current := p.account(bankstub.CurrentIBAN)
	unit := current.Balances[0]
	if unit.Balance != nil || unit.State == nil || *unit.State != "failed" || *unit.EntryAllowed {
		t.Errorf("%+v", unit)
	}
	path := "/v1/accounts/" + current.Id.String() + "/balance"
	p.refused(http.MethodPut, path, map[string]any{"amount": "5", "date": today()}, http.StatusConflict, "account_connected")
	f.bank.FailPage(0)
	syncNow(p, c.Id.String())
	if state := *p.account(bankstub.CurrentIBAN).Balances[0].State; state != "missing" {
		t.Error(state)
	}
}

func TestStoredEntriesGetATitle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.SetSparse(true)
	for i, code := range []string{"MCOP", "ACMT-MCOP", "MCOP"} {
		f.add(t, bankstub.SavingsAccount, bankstub.Entry{DaysAgo: 1, Amount: "0.1" + string(rune('1'+i)), Code: code, SubCode: "INTR"})
	}
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	p.connect()
	category, own := p.category(p.me.PersonalSpaceId, "living").Id, p.category(p.me.PersonalSpaceId, "health").Id
	savings := p.account(bankstub.SavingsIBAN)
	cash := other.manualAccount("Cash", "cash", "1")
	entered := other.enter(cash.Id, "-1", "Shop", "")

	// The entries as a server before the titles left them, with one that cannot be opened.
	f.exec(t, "UPDATE transactions SET title_kind=NULL, title_fallback=NULL")
	f.exec(t, "UPDATE transactions SET raw_payload='broken' WHERE amount=0.13")
	p.addRule(category, 1, map[string]any{"counterparty": "Interest"})
	ids := map[string]gen.Transaction{}
	for _, x := range p.transactions("&account_id=" + savings.Id.String()) {
		ids[strings.TrimRight(x.Amount, "0")] = x
	}
	p.setCategory(ids["0.12"], &own)
	keys := f.count(t, "SELECT count(DISTINCT source_key) FROM transactions")
	p.sorted(ids["0.11"].Id, nil, "")

	f.enrich(t)
	got := p.titles(savings.Id)
	if diff := cmp.Diff([]string{"key interest", "key interest", "key income"}, []string{got["0.11"], got["0.12"], got["0.13"]}); diff != "" {
		t.Error(diff)
	}
	p.sorted(ids["0.11"].Id, &category, "rule")
	p.sorted(ids["0.12"].Id, &own, "manual")
	p.sorted(ids["0.13"].Id, nil, "")
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE title_kind IS NULL AND id <> $1", entered.Id); n != 1 {
		t.Errorf("%d entries without a title, want the broken one", n)
	}
	if f.count(t, "SELECT count(DISTINCT source_key) FROM transactions") != keys {
		t.Error("the identity of an entry changed")
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE id=$1 AND title_kind IS NULL", entered.Id); n != 1 {
		t.Error("an entered transaction is not one of a bank")
	}
	if log := f.log.String(); strings.Count(log, "stored entries could not be read for a title") != 1 || strings.Contains(log, "broken") {
		t.Error("expected one line about the entry that cannot be opened")
	}
	// The pass is over until an hour later, and then does nothing twice.
	f.exec(t, "UPDATE transactions SET title_kind=NULL WHERE amount=0.11")
	f.enrich(t)
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE title_kind IS NULL AND amount=0.11"); n != 1 {
		t.Error("a pass began too early")
	}
	f.clock.Advance(2 * time.Hour)
	f.enrich(t)
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE title_kind IS NULL AND amount=0.11"); n != 0 {
		t.Error("no second pass")
	}
}

func TestBalanceWithoutOneOfTheBank(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.balances(t)
	f.add(t, bankstub.CurrentAccount, bankstub.Entry{DaysAgo: 1, Amount: "-3", Reference: "A-1", BalanceAfter: "120.5", Clock: "08:00:00"})
	f.add(t, bankstub.CurrentAccount, bankstub.Entry{DaysAgo: 1, Amount: "-4", Reference: "A-2", BalanceAfter: "116.5", Clock: "09:00:00"})
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	c := p.connect()
	unit := func() gen.AccountBalance {
		t.Helper()
		got := p.account(bankstub.CurrentIBAN).Balances
		if len(got) != 1 {
			t.Fatalf("%d currencies", len(got))
		}
		return got[0]
	}
	check := func(when, amount, source, state string, entry bool) {
		t.Helper()
		got := unit()
		if got.Balance == nil || !strings.HasPrefix(got.Balance.Amount, amount) || got.Balance.Source == nil || string(*got.Balance.Source) != source ||
			got.State == nil || string(*got.State) != state || *got.EntryAllowed != entry {
			t.Errorf("%s: %+v, state %v", when, got, got.State)
		}
	}
	check("from the latest booking", "116.5", "transaction", "supplied", false)
	current := p.account(bankstub.CurrentIBAN)
	path := "/v1/accounts/" + current.Id.String() + "/balance"
	enter := map[string]any{"amount": "77", "date": today()}
	p.refused(http.MethodPut, path, enter, http.StatusConflict, "account_connected")

	// A later booking without a balance leaves the last one, and lets the manager enter one.
	f.add(t, bankstub.CurrentAccount, bankstub.Entry{DaysAgo: 0, Amount: "-5", Reference: "A-3"})
	syncNow(p, c.Id.String())
	check("without a newer one", "116.5", "transaction", "missing", true)
	h := makeHousehold(t, p, other)
	p.share(current.Id, h.Id, map[uuid.UUID]string{p.me.Id: "50", other.me.Id: "50"})
	if seen := other.accounts()[0].Balances[0]; seen.EntryAllowed != nil && *seen.EntryAllowed {
		t.Error("only the manager may enter a balance")
	}
	other.refused(http.MethodPut, path, enter, http.StatusForbidden, "not_manager")
	p.refused(http.MethodPut, path, map[string]any{"amount": "77", "date": today(), "currency": "USD"}, http.StatusBadRequest, "invalid_request")
	p.do(http.MethodPut, path, map[string]any{"amount": "77", "date": today(), "currency": "EUR"}, http.StatusOK, nil)
	check("entered", "77", "manual", "missing", true)
	syncNow(p, c.Id.String())
	check("a read without a balance keeps the entered one", "77", "manual", "missing", true)

	// The bank has the last word as soon as it gives a balance, of an earlier day too.
	f.balances(t, bankstub.Balance{Type: "INFO", Currency: "EUR", Amount: "90", DaysAgo: 1})
	syncNow(p, c.Id.String())
	check("from the bank", "90", "bank", "supplied", false)
	p.refused(http.MethodPut, path, enter, http.StatusConflict, "account_connected")
	if n := f.count(t, "SELECT count(*) FROM balance_history WHERE account_id=$1 AND source='manual'", current.Id); n != 0 {
		t.Error("the entered balance hides the one of the bank")
	}
}

func TestAnUnclearKindAsksOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.SetSparse(true)
	p := f.signIn(t, ada)
	c := p.connect()
	asks := func(a gen.Account) bool { return a.KindConfirmationNeeded != nil && *a.KindConfirmationNeeded }
	current, savings := p.account(bankstub.CurrentIBAN), p.account(bankstub.SavingsIBAN)
	if !asks(current) || !asks(savings) || current.Name != "Stub Bank, Girokonto "+bankstub.CurrentIBAN[len(bankstub.CurrentIBAN)-4:] {
		t.Fatalf("%q, %q", current.Name, savings.Name)
	}
	patch := func(id uuid.UUID, body map[string]any) (out gen.Account) {
		t.Helper()
		p.do(http.MethodPatch, "/v1/accounts/"+id.String(), body, http.StatusOK, &out)
		return out
	}
	// Another name answers nothing, and the suggested kind itself does.
	if got := patch(current.Id, map[string]any{"name": "Everyday"}); !asks(got) {
		t.Error("a new name is no answer")
	}
	if got := patch(current.Id, map[string]any{"kind": "current"}); asks(got) || got.Kind != "current" {
		t.Error("the confirmed kind still asks")
	}
	if got := patch(savings.Id, map[string]any{"kind": "savings"}); asks(got) || got.Name != "Stub Bank, Tagesgeld" {
		t.Errorf("%q", got.Name)
	}
	if got := p.account(bankstub.CurrentIBAN); got.Name != "Everyday" || *got.BankName != "Stub Bank, Girokonto" {
		t.Errorf("%q, suggested %q", got.Name, *got.BankName)
	}
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	for _, iban := range []string{bankstub.CurrentIBAN, bankstub.SavingsIBAN} {
		if asks(p.account(iban)) {
			t.Error("a renewal asks again")
		}
	}
}

func TestModelsGetTheTitleOfASparseEntry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.SetSparse(true)
	f.add(t, bankstub.SavingsAccount, bankstub.Entry{DaysAgo: 1, Amount: "-0.12", CodeText: "Bakery DE89370400440532013000"})
	f.add(t, bankstub.SavingsAccount, bankstub.Entry{DaysAgo: 1, Amount: "-0.13", Code: "CCRD", SubCode: "POSD"})
	p := f.signIn(t, ada)
	p.connect()
	m := f.withModel(t)
	p.switchAI(p.me.PersonalSpaceId, true)
	f.sweep(t)
	// Only the entries with more than an amount are worth a question.
	facts := strings.Join(m.facts(t), "\n")
	if len(m.facts(t)) != 2 || !strings.Contains(facts, `"title":"card payment"`) || !strings.Contains(facts, `"title":"Bakery `) || strings.Contains(facts, "DE89") {
		t.Errorf("%s", facts)
	}
	m.script(tool("search_transactions", `{"text":"kartenzahlung"}`), says("{{v1}}"))
	_, got := p.ask("Card payments?")
	if len(got.Queries) != 1 || len(got.Queries[0].Transactions) != 1 {
		t.Fatalf("%+v", got.Queries)
	}
	found := got.Queries[0].Transactions[0]
	if shownTitle(found.Title, found.TitleKey) != "key card_payment" || !strings.Contains(m.results(t)[0], `"title":"card payment"`) {
		t.Errorf("%s", m.results(t)[0])
	}
}

func TestABalanceEnteredDuringASyncGivesWayToTheBank(t *testing.T) {
	t.Parallel()
	for name, day := range map[string]int{"same day": 0, "earlier day": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.balances(t)
			p := f.signIn(t, ada)
			c := p.connect()
			current := p.account(bankstub.CurrentIBAN)
			path := "/v1/accounts/" + current.Id.String() + "/balance"
			f.balances(t, bankstub.Balance{Type: "CLBD", Currency: "EUR", Amount: "90", DaysAgo: day})
			// The second page needs the whole history again.
			f.exec(t, "UPDATE account_links SET synced_until = NULL")
			p.do(http.MethodPost, "/v1/bank-connections/"+c.Id.String()+"/sync", nil, http.StatusAccepted, nil)
			f.duringSync(t, func() {
				p.do(http.MethodPut, path, map[string]any{"amount": "77", "date": today()}, http.StatusOK, nil)
			})
			f.run(t)
			got := p.account(bankstub.CurrentIBAN).Balances[0]
			if !strings.HasPrefix(got.Balance.Amount, "90") || *got.Balance.Source != "bank" || *got.State != "supplied" {
				t.Errorf("%+v, state %s", got.Balance, *got.State)
			}
		})
	}
}

func TestTheFirstSyncIsNoEmptyAnswer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.balances(t)
	p := f.signIn(t, ada)
	p.addApplication()
	var c gen.BankConnection
	p.do(http.MethodPost, "/v1/bank-connections", map[string]any{"bank_name": bankstub.BankName, "bank_country": bankstub.BankCountry}, http.StatusCreated, &c)
	if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
		t.Fatal(got)
	}
	current := p.account(bankstub.CurrentIBAN)
	if got := current.Balances[0]; *got.State != "waiting" || *got.EntryAllowed {
		t.Errorf("%s", *got.State)
	}
	p.refused(http.MethodPut, "/v1/accounts/"+current.Id.String()+"/balance", map[string]any{"amount": "5", "date": today()}, http.StatusConflict, "account_connected")
}

func TestAMissingCurrencyBesideOneOfTheBank(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.MixCurrencies()
	p := f.signIn(t, ada)
	c := p.connect()
	a := p.account(bankstub.CurrentIBAN)
	f.balances(t, bankstub.Balance{Type: "ITBD", Currency: "EUR", Amount: "101"})
	syncNow(p, c.Id.String())
	states := func() (out []string) {
		for _, b := range p.get1(a.Id).Balances {
			out = append(out, b.Currency+" "+string(*b.State)+" "+strings.TrimRight(strings.TrimRight(b.Balance.Amount, "0"), ".")+" "+string(*b.Balance.Source))
		}
		return out
	}
	if diff := cmp.Diff([]string{"EUR supplied 101 bank", "USD missing 40 bank"}, states()); diff != "" {
		t.Error(diff)
	}
	path := "/v1/accounts/" + a.Id.String() + "/balance"
	enter := func(currency any) map[string]any {
		return map[string]any{"amount": "7", "date": today(), "currency": currency}
	}
	p.refused(http.MethodPut, path, map[string]any{"amount": "7", "date": today()}, http.StatusBadRequest, "invalid_request")
	p.refused(http.MethodPut, path, enter("EUR"), http.StatusConflict, "account_connected")
	for _, bad := range []string{"CAD", "XXX", "usd"} {
		p.refused(http.MethodPut, path, enter(bad), http.StatusBadRequest, "invalid_request")
	}
	p.do(http.MethodPut, path, enter("USD"), http.StatusOK, nil)
	if diff := cmp.Diff([]string{"EUR supplied 101 bank", "USD missing 7 manual"}, states()); diff != "" {
		t.Error(diff)
	}
}

func TestOverviewCountsEnteredBankBalance(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.balances(t)
	p := f.signIn(t, ada)
	p.connect()
	id := p.account(bankstub.CurrentIBAN).Id
	p.do(http.MethodPut, "/v1/accounts/"+id.String()+"/balance", map[string]any{"amount": "77", "date": today(), "currency": "EUR"}, http.StatusOK, nil)
	var result gen.MoneyOverview
	p.get("/v1/overview", &result)
	for _, group := range result.Currencies {
		for _, line := range group.Lines {
			if line.AccountId == id && line.Kind == "balance" && line.Amount != nil && *line.Amount == "77.00" {
				return
			}
		}
	}
	t.Fatal("entered balance missing from overview")
}

func TestFailedPageKeepsEnteredBalance(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.balances(t)
	p := f.signIn(t, ada)
	c := p.connect()
	id := p.account(bankstub.CurrentIBAN).Id
	p.do(http.MethodPut, "/v1/accounts/"+id.String()+"/balance", map[string]any{"amount": "77", "date": today()}, http.StatusOK, nil)
	f.balances(t, bankstub.Balance{Type: "CLBD", Currency: "EUR", Amount: "90", DaysAgo: 1})
	f.exec(t, "UPDATE account_links SET synced_until = NULL")
	f.bank.FailPage(2)
	syncNow(p, c.Id.String())
	got := p.get1(id).Balances[0]
	if *got.State != "failed" || got.Balance == nil || *got.Balance.Source != "manual" || !strings.HasPrefix(got.Balance.Amount, "77") || f.count(t, "SELECT count(*) FROM balance_history WHERE account_id=$1", id) != 1 {
		t.Errorf("after failure: %+v", got.Balance)
	}
	f.bank.FailPage(0)
	syncNow(p, c.Id.String())
	got = p.get1(id).Balances[0]
	if *got.State != "supplied" || got.Balance == nil || *got.Balance.Source != "bank" || !strings.HasPrefix(got.Balance.Amount, "90") {
		t.Errorf("after retry: %+v", got.Balance)
	}
}

func TestEnterBothMissingCurrencies(t *testing.T) {
	t.Parallel()
	for _, order := range [][]string{{"EUR", "USD"}, {"USD", "EUR"}} {
		t.Run(order[0], func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.bank.UntypedBalance(false)
			f.balances(t)
			f.add(t, bankstub.CurrentAccount, bankstub.Entry{Amount: "3", Currency: "USD", DaysAgo: 1})
			p := f.signIn(t, ada)
			p.connect()
			id := p.account(bankstub.CurrentIBAN).Id
			for _, currency := range order {
				units := p.get1(id).Balances
				if len(units) != 2 || units[0].Currency != "EUR" || units[1].Currency != "USD" || !*units[0].EntryAllowed || !*units[1].EntryAllowed {
					t.Fatalf("before %s: %+v", currency, units)
				}
				p.do(http.MethodPut, "/v1/accounts/"+id.String()+"/balance", map[string]any{"currency": currency, "amount": "7", "date": today()}, http.StatusOK, nil)
			}
			units := p.get1(id).Balances
			if len(units) != 2 || units[0].Balance == nil || units[1].Balance == nil || *units[0].Balance.Source != "manual" || *units[1].Balance.Source != "manual" {
				t.Errorf("entered balances: %+v", units)
			}
		})
	}
}

func TestABalanceOfABookingLeavesTheOtherCurrencies(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.UntypedBalance(false)
	f.balances(t)
	f.add(t, bankstub.CurrentAccount, bankstub.Entry{Amount: "3", Currency: "USD", DaysAgo: 1})
	p := f.signIn(t, ada)
	c := p.connect()
	id := p.account(bankstub.CurrentIBAN).Id
	f.add(t, bankstub.CurrentAccount, bankstub.Entry{Amount: "-4", Reference: "A-1", BalanceAfter: "116.5", Clock: "09:00:00"})
	syncNow(p, c.Id.String())
	units := p.get1(id).Balances
	if len(units) != 2 || units[0].Currency != "EUR" || *units[0].State != "supplied" || *units[0].EntryAllowed || *units[0].Balance.Source != "transaction" ||
		units[1].Currency != "USD" || *units[1].State != "missing" || !*units[1].EntryAllowed || units[1].Balance != nil {
		t.Fatalf("after the booking: %+v", units)
	}
	p.do(http.MethodPut, "/v1/accounts/"+id.String()+"/balance", map[string]any{"currency": "USD", "amount": "7", "date": today()}, http.StatusOK, nil)
	units = p.get1(id).Balances
	if len(units) != 2 || *units[0].Balance.Source != "transaction" || units[1].Balance == nil || *units[1].Balance.Source != "manual" {
		t.Errorf("after the entry: %+v", units)
	}
}

func TestAnOlderBookingKeepsTheEnteredBalanceOpen(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.balances(t)
	p := f.signIn(t, ada)
	c := p.connect()
	id := p.account(bankstub.CurrentIBAN).Id
	path := "/v1/accounts/" + id.String() + "/balance"
	p.do(http.MethodPut, path, map[string]any{"amount": "77", "date": today()}, http.StatusOK, nil)
	f.add(t, bankstub.CurrentAccount, bankstub.Entry{DaysAgo: 1, Amount: "-4", Reference: "A-1", BalanceAfter: "116.5", Clock: "09:00:00"})
	syncNow(p, c.Id.String())
	got := p.get1(id).Balances[0]
	if *got.State != "missing" || !*got.EntryAllowed || *got.Balance.Source != "manual" || !strings.HasPrefix(got.Balance.Amount, "77") {
		t.Errorf("%+v, state %s", got.Balance, *got.State)
	}
	p.do(http.MethodPut, path, map[string]any{"amount": "78", "date": today()}, http.StatusOK, nil)
}

func TestManySparseEntries(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.bank.SetSparse(true)
	const many = 200
	for i := range many {
		f.add(t, bankstub.SavingsAccount, bankstub.Entry{DaysAgo: 1 + i%5, Amount: "1", Reference: "I", Code: "MCOP", SubCode: "INTR"})
	}
	p := f.signIn(t, ada)
	p.connect()
	rows := p.transactions("&q=zinsen")
	automatic, manual := p.category(p.me.PersonalSpaceId, "living").Id, p.category(p.me.PersonalSpaceId, "health").Id
	p.setCategory(rows[0], &manual)
	// Leave exactly one full batch for the worker.
	f.exec(t, "UPDATE transactions SET title_kind=NULL WHERE title_kind='interest'")
	p.addRule(automatic, 1, map[string]any{"counterparty": "Interest"})
	if err := f.worker.EnrichOnce(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}
	f.restartWorker()
	f.enrich(t)
	p.sorted(rows[0].Id, &manual, "manual")
	p.sorted(rows[1].Id, &automatic, "rule")
	// A longer pass still advances past the first batch.
	f.exec(t, "UPDATE transactions SET title_kind=NULL, title_fallback=NULL")
	f.restartWorker()
	if err := f.worker.EnrichOnce(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}
	if left := f.count(t, "SELECT count(*) FROM transactions WHERE title_kind IS NULL"); left == 0 {
		t.Error("one batch took every entry")
	}
	f.enrich(t)
	if left := f.count(t, "SELECT count(*) FROM transactions WHERE title_kind IS NULL"); left != 0 {
		t.Errorf("%d entries without a title", left)
	}
	// The search applies before the pages are cut.
	found, next := 0, "/v1/transactions?limit=50&q=zinsen"
	for next != "" {
		var list gen.TransactionList
		p.get(next, &list)
		found += len(list.Items)
		next = ""
		if list.NextCursor != nil {
			next = "/v1/transactions?limit=50&q=zinsen&cursor=" + url.QueryEscape(*list.NextCursor)
		}
	}
	if found != many {
		t.Errorf("found %d of %d", found, many)
	}
}

func TestAMatchedImportTakesTheTitleOfTheBank(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	current := p.account(bankstub.CurrentIBAN)
	file := upload{file: "Date,Amount,Payee,Purpose\n" + ago(1) + ",-7.77,File Payee,file purpose\n"}
	imported := p.importFile(current.Id.String(), file)
	if got := p.titles(current.Id)["-7.77"]; got != "File Payee" {
		t.Fatalf("%q", got)
	}
	f.add(t, bankstub.CurrentAccount, bankstub.Entry{DaysAgo: 1, Amount: "-7.77", Sparse: true, Code: "CCRD", SubCode: "POSD"})
	syncNow(p, c.Id.String())
	before := len(booked(t, p))
	if got := p.titles(current.Id)["-7.77"]; got != "key card_payment" {
		t.Errorf("after the match: %q", got)
	}
	// The bank confirmed the row, so it stays, and a further read adds nothing.
	p.undo(current.Id.String(), imported)
	syncNow(p, c.Id.String())
	if got := p.titles(current.Id)["-7.77"]; got != "key card_payment" || len(booked(t, p)) != before {
		t.Errorf("after the undo: %q, %d entries, before %d", got, len(booked(t, p)), before)
	}
}
