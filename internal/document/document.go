// SPDX-License-Identifier: Elastic-2.0

// Package document keeps the documents of the contracts. A document follows its contract: every
// person who sees the contract sees, adds and deletes its documents.
//
// The file name of a document is personal data: no log line, error or object key holds it.
package document

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

const (
	// maxDocuments is the most documents of one contract.
	maxDocuments = 20
	// fallbackName names a document whose file name holds nothing to keep.
	fallbackName = "document"
)

// Document is a file kept at a contract.
type Document = sqlcgen.ListContractDocumentsRow

// Service reads and changes the documents.
type Service struct {
	pool  *pgxpool.Pool
	files *file.Service
}

// New builds a Service.
func New(pool *pgxpool.Pool, files *file.Service) *Service { return &Service{pool: pool, files: files} }

func (s *Service) read(ctx context.Context, userID uuid.UUID, fn func(*sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.pool, userID, fn)
}

// check is fault.NotFound for a contract that the person does not see.
func check(ctx context.Context, q *sqlcgen.Queries, userID, contractID uuid.UUID) error {
	found, err := q.HasContract(ctx, sqlcgen.HasContractParams{UserID: userID, ID: contractID})
	if err != nil {
		return fmt.Errorf("find the contract: %w", err)
	}
	if !found {
		return fault.NotFound
	}
	return nil
}

// List is a page of the documents of a contract, oldest first, and the cursor of the next one.
func (s *Service) List(ctx context.Context, userID, contractID uuid.UUID, limit *int, cursor *string) (out []Document, next *string, err error) {
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q, userID, contractID); err != nil {
			return err
		}
		out, err = q.ListContractDocuments(ctx, sqlcgen.ListContractDocumentsParams{
			UserID: userID, ContractID: contractID, MaxRows: maxDocuments,
		})
		if err != nil {
			return fmt.Errorf("list the documents: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return page.Cut(limit, cursor, out, func(d Document) uuid.UUID { return d.ID })
}

// Upload adds a file to a contract. read gives the name and the content, and is called only when the
// contract can take a document, so that a body is not read for nothing.
func (s *Service) Upload(ctx context.Context, userID, contractID uuid.UUID, read func() (string, []byte, error)) (out Document, err error) {
	room := func(q *sqlcgen.Queries) error {
		n, err := q.CountContractDocuments(ctx, sqlcgen.CountContractDocumentsParams{UserID: userID, ContractID: contractID})
		if err != nil {
			return fmt.Errorf("count the documents: %w", err)
		}
		if n >= maxDocuments {
			return fault.LimitReached
		}
		return nil
	}
	if err := s.read(ctx, userID, func(q *sqlcgen.Queries) error {
		if err := check(ctx, q, userID, contractID); err != nil {
			return err
		}
		return room(q)
	}); err != nil {
		return out, err
	}
	upload, err := s.files.Prepare(ctx, read, fallbackName)
	if err != nil {
		return out, err
	}
	err = s.files.Save(ctx, userID, upload.Data, func(q *sqlcgen.Queries, objectKey, keyID string) error {
		// The lock keeps two uploads from both taking the last place, and the contract in its space.
		spaceID, err := q.LockContract(ctx, sqlcgen.LockContractParams{UserID: userID, ID: contractID})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("lock the contract: %w", err)
		}
		if err := room(q); err != nil {
			return err
		}
		row, err := q.InsertContractDocument(ctx, sqlcgen.InsertContractDocumentParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, ContractID: contractID, ObjectKey: objectKey, KeyID: keyID,
			Name: upload.Name, ContentType: upload.ContentType, SizeBytes: int32(len(upload.Data)), //nolint:gosec // At most filestore.MaxSize.
		})
		if err != nil {
			return fmt.Errorf("store the document: %w", err)
		}
		out = Document(row)
		return events.Announce(ctx, q, userID)
	})
	return out, err
}

// Content reads the file of a document.
func (s *Service) Content(ctx context.Context, userID, id uuid.UUID) (out file.Content, err error) {
	var row sqlcgen.GetContractDocumentRow
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetContractDocument(ctx, sqlcgen.GetContractDocumentParams{UserID: userID, ID: id})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the document: %w", err)
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	return s.files.Load(ctx, row.ObjectKey, row.KeyID, row.Name, row.ContentType)
}

// Remove deletes a document. The contract stays.
func (s *Service) Remove(ctx context.Context, userID, id uuid.UUID) error {
	return s.read(ctx, userID, func(q *sqlcgen.Queries) error {
		n, err := q.DeleteContractDocument(ctx, sqlcgen.DeleteContractDocumentParams{UserID: userID, ID: id})
		if err != nil {
			return fmt.Errorf("delete the document: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Announce(ctx, q, userID)
	})
}

// Scope names what is about to be deleted: at most one is set, and none means the own account at
// Cashflut.
type Scope struct{ ContractID, AccountID *uuid.UUID }

// Count says how many documents go with a deletion.
func (s *Service) Count(ctx context.Context, userID uuid.UUID, scope Scope) (out sqlcgen.CountContractDocumentsGoingRow, err error) {
	if scope.ContractID != nil && scope.AccountID != nil {
		return out, fault.Invalid
	}
	err = s.read(ctx, userID, func(q *sqlcgen.Queries) error {
		if scope.ContractID != nil {
			if err := check(ctx, q, userID, *scope.ContractID); err != nil {
				return err
			}
		}
		if scope.AccountID != nil {
			if err := account.CheckManaged(ctx, q, userID, *scope.AccountID); err != nil {
				return err
			}
		}
		n, err := q.CountContractDocumentsGoing(ctx, sqlcgen.CountContractDocumentsGoingParams{
			UserID: userID, ContractID: scope.ContractID, AccountID: scope.AccountID,
		})
		if err != nil {
			return fmt.Errorf("count the documents: %w", err)
		}
		out = n
		return nil
	})
	return out, err
}
