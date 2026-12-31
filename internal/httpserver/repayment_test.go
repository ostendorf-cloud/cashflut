// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

func (p *person) repayment(t gen.Transaction) *gen.RepaymentDetails {
	p.t.Helper()
	var out gen.Transaction
	p.do(http.MethodGet, "/v1/transactions/"+t.Id.String(), nil, 200, &out)
	if out.Repayment == nil {
		p.t.Fatal("no repayment details")
	}
	return out.Repayment
}

func TestSplitRepayment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "100")
	ticket := p.pay(a.Id, "-100", "Train", "2026-01-11")
	lunch := p.pay(a.Id, "-10", "Cafe", "2026-01-12")
	salary := p.pay(a.Id, "2060", "Work", "2026-03-01")
	p.do(http.MethodPut, "/v1/transactions/"+ticket.Id.String()+"/repayment-expectation", map[string]any{"space_id": ticket.SpaceId, "payer": "Work"}, 204, nil)
	in := gen.RepaymentInput{SpaceId: ticket.SpaceId, PaymentId: salary.Id, Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: "60"}, {PurchaseId: lunch.Id, Amount: "11"}}}
	p.refused(http.MethodPost, "/v1/repayments", in, 409, "preview_changed")
	if d := p.repayment(ticket); len(d.Links) != 0 || d.Payer == nil {
		t.Fatal("failed split changed the purchase")
	}
	in.Parts[1].Amount = "10"
	p.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	if d := p.repayment(salary); len(d.Links) != 2 || d.Available != "1990.0000" {
		t.Fatalf("salary: %+v", d)
	}
	d := p.repayment(ticket)
	if d.Available != "40.0000" || len(d.Links) != 1 {
		t.Fatalf("ticket: %+v", d)
	}
	p.do(http.MethodDelete, "/v1/repayments/"+d.Links[0].Id.String(), nil, 204, nil)
	if p.repayment(ticket).Available != "100.0000" || p.repayment(salary).Available != "2050.0000" {
		t.Fatal("undo did not release both ends")
	}
}

func TestPrivateRepayment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	joint := a.manualAccount("Joint", "cash", "100")
	own := b.manualAccount("Own", "cash", "100")
	a.share(joint.Id, h.Id, nil)
	ticket := a.pay(joint.Id, "-100", "Train", "2026-01-11")
	salary := b.pay(own.Id, "100", "Work", "2026-03-01")
	shared := a.pay(joint.Id, "100", "Work", "2026-03-01")
	b.mark(ticket.Id, nil)
	in := gen.RepaymentInput{SpaceId: salary.SpaceId, PaymentId: salary.Id, Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: "50.01"}}}
	b.refused(http.MethodPost, "/v1/repayments", in, 409, "preview_changed")
	in.Parts[0].Amount = "50"
	b.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	if d := a.repayment(ticket); len(d.Links) != 0 || d.Available != "100.0000" || d.PersonalAvailable != "50.00" {
		t.Fatalf("shared details: %+v", d)
	}
	if d := b.repayment(ticket); len(d.Links) != 1 || d.PersonalAvailable != "0.0000" {
		t.Fatalf("personal details: %+v", d)
	}
	if m := b.marks(2026); len(m) != 1 || m[0].Remaining == nil || *m[0].Remaining != "0.0000" {
		t.Fatal("mark did not reflect the private link")
	}
	var manager, owner gen.DataExport
	a.get("/v1/exports/data", &manager)
	b.get("/v1/exports/data", &owner)
	if len(manager.Repayments) != 0 || len(manager.TaxMarks) != 0 || len(owner.Repayments) != 0 {
		t.Fatal("export included a link spanning accounts of different managers")
	}
	if len(owner.TaxMarks) != 1 || text(owner.TaxMarks[0].Repaid) != "50.0000" || text(owner.TaxMarks[0].Remaining) != "0.0000" {
		t.Fatal("private mark omitted the repayment breakdown")
	}
	for _, tc := range []struct {
		who        *person
		view, want string
	}{{a, "person", "-50.00"}, {b, "person", "0.00"}, {a, "household", "-100.00"}, {b, "household", "-100.00"}} {
		sum, n := tc.who.counted(tc.view, "currency=EUR&figure=spending&from=2026-01&to=2026-01")
		if sum != tc.want || n != 1 {
			t.Errorf("%s: got %s on %d rows", tc.view, sum, n)
		}
	}
	link := b.repayment(salary).Links[0].Id
	for _, tc := range []struct{ first, second, available string }{
		{"100", "0", "100.00"}, {"75", "25", "75.00"}, {"50", "50", "50.00"},
	} {
		a.share(joint.Id, h.Id, map[uuid.UUID]string{a.me.Id: tc.first, b.me.Id: tc.second})
		if d := b.repayment(salary); len(d.Links) != 1 || d.Links[0].Id != link || fixed(t, d.Available) != tc.available {
			t.Fatalf("receipt after share change to %s: %+v", tc.second, d)
		}
		if d := b.repayment(ticket); len(d.Links) != 1 || fixed(t, d.PersonalAvailable) != "0.00" || d.Available != "100.0000" {
			t.Fatal("share edit changed shared capacity or lost the private link")
		}
		if sum, n := b.counted("household", "currency=EUR&figure=spending&from=2026-01&to=2026-01"); sum != "-100.00" || n != 1 {
			t.Fatal("share edit changed household spending")
		}
		b.refused(http.MethodPost, "/v1/repayments", in, 409, "preview_changed")
	}
	in.PaymentId = shared.Id
	in.SpaceId = h.Id
	a.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	if d := b.repayment(salary); len(d.Links) != 0 || d.Available != "100.0000" || d.NeedsReview == nil || !*d.NeedsReview {
		t.Fatal("private link survived reduced capacity")
	}
	private := b.pay(own.Id, "-50", "Shop", "2026-02-01")
	in.SpaceId = salary.SpaceId
	in.Parts[0].PurchaseId = private.Id
	b.refused(http.MethodPost, "/v1/repayments", in, 409, "preview_changed")
	in.Parts[0].Amount = "25"
	b.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	if d := a.repayment(shared); len(d.Links) != 1 || d.Available != "50.0000" {
		t.Fatal("private purchase changed shared receipt")
	}
	b.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, 204, nil)
	if d := b.repayment(private); len(d.Links) != 0 || d.Available != "50.0000" {
		t.Fatal("leaving did not release private purchase")
	}
}

func TestRepaymentRecognition(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "100")
	rule := gen.RepaymentRule{SpaceId: p.me.PersonalSpaceId, Recipient: "Train", Payer: optionalText("Work")}
	p.do(http.MethodPut, "/v1/repayment-rules", rule, 204, nil)
	enable := gen.RepaymentPayer{SpaceId: rule.SpaceId, Payer: "work", Enabled: true}
	var manual gen.Transaction
	for i := range 3 {
		ticket := p.pay(a.Id, "-10", "Train", "2026-01-11")
		manual = ticket
		payment := p.pay(a.Id, "10", "Work", "2026-02-11")
		var list gen.RepaymentProposalList
		p.get("/v1/repayment-suggestions", &list)
		if len(list.Items) != 1 || list.Items[0].Allocation.PaymentId != payment.Id || list.Items[0].Allocation.Parts[0].PurchaseId != ticket.Id {
			t.Fatalf("proposal %d: %+v", i, list)
		}
		p.do(http.MethodPost, "/v1/repayment-suggestions/confirm", list.Items[0], 204, nil)
		p.refused(http.MethodPost, "/v1/repayment-suggestions/confirm", list.Items[0], 409, "preview_changed")
		if i < 2 {
			p.refused(http.MethodPut, "/v1/repayment-payers", enable, 409, "preview_changed")
		}
	}
	p.do(http.MethodPut, "/v1/repayment-payers", enable, 204, nil)
	p.refused(http.MethodPut, "/v1/repayment-payers", map[string]any{"space_id": rule.SpaceId, "payer": "work"}, 400, "invalid_request")
	p.pay(a.Id, "-6", "Train", "2026-01-02")
	p.pay(a.Id, "-4", "Train", "2026-01-01")
	var open gen.OpenPurchaseList
	p.get("/v1/open-purchases?limit=1", &open)
	if len(open.Items) != 1 || open.Items[0].BookingDate != "2026-01-01" || open.NextCursor == nil || len(open.Totals) != 1 || open.Totals[0].Amount != "10.0000" {
		t.Fatalf("page %+v", open)
	}
	paid := p.pay(a.Id, "10", "Work", "2026-02-01")
	d := p.repayment(paid)
	if len(d.Links) != 2 || d.Links[0].Source != "automatic" {
		t.Fatalf("automatic split %+v", d)
	}
	p.do(http.MethodDelete, "/v1/repayments/"+d.Links[0].Id.String(), nil, 204, nil)
	p.resort(rule.SpaceId)
	if len(p.repayment(paid).Links) != 1 {
		t.Fatal("undone link returned")
	}
	p.pay(a.Id, "-4", "Train", "2026-01-03")
	ambiguous := p.pay(a.Id, "4", "Work", "2026-02-01")
	if len(p.repayment(ambiguous).Links) != 0 {
		t.Fatal("ambiguous receipt linked")
	}
	enable.Enabled = false
	p.do(http.MethodPut, "/v1/repayment-payers", enable, 204, nil)
	p.pay(a.Id, "-7", "Train", "2026-01-03")
	disabled := p.pay(a.Id, "7", "Work", "2026-02-01")
	if len(p.repayment(disabled).Links) != 0 {
		t.Fatal("disabled payer linked")
	}
	var data gen.DataExport
	p.get("/v1/exports/data", &data)
	if len(data.Repayments) != 5 || len(data.RepaymentSettings) != 2 || len(data.RepaymentExpectations) != 7 {
		t.Fatal("missing records from export")
	}
	// Reopen only an automatic pair whose dates no longer match.
	enable.Enabled = true
	p.do(http.MethodPut, "/v1/repayment-payers", enable, 204, nil)
	purchase := p.pay(a.Id, "-80", "Train", "2026-01-01")
	payment := p.pay(a.Id, "80", "Work", "2026-01-02")
	if len(p.repayment(payment).Links) != 1 {
		t.Fatal("no automatic match before edit")
	}
	f.exec(t, "UPDATE transactions SET booking_date='2026-01-02' WHERE id=$1", purchase.Id)
	if len(p.repayment(payment).Links) != 1 {
		t.Fatal("same-day match lost")
	}
	f.exec(t, "UPDATE transactions SET booking_date='2026-03-01' WHERE id IN ($1,$2)", purchase.Id, manual.Id)
	for _, booking := range []gen.Transaction{purchase, payment} {
		if d := p.repayment(booking); len(d.Links) != 0 || d.Available != "80.0000" {
			t.Fatal("invalid automatic pair still counted")
		}
	}
	if len(p.repayment(manual).Links) != 1 {
		t.Fatal("manual link lost on date edit")
	}
}

func TestLateRepayment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	own := p.me.PersonalSpaceId
	a := p.manualAccount("Current", "current", "100")
	category := p.category(own, "living.groceries").Id
	p.pay(a.Id, "1", "Opening", monthStart(-6))
	ticket := p.book(a.Id, monthStart(-3), "-100", "Train", category)
	first := p.pay(a.Id, "40", "Work", monthStart(-2))
	salary := p.pay(a.Id, "2060", "Work", monthStart(-1))
	budget := p.budgetOn(monthStart(-3), category, "monthly", "EUR", "100", true)
	project := p.addProject(projectBody(own, "Trip", "100"))
	p.addTo(project.Id, ticket)
	p.mark(ticket.Id, map[string]any{"tax_year": thisYear()})
	goal := goalBody(own, "Trip", "1000", nil, "0")
	goal["due_on"] = monthStart(2)
	p.addGoal(goal)
	before := p.euros("person")
	if before.GoalsPerMonth == nil {
		t.Fatal("missing goal projection")
	}
	for _, tc := range []struct {
		payment           gen.Transaction
		amount, remaining string
	}{{first, "40", "60.00"}, {salary, "60", "0.00"}} {
		in := gen.RepaymentInput{SpaceId: own, PaymentId: tc.payment.Id, Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: tc.amount}}}
		p.do(http.MethodPost, "/v1/repayments", in, 204, nil)
		c := p.currency("person", monthStart(-3)[:7], "EUR")
		if fixed(t, last(c.Months).Spending) != tc.remaining {
			t.Fatal("spending in purchase month")
		}
		if fixed(t, spentOf(p.project(project.Id).Project)["EUR"]) != tc.remaining {
			t.Fatal("project remaining")
		}
		if m := p.marks(thisYear()); len(m) != 1 || m[0].Remaining == nil || fixed(t, *m[0].Remaining) != tc.remaining {
			t.Fatal("tax mark remaining")
		}
	}
	if fixed(t, last(p.currency("person", monthStart(-1)[:7], "EUR").Months).Income) != "2000.00" {
		t.Fatal("salary remainder")
	}
	if got := p.readBudget(monthStart(-2), budget.ID); fixed(t, got.Carried) != "100.00" {
		t.Fatal("carryover did not follow repayment")
	}
	if !cmp.Equal(before, p.euros("person")) {
		t.Fatal("repayment changed forecast")
	}
	d := p.repayment(salary)
	p.do(http.MethodDelete, "/v1/repayments/"+d.Links[0].Id.String(), nil, 204, nil)
	if fixed(t, p.readBudget(monthStart(-2), budget.ID).Carried) != "40.00" {
		t.Fatal("undo did not restore carryover")
	}
	if !cmp.Equal(before, p.euros("person")) {
		t.Fatal("undo changed forecast")
	}
}

func TestCompetingRepayments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Current", "current", "100")
	ticket := p.pay(a.Id, "-10", "Train", today())
	payments := []gen.Transaction{p.pay(a.Id, "8", "Work", today()), p.pay(a.Id, "8", "Work", today())}
	results := make(chan int, 2)
	for _, payment := range payments {
		caller := *p
		caller.cookies = slices.Clone(p.cookies)
		go func() {
			in := gen.RepaymentInput{SpaceId: ticket.SpaceId, PaymentId: payment.Id, Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: "8"}}}
			results <- caller.send(http.MethodPost, "/v1/repayments", in).Code
		}()
	}
	codes := []int{<-results, <-results}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{204, 409}) || p.repayment(ticket).Available != "2.0000" {
		t.Fatalf("concurrent requests: %v", codes)
	}
}

func TestRepaymentEdits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "100")
	own := p.me.PersonalSpaceId
	other := p.newAccount("Dollars", "USD", "")
	ticket := p.pay(a.Id, "-10", "Shop", today())
	foreign := p.pay(other.Id, "10", "Shop", today())
	in := gen.RepaymentInput{SpaceId: own, PaymentId: foreign.Id, Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: "5"}}}
	p.refused(http.MethodPost, "/v1/repayments", in, 409, "preview_changed")
	debit := p.pay(a.Id, "-10", "Other", today())
	in.PaymentId = debit.Id
	p.refused(http.MethodPost, "/v1/repayments", in, 409, "preview_changed")
	id := p.importFile(a.Id.String(), csvFile([3]string{today(), "10", "Incoming"}))
	entries := p.transactions("&account_id=" + a.Id.String())
	i := slices.IndexFunc(entries, func(t gen.Transaction) bool { return t.Source == "import" })
	if i < 0 {
		t.Fatal("no imported payment")
	}
	in.PaymentId = entries[i].Id
	in.Parts = append(in.Parts, in.Parts[0])
	p.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	if d := p.repayment(ticket); len(d.Links) != 1 || d.Available != "0.0000" {
		t.Fatal("duplicate parts not combined")
	}
	p.undo(a.Id.String(), id)
	if d := p.repayment(ticket); len(d.Links) != 0 || d.Available != "10.0000" {
		t.Fatal("import rollback left a link")
	}
	payment := p.pay(a.Id, "10", "Shop", today())
	in.PaymentId = payment.Id
	p.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	p.do(http.MethodPut, "/v1/transactions/"+ticket.Id.String(), change("-2", "Edited"), 200, nil)
	if d := p.repayment(payment); len(d.Links) != 0 || d.Available != "10.0000" {
		t.Fatal("edit left an oversized link")
	}
}

func TestLeavingWithSharedRepayment(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	account := a.manualAccount("Purchases", "cash", "100")
	receipts := b.manualAccount("Receipts", "cash", "100")
	a.share(account.Id, h.Id, nil)
	b.share(receipts.Id, h.Id, nil)
	ticket := a.pay(account.Id, "-10.01", "Train", today())
	b.mark(ticket.Id, nil)
	payment := b.pay(receipts.Id, "10", "Work", today())
	b.do(http.MethodPost, "/v1/repayments", gen.RepaymentInput{SpaceId: h.Id, PaymentId: payment.Id, Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: "10"}}}, 204, nil)
	b.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, 204, nil)
	m := b.marks(thisYear())
	if len(m) != 1 || m[0].TransactionVisible || text(m[0].Personal) != "5.0100" || text(m[0].Repaid) != "5.0000" || text(m[0].Remaining) != "0.0100" {
		t.Fatal("the last rounded share must survive the move of the receipt")
	}
	if d := a.repayment(ticket); len(d.Links) != 0 || d.Available != "10.0100" {
		t.Fatal("link followed a receipt into another space")
	}
}

func TestRepaymentEvidence(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	own := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	p.newAccount("Current", "EUR", giroIBAN)
	purchase := p.pay(a.Id, "-10", "Shop", today())
	receipt := p.pay(a.Id, "10", "Shop", today())
	var list gen.RepaymentProposalList
	p.get("/v1/repayment-suggestions", &list)
	if len(list.Items) != 1 || list.Items[0].Allocation.Parts[0].PurchaseId != purchase.Id {
		t.Fatal("no shop refund")
	}
	// A category override cannot make a transfer eligible.
	f.exec(t, "UPDATE transactions SET counterparty_iban=$1 WHERE id=$2", giroIBAN, receipt.Id)
	category := p.category(own, "living.groceries")
	p.setCategory(receipt, &category.Id)
	p.refused(http.MethodPost, "/v1/repayment-suggestions/confirm", list.Items[0], 409, "preview_changed")
	p.get("/v1/repayment-suggestions", &list)
	if len(list.Items) != 0 {
		t.Fatal("transfer suggested as a refund")
	}
	rule := gen.RepaymentRule{SpaceId: own, Recipient: "SHOP", Payer: optionalText("Work")}
	var preview gen.RepaymentPreview
	p.do(http.MethodPost, "/v1/repayment-rules/preview", rule, 200, &preview)
	if preview.Count != 1 {
		t.Fatal("wrong preview count")
	}
	p.do(http.MethodPut, "/v1/repayment-rules", rule, 204, nil)
	payment := p.pay(a.Id, "10", "Expenses", today())
	edit := change("10", "Report for Shop")
	edit["counterparty_name"] = "Expenses"
	p.do(http.MethodPut, "/v1/transactions/"+payment.Id.String(), edit, 200, nil)
	p.get("/v1/repayment-suggestions", &list)
	if len(list.Items) != 1 || list.Items[0].Id != payment.Id {
		t.Fatal("no match by purpose")
	}
	path := "/v1/transactions/" + purchase.Id.String() + "/repayment-expectation"
	p.refused(http.MethodPut, "/v1/repayment-rules", map[string]any{"space_id": own, "recipient": "SHOP"}, 400, "invalid_request")
	p.refused(http.MethodPut, path, map[string]any{"space_id": own}, 400, "invalid_request")
	if text(p.repayment(purchase).Payer) != "Work" {
		t.Fatal("missing payer cleared expectation")
	}
	confirm := "/v1/repayment-suggestions/confirm"
	old := list.Items[0]
	incomplete := old
	incomplete.Allocation.Parts = slices.Clone(old.Allocation.Parts)
	incomplete.Allocation.Parts[0].BookingDate = ""
	p.refused(http.MethodPost, confirm, incomplete, 400, "invalid_request")
	edit["counterparty_name"] = ""
	p.do(http.MethodPut, "/v1/transactions/"+payment.Id.String(), edit, 200, nil)
	p.refused(http.MethodPost, confirm, old, 409, "preview_changed")
	p.get("/v1/repayment-suggestions", &list)
	if len(list.Items) != 1 || list.Items[0].Payer != "" {
		t.Fatal("unnamed receipt missing")
	}
	old = list.Items[0]
	f.exec(t, "UPDATE transactions SET booking_date=booking_date+1 WHERE id=$1", payment.Id)
	p.refused(http.MethodPost, confirm, old, 409, "preview_changed")
	p.get("/v1/repayment-suggestions", &list)
	old = list.Items[0]
	edit["booking_date"] = old.BookingDate
	edit["counterparty_name"] = "Payroll"
	p.do(http.MethodPut, "/v1/transactions/"+payment.Id.String(), edit, 200, nil)
	p.refused(http.MethodPost, confirm, old, 409, "preview_changed")
	var settings gen.RepaymentSettingList
	p.get("/v1/repayment-settings", &settings)
	if len(settings.Items) != 1 || settings.Items[0].Recipient == nil || len(p.repayment(payment).Links) != 0 {
		t.Fatal("stale confirmation changed history")
	}
	p.get("/v1/repayment-suggestions", &list)
	for _, account := range []string{"DE123", "N/A", "DE02120300000000202051"} {
		f.exec(t, "UPDATE transactions SET counterparty_iban=$1 WHERE id=$2", account, payment.Id)
		p.refused(http.MethodPost, confirm, list.Items[0], 409, "preview_changed")
		p.get("/v1/repayment-suggestions", &list)
	}
	p.do(http.MethodPost, confirm, list.Items[0], 204, nil)
	p.get("/v1/repayment-settings", &settings)
	if len(settings.Items) != 2 || !slices.ContainsFunc(settings.Items, func(item gen.RepaymentSetting) bool { return item.Recipient == nil && item.Confirmations == 1 }) {
		t.Fatal("fresh confirmation missing")
	}
	p.do(http.MethodDelete, "/v1/repayments/"+p.repayment(payment).Links[0].Id.String(), nil, 204, nil)
	// Review another receipt so undo history cannot mask a cleared expectation.
	p.pay(a.Id, "10", "Work", today())
	p.get("/v1/repayment-suggestions", &list)
	if len(list.Items) != 1 {
		t.Fatal("missing suggestion before clear")
	}
	p.do(http.MethodPut, path, gen.RepaymentExpectationInput{SpaceId: own}, 204, nil)
	p.resort(own)
	if d := p.repayment(purchase); d.Payer != nil {
		t.Fatal("manual clear overwritten by rule")
	}
	p.refused(http.MethodPost, confirm, list.Items[0], 409, "preview_changed")
	rule.Payer = nil
	p.do(http.MethodPut, "/v1/repayment-rules", rule, 204, nil)
	p.get("/v1/repayment-settings", &settings)
	if len(settings.Items) != 0 {
		t.Fatal("explicit null did not clear rule")
	}
}

func TestUnnamedPurchase(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "100")
	var purchase gen.Transaction
	p.do(http.MethodPost, "/v1/transactions", entry(a.Id, "-10", "Ticket"), 201, &purchase)
	p.do(http.MethodPut, "/v1/transactions/"+purchase.Id.String()+"/repayment-expectation", gen.RepaymentExpectationInput{SpaceId: p.me.PersonalSpaceId, Payer: optionalText("Work")}, 204, nil)
	var open gen.OpenPurchaseList
	p.get("/v1/open-purchases", &open)
	if len(open.Items) != 1 || open.Items[0].Recipient != "" {
		t.Fatal("missing unnamed purchase")
	}
}

func TestRepaymentHistoryBySpace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	account := a.manualAccount("Cash", "cash", "100")
	purchase := a.pay(account.Id, "-10", "Shop", today())
	a.pay(account.Id, "10", "Shop", today())
	suggestions := func(p *person) []gen.RepaymentProposal {
		var list gen.RepaymentProposalList
		p.get("/v1/repayment-suggestions", &list)
		return list.Items
	}
	confirm := "/v1/repayment-suggestions/confirm"
	a.do(http.MethodPost, confirm, suggestions(a)[0], 204, nil)
	a.do(http.MethodDelete, "/v1/repayments/"+a.repayment(purchase).Links[0].Id.String(), nil, 204, nil)
	if len(suggestions(a)) != 0 {
		t.Fatal("personal undo ignored")
	}
	a.share(account.Id, h.Id, nil)
	proposals := suggestions(b)
	if len(proposals) != 1 || proposals[0].Allocation.SpaceId != h.Id || !cmp.Equal(proposals, suggestions(a)) {
		t.Fatal("private history changed household suggestions")
	}
	a.do(http.MethodPost, confirm, proposals[0], 204, nil)
	a.do(http.MethodDelete, "/v1/repayments/"+a.repayment(purchase).Links[0].Id.String(), nil, 204, nil)
	if len(suggestions(a))+len(suggestions(b)) != 0 {
		t.Fatal("household undo ignored")
	}
}

func TestRepaymentCategoryAndRecipient(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	own := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	old := p.category(own, "living.groceries").Id
	health := p.category(own, "health").Id
	p.book(a.Id, "2024-05-01", "-100", "Other", old)
	purchase := p.book(a.Id, "2025-05-01", "-100", "Shop", old)
	payment := p.pay(a.Id, "40", "Work", "2025-07-01")
	in := gen.RepaymentInput{SpaceId: own, PaymentId: payment.Id, Parts: []gen.RepaymentPart{{PurchaseId: purchase.Id, Amount: "40"}}}
	p.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	p.setCategory(purchase, &health)
	month := p.currency("person", "2025-05", "EUR")
	if fixed(t, categoryWith(t, month, health).Spent) != "60.00" || len(month.Counterparties) != 1 || month.Counterparties[0].Name != "Shop" || fixed(t, month.Counterparties[0].Spent) != "60.00" {
		t.Fatal("adjusted spending did not follow category or recipient")
	}
	query := "currency=EUR&figure=spending&from=2025-05&to=2025-05"
	for _, filter := range []string{"&counterparty=Shop", "&category_id=" + health.String()} {
		if got, n := p.counted("person", query+filter); got != "-60.00" || n != 1 {
			t.Fatal("details disagree with spending")
		}
	}
	if _, n := p.counted("person", query+"&category_id="+old.String()); n != 0 {
		t.Fatal("purchase still in former category")
	}
	c := p.currency("person", chosen, "EUR")
	if c.AverageMonths != 12 || rounded(t, categoryWith(t, c, health).Average) != "5.00" {
		t.Fatal("wrong twelve-month average")
	}
	if got, n := p.counted("person", "currency=EUR&figure=spending&from=2024-06&to=2025-05&category_id="+health.String()); got != "-60.00" || n != 1 {
		t.Fatal("details disagree with average")
	}
}

func TestImportedRepaymentPayers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.currentAccount()
	rule := gen.RepaymentRule{SpaceId: p.me.PersonalSpaceId, Recipient: "Train", Payer: optionalText("Work")}
	p.do(http.MethodPut, "/v1/repayment-rules", rule, 204, nil)
	receive := func(day, name, account string) gen.Transaction {
		t.Helper()
		ticket := p.pay(a.Id, "-10", "Train", ago(150))
		p.importFile(a.Id.String(), upload{file: "Date,Amount,Purpose,Name,IBAN\n" + day + ",10,Train " + day + "," + name + "," + account + "\n"})
		return ticket
	}
	confirm := func() {
		t.Helper()
		var list gen.RepaymentProposalList
		p.get("/v1/repayment-suggestions", &list)
		if len(list.Items) != 1 {
			t.Fatal("expected one manual proposal")
		}
		p.do(http.MethodPost, "/v1/repayment-suggestions/confirm", list.Items[0], 204, nil)
	}
	for i, name := range []string{"Work", "Other", "Work"} {
		receive(ago(120-10*i), name, "N/A")
		confirm()
	}
	enable := gen.RepaymentPayer{SpaceId: rule.SpaceId, Payer: "n/a", Enabled: true}
	p.refused(http.MethodPut, "/v1/repayment-payers", enable, 409, "preview_changed")
	const bank = "DE02120300000000202051"
	for i := range 3 {
		receive(ago(90-10*i), "Work", bank)
		confirm()
	}
	enable.Payer = "de02120300000000202051"
	p.do(http.MethodPut, "/v1/repayment-payers", enable, 204, nil)
	if len(p.repayment(receive(ago(60), "Work", bank)).Links) != 1 {
		t.Fatal("validated payer did not match")
	}
	for i, row := range [][2]string{{"Other", "N/A"}, {bank, ""}, {"Work", "DE02120300000000202052"}} {
		if len(p.repayment(receive(ago(50-10*i), row[0], row[1])).Links) != 0 {
			t.Fatal("unexpected automatic repayment")
		}
		confirm()
	}
	var settings gen.RepaymentSettingList
	p.get("/v1/repayment-settings", &settings)
	if len(settings.Items) != 2 || !slices.ContainsFunc(settings.Items, func(item gen.RepaymentSetting) bool {
		return item.Payer == enable.Payer && item.Enabled && item.Confirmations == 3
	}) {
		t.Fatal("unexpected payer history")
	}
}

func TestRepaymentVisibility(t *testing.T) {
	for _, household := range []bool{false, true} {
		t.Run(map[bool]string{false: "personal", true: "household"}[household], func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			c := p.connect()
			buyer, payer := p.account(bankstub.CurrentIBAN), p.account(bankstub.SavingsIBAN)
			if household {
				h := makeHousehold(t, p, f.signIn(t, grace))
				for _, account := range []gen.Account{buyer, payer} {
					p.share(account.Id, h.Id, map[uuid.UUID]string{p.me.Id: "100"})
				}
			}
			ticket := p.bankBooking(c.Id, bankstub.CurrentAccount, "Ticket", "-100.00")
			salary := p.bankBooking(c.Id, bankstub.SavingsAccount, "Employer", "60.00")
			p.do(http.MethodPut, "/v1/transactions/"+ticket.Id.String()+"/repayment-expectation", map[string]any{"space_id": ticket.SpaceId, "payer": "Employer"}, 204, nil)
			p.mark(ticket.Id, nil)
			for _, account := range []uuid.UUID{buyer.Id, payer.Id} {
				p.switchAccount(account, c.Id, false)
				var matches gen.RepaymentProposalList
				p.get("/v1/repayment-suggestions", &matches)
				if len(matches.Items) != 0 {
					t.Fatal("hidden booking matched")
				}
				p.switchAccount(account, c.Id, true)
			}
			p.do(http.MethodPost, "/v1/repayments", gen.RepaymentInput{SpaceId: ticket.SpaceId, PaymentId: salary.Id, Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: "60"}}}, 204, nil)
			link := p.repayment(ticket).Links[0].Id
			check := func(remaining string) {
				t.Helper()
				var list gen.OpenPurchaseList
				p.get("/v1/open-purchases", &list)
				marks := p.marks(thisYear())
				if remaining == "" {
					if len(list.Items)+len(list.Totals)+len(marks) != 0 {
						t.Fatal("hidden purchase counted")
					}
				} else if len(list.Items) != 1 || list.Items[0].Remaining != remaining || list.Totals[0].Amount != remaining || len(marks) != 1 || *marks[0].Remaining != remaining {
					t.Fatalf("wrong visible repayment: %v %v", list, marks)
				}
			}
			check("40.0000")
			p.switchAccount(buyer.Id, c.Id, false)
			check("")
			p.switchAccount(buyer.Id, c.Id, true)
			p.switchAccount(payer.Id, c.Id, false)
			check("100.0000")
			p.switchAccount(payer.Id, c.Id, true)
			check("40.0000")
			if p.repayment(ticket).Links[0].Id != link {
				t.Fatal("link changed")
			}
		})
	}
}

func TestPrivateRepaymentAfterShareReduction(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	joint := a.manualAccount("Joint", "cash", "100")
	own := b.manualAccount("Own", "cash", "100")
	a.share(joint.Id, h.Id, nil)
	ticket := a.pay(joint.Id, "-100", "Train", "2026-01-11")
	salary := b.pay(own.Id, "100", "Work", "2026-03-01")
	b.mark(ticket.Id, nil)
	b.do(http.MethodPost, "/v1/repayments", gen.RepaymentInput{
		SpaceId: salary.SpaceId, PaymentId: salary.Id,
		Parts: []gen.RepaymentPart{{PurchaseId: ticket.Id, Amount: "50"}},
	}, 204, nil)
	a.share(joint.Id, h.Id, map[uuid.UUID]string{a.me.Id: "75", b.me.Id: "25"})
	check := func() {
		t.Helper()
		var data gen.DataExport
		b.get("/v1/exports/data", &data)
		if len(data.TaxMarks) != 1 || fixed(t, text(data.TaxMarks[0].Repaid)) != "25.00" || fixed(t, text(data.TaxMarks[0].Remaining)) != "0.00" {
			t.Fatal("export counted more than the covered share")
		}
	}
	check()
	b.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, 204, nil)
	check()
}
