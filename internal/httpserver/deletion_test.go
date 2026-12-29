// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

type mailbox map[accounts.MailPurpose]string

func (m mailbox) Send(_ context.Context, msg accounts.Message) error {
	m[msg.Purpose] = msg.Token
	return nil
}

const (
	currentAccount = "/v1/auth/v1/accounts/current"
	deletions      = "/v1/auth/v1/account-deletions"
)

func TestDeletionByMail(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	box := mailbox{}
	f.mail = &accounts.MailConfig{Mail: box, Submit: func(run func(context.Context)) bool { run(t.Context()); return true }}
	f.handler = f.build(t, f.connections, ada, grace)
	p := f.signIn(t, ada)
	other := f.signIn(t, grace)
	rec := p.send(http.MethodPost, currentAccount+"/deletion", p.deletionProof())
	if rec.Code != 409 || !bytes.Contains(rec.Body.Bytes(), []byte("verify_address")) {
		t.Fatalf("unverified deletion = %d", rec.Code)
	}
	p.do(http.MethodPost, currentAccount+"/email-confirmation", nil, 202, nil)
	other.do(http.MethodPost, "/v1/auth/v1/email-confirmations/confirm", map[string]string{"token": box[accounts.Confirmation]}, 204, nil)
	p.requestDeletion()
	link := func() map[string]string { return map[string]string{"token": box[accounts.DeletionConfirmation]} }
	first := link()
	other.do(http.MethodPost, deletions+"/preview", first, 200, nil)
	p.do(http.MethodGet, "/v1/me", nil, 200, nil)
	p.do(http.MethodDelete, currentAccount+"/deletion", nil, 204, nil)
	other.do(http.MethodPost, deletions+"/confirm", first, 400, nil)
	p.requestDeletion()
	f.clock.Advance(31 * time.Minute)
	other.do(http.MethodPost, deletions+"/preview", link(), 400, nil)
	p.requestDeletion()
	h := makeHousehold(t, p, other)
	a := p.manualAccount("Cash", "cash", "10")
	path := "/v1/accounts/" + a.Id.String() + "/assignment"
	p.do(http.MethodPut, path, assign(&h.Id), 200, nil)
	other.do(http.MethodPost, deletions+"/confirm", link(), 409, nil)
	p.do(http.MethodPut, path, assign(nil), 200, nil)
	other.do(http.MethodPost, deletions+"/confirm", link(), 202, nil)
	other.do(http.MethodPost, deletions+"/confirm", link(), 400, nil)
	p.do(http.MethodGet, "/v1/me", nil, 401, nil)
	other.do(http.MethodGet, "/v1/me", nil, 200, nil)
	if err := f.auth.Maintain(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, ok := box[accounts.DeletionCompleted]; !ok {
		t.Fatal("missing completion notice")
	}
}

func TestCleanupRechecksFormerMemberMarks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	other := f.signIn(t, grace)
	h := makeHousehold(t, p, other)
	a := p.manualAccount("Cash", "cash", "10")
	tx := p.pay(a.Id, "-1", "Test", today())
	p.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", assign(&h.Id), 200, nil)
	mark := other.mark(tx.Id, nil)
	other.attach(mark.Id, pdf)
	other.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, 204, nil)
	rec := p.send(http.MethodPost, currentAccount+"/deletion", p.deletionProof())
	if rec.Code != 409 || !bytes.Contains(rec.Body.Bytes(), []byte("dependent_records")) {
		t.Fatal("former member's mark did not prevent deletion")
	}
	if len(f.stored(t)) != 1 {
		t.Fatal("receipt lost")
	}
}

func TestSharingBetweenAcceptanceAndCleanup(t *testing.T) {
	t.Parallel()
	for _, joinFirst := range []bool{false, true} {
		f := newFixture(t)
		p := f.signIn(t, ada)
		other := f.signIn(t, grace)
		var h gen.Household
		p.do(http.MethodPost, "/v1/households", map[string]string{"name": "Home"}, 201, &h)
		a := p.manualAccount("Cash", "cash", "10")
		p.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", assign(&h.Id), 200, nil)
		p.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/invitations", map[string]string{"email": grace}, 201, nil)
		var received gen.ReceivedInvitationList
		other.get("/v1/invitations", &received)
		path := "/v1/invitations/" + received.Items[0].Id.String() + "/accept"
		p.requestDeletion()
		if joinFirst {
			other.do(http.MethodPost, path, nil, 200, nil)
			if f.auth.Maintain(t.Context()) == nil || len(other.accounts()) != 1 {
				t.Fatal("cleanup failed to preserve the shared account")
			}
			other.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, 204, nil)
		}
		if err := f.auth.Maintain(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !joinFirst {
			other.do(http.MethodPost, path, nil, 404, nil)
		}
		other.do(http.MethodGet, "/v1/me", nil, 200, nil)
	}
}

func TestUnreadableConsentStaysPending(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	f.exec(t, "UPDATE bank_connections SET key_id='retired' WHERE session_id IS NOT NULL")
	p.requestDeletion()
	if f.auth.Maintain(t.Context()) == nil || f.count(t, "SELECT count(*) FROM bank_connections WHERE session_id IS NOT NULL") != 1 {
		t.Fatal("unreadable consent must remain pending")
	}
}
