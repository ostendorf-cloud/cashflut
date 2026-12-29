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
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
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

func TestDeletionRefusesFormerMemberMarks(t *testing.T) {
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
		tx := p.pay(a.Id, "-1", "Test", today())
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
			mark := other.mark(tx.Id, nil)
			other.attach(mark.Id, pdf)
			other.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, 204, nil)
			if f.auth.Maintain(t.Context()) == nil || len(f.stored(t)) != 1 || other.taxCount("").Marks != 1 {
				t.Fatal("cleanup failed to preserve the former member's mark and receipt")
			}
			other.do(http.MethodDelete, "/v1/tax-marks/"+mark.Id.String(), nil, 204, nil)
		}
		if err := f.auth.Maintain(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !joinFirst {
			other.do(http.MethodPost, path, nil, 404, nil)
			other.refused(http.MethodPost, "/v1/tax-marks", map[string]any{"transaction_id": tx.Id, "kind_key": "work"}, 404, "not_found")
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

type failedDelivery struct{ mailbox }

func (s failedDelivery) Send(ctx context.Context, msg accounts.Message) error {
	if msg.Purpose == accounts.DeletionConfirmation {
		s.mailbox[msg.Purpose] = msg.Token
		return context.DeadlineExceeded
	}
	return s.mailbox.Send(ctx, msg)
}

func TestDeliveryFailureNeverClosesAccount(t *testing.T) {
	t.Parallel()
	for _, full := range []bool{false, true} {
		f := newFixture(t)
		box := mailbox{}
		reject := false
		f.mail = &accounts.MailConfig{Mail: failedDelivery{box}, Submit: func(run func(context.Context)) bool {
			if reject {
				return false
			}
			run(t.Context())
			return true
		}}
		f.handler = f.build(t, f.connections, ada)
		p := f.signIn(t, ada)
		p.do(http.MethodPost, currentAccount+"/email-confirmation", nil, 202, nil)
		p.do(http.MethodPost, "/v1/auth/v1/email-confirmations/confirm", map[string]string{"token": box[accounts.Confirmation]}, 204, nil)
		reject = full
		want := 202
		if full {
			want = 429
		}
		p.do(http.MethodPost, currentAccount+"/deletion", p.deletionProof(), want, nil)
		if !full {
			p.do(http.MethodPost, deletions+"/confirm", map[string]string{"token": box[accounts.DeletionConfirmation]}, 400, nil)
		}
		var status struct {
			Pending bool `json:"pending"`
		}
		p.get(currentAccount+"/deletion", &status)
		if status.Pending {
			t.Fatal("failed mail left a pending link")
		}
		p.do(http.MethodGet, "/v1/me", nil, 200, nil)
	}
}

func TestCleanupAcceptsConfirmedRevocation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	f.bank.RevokeSessions()
	p.deleteAccount()
	if f.count(t, "SELECT count(*) FROM users") != 0 {
		t.Fatal("confirmed revocation blocked cleanup")
	}
}

func TestDeletionWaitsForRetiredSession(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	down := refuseEnd
	f.hold.Store(&down)
	for range 2 {
		if got := p.callback(p.authorize(c.Id.String())); got != "connected" {
			t.Fatal(got)
		}
	}
	f.exec(t, "UPDATE bank_connections SET consent_expires_at=now()-interval '1 day'")
	p.requestDeletion()
	if f.auth.Maintain(t.Context()) == nil || f.count(t, "SELECT count(*) FROM bank_applications") != 1 || f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 2 || f.bank.OpenSessions() != 3 {
		t.Fatal("erasure lost pending work")
	}

	// One retirement belongs to a worker that stopped after claiming it.
	claims, err := sqlcgen.New(f.pool).ClaimBankSessions(t.Context(), 1)
	if err != nil || len(claims) != 1 {
		t.Fatal("claim retirement", err)
	}
	f.hold.Store(nil)
	if f.auth.Maintain(t.Context()) == nil || f.count(t, "SELECT count(*) FROM bank_applications") != 1 || f.count(t, "SELECT count(*) FROM pending_bank_sessions") != 1 || f.bank.OpenSessions() != 1 {
		t.Fatal("erasure must respect the lease and end every other session")
	}
	f.exec(t, "UPDATE pending_bank_sessions SET due_at=now() WHERE id=$1", claims[0].ID)
	if err := f.auth.Maintain(t.Context()); err != nil || f.bank.OpenSessions() != 0 || f.count(t, "SELECT count(*) FROM bank_applications") != 0 {
		t.Fatal("retired consent blocked erasure", err)
	}
}

func TestDeletionDuringSessionCreation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	q := p.authorize(c.Id.String()).Query()
	started, release := make(chan struct{}), make(chan struct{})
	hold := func(r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/sessions" {
			close(started)
			<-release
		}
	}
	f.hold.Store(&hold)
	done := make(chan error, 1)
	go func() {
		_, err := f.connections.Finish(t.Context(), p.me.Id, q.Get("state"), q.Get("code"))
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatal("creation failed early", err)
	}
	func() {
		defer close(release)
		p.requestDeletion()
		if f.auth.Maintain(t.Context()) == nil || f.count(t, "SELECT count(*) FROM bank_applications") != 1 || f.count(t, "SELECT count(*) FROM pending_bank_sessions WHERE session_id IS NULL") != 1 || f.bank.OpenSessions() != 0 {
			t.Fatal("erasure ignored reservation")
		}
	}()
	if err := <-done; err == nil || f.bank.OpenSessions() != 0 || f.bank.EndedSessions() != 2 {
		t.Fatal("late consent activated or left open")
	}
	if err := f.auth.Maintain(t.Context()); err != nil || f.count(t, "SELECT count(*) FROM users") != 0 {
		t.Fatal("already closed consent blocked erasure", err)
	}
}

func TestMailConfirmationRechecksDocuments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	box := mailbox{}
	f.mail = &accounts.MailConfig{Mail: box, Submit: func(run func(context.Context)) bool { run(t.Context()); return true }}
	f.handler = f.build(t, f.connections, ada, grace)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	p.do(http.MethodPost, currentAccount+"/email-confirmation", nil, 202, nil)
	other.do(http.MethodPost, "/v1/auth/v1/email-confirmations/confirm", map[string]string{"token": box[accounts.Confirmation]}, 204, nil)
	a := p.manualAccount("Cash", "cash", "10")
	c := p.contract(a.Id, "Bills")
	p.addDocument(c.Id)
	var count gen.ContractDocumentCount
	request := func() {
		p.get("/v1/contract-document-counts", &count)
		p.confirmFiles(currentAccount+"/deletion", *count.DocumentSet, 202)
	}
	confirm := func(status int) {
		other.do(http.MethodPost, deletions+"/confirm", map[string]string{"token": box[accounts.DeletionConfirmation]}, status, nil)
	}
	request()
	p.addDocument(c.Id)
	confirm(409)
	if len(p.documents(c.Id)) != 2 {
		t.Fatal("stale confirmation removed files")
	}
	request()
	confirm(202)
	if err := f.auth.Maintain(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.deleteDue(t)
	if len(f.stored(t)) != 0 {
		t.Fatal("confirmed files remain")
	}
}
