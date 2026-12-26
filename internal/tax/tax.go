// SPDX-License-Identifier: Elastic-2.0

// Package tax keeps what a person marks for their tax return: the marks on booked transactions, the
// own kinds and the receipts. Nobody else of the household sees any of it, so a change is told to the
// person only.
//
// The file name of a receipt and the note of a mark are personal data: no log line, error or object
// key holds them.
package tax

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

const (
	maxKindName = 60
	maxNote     = 500
	maxFileName = 200
	minYear     = 1990
	maxYear     = 2100
	// maxYears is above the years that marks can count for and that bookings can have.
	maxYears = 1000
)

// fixedKinds are the kinds every person has. They say what a payment was for, not whether it counts.
var fixedKinds = []string{"work", "home", "insurance", "health", "donations", "childcare", "other"}

// Mark is a tax mark with its receipts.
type Mark = export.TaxMark

// Input is what a person sets on a mark. Exactly one of KindKey and KindID is set.
type Input struct {
	KindKey *string
	KindID  *uuid.UUID
	Note    string
	// TaxYear is nil to follow the booking date.
	TaxYear *int
}

func (in Input) check() (Input, *int32, error) {
	in.Note = strings.TrimSpace(in.Note)
	switch {
	case (in.KindKey == nil) == (in.KindID == nil),
		in.KindKey != nil && !slices.Contains(fixedKinds, *in.KindKey),
		!utf8.ValidString(in.Note) || utf8.RuneCountInString(in.Note) > maxNote || strings.ContainsRune(in.Note, 0),
		in.TaxYear != nil && (*in.TaxYear < minYear || *in.TaxYear > maxYear):
		return in, nil, fault.Invalid
	}
	if in.TaxYear == nil {
		return in, nil, nil
	}
	year := int32(*in.TaxYear) //nolint:gosec // Between minYear and maxYear.
	return in, &year, nil
}

// Service reads and changes tax marks.
type Service struct {
	pool  *pgxpool.Pool
	files *file.Service
}

// New builds a Service.
func New(pool *pgxpool.Pool, files *file.Service) *Service { return &Service{pool: pool, files: files} }

// write runs a change of the person and tells the clients of that person after.
func (s *Service) write(ctx context.Context, userID uuid.UUID, change func(*sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := change(q); err != nil {
			return err
		}
		return events.Tell(ctx, q, userID)
	})
}

func (s *Service) read(ctx context.Context, userID uuid.UUID, fn func(*sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.pool, userID, fn)
}

func kindName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxKindName || strings.ContainsRune(name, 0) {
		return "", fault.Invalid
	}
	return name, nil
}

// Kinds are the own kinds of the person, by name.
func (s *Service) Kinds(ctx context.Context, userID uuid.UUID) (out []sqlcgen.ListTaxKindsRow, err error) {
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		out, err = q.ListTaxKinds(ctx, sqlcgen.ListTaxKindsParams{UserID: userID, MaxRows: export.MaxTaxKinds})
		if err != nil {
			return fmt.Errorf("list the kinds: %w", err)
		}
		return nil
	})
	return out, err
}

// AddKind adds an own kind.
func (s *Service) AddKind(ctx context.Context, userID uuid.UUID, name string) (out sqlcgen.InsertTaxKindRow, err error) {
	if name, err = kindName(name); err != nil {
		return out, err
	}
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		// The lock keeps two requests from both adding the last kind.
		if _, err := q.LockUser(ctx, userID); err != nil {
			return fmt.Errorf("lock the person: %w", err)
		}
		n, err := q.CountTaxKinds(ctx, userID)
		if err != nil {
			return fmt.Errorf("count the kinds: %w", err)
		}
		if n >= export.MaxTaxKinds {
			return fault.LimitReached
		}
		out, err = q.InsertTaxKind(ctx, sqlcgen.InsertTaxKindParams{ID: uuid.Must(uuid.NewV7()), UserID: userID, Name: name})
		if db.IsUniqueViolation(err) {
			return fault.TaxKindExists
		}
		if err != nil {
			return fmt.Errorf("add the kind: %w", err)
		}
		return nil
	})
	return out, err
}

// RenameKind renames an own kind.
func (s *Service) RenameKind(ctx context.Context, userID, id uuid.UUID, name string) (out sqlcgen.RenameTaxKindRow, err error) {
	if name, err = kindName(name); err != nil {
		return out, err
	}
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		out, err = q.RenameTaxKind(ctx, sqlcgen.RenameTaxKindParams{UserID: userID, ID: id, Name: name})
		switch {
		case db.IsNoRows(err):
			return fault.NotFound
		case db.IsUniqueViolation(err):
			return fault.TaxKindExists
		case err != nil:
			return fmt.Errorf("rename the kind: %w", err)
		}
		return nil
	})
	return out, err
}

// RemoveKind deletes an own kind that no mark has.
func (s *Service) RemoveKind(ctx context.Context, userID, id uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		used, err := q.TaxKindInUse(ctx, sqlcgen.TaxKindInUseParams{UserID: userID, KindID: id})
		if err != nil {
			return fmt.Errorf("look for marks of the kind: %w", err)
		}
		if used {
			return fault.TaxKindInUse
		}
		n, err := q.DeleteTaxKind(ctx, sqlcgen.DeleteTaxKindParams{UserID: userID, ID: id})
		// A mark that was added meanwhile holds the kind.
		if db.IsForeignKeyViolation(err) {
			return fault.TaxKindInUse
		}
		if err != nil {
			return fmt.Errorf("delete the kind: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return nil
	})
}

// Year is a year with marks.
type Year = sqlcgen.ListTaxYearsRow

// Years are the years with own marks, newest first.
func (s *Service) Years(ctx context.Context, userID uuid.UUID) (out []Year, err error) {
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		out, err = q.ListTaxYears(ctx, sqlcgen.ListTaxYearsParams{UserID: userID, MaxRows: maxYears})
		if err != nil {
			return fmt.Errorf("list the years: %w", err)
		}
		return nil
	})
	return out, err
}

// Marks is a page of the marks of a year, the newest booking first, and the cursor of the next one.
func (s *Service) Marks(ctx context.Context, userID uuid.UUID, year int, limit *int, cursor *string) (out []Mark, next *string, err error) {
	n, err := page.Limit(limit)
	if err != nil {
		return nil, nil, err
	}
	if year < 1900 || year > 2200 {
		return nil, nil, fault.Invalid
	}
	y := int32(year)                                                                      //nolint:gosec // Bounded above.
	params := sqlcgen.ListTaxMarksParams{UserID: userID, Year: &y, MaxRows: int32(n) + 1} //nolint:gosec // At most page.MaxLimit.
	if cursor != nil && *cursor != "" {
		date, id, err := page.ParseDated(*cursor)
		if err != nil {
			return nil, nil, err
		}
		params.AfterDate, params.AfterID = &date, &id
	}
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) error {
		rows, err := q.ListTaxMarks(ctx, params)
		if err != nil {
			return fmt.Errorf("list the marks: %w", err)
		}
		if len(rows) > n {
			rows = rows[:n]
			c := page.Dated(rows[n-1].BookingDate, rows[n-1].ID)
			next = &c
		}
		out, err = export.TaxReceipts(ctx, q, userID, rows)
		return err
	})
	return out, next, err
}

func find(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Mark, error) {
	rows, err := q.ListTaxMarks(ctx, sqlcgen.ListTaxMarksParams{UserID: userID, ID: &id, MaxRows: 1})
	if err != nil {
		return Mark{}, fmt.Errorf("find the mark: %w", err)
	}
	if len(rows) == 0 {
		return Mark{}, fault.NotFound
	}
	marks, err := export.TaxReceipts(ctx, q, userID, rows)
	if err != nil {
		return Mark{}, err
	}
	return marks[0], nil
}

// Mark is one mark of the person.
func (s *Service) Mark(ctx context.Context, userID, id uuid.UUID) (out Mark, err error) {
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		out, err = find(ctx, q, userID, id)
		return err
	})
	return out, err
}

// checkKind refuses an own kind that the person does not have.
func checkKind(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	found, err := q.HasTaxKind(ctx, sqlcgen.HasTaxKindParams{UserID: userID, ID: *id})
	if err != nil {
		return fmt.Errorf("find the kind: %w", err)
	}
	if !found {
		return fault.NotFound
	}
	return nil
}

// Add marks a booked transaction that the person sees.
func (s *Service) Add(ctx context.Context, userID, transactionID uuid.UUID, in Input) (out Mark, err error) {
	in, year, err := in.check()
	if err != nil {
		return out, err
	}
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		if err := checkKind(ctx, q, userID, in.KindID); err != nil {
			return err
		}
		id := uuid.Must(uuid.NewV7())
		n, err := q.InsertTaxMark(ctx, sqlcgen.InsertTaxMarkParams{
			ID: id, UserID: userID, TransactionID: transactionID, KindKey: in.KindKey, KindID: in.KindID, Note: in.Note, TaxYear: year,
		})
		switch {
		case db.IsUniqueViolation(err):
			return fault.TaxMarkExists
		case err != nil:
			return fmt.Errorf("add the mark: %w", err)
		case n == 0:
			return fault.NotFound
		}
		out, err = find(ctx, q, userID, id)
		return err
	})
	return out, err
}

// Change sets the kind, the note and the year of a mark.
func (s *Service) Change(ctx context.Context, userID, id uuid.UUID, in Input) (out Mark, err error) {
	in, year, err := in.check()
	if err != nil {
		return out, err
	}
	err = s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		if err := checkKind(ctx, q, userID, in.KindID); err != nil {
			return err
		}
		n, err := q.UpdateTaxMark(ctx, sqlcgen.UpdateTaxMarkParams{
			UserID: userID, ID: id, KindKey: in.KindKey, KindID: in.KindID, Note: in.Note, TaxYear: year,
		})
		if err != nil {
			return fmt.Errorf("change the mark: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		out, err = find(ctx, q, userID, id)
		return err
	})
	return out, err
}

// Remove deletes a mark with its receipts.
func (s *Service) Remove(ctx context.Context, userID, id uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		n, err := q.DeleteTaxMark(ctx, sqlcgen.DeleteTaxMarkParams{UserID: userID, ID: id})
		if err != nil {
			return fmt.Errorf("delete the mark: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return nil
	})
}

// Upload attaches a file to a mark. read gives the name and the content, and is called only when the
// mark can take a receipt, so that a body is not read for nothing.
func (s *Service) Upload(ctx context.Context, userID, markID uuid.UUID, read func() (string, []byte, error)) (out sqlcgen.InsertTaxReceiptRow, err error) {
	room := func(q *sqlcgen.Queries) error {
		n, err := q.CountTaxReceipts(ctx, sqlcgen.CountTaxReceiptsParams{UserID: userID, TaxMarkID: markID})
		if err != nil {
			return fmt.Errorf("count the receipts: %w", err)
		}
		if n >= export.MaxTaxReceipts {
			return fault.LimitReached
		}
		return nil
	}
	if err := s.read(ctx, userID, func(q *sqlcgen.Queries) error {
		if _, err := find(ctx, q, userID, markID); err != nil {
			return err
		}
		return room(q)
	}); err != nil {
		return out, err
	}
	if s.files.State(ctx) != filestore.Ready {
		return out, fault.FileStorageUnavailable
	}
	name, content, err := read()
	if err != nil {
		return out, err
	}
	if len(content) > filestore.MaxSize {
		return out, fault.TooLarge
	}
	contentType, ok := filestore.DetectType(content)
	if !ok {
		return out, fault.FileTypeUnsupported
	}
	name = cleanName(name)
	err = s.files.Save(ctx, userID, content, func(q *sqlcgen.Queries, objectKey, keyID string) error {
		// The lock of the mark keeps two uploads from both taking the last place.
		if _, err := q.LockTaxMark(ctx, sqlcgen.LockTaxMarkParams{UserID: userID, ID: markID}); err != nil {
			if db.IsNoRows(err) {
				return fault.NotFound
			}
			return fmt.Errorf("lock the mark: %w", err)
		}
		if err := room(q); err != nil {
			return err
		}
		out, err = q.InsertTaxReceipt(ctx, sqlcgen.InsertTaxReceiptParams{
			ID: uuid.Must(uuid.NewV7()), UserID: userID, TaxMarkID: markID, ObjectKey: objectKey, KeyID: keyID, Name: name,
			ContentType: contentType, SizeBytes: int32(len(content)), //nolint:gosec // At most filestore.MaxSize.
		})
		if err != nil {
			return fmt.Errorf("store the receipt: %w", err)
		}
		return events.Tell(ctx, q, userID)
	})
	return out, err
}

// cleanName keeps a file name without path and control characters, cut to what the database takes.
func cleanName(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name))
	if runes := []rune(name); len(runes) > maxFileName {
		name = strings.TrimSpace(string(runes[:maxFileName]))
	}
	if name == "" || name == "." || name == ".." {
		return "receipt"
	}
	return name
}

// Content is a receipt with its file.
type Content struct {
	Name, ContentType string
	Data              []byte
}

// Receipt reads the file of a receipt.
func (s *Service) Receipt(ctx context.Context, userID, id uuid.UUID) (out Content, err error) {
	var row sqlcgen.GetTaxReceiptRow
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetTaxReceipt(ctx, sqlcgen.GetTaxReceiptParams{UserID: userID, ID: id})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the receipt: %w", err)
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	data, err := s.files.Open(ctx, row.ObjectKey, row.KeyID)
	switch {
	case errors.Is(err, file.ErrNotConfigured):
		return out, fault.FileStorageUnavailable
	case errors.Is(err, file.ErrMissing):
		return out, fault.NotFound
	case err != nil:
		return out, err
	}
	return Content{Name: row.Name, ContentType: row.ContentType, Data: data}, nil
}

// RemoveReceipt deletes a receipt. The mark stays.
func (s *Service) RemoveReceipt(ctx context.Context, userID, id uuid.UUID) error {
	return s.write(ctx, userID, func(q *sqlcgen.Queries) error {
		n, err := q.DeleteTaxReceipt(ctx, sqlcgen.DeleteTaxReceiptParams{UserID: userID, ID: id})
		if err != nil {
			return fmt.Errorf("delete the receipt: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return nil
	})
}

// Going is what a deletion takes with it.
type Going struct{ Marks, Receipts int }

// Scope names what is about to be deleted: at most one is set, and none means the own account.
type Scope struct{ AccountID, ImportID, TransactionID *uuid.UUID }

// account is the account of the scope, or nil for the own account of the person.
func (scope Scope) account(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) (*uuid.UUID, error) {
	switch {
	case scope.AccountID != nil:
		return scope.AccountID, nil
	case scope.ImportID != nil:
		id, err := q.FindImportAccount(ctx, *scope.ImportID)
		if db.IsNoRows(err) {
			return nil, fault.NotFound
		}
		if err != nil {
			return nil, fmt.Errorf("find the import: %w", err)
		}
		return &id, nil
	case scope.TransactionID != nil:
		rows, err := q.ListTransactions(ctx, sqlcgen.ListTransactionsParams{UserID: userID, ID: scope.TransactionID, MaxRows: 1})
		if err != nil {
			return nil, fmt.Errorf("find the transaction: %w", err)
		}
		if len(rows) == 0 {
			return nil, fault.NotFound
		}
		return &rows[0].AccountID, nil
	}
	return nil, nil
}

// Count says how many marks and receipts of everybody go with a deletion. It does not say whose.
func (s *Service) Count(ctx context.Context, userID uuid.UUID, scope Scope) (out Going, err error) {
	set := 0
	for _, id := range []*uuid.UUID{scope.AccountID, scope.ImportID, scope.TransactionID} {
		if id != nil {
			set++
		}
	}
	if set > 1 {
		return out, fault.Invalid
	}
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) error {
		accountID, err := scope.account(ctx, q, userID)
		if err != nil {
			return err
		}
		// Who may not delete it learns nothing about it.
		if accountID != nil {
			if err := account.CheckManaged(ctx, q, userID, *accountID); err != nil {
				return err
			}
		}
		row, err := q.CountTaxMarksGoing(ctx, sqlcgen.CountTaxMarksGoingParams{
			AccountID: scope.AccountID, ImportID: scope.ImportID, TransactionID: scope.TransactionID,
		})
		if err != nil {
			return fmt.Errorf("count the marks: %w", err)
		}
		out = Going{Marks: int(row.Marks), Receipts: int(row.Receipts)}
		return nil
	})
	return out, err
}
