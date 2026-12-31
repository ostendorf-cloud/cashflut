// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

const pdf = "%PDF-1.7\nthe content of a receipt"

func (p *person) mark(transaction uuid.UUID, values map[string]any) gen.TaxMark {
	p.t.Helper()
	body := map[string]any{"transaction_id": transaction, "kind_key": "work"}
	if _, ok := values["kind_id"]; ok {
		delete(body, "kind_key")
	}
	for k, v := range values {
		body[k] = v
	}
	var out gen.TaxMark
	p.do(http.MethodPost, "/v1/tax-marks", body, http.StatusCreated, &out)
	return out
}

func (p *person) attach(mark uuid.UUID, content string) gen.TaxReceipt {
	p.t.Helper()
	var out gen.TaxReceipt
	p.do(http.MethodPost, "/v1/tax-marks/"+mark.String()+"/receipts", upload{file: content}, http.StatusCreated, &out)
	return out
}

func (p *person) marks(year int) []gen.TaxMark {
	p.t.Helper()
	var list gen.TaxMarkList
	p.get("/v1/tax-marks?limit=200&year="+strconv.Itoa(year), &list)
	return list.Items
}

func (p *person) taxCount(query string) gen.TaxMarkCount {
	p.t.Helper()
	var out gen.TaxMarkCount
	p.get("/v1/tax-mark-counts"+query, &out)
	return out
}

// archive downloads a year and returns the content of its entries by name.
func (p *person) archive(year int) map[string]string {
	p.t.Helper()
	rec := p.send(http.MethodGet, "/v1/exports/tax-years/"+strconv.Itoa(year), nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "taxes-"+strconv.Itoa(year)+".zip") {
		p.t.Fatalf("export = %d %v: %s", rec.Code, rec.Header(), rec.Body)
	}
	reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		p.t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range reader.File {
		content, err := f.Open()
		if err != nil {
			p.t.Fatal(err)
		}
		data, err := io.ReadAll(content)
		if err != nil {
			p.t.Fatal(err)
		}
		_ = content.Close()
		out[f.Name] = string(data)
	}
	return out
}

// rows are the lines of the CSV file of an archive, by their column names.
func rows(t *testing.T, entries map[string]string, year int) []map[string]string {
	t.Helper()
	text, ok := entries["taxes-"+strconv.Itoa(year)+".csv"]
	if !ok {
		t.Fatalf("no CSV file among %d entries", len(entries))
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for _, record := range records[1:] {
		row := map[string]string{}
		for i, name := range records[0] {
			row[name] = record[i]
		}
		out = append(out, row)
	}
	return out
}

// stored are the names of the files in the folder of the store.
func (f *fixture) stored(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(f.folder, "files"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func (f *fixture) deleteDue(t *testing.T) {
	t.Helper()
	if err := f.files.DeleteDue(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}
}

func thisYear() int {
	year, _ := strconv.Atoi(today()[:4])
	return year
}

func TestMarkAChangeAndRemove(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	paid := p.pay(cash.Id, "-12.50", "Stationer", today())
	year := thisYear()

	var kind gen.TaxKind
	p.do(http.MethodPost, "/v1/tax-kinds", map[string]any{"name": " Union fee "}, http.StatusCreated, &kind)
	p.refused(http.MethodPost, "/v1/tax-kinds", map[string]any{"name": "union fee"}, 409, "tax_kind_exists")
	p.refused(http.MethodPost, "/v1/tax-kinds", map[string]any{"name": "  "}, 400, "invalid_request")

	for _, body := range []map[string]any{
		{"transaction_id": paid.Id},
		{"transaction_id": paid.Id, "kind_key": "work", "kind_id": kind.Id},
		{"transaction_id": paid.Id, "kind_key": "nothing"},
		{"transaction_id": paid.Id, "kind_key": "work", "tax_year": 1800},
		{"transaction_id": paid.Id, "kind_key": "work", "note": strings.Repeat("x", 501)},
		{"transaction_id": paid.Id, "kind_key": "work", "note": "a\x00b"},
	} {
		p.refused(http.MethodPost, "/v1/tax-marks", body, 400, "invalid_request")
	}
	p.refused(http.MethodPost, "/v1/tax-marks", map[string]any{"transaction_id": uuid.New(), "kind_key": "work"}, 404, "not_found")
	p.refused(http.MethodPost, "/v1/tax-marks", map[string]any{"transaction_id": paid.Id, "kind_id": uuid.New()}, 404, "not_found")

	mark := p.mark(paid.Id, map[string]any{"note": "a desk"})
	if !mark.TransactionVisible || mark.Year != year || mark.TaxYear != nil || mark.Amount != "-12.5000" && mark.Amount != "-12.50" ||
		mark.AccountName == nil || *mark.AccountName != "Cash" || mark.CounterpartyName != "Stationer" || mark.Note != "a desk" {
		t.Errorf("mark = %+v", mark)
	}
	p.refused(http.MethodPost, "/v1/tax-marks", map[string]any{"transaction_id": paid.Id, "kind_key": "home"}, 409, "tax_mark_exists")
	if got := p.transactions("")[0].TaxMarkId; got == nil || *got != mark.Id {
		t.Errorf("the transaction names the mark %v", got)
	}

	var changed gen.TaxMark
	p.do(http.MethodPatch, "/v1/tax-marks/"+mark.Id.String(), map[string]any{"kind_id": kind.Id, "note": "", "tax_year": year - 1}, http.StatusOK, &changed)
	if changed.Year != year-1 || changed.KindName == nil || *changed.KindName != "Union fee" || changed.KindKey != nil {
		t.Errorf("changed = %+v", changed)
	}
	if len(p.marks(year)) != 0 || len(p.marks(year-1)) != 1 {
		t.Error("the year of the mark does not count")
	}
	p.refused(http.MethodDelete, "/v1/tax-kinds/"+kind.Id.String(), nil, 409, "tax_kind_in_use")

	var years gen.TaxYearList
	p.get("/v1/tax-years", &years)
	if len(years.Items) != 1 || years.Items[0] != (gen.TaxYear{Year: year - 1, Marks: 1}) {
		t.Errorf("years = %+v", years.Items)
	}
	p.do(http.MethodDelete, "/v1/tax-marks/"+mark.Id.String(), nil, http.StatusNoContent, nil)
	p.refused(http.MethodGet, "/v1/tax-marks/"+mark.Id.String(), nil, 404, "not_found")
	p.do(http.MethodDelete, "/v1/tax-kinds/"+kind.Id.String(), nil, http.StatusNoContent, nil)
	if p.transactions("")[0].TaxMarkId != nil {
		t.Error("the transaction still names a mark")
	}
}

func TestTwoMembersMarkOneTransaction(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	cash := anna.manualAccount("Cash", "cash", "100")
	anna.do(http.MethodPut, "/v1/accounts/"+cash.Id.String()+"/assignment", map[string]any{
		"household_id": h.Id, "shares": []map[string]any{{"user_id": anna.me.Id, "percent": "50"}, {"user_id": ben.me.Id, "percent": "50"}},
	}, http.StatusOK, nil)
	paid := anna.pay(cash.Id, "-30", "Plumber", today())

	own := anna.mark(paid.Id, map[string]any{"note": "of anna"})
	other := ben.mark(paid.Id, map[string]any{"note": "of ben", "kind_key": "home"})
	ben.attach(other.Id, pdf)
	if got := anna.marks(thisYear()); len(got) != 1 || got[0].Note != "of anna" || len(got[0].Receipts) != 0 {
		t.Errorf("anna sees %+v", got)
	}
	if got := ben.transactions("")[0].TaxMarkId; got == nil || *got != other.Id {
		t.Errorf("ben's transaction names %v", got)
	}
	anna.refused(http.MethodGet, "/v1/tax-marks/"+other.Id.String(), nil, 404, "not_found")
	for _, row := range rows(t, anna.archive(thisYear()), thisYear()) {
		if row["note"] != "of anna" {
			t.Errorf("the export of anna holds %q", row["note"])
		}
	}
	// The manager counts what goes, a member who may not delete learns nothing.
	if got := anna.taxCount("?account_id=" + cash.Id.String()); got != (gen.TaxMarkCount{Marks: 2, Receipts: 1}) {
		t.Errorf("count = %+v", got)
	}
	ben.refused(http.MethodGet, "/v1/tax-mark-counts?account_id="+cash.Id.String(), nil, 403, "not_manager")
	ben.refused(http.MethodGet, "/v1/tax-mark-counts?transaction_id="+paid.Id.String(), nil, 403, "not_manager")
	anna.refused(http.MethodGet, "/v1/tax-mark-counts?transaction_id="+paid.Id.String()+"&account_id="+cash.Id.String(), nil, 400, "invalid_request")
	_ = own
}

func TestMarksStayAfterLosingSight(t *testing.T) {
	t.Parallel()
	for name, lose := range map[string]func(t *testing.T, anna, ben *person, h gen.Household, account uuid.UUID){
		"leaving the household": func(_ *testing.T, _, ben *person, h gen.Household, _ uuid.UUID) {
			ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
		},
		"the account moves out": func(_ *testing.T, anna, _ *person, _ gen.Household, account uuid.UUID) {
			anna.do(http.MethodPut, "/v1/accounts/"+account.String()+"/assignment", map[string]any{"household_id": nil}, http.StatusOK, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			anna, ben := f.signIn(t, ada), f.signIn(t, grace)
			h := makeHousehold(t, anna, ben)
			cash := anna.manualAccount("Joint", "cash", "100")
			anna.do(http.MethodPut, "/v1/accounts/"+cash.Id.String()+"/assignment", map[string]any{
				"household_id": h.Id, "shares": []map[string]any{{"user_id": anna.me.Id, "percent": "50"}, {"user_id": ben.me.Id, "percent": "50"}},
			}, http.StatusOK, nil)
			paid := anna.pay(cash.Id, "-30", "Plumber", today())
			mark := ben.mark(paid.Id, map[string]any{"note": "pipe"})
			ben.attach(mark.Id, pdf)
			edited := anna.pay(cash.Id, "-30", "Edited", today())
			ben.mark(edited.Id, map[string]any{"tax_year": thisYear() - 1})
			anna.do(http.MethodPut, "/v1/transactions/"+edited.Id.String(), change("-200", "Edit"), http.StatusOK, nil)

			anna.do(http.MethodPut, "/v1/accounts/"+cash.Id.String()+"/assignment", map[string]any{
				"household_id": h.Id, "shares": []map[string]any{{"user_id": anna.me.Id, "percent": "75"}, {"user_id": ben.me.Id, "percent": "25"}},
			}, http.StatusOK, nil)
			if live := ben.marks(thisYear()); len(live) != 1 || live[0].Personal == nil || *live[0].Personal != "15.00" {
				t.Fatal("expected the verified half share to survive a new split")
			}
			lose(t, anna, ben, h, cash.Id)

			before := rows(t, ben.archive(thisYear()-1), thisYear()-1)
			if len(before) != 1 || before[0]["amount"] != "-30.0000" || before[0]["personal"] != "15.0000" {
				t.Fatal("an edit replaced the original copy or its share")
			}
			got := ben.marks(thisYear())
			if len(got) != 1 || got[0].TransactionVisible || got[0].AccountName != nil || got[0].Purpose != nil ||
				got[0].CounterpartyName != "Plumber" || got[0].BookingDate != today() || len(got[0].Receipts) != 1 {
				t.Fatalf("marks = %+v", got)
			}
			entries := ben.archive(thisYear())
			row := rows(t, entries, thisYear())
			if len(row) != 1 || row[0]["personal"] != "15.0000" || row[0]["remaining"] != "15.0000" || row[0]["counterparty"] != "Plumber" || row[0]["account"] != "" || row[0]["purpose"] != "" || len(entries) != 2 {
				t.Errorf("export = %v", row)
			}
			// The mark still changes.
			ben.do(http.MethodPatch, "/v1/tax-marks/"+mark.Id.String(), map[string]any{"kind_key": "home", "note": "x", "tax_year": nil}, http.StatusOK, nil)
		})
	}
}

func TestReceipts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	mark := p.mark(p.pay(cash.Id, "-1", "Shop", today()).Id, nil)
	path := "/v1/tax-marks/" + mark.Id.String() + "/receipts"

	p.refused(http.MethodPost, path, upload{file: "<html>"}, 422, "file_type_unsupported")
	p.refused(http.MethodPost, path, upload{file: ""}, 422, "file_type_unsupported")
	p.refused(http.MethodPost, path, upload{file: "%PDF-" + strings.Repeat("x", filestore.MaxSize-4)}, 413, "too_large")
	p.refused(http.MethodPost, path, upload{file: pdf, fields: map[string]string{"name": "x"}}, 400, "invalid_request")
	p.attach(mark.Id, "%PDF-"+strings.Repeat("x", filestore.MaxSize-5))
	first := p.attach(mark.Id, pdf)
	if first.ContentType != "application/pdf" || first.SizeBytes != len(pdf) || first.Name != "DE89370400440532013000.csv" {
		t.Errorf("receipt = %+v", first)
	}
	// The store holds no readable content.
	for _, name := range f.stored(t) {
		data, err := os.ReadFile(filepath.Join(f.folder, "files", name)) //nolint:gosec // A file of the test.
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("%PDF")) || bytes.Contains(data, []byte("content of a receipt")) {
			t.Error("the store holds the content as it is")
		}
	}
	rec := p.send(http.MethodGet, "/v1/tax-receipts/"+first.Id.String()+"/content", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != pdf || rec.Header().Get("Content-Type") != "application/pdf" ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("content = %d %v", rec.Code, rec.Header())
	}
	for range 18 {
		p.attach(mark.Id, pdf)
	}
	p.refused(http.MethodPost, path, upload{file: pdf}, 409, "limit_reached")

	p.do(http.MethodDelete, "/v1/tax-receipts/"+first.Id.String(), nil, http.StatusNoContent, nil)
	p.refused(http.MethodGet, "/v1/tax-receipts/"+first.Id.String()+"/content", nil, 404, "not_found")
	f.deleteDue(t)
	if got := len(f.stored(t)); got != 19 {
		t.Errorf("%d files", got)
	}
}

func TestWithoutAStoreMarksAndTheExportWork(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	mark := p.mark(p.pay(cash.Id, "-1", "Shop", today()).Id, nil)
	receipt := p.attach(mark.Id, pdf)

	f.useStore(nil)
	f.handler = f.build(t, f.connections, ada)
	var storage gen.FileStorage
	p.get("/v1/file-storage", &storage)
	if storage.State != gen.StoreNotConfigured {
		t.Errorf("state = %s", storage.State)
	}
	p.refused(http.MethodPost, "/v1/tax-marks/"+mark.Id.String()+"/receipts", upload{file: pdf}, 503, "file_storage_unavailable")
	p.refused(http.MethodGet, "/v1/tax-receipts/"+receipt.Id.String()+"/content", nil, 503, "file_storage_unavailable")
	if len(p.marks(thisYear())) != 1 {
		t.Error("no mark without a store")
	}
	entries := p.archive(thisYear())
	row := rows(t, entries, thisYear())
	if len(entries) != 1 || row[0]["receipts"] != "" || row[0]["receipts_missing"] == "" {
		t.Errorf("export = %v", row)
	}
}

func TestTheExportOfAYear(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	year := thisYear()
	mark := p.mark(p.pay(cash.Id, "-1", "=cmd()", today()).Id, map[string]any{"note": "+1", "tax_year": year - 2})
	p.mark(p.pay(cash.Id, "-2", "Other", today()).Id, nil)
	p.attach(mark.Id, pdf)
	// A name that tries to leave the folder, and one that is lost in the store.
	f.exec(t, "UPDATE tax_receipts SET name = '../../x'")
	lost := p.attach(mark.Id, "\x89PNG\r\n\x1a\nimage")
	var key string
	if err := f.owner.QueryRow(t.Context(), "SELECT object_key FROM tax_receipts WHERE id = $1", lost.Id).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.folder, key)); err != nil {
		t.Fatal(err)
	}

	entries := p.archive(year - 2)
	names := []string{}
	for name := range entries {
		names = append(names, name)
	}
	slices.Sort(names)
	want := []string{"receipts/1-x.pdf", "taxes-" + strconv.Itoa(year-2) + ".csv"}
	if !slices.Equal(names, want) || entries[want[0]] != pdf {
		t.Errorf("entries = %v", names)
	}
	row := rows(t, entries, year-2)
	if len(row) != 1 || row[0]["counterparty"] != "'=cmd()" || row[0]["note"] != "'+1" || row[0]["kind_key"] != "work" ||
		row[0]["receipts"] != "receipts/1-x.pdf" || row[0]["receipts_missing"] != "receipts/2-DE89370400440532013000.csv.png" {
		t.Errorf("row = %v", row)
	}
}

// failing is a store that stops answering after a number of reads.
type failing struct {
	filestore.Folder
	reads atomic.Int32
}

func (s *failing) Get(ctx context.Context, key string) ([]byte, error) {
	if s.reads.Add(-1) < 0 {
		return nil, errors.New("no answer")
	}
	return s.Folder.Get(ctx, key)
}

func TestAStoreThatFailsDuringAnExport(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	mark := p.mark(p.pay(cash.Id, "-1", "Shop", today()).Id, nil)
	p.attach(mark.Id, pdf)
	p.attach(mark.Id, pdf)
	store := &failing{Folder: filestore.NewFolder(f.folder)}
	f.useStore(store)
	f.handler = f.build(t, f.connections, ada)

	// Before the first byte it is a problem.
	p.refused(http.MethodGet, "/v1/exports/tax-years/"+strconv.Itoa(thisYear()), nil, 503, "file_storage_unavailable")

	// Later the connection breaks, so that no client takes the file for complete.
	store.reads.Store(1)
	server := httptest.NewServer(f.handler)
	t.Cleanup(server.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/v1/exports/tax-years/"+strconv.Itoa(thisYear()), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "app.example.com"
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || err == nil {
		t.Errorf("%d with %d bytes and no error", resp.StatusCode, len(body))
	}
	if _, err := zip.NewReader(bytes.NewReader(body), int64(len(body))); err == nil {
		t.Error("the cut answer is a complete archive")
	}
}

// deadlines records when the handler last moved the time limit of its answer.
type deadlines struct {
	*httptest.ResponseRecorder
	last atomic.Pointer[time.Time]
}

func (d *deadlines) SetWriteDeadline(t time.Time) error {
	d.last.Store(&t)
	return nil
}

// hooked calls before at every read.
type hooked struct {
	filestore.Folder
	before func()
}

func (s hooked) Get(ctx context.Context, key string) ([]byte, error) {
	s.before()
	return s.Folder.Get(ctx, key)
}

// The server ends an answer after a time. The export reads from the store before its first byte, so
// it needs the time of a download from the start of that read, also after it waited for its turn.
func TestAnExportHasItsTimeWhenItReadsTheStore(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	p.attach(p.mark(p.pay(cash.Id, "-1", "Shop", today()).Id, nil).Id, pdf)

	out := &deadlines{ResponseRecorder: httptest.NewRecorder()}
	var left atomic.Int64
	f.useStore(hooked{Folder: filestore.NewFolder(f.folder), before: func() {
		if at := out.last.Load(); at != nil {
			left.Store(int64(time.Until(*at)))
		}
	}})
	f.handler = f.build(t, f.connections, ada)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/exports/tax-years/"+strconv.Itoa(thisYear()), nil)
	req.Host = "app.example.com"
	for _, c := range p.cookies {
		req.AddCookie(c)
	}
	f.handler.ServeHTTP(out, req)
	if out.Code != http.StatusOK || time.Duration(left.Load()) < 2*time.Minute {
		t.Errorf("%d, the store was read with %s left", out.Code, time.Duration(left.Load()))
	}
}

// What the warning counts before a deletion is gone after it, and no file stays.
func TestADeletionTakesWhatWasCounted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	other := p.manualAccount("Other", "cash", "100")
	withReceipt := func(transaction uuid.UUID) {
		p.attach(p.mark(transaction, nil).Id, pdf)
	}
	manual := p.pay(cash.Id, "-1", "Manual", today())
	withReceipt(manual.Id)
	imported := p.importFile(cash.Id.String(), upload{file: "Date,Amount,Name\n2026-01-15,-2.00,First\n2026-01-16,-3.00,Second\n"})
	var ofImport []gen.Transaction
	for _, x := range p.transactions("&account_id=" + cash.Id.String()) {
		if x.Source != "manual" {
			ofImport = append(ofImport, x)
		}
	}
	for _, x := range ofImport {
		withReceipt(x.Id)
	}
	// A row that the bank confirmed stays when the import is taken back.
	f.exec(t, "UPDATE transactions SET matched_key = 'bank' WHERE id = $1", ofImport[0].Id)
	withReceipt(p.pay(other.Id, "-4", "Kept", today()).Id)

	gone := func(query, method, path string, body any, want gen.TaxMarkCount) {
		t.Helper()
		if got := p.taxCount(query); got != want {
			t.Errorf("count of %s = %+v, want %+v", query, got, want)
		}
		before := len(f.stored(t))
		if path == "/v1/me" {
			p.deleteAccount()
		} else {
			p.do(method, path, body, http.StatusNoContent, nil)
		}
		f.deleteDue(t)
		if got := before - len(f.stored(t)); got != want.Receipts {
			t.Errorf("%s: %d files gone, want %d", path, got, want.Receipts)
		}
	}
	one := gen.TaxMarkCount{Marks: 1, Receipts: 1}
	gone("?transaction_id="+manual.Id.String(), http.MethodDelete, "/v1/transactions/"+manual.Id.String(), nil, one)
	gone("?import_id="+imported.String(), http.MethodDelete, "/v1/accounts/"+cash.Id.String()+"/imports/"+imported.String(), nil, one)
	gone("?account_id="+cash.Id.String(), http.MethodDelete, "/v1/accounts/"+cash.Id.String(), nil, one)
	gone("", http.MethodDelete, "/v1/me", nil, one)
	if got := f.stored(t); len(got) != 0 {
		t.Errorf("files stay: %v", got)
	}
}

func TestNoLogLineHoldsAFileNameANoteOrAKind(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	cash := p.manualAccount("Cash", "cash", "100")
	var kind gen.TaxKind
	p.do(http.MethodPost, "/v1/tax-kinds", map[string]any{"name": "Zebra kind"}, http.StatusCreated, &kind)
	mark := p.mark(p.pay(cash.Id, "-1", "Shop", today()).Id, map[string]any{"kind_id": kind.Id, "note": "Zebra note"})
	receipt := p.attach(mark.Id, pdf)
	p.refused(http.MethodPost, "/v1/tax-marks/"+mark.Id.String()+"/receipts", upload{file: "x"}, 422, "file_type_unsupported")
	// A lost file and a store that refuses are logged without what names them.
	for _, name := range f.stored(t) {
		if err := os.Remove(filepath.Join(f.folder, "files", name)); err != nil {
			t.Fatal(err)
		}
	}
	p.refused(http.MethodGet, "/v1/tax-receipts/"+receipt.Id.String()+"/content", nil, 404, "not_found")
	p.archive(thisYear())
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
