// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

// contract enters a contract on an account.
func (p *person) contract(account uuid.UUID, name string) gen.Contract {
	p.t.Helper()
	var out gen.Contract
	p.do(http.MethodPost, "/v1/contracts", contractBody(account, name, "10", "monthly", today()), http.StatusCreated, &out)
	return out
}

func documentsPath(contract uuid.UUID) string {
	return "/v1/contracts/" + contract.String() + "/documents"
}

func (p *person) addDocument(contract uuid.UUID) gen.ContractDocument {
	p.t.Helper()
	var out gen.ContractDocument
	p.do(http.MethodPost, documentsPath(contract), upload{file: pdf}, http.StatusCreated, &out)
	return out
}

func (p *person) documents(contract uuid.UUID) []gen.ContractDocument {
	p.t.Helper()
	var list gen.ContractDocumentList
	p.get(documentsPath(contract), &list)
	return list.Items
}

func (p *person) documentCount(query string) int {
	p.t.Helper()
	var out gen.ContractDocumentCount
	p.get("/v1/contract-document-counts"+query, &out)
	return out.Documents
}

func TestContractDocuments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	contract := p.contract(cash.Id, "Lease")
	path := documentsPath(contract.Id)

	p.refused(http.MethodPost, path, upload{file: "<html>"}, 422, "file_type_unsupported")
	p.refused(http.MethodPost, path, upload{file: "%PDF-" + strings.Repeat("x", filestore.MaxSize-4)}, 413, "too_large")
	p.refused(http.MethodPost, path, upload{file: pdf, fields: map[string]string{"name": "x"}}, 400, "invalid_request")
	p.refused(http.MethodPost, documentsPath(uuid.New()), upload{file: pdf}, 404, "not_found")
	p.refused(http.MethodGet, documentsPath(uuid.New()), nil, 404, "not_found")
	if len(p.documents(contract.Id)) != 0 || len(f.stored(t)) != 0 {
		t.Fatal("a refused upload stays")
	}

	first := p.addDocument(contract.Id)
	if first.ContentType != "application/pdf" || first.SizeBytes != len(pdf) || first.Name != "DE89370400440532013000.csv" {
		t.Errorf("document = %+v", first)
	}
	rec := p.send(http.MethodGet, "/v1/contract-documents/"+first.Id.String()+"/content", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != pdf || rec.Header().Get("Content-Type") != "application/pdf" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), first.Name) {
		t.Errorf("content = %d %v", rec.Code, rec.Header())
	}

	// A contract that ended keeps its documents and takes new ones.
	body := contractBody(cash.Id, "Lease", "10", "monthly", ago(400))
	body["ends_on"] = ago(30)
	var ended gen.Contract
	p.do(http.MethodPut, "/v1/contracts/"+contract.Id.String(), body, http.StatusOK, &ended)
	if !ended.Ended {
		t.Fatalf("not ended: %+v", ended)
	}
	second := p.addDocument(contract.Id)
	var page gen.ContractDocumentList
	p.get(path+"?limit=1", &page)
	if len(page.Items) != 1 || page.Items[0].Id != first.Id || page.NextCursor == nil {
		t.Fatalf("first page = %+v", page)
	}
	p.get(path+"?limit=1&cursor="+*page.NextCursor, &page)
	if len(page.Items) != 1 || page.Items[0].Id != second.Id || page.NextCursor != nil {
		t.Errorf("second page = %+v", page)
	}
	for range 18 {
		p.addDocument(contract.Id)
	}
	p.refused(http.MethodPost, path, upload{file: pdf}, 409, "limit_reached")

	p.do(http.MethodDelete, "/v1/contract-documents/"+first.Id.String(), nil, http.StatusNoContent, nil)
	p.refused(http.MethodDelete, "/v1/contract-documents/"+first.Id.String(), nil, 404, "not_found")
	p.refused(http.MethodGet, "/v1/contract-documents/"+first.Id.String()+"/content", nil, 404, "not_found")
	f.deleteDue(t)
	if got := len(f.stored(t)); got != 19 {
		t.Errorf("%d files", got)
	}
}

func TestDocumentsFollowTheirContract(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	shared := anna.manualAccount("Shared", "cash", "100")
	private := anna.manualAccount("Private", "cash", "100")
	contract := anna.contract(shared.Id, "Lease")
	own := anna.contract(private.Id, "Secret")
	document := anna.addDocument(contract.Id)
	secret := anna.addDocument(own.Id)

	hidden := func(contractID, documentID uuid.UUID) {
		t.Helper()
		ben.refused(http.MethodGet, documentsPath(contractID), nil, 404, "not_found")
		ben.refused(http.MethodPost, documentsPath(contractID), upload{file: pdf}, 404, "not_found")
		ben.refused(http.MethodGet, "/v1/contract-document-counts?contract_id="+contractID.String(), nil, 404, "not_found")
		ben.refused(http.MethodGet, "/v1/contract-documents/"+documentID.String()+"/content", nil, 404, "not_found")
		ben.refused(http.MethodDelete, "/v1/contract-documents/"+documentID.String(), nil, 404, "not_found")
	}
	hidden(own.Id, secret.Id)
	hidden(contract.Id, document.Id)

	// The account takes the documents into the household and back.
	assignment := "/v1/accounts/" + shared.Id.String() + "/assignment"
	anna.do(http.MethodPut, assignment, assign(&h.Id), http.StatusOK, nil)
	if got := ben.documents(contract.Id); len(got) != 1 || got[0].Id != document.Id {
		t.Fatalf("ben sees %+v", got)
	}
	if rec := ben.send(http.MethodGet, "/v1/contract-documents/"+document.Id.String()+"/content", nil); rec.Code != http.StatusOK || rec.Body.String() != pdf {
		t.Errorf("content for a member = %d", rec.Code)
	}
	added := ben.addDocument(contract.Id)
	if got := ben.documentCount("?contract_id=" + contract.Id.String()); got != 2 {
		t.Errorf("%d documents of the contract", got)
	}
	ben.do(http.MethodDelete, "/v1/contract-documents/"+added.Id.String(), nil, http.StatusNoContent, nil)
	hidden(own.Id, secret.Id)
	anna.do(http.MethodPut, assignment, assign(nil), http.StatusOK, nil)
	hidden(contract.Id, document.Id)
	if len(anna.documents(contract.Id)) != 1 {
		t.Error("the document did not come back")
	}

	// A contract that moves to an account of the other space takes them along.
	anna.do(http.MethodPut, assignment, assign(&h.Id), http.StatusOK, nil)
	anna.do(http.MethodPut, "/v1/contracts/"+own.Id.String(), contractBody(shared.Id, "Secret", "10", "monthly", today()), http.StatusOK, nil)
	if got := ben.documents(own.Id); len(got) != 1 || got[0].Id != secret.Id {
		t.Errorf("ben sees %+v", got)
	}
	anna.do(http.MethodPut, "/v1/contracts/"+own.Id.String(), contractBody(private.Id, "Secret", "10", "monthly", today()), http.StatusOK, nil)
	hidden(own.Id, secret.Id)
}

func (p *person) confirmFiles(path, set string, want int) {
	p.t.Helper()
	c := call{method: http.MethodDelete, path: path, cookie: p.cookies, csrf: p.cookie("__Host-cashflut_csrf"), origin: appURL, documentSet: set}
	if path == currentAccount+"/deletion" {
		c.method = http.MethodPost
		c.body = p.deletionProof()
	}
	rec := p.f.send(p.t, c)
	if rec.Code != want || want == 409 && !strings.Contains(rec.Body.String(), "documents_changed") {
		p.t.Fatalf("confirmation returned %d, want %d", rec.Code, want)
	}
}

func TestReplacingOneDocumentNeedsNewConfirmation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "10")
	c := p.contract(a.Id, "Bills")
	first := p.addDocument(c.Id)
	var count gen.ContractDocumentCount
	p.get("/v1/contract-document-counts?account_id="+a.Id.String(), &count)
	path := "/v1/accounts/" + a.Id.String()
	p.confirmFiles(path, "", 409)
	p.confirmFiles(currentAccount+"/deletion", "", 409)
	p.do(http.MethodDelete, "/v1/contract-documents/"+first.Id.String(), nil, 204, nil)
	next := p.addDocument(c.Id)
	p.confirmFiles(path, *count.DocumentSet, 409)
	p.confirmFiles(currentAccount+"/deletion", *count.DocumentSet, 409)
	if files := p.documents(c.Id); len(files) != 1 || files[0].Id != next.Id {
		t.Fatal("replacement document lost")
	}
	p.get("/v1/contract-document-counts?account_id="+a.Id.String(), &count)
	p.confirmFiles(path, *count.DocumentSet, 204)
}

func TestADeletionTakesTheCountedDocuments(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	cash := anna.manualAccount("Cash", "cash", "100")
	other := anna.manualAccount("Other", "cash", "100")
	shared := ben.manualAccount("Shared", "cash", "100")
	ben.do(http.MethodPut, "/v1/accounts/"+shared.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)

	first := anna.contract(cash.Id, "First")
	anna.addDocument(first.Id)
	anna.addDocument(anna.contract(cash.Id, "Second").Id)
	anna.addDocument(anna.contract(other.Id, "Third").Id)
	// What a member added to a contract of another stays with it.
	kept := ben.contract(shared.Id, "Kept")
	anna.addDocument(kept.Id)

	anna.refused(http.MethodGet, "/v1/contract-document-counts?account_id="+shared.Id.String(), nil, 403, "not_manager")
	ben.refused(http.MethodGet, "/v1/contract-document-counts?account_id="+cash.Id.String(), nil, 404, "not_found")
	anna.refused(http.MethodGet, "/v1/contract-document-counts?account_id="+cash.Id.String()+"&contract_id="+first.Id.String(), nil, 400, "invalid_request")

	gone := func(query, path string, want int) {
		t.Helper()
		if got := anna.documentCount(query); got != want {
			t.Errorf("count of %q = %d, want %d", query, got, want)
		}
		before := len(f.stored(t))
		var count gen.ContractDocumentCount
		anna.get("/v1/contract-document-counts"+query, &count)
		switch {
		case path == "/v1/me":
			anna.confirmFiles(currentAccount+"/deletion", *count.DocumentSet, 202)
			if err := f.auth.Maintain(t.Context()); err != nil {
				t.Fatal(err)
			}
		case strings.HasPrefix(path, "/v1/accounts/"):
			anna.confirmFiles(path, *count.DocumentSet, 204)
		default:
			anna.do(http.MethodDelete, path, nil, http.StatusNoContent, nil)
		}
		f.deleteDue(t)
		if got := before - len(f.stored(t)); got != want {
			t.Errorf("%s: %d files gone, want %d", path, got, want)
		}
	}
	gone("?contract_id="+first.Id.String(), "/v1/contracts/"+first.Id.String(), 1)
	gone("?account_id="+cash.Id.String(), "/v1/accounts/"+cash.Id.String(), 1)
	gone("", "/v1/me", 1)
	if got := ben.documents(kept.Id); len(got) != 1 || len(f.stored(t)) != 1 {
		t.Errorf("%d documents and %d files stay", len(got), len(f.stored(t)))
	}
}

func TestWithoutAStoreContractsAndTheExportWork(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	cash := anna.manualAccount("Cash", "cash", "100")
	shared := ben.manualAccount("Shared", "cash", "100")
	ben.do(http.MethodPut, "/v1/accounts/"+shared.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	contract := anna.contract(cash.Id, "Lease")
	document := anna.addDocument(contract.Id)
	anna.contract(cash.Id, "Empty")
	anna.addDocument(ben.contract(shared.Id, "Of Ben").Id)

	f.useStore(nil)
	f.handler = f.build(t, f.connections, ada, grace)
	anna.refused(http.MethodPost, documentsPath(contract.Id), upload{file: pdf}, 503, "file_storage_unavailable")
	anna.refused(http.MethodGet, "/v1/contract-documents/"+document.Id.String()+"/content", nil, 503, "file_storage_unavailable")
	if len(anna.contracts("")) != 3 || len(anna.documents(contract.Id)) != 1 {
		t.Error("contracts and their documents are not listed without a store")
	}

	rec := anna.send(http.MethodGet, "/v1/exports/data", nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "content of a receipt") {
		t.Fatalf("export = %d: %s", rec.Code, rec.Body)
	}
	var data gen.DataExport
	anna.get("/v1/exports/data", &data)
	held := map[string]int{}
	for _, a := range data.Accounts {
		for _, c := range a.Contracts {
			if c.Documents == nil {
				t.Errorf("%s: no list of documents", c.Name)
			}
			held[c.Name] = len(c.Documents)
		}
	}
	if len(held) != 2 || held["Lease"] != 1 || held["Empty"] != 0 {
		t.Errorf("documents of the export = %v", held)
	}
}

func TestNoLogLineHoldsTheNameOfADocument(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	contract := p.contract(cash.Id, "Zebra contract")
	document := p.addDocument(contract.Id)
	p.refused(http.MethodPost, documentsPath(contract.Id), upload{file: "x"}, 422, "file_type_unsupported")
	for _, name := range f.stored(t) {
		if err := os.Remove(filepath.Join(f.folder, "files", name)); err != nil {
			t.Fatal(err)
		}
	}
	p.refused(http.MethodGet, "/v1/contract-documents/"+document.Id.String()+"/content", nil, 404, "not_found")
	log := searchable(t, f.log.String())
	for _, private := range []string{"Zebra", "DE89370400440532013000", "content of a receipt"} {
		if strings.Contains(log, private) {
			t.Errorf("the log holds %q", private)
		}
	}
	if !strings.Contains(log, "a stored file is missing") {
		t.Error("the lost file is not logged")
	}
}

func TestDocumentTransferRequiresCurrentManager(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	home := makeHousehold(t, a, b)
	source := a.manualAccount("Source", "cash", "10")
	target := b.manualAccount("Destination", "cash", "10")
	a.share(source.Id, home.Id, nil)
	b.share(target.Id, home.Id, nil)
	c := a.contract(source.Id, "Lease")
	doc := b.addDocument(c.Id)
	booking := b.pay(target.Id, "-10", "Rent", today())
	choicePath := "/v1/transactions/" + booking.Id.String() + "/recurrence"
	choice := gen.PaymentChoice{TargetId: &c.Id}
	b.do(http.MethodPut, choicePath, choice, 204, nil)
	choice.Future = true
	a.refused(http.MethodPut, choicePath, choice, 409, "confirm_document_transfer")
	choice.DocumentRecipientId = &b.me.Id
	b.refused(http.MethodPut, choicePath, choice, 403, "document_manager_required")
	path := "/v1/contracts/" + c.Id.String()
	change := contractBody(target.Id, "Lease", "10", "monthly", today())
	a.refused(http.MethodPut, path, change, 409, "confirm_document_transfer")
	change["document_recipient_id"] = a.me.Id
	a.refused(http.MethodPut, path, change, 409, "confirm_document_transfer")
	change["document_recipient_id"] = b.me.Id
	b.refused(http.MethodPut, path, change, 403, "document_manager_required")
	if a.documentCount("?account_id="+source.Id.String()) != 1 {
		t.Fatal("refusal moved the contract")
	}
	a.do(http.MethodPut, path, change, 200, nil)
	if b.documentCount("?account_id="+target.Id.String()) != 1 || b.documents(c.Id)[0].Id != doc.Id {
		t.Fatal("document did not follow authorized transfer")
	}
}
