// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/tax"
	"github.com/ostendorf-cloud/cashflut/internal/title"
)

func toTaxKind(id uuid.UUID, name string, created time.Time) gen.TaxKind {
	return gen.TaxKind{Id: id, Name: name, CreatedAt: created}
}

func toTaxReceipt(r sqlcgen.ListTaxReceiptsRow) gen.TaxReceipt {
	return gen.TaxReceipt{
		Id: r.ID, Name: r.Name, ContentType: gen.TaxReceiptContentType(r.ContentType), SizeBytes: int(r.SizeBytes),
		CreatedAt: r.CreatedAt,
	}
}

func toTaxMark(m tax.Mark) gen.TaxMark {
	purpose := ""
	if m.Purpose != nil {
		purpose = bank.ParsePurpose(*m.Purpose).Purpose
		m.Purpose = optional(purpose)
	}
	text, key := titleOf(title.Entry{Counterparty: m.CounterpartyName, Purpose: purpose, Fallback: m.TitleFallback, Kind: m.TitleKind, Amount: m.Amount})
	out := gen.TaxMark{
		OwnTransfer: &m.OwnTransfer,
		Title:       text, TitleKey: key,
		Id: m.ID, TransactionId: m.TransactionID, TransactionVisible: m.TransactionVisible, BookingDate: m.BookingDate,
		Amount: m.Amount, Currency: m.Currency, CounterpartyName: m.CounterpartyName, AccountName: m.AccountName,
		Purpose: m.Purpose, KindKey: (*gen.TaxKindKey)(m.KindKey), KindId: m.KindID, KindName: m.KindName, Note: m.Note,
		TaxYear: exportNumber(m.TaxYear), Year: int(m.Year), Receipts: []gen.TaxReceipt{},
	}
	if m.Personal != "" {
		out.Personal, out.Repaid, out.Remaining = &m.Personal, &m.Repaid, &m.Remaining
	}
	for _, r := range m.Receipts {
		out.Receipts = append(out.Receipts, toTaxReceipt(r))
	}
	return out
}

func (a *api) ListTaxKinds(ctx context.Context, r gen.ListTaxKindsRequestObject) (gen.ListTaxKindsResponseObject, error) {
	rows, err := a.Taxes.Kinds(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(k sqlcgen.ListTaxKindsRow) uuid.UUID { return k.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListTaxKinds200JSONResponse{Items: []gen.TaxKind{}, NextCursor: next}
	for _, k := range rows {
		out.Items = append(out.Items, toTaxKind(k.ID, k.Name, k.CreatedAt))
	}
	return out, nil
}

func (a *api) CreateTaxKind(ctx context.Context, r gen.CreateTaxKindRequestObject) (gen.CreateTaxKindResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	k, err := a.Taxes.AddKind(ctx, userFrom(ctx).ID, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.CreateTaxKind201JSONResponse(toTaxKind(k.ID, k.Name, k.CreatedAt)), nil
}

func (a *api) UpdateTaxKind(ctx context.Context, r gen.UpdateTaxKindRequestObject) (gen.UpdateTaxKindResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	k, err := a.Taxes.RenameKind(ctx, userFrom(ctx).ID, r.Id, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.UpdateTaxKind200JSONResponse(toTaxKind(k.ID, k.Name, k.CreatedAt)), nil
}

func (a *api) DeleteTaxKind(ctx context.Context, r gen.DeleteTaxKindRequestObject) (gen.DeleteTaxKindResponseObject, error) {
	if err := a.Taxes.RemoveKind(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteTaxKind204Response{}, nil
}

// ListTaxYears pages by the year: the cursor is the last year of the page before.
func (a *api) ListTaxYears(ctx context.Context, r gen.ListTaxYearsRequestObject) (gen.ListTaxYearsResponseObject, error) {
	n, err := page.Limit(r.Params.Limit)
	if err != nil {
		return nil, err
	}
	before := 0
	if c := r.Params.Cursor; c != nil && *c != "" {
		if before, err = strconv.Atoi(*c); err != nil || before <= 0 {
			return nil, page.ErrInvalid
		}
	}
	years, err := a.Taxes.Years(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	out := gen.ListTaxYears200JSONResponse{Items: []gen.TaxYear{}}
	for _, y := range years {
		if before != 0 && int(y.Year) >= before {
			continue
		}
		if len(out.Items) == n {
			next := strconv.Itoa(out.Items[n-1].Year)
			out.NextCursor = &next
			break
		}
		out.Items = append(out.Items, gen.TaxYear{Year: int(y.Year), Marks: int(y.Marks), Receipts: int(y.Receipts)})
	}
	return out, nil
}

func (a *api) ListTaxMarks(ctx context.Context, r gen.ListTaxMarksRequestObject) (gen.ListTaxMarksResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	rows, next, err := a.Taxes.Marks(ctx, userFrom(ctx).ID, r.Params.Year, r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	out := gen.ListTaxMarks200JSONResponse{Items: []gen.TaxMark{}, NextCursor: next}
	if r.Params.Reporting != nil {
		user := userFrom(ctx).ID
		if err := db.InUserTx(ctx, a.Pool, user, func(q *sqlcgen.Queries) error {
			year := int32(r.Params.Year) //nolint:gosec // Marks validated the year.
			count, err := q.CountExcludedTaxMarks(ctx, sqlcgen.CountExcludedTaxMarksParams{UserID: user, Year: &year})
			if err != nil {
				return err
			}
			n := int(count)
			out.ExcludedBookings = &n
			return export.ValueTaxMarks(ctx, q, rows)
		}); err != nil {
			return nil, err
		}
	}
	for _, m := range rows {
		item := toTaxMark(m)
		item.AmountEur, item.PersonalEur, item.RepaidEur, item.RemainingEur = optional(m.AmountEUR), optional(m.PersonalEUR), optional(m.RepaidEUR), optional(m.RemainingEUR)
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (a *api) CreateTaxMark(ctx context.Context, r gen.CreateTaxMarkRequestObject) (gen.CreateTaxMarkResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	b := r.Body
	in := tax.Input{KindKey: (*string)(b.KindKey), KindID: b.KindId, TaxYear: b.TaxYear}
	if b.Note != nil {
		in.Note = *b.Note
	}
	m, err := a.Taxes.Add(ctx, userFrom(ctx).ID, b.TransactionId, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateTaxMark201JSONResponse(toTaxMark(m)), nil
}

func (a *api) GetTaxMark(ctx context.Context, r gen.GetTaxMarkRequestObject) (gen.GetTaxMarkResponseObject, error) {
	m, err := a.Taxes.Mark(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetTaxMark200JSONResponse(toTaxMark(m)), nil
}

func (a *api) UpdateTaxMark(ctx context.Context, r gen.UpdateTaxMarkRequestObject) (gen.UpdateTaxMarkResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	b := r.Body
	m, err := a.Taxes.Change(ctx, userFrom(ctx).ID, r.Id, tax.Input{
		KindKey: (*string)(b.KindKey), KindID: b.KindId, Note: b.Note, TaxYear: b.TaxYear,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateTaxMark200JSONResponse(toTaxMark(m)), nil
}

func (a *api) DeleteTaxMark(ctx context.Context, r gen.DeleteTaxMarkRequestObject) (gen.DeleteTaxMarkResponseObject, error) {
	if err := a.Taxes.Remove(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteTaxMark204Response{}, nil
}

func (a *api) UploadTaxReceipt(ctx context.Context, r gen.UploadTaxReceiptRequestObject) (gen.UploadTaxReceiptResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.upload, id); err != nil {
		return nil, err
	}
	receipt, err := a.Taxes.Upload(ctx, id, r.Id, func() (string, []byte, error) { return readFile(r.Body) })
	if err != nil {
		return nil, err
	}
	return gen.UploadTaxReceipt201JSONResponse(toTaxReceipt(sqlcgen.ListTaxReceiptsRow(receipt))), nil
}

// receiptResponse answers with the file of a receipt.
type receiptResponse struct{ file.Content }

func (x receiptResponse) VisitGetTaxReceiptContentResponse(w http.ResponseWriter) error {
	return writeFile(w, x.Content)
}

func (a *api) GetTaxReceiptContent(ctx context.Context, r gen.GetTaxReceiptContentRequestObject) (gen.GetTaxReceiptContentResponseObject, error) {
	content, err := a.Taxes.Receipt(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return receiptResponse{content}, nil
}

func (a *api) DeleteTaxReceipt(ctx context.Context, r gen.DeleteTaxReceiptRequestObject) (gen.DeleteTaxReceiptResponseObject, error) {
	if err := a.Taxes.RemoveReceipt(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteTaxReceipt204Response{}, nil
}

func (a *api) CountTaxMarks(ctx context.Context, r gen.CountTaxMarksRequestObject) (gen.CountTaxMarksResponseObject, error) {
	p := r.Params
	going, err := a.Taxes.Count(ctx, userFrom(ctx).ID, tax.Scope{AccountID: p.AccountId, ImportID: p.ImportId, TransactionID: p.TransactionId})
	if err != nil {
		return nil, err
	}
	return gen.CountTaxMarks200JSONResponse{Marks: going.Marks, Receipts: going.Receipts}, nil
}

func (a *api) GetFileStorage(ctx context.Context, _ gen.GetFileStorageRequestObject) (gen.GetFileStorageResponseObject, error) {
	state := gen.StoreUnavailable
	switch a.Files.State(ctx) {
	case filestore.Ready:
		state = gen.StoreReady
	case filestore.NotConfigured:
		state = gen.StoreNotConfigured
	case filestore.Unreachable, filestore.Versioned:
	}
	return gen.GetFileStorage200JSONResponse{State: state}, nil
}

// archiveResponse streams the ZIP of a year. The generated type would end a failed answer like a
// complete one, and a cut ZIP would look whole.
type archiveResponse struct {
	// ctx is the one of the request, which the generated interface does not hand on.
	ctx     context.Context //nolint:containedctx // The answer is written after the operation returned.
	archive *tax.Archive
	leave   func()
}

// startingWriter sends the headers with the first byte, so that a failure before it is a problem.
type startingWriter struct {
	w       http.ResponseWriter
	control *http.ResponseController
	name    string
	started bool
}

func (s *startingWriter) Write(p []byte) (int, error) {
	if !s.started {
		s.started = true
		h := s.w.Header()
		h.Set("Content-Type", "application/zip")
		h.Set("Content-Disposition", *attachment(s.name))
		s.w.WriteHeader(http.StatusOK)
	}
	n, err := s.w.Write(p)
	if err != nil {
		return n, err
	}
	// What is written reaches the client, so that a later failure cuts the answer and not its start.
	return n, s.control.Flush()
}

func (x archiveResponse) VisitExportTaxYearResponse(w http.ResponseWriter) error {
	defer x.leave()
	rc := http.NewResponseController(w)
	out := &startingWriter{w: w, control: rc, name: x.archive.Name()}
	err := x.archive.Write(x.ctx, out, func() {
		// A year of receipts takes longer than one answer may.
		_ = rc.SetWriteDeadline(time.Now().Add(uploadWriteTimeout))
	})
	if err == nil || !out.started {
		return err
	}
	loggerFrom(x.ctx).WarnContext(x.ctx, "an export broke off", "error", err)
	// Closing the connection tells the client that the file is not complete.
	panic(http.ErrAbortHandler)
}

func (a *api) ExportTaxYear(ctx context.Context, r gen.ExportTaxYearRequestObject) (gen.ExportTaxYearResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	id := userFrom(ctx).ID
	if r.Year < 1900 || r.Year > 2200 {
		return nil, fault.Invalid
	}
	if err := a.limited(a.limits.export, id); err != nil {
		return nil, err
	}
	leave, err := a.turn(ctx, a.limits.yearExport, id)
	if err != nil {
		return nil, err
	}
	// The wait for the turn used time that the file store may need before the first byte.
	extendDownload(ctx)
	archive, err := a.Taxes.ReportArchive(ctx, id, r.Year, r.Params.Reporting != nil)
	if err != nil {
		leave()
		return nil, err
	}
	return archiveResponse{ctx: ctx, archive: archive, leave: leave}, nil
}
