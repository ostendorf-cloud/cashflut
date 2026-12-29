// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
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
	for _, tc := range []struct {
		who        *person
		view, want string
	}{{a, "person", "-50.00"}, {b, "person", "0.00"}, {a, "household", "-100.00"}, {b, "household", "-100.00"}} {
		sum, n := tc.who.counted(tc.view, "currency=EUR&figure=spending&from=2026-01&to=2026-01")
		if sum != tc.want || n != 1 {
			t.Errorf("%s: got %s on %d rows", tc.view, sum, n)
		}
	}
	in.PaymentId = shared.Id
	in.SpaceId = h.Id
	a.do(http.MethodPost, "/v1/repayments", in, 204, nil)
	if d := b.repayment(salary); len(d.Links) != 0 || d.Available != "100.0000" {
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
	for i := range 3 {
		ticket := p.pay(a.Id, "-10", "Train", "2026-01-11")
		payment := p.pay(a.Id, "10", "Work", "2026-02-11")
		var list gen.RepaymentProposalList
		p.get("/v1/repayment-suggestions", &list)
		if len(list.Items) != 1 || list.Items[0].Allocation.PaymentId != payment.Id || list.Items[0].Allocation.Parts[0].PurchaseId != ticket.Id {
			t.Fatalf("proposal %d: %+v", i, list)
		}
		p.do(http.MethodPost, "/v1/repayment-suggestions/confirm", list.Items[0].Allocation, 204, nil)
		p.refused(http.MethodPost, "/v1/repayment-suggestions/confirm", list.Items[0].Allocation, 409, "preview_changed")
		if i < 2 {
			p.refused(http.MethodPut, "/v1/repayment-payers", enable, 409, "preview_changed")
		}
	}
	p.do(http.MethodPut, "/v1/repayment-payers", enable, 204, nil)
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
}
