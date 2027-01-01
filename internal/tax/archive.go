// SPDX-License-Identifier: Elastic-2.0

package tax

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

// maxEntryName is the most bytes of a receipt name in an entry. Common file systems take 255 bytes
// for a name, which leaves room for the number and the extension.
const maxEntryName = 200

// Archive is the ZIP of the marks of a year: a CSV file and the receipts.
type Archive struct {
	reportEUR bool
	service   *Service
	year      int
	// marks are in the order of the booking date.
	marks []Mark
	// first is the content of the first receipt, read before the first byte.
	first    []byte
	firstErr error
}

// Name is the name of the file.
func (a *Archive) Name() string { return "taxes-" + strconv.Itoa(a.year) + ".zip" }

// Archive reads the marks of a year. A store that does not answer for the first receipt fails here,
// before the answer begins.
func (s *Service) Archive(ctx context.Context, userID uuid.UUID, year int) (*Archive, error) {
	return s.ReportArchive(ctx, userID, year, false)
}

// ReportArchive includes dated EUR columns on request.
func (s *Service) ReportArchive(ctx context.Context, userID uuid.UUID, year int, reportEUR bool) (*Archive, error) {
	out := &Archive{service: s, year: year, reportEUR: reportEUR}
	y := int32(year) //nolint:gosec // The contract bounds it.
	// The database transaction ends before the first file is read.
	err := s.read(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		out.marks, err = export.TaxMarks(ctx, q, userID, &y)
		if err == nil && reportEUR {
			return export.ValueTaxMarks(ctx, q, out.marks)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	slices.Reverse(out.marks)
	for _, m := range out.marks {
		if len(m.Receipts) > 0 {
			out.first, out.firstErr = s.files.Open(ctx, m.Receipts[0].ObjectKey, m.Receipts[0].KeyID)
			if out.firstErr != nil && !missing(out.firstErr) {
				return nil, out.firstErr
			}
			break
		}
	}
	return out, nil
}

// missing reports whether a receipt is lost for the export, which goes on without it.
func missing(err error) bool {
	return errors.Is(err, file.ErrMissing) || errors.Is(err, file.ErrNotConfigured)
}

var extensions = map[string]string{filestore.TypePDF: ".pdf", filestore.TypeJPEG: ".jpg", filestore.TypePNG: ".png"}

// entryName is the name of a receipt in the archive: a number, the name without what Windows refuses,
// and the extension of the type found in the content.
func entryName(number int, name, contentType string) string {
	name = file.CleanName(name, fallbackName)
	lower := strings.ToLower(name)
	for _, ext := range []string{".pdf", ".jpeg", ".jpg", ".png"} {
		if strings.HasSuffix(lower, ext) {
			name = name[:len(name)-len(ext)]
			break
		}
	}
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	if len(name) > maxEntryName {
		cut := maxEntryName
		for !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut]
	}
	if name = strings.TrimRight(name, ". "); name == "" {
		name = fallbackName
	}
	return "receipts/" + strconv.Itoa(number) + "-" + name + extensions[contentType]
}

// Write writes the archive, one receipt at a time, so that memory holds one file. entry is called
// before each entry. The CSV file comes last, because only then is it known which receipts are
// missing. After an error the archive is not complete, and nothing closes it.
func (a *Archive) Write(ctx context.Context, w io.Writer, entry func()) error {
	archive := zip.NewWriter(w)
	number := 0
	included, lost := make([][]string, len(a.marks)), make([][]string, len(a.marks))
	for i, m := range a.marks {
		for _, r := range m.Receipts {
			number++
			name := entryName(number, r.Name, r.ContentType)
			var content []byte
			var err error
			if number == 1 {
				content, err, a.first = a.first, a.firstErr, nil
			} else {
				content, err = a.service.files.Open(ctx, r.ObjectKey, r.KeyID)
			}
			if missing(err) {
				lost[i] = append(lost[i], name)
				continue
			}
			if err != nil {
				return err
			}
			entry()
			// A PDF and a picture are compressed already.
			if err := writeEntry(archive, &zip.FileHeader{Name: name, Method: zip.Store, Modified: r.CreatedAt}, content); err != nil {
				return err
			}
			included[i] = append(included[i], name)
		}
	}
	csv, err := a.csv(included, lost)
	if err != nil {
		return err
	}
	entry()
	name := "taxes-" + strconv.Itoa(a.year) + ".csv"
	if err := writeEntry(archive, &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()}, csv); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("finish the archive: %w", err)
	}
	return nil
}

func writeEntry(archive *zip.Writer, header *zip.FileHeader, content []byte) error {
	w, err := archive.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("add an entry: %w", err)
	}
	if _, err := w.Write(content); err != nil {
		return fmt.Errorf("write an entry: %w", err)
	}
	// What is written reaches the client, so that a later failure cuts the answer.
	if err := archive.Flush(); err != nil {
		return fmt.Errorf("write an entry: %w", err)
	}
	return nil
}

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (a *Archive) csv(included, lost [][]string) ([]byte, error) {
	header := []string{
		"booking_date", "amount", "currency", "counterparty", "account", "purpose", "kind_key",
		"kind_name", "note", "receipts", "receipts_missing", "personal", "repaid", "remaining",
	}
	if a.reportEUR {
		header = append(header, "amount_eur", "personal_eur", "repaid_eur", "remaining_eur", "missing_rate")
	}
	buf, w, err := export.NewCSV(header...)
	if err != nil {
		return nil, fmt.Errorf("write the file: %w", err)
	}
	for i, m := range a.marks {
		row := []string{
			m.BookingDate, m.Amount, m.Currency, export.Cell(m.CounterpartyName), export.Cell(text(m.AccountName)),
			export.Cell(text(m.Purpose)), text(m.KindKey), export.Cell(text(m.KindName)), export.Cell(m.Note),
			strings.Join(included[i], "; "), strings.Join(lost[i], "; "), m.Personal, m.Repaid, m.Remaining,
		}
		if a.reportEUR {
			row = append(row, m.AmountEUR, m.PersonalEUR, m.RepaidEUR, m.RemainingEUR, strconv.FormatBool(m.AmountEUR == ""))
		}
		if err := w.Write(row); err != nil {
			return nil, fmt.Errorf("write the file: %w", err)
		}
	}
	return export.Bytes(buf, w)
}
