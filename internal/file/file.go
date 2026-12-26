// SPDX-License-Identifier: Elastic-2.0

// Package file ties the file store to the database. A file is sealed with the key of the
// installation before it leaves the server, and every object is either referred to by a row or
// listed to be deleted. The package knows nothing of what a file is for.
//
// A table that refers to objects has a column object_key and the trigger cashflut_forget_file, which
// lists the object when its row goes.
package file

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
)

const (
	// interval is how often the job deletes what is due.
	interval = time.Minute
	// batch is how many objects one run deletes.
	batch = 50
	// retry is how long a claimed deletion waits before it is tried again.
	retry = 10 * time.Minute
)

// The reasons why Open gives no content, besides a store that does not answer.
var (
	// ErrNotConfigured is an installation without a file store.
	ErrNotConfigured = errors.New("no file store is configured")
	// ErrMissing is a file that the store does not have or that does not open.
	ErrMissing = errors.New("the file is missing or cannot be opened")
)

// Service stores and reads files.
type Service struct {
	pool    *pgxpool.Pool
	cipher  *seal.Cipher
	monitor *filestore.Monitor
	logger  *slog.Logger
}

// New builds a Service. logger is slog.Default() when nil.
func New(pool *pgxpool.Pool, cipher *seal.Cipher, monitor *filestore.Monitor, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{pool: pool, cipher: cipher, monitor: monitor, logger: logger}
}

// State says whether files can be stored.
func (s *Service) State(ctx context.Context) filestore.State { return s.monitor.State(ctx) }

// sealContext binds sealed content to its object, so that a moved object does not open.
func sealContext(key string) string { return "file:" + key }

// Save stores the content and then runs insert, which writes the row that refers to the object, in a
// transaction of the person. A failure at any point leaves a reservation, after which the object is
// deleted.
func (s *Service) Save(ctx context.Context, userID uuid.UUID, content []byte, insert func(q *sqlcgen.Queries, objectKey, keyID string) error) error {
	if s.State(ctx) != filestore.Ready {
		return fault.FileStorageUnavailable
	}
	id := uuid.Must(uuid.NewV7())
	key := "files/" + id.String()
	// A transaction of its own, so that the reservation stays when anything after it fails.
	if err := db.InTx(ctx, s.pool, func(q *sqlcgen.Queries) error {
		return q.ReserveFile(ctx, sqlcgen.ReserveFileParams{ID: id, ObjectKey: key})
	}); err != nil {
		return fmt.Errorf("reserve the object: %w", err)
	}
	sealed, keyID, err := s.cipher.SealBytes(content, sealContext(key))
	if err != nil {
		return fmt.Errorf("seal a file: %w", err)
	}
	if err := s.monitor.Store().Put(ctx, key, sealed); err != nil {
		s.logger.WarnContext(ctx, "storing a file failed", "error", err)
		return fault.FileStorageUnavailable
	}
	return db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if err := insert(q, key, keyID); err != nil {
			return err
		}
		kept, err := q.KeepFile(ctx, key)
		if err != nil {
			return fmt.Errorf("keep the object: %w", err)
		}
		if !kept {
			return errors.New("the reservation of the object is gone")
		}
		return nil
	})
}

// Open reads and unseals a file. A store that does not answer is fault.FileStorageUnavailable.
func (s *Service) Open(ctx context.Context, objectKey, keyID string) ([]byte, error) {
	store := s.monitor.Store()
	if store == nil {
		return nil, ErrNotConfigured
	}
	sealed, err := store.Get(ctx, objectKey)
	if errors.Is(err, filestore.ErrNotFound) {
		s.logger.WarnContext(ctx, "a stored file is missing")
		return nil, ErrMissing
	}
	if err != nil {
		s.logger.WarnContext(ctx, "reading a file failed", "error", err)
		return nil, fault.FileStorageUnavailable
	}
	content, err := s.cipher.OpenBytes(sealed, keyID, sealContext(objectKey))
	if err != nil {
		s.logger.WarnContext(ctx, "a stored file does not open", "error", err)
		return nil, ErrMissing
	}
	return content, nil
}

// Run deletes what is due, now and then every minute, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.DeleteDue(ctx); err != nil && ctx.Err() == nil {
			s.logger.WarnContext(ctx, "deleting files failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// DeleteDue deletes one batch of the objects that nothing refers to. An object leaves the list only
// after the store confirmed. Without a store that is ready the rows wait. Several processes may run
// it at once.
func (s *Service) DeleteDue(ctx context.Context) error {
	if s.State(ctx) != filestore.Ready {
		return nil
	}
	var due []sqlcgen.ClaimFileDeletionsRow
	err := db.InTx(ctx, s.pool, func(q *sqlcgen.Queries) (err error) {
		due, err = q.ClaimFileDeletions(ctx, sqlcgen.ClaimFileDeletionsParams{RetrySeconds: int32(retry / time.Second), MaxRows: batch})
		return err
	})
	if err != nil {
		return fmt.Errorf("claim the deletions: %w", err)
	}
	for _, d := range due {
		if err := s.monitor.Store().Delete(ctx, d.ObjectKey); err != nil {
			s.logger.WarnContext(ctx, "deleting a file failed", "error", err)
			continue
		}
		if err := db.InTx(ctx, s.pool, func(q *sqlcgen.Queries) error { return q.FinishFileDeletion(ctx, d.ID) }); err != nil {
			return fmt.Errorf("finish a deletion: %w", err)
		}
	}
	return nil
}
