// SPDX-License-Identifier: Elastic-2.0

package file_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

// flaky is a folder that refuses what the test says.
type flaky struct {
	filestore.Folder
	put, delete bool
}

func (f *flaky) Put(ctx context.Context, key string, body []byte) error {
	if f.put {
		return errors.New("refused")
	}
	return f.Folder.Put(ctx, key, body)
}

func (f *flaky) Delete(ctx context.Context, key string) error {
	if f.delete {
		return errors.New("refused")
	}
	return f.Folder.Delete(ctx, key)
}

type setup struct {
	owner, app *pgxpool.Pool
	dir        string
	store      *flaky
	cipher     *seal.Cipher
	service    *file.Service
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	url := dbtest.NewMigrated(t)
	connect := func(u string) *pgxpool.Pool {
		pool, err := pgxpool.New(t.Context(), u)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}
	s := &setup{owner: connect(url), app: connect(dbtest.AppURL(t, url)), dir: t.TempDir()}
	s.store = &flaky{Folder: filestore.NewFolder(s.dir)}
	var err error
	if s.cipher, err = seal.New(bytes.Repeat([]byte{1}, seal.KeySize)); err != nil {
		t.Fatal(err)
	}
	s.service = s.with(s.store)
	return s
}

func (s *setup) with(store filestore.Store) *file.Service {
	logger := slog.New(slog.DiscardHandler)
	return file.New(s.app, s.cipher, filestore.NewMonitor(store, logger, nil), logger)
}

// save stores content and returns the key of its object, without a row that refers to it.
func (s *setup) save(t *testing.T, content string, insert error) (key, keyID string, err error) {
	t.Helper()
	err = s.service.Save(t.Context(), uuid.New(), []byte(content), func(_ *sqlcgen.Queries, objectKey, id string) error {
		key, keyID = objectKey, id
		return insert
	})
	return key, keyID, err
}

func (s *setup) files(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(s.dir, "files"))
	if errors.Is(err, os.ErrNotExist) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func (s *setup) listed(t *testing.T) int {
	t.Helper()
	var n int
	if err := s.owner.QueryRow(t.Context(), "SELECT count(*) FROM file_deletions").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// later makes every listed object due.
func (s *setup) later(t *testing.T) {
	t.Helper()
	if _, err := s.owner.Exec(t.Context(), "UPDATE file_deletions SET due_at = now() - interval '1 second'"); err != nil {
		t.Fatal(err)
	}
}

func (s *setup) deleteDue(t *testing.T) {
	t.Helper()
	if err := s.service.DeleteDue(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestSaveAndOpen(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	key, keyID, err := s.save(t, "the content", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.listed(t) != 0 {
		t.Error("a kept object is listed")
	}
	stored, err := os.ReadFile(filepath.Join(s.dir, key)) //nolint:gosec // A file of the test.
	if err != nil || bytes.Contains(stored, []byte("the content")) {
		t.Errorf("stored as it is, %v", err)
	}
	got, err := s.service.Open(t.Context(), key, keyID)
	if err != nil || string(got) != "the content" {
		t.Errorf("Open = %q, %v", got, err)
	}
	// A file that was moved to another object does not open.
	if err := os.Rename(filepath.Join(s.dir, key), filepath.Join(s.dir, "files", "other")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.service.Open(t.Context(), "files/other", keyID); !errors.Is(err, file.ErrMissing) {
		t.Errorf("a moved file: %v", err)
	}
	if _, err := s.service.Open(t.Context(), key, keyID); !errors.Is(err, file.ErrMissing) {
		t.Errorf("a missing file: %v", err)
	}
	if _, err := s.with(nil).Open(t.Context(), key, keyID); !errors.Is(err, file.ErrNotConfigured) {
		t.Errorf("without a store: %v", err)
	}
}

func TestAFailedUploadIsCleanedUp(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	refused := errors.New("no row")
	if _, _, err := s.save(t, "x", refused); !errors.Is(err, refused) {
		t.Fatalf("Save = %v", err)
	}
	s.store.put = true
	if _, _, err := s.save(t, "y", nil); !errors.Is(err, fault.FileStorageUnavailable) {
		t.Fatalf("Save = %v", err)
	}
	if s.listed(t) != 2 || s.files(t) != 1 {
		t.Fatalf("%d listed, %d files", s.listed(t), s.files(t))
	}
	// An upload has an hour.
	s.deleteDue(t)
	if s.listed(t) != 2 {
		t.Error("a reservation was taken at once")
	}
	s.later(t)
	s.deleteDue(t)
	if s.listed(t) != 0 || s.files(t) != 0 {
		t.Errorf("%d listed, %d files", s.listed(t), s.files(t))
	}
}

func TestARowIsRefusedWhenTheReservationIsGone(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	err := s.service.Save(t.Context(), uuid.New(), []byte("x"), func(*sqlcgen.Queries, string, string) error {
		s.later(t)
		s.deleteDue(t)
		return nil
	})
	if err == nil {
		t.Error("the row counts though its object is deleted")
	}
}

func TestAFailedDeleteIsTriedAgain(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	if _, _, err := s.save(t, "x", errors.New("no row")); err == nil {
		t.Fatal("saved")
	}
	s.later(t)
	s.store.delete = true
	s.deleteDue(t)
	var waits bool
	if err := s.owner.QueryRow(t.Context(), "SELECT due_at > now() + interval '5 minutes' FROM file_deletions").Scan(&waits); err != nil || !waits {
		t.Fatalf("the deletion does not wait, %v", err)
	}
	s.store.delete = false
	s.later(t)
	s.deleteDue(t)
	if s.listed(t) != 0 || s.files(t) != 0 {
		t.Errorf("%d listed, %d files", s.listed(t), s.files(t))
	}
}

func TestWithoutAStoreNothingIsLost(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	if _, _, err := s.save(t, "x", errors.New("no row")); err == nil {
		t.Fatal("saved")
	}
	s.later(t)
	none := s.with(nil)
	if err := none.DeleteDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.listed(t) != 1 {
		t.Errorf("%d listed", s.listed(t))
	}
	err := none.Save(t.Context(), uuid.New(), []byte("x"), func(*sqlcgen.Queries, string, string) error { return nil })
	if !errors.Is(err, fault.FileStorageUnavailable) || strings.Contains(err.Error(), "files/") {
		t.Errorf("Save without a store = %v", err)
	}
}
