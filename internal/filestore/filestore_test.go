// SPDX-License-Identifier: Elastic-2.0

package filestore_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

func TestDetectType(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ content, want string }{
		"pdf":       {"%PDF-1.7\n", filestore.TypePDF},
		"png":       {"\x89PNG\r\n\x1a\nrest", filestore.TypePNG},
		"jpeg":      {"\xff\xd8\xff\xe0", filestore.TypeJPEG},
		"xml":       {`<?xml version="1.0"?><a/>`, ""},
		"html":      {"<html>", ""},
		"text":      {"invoice.pdf", ""},
		"empty":     {"", ""},
		"a program": {"MZ\x90\x00", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok := filestore.DetectType([]byte(tt.content))
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("DetectType = %q, %v, want %q", got, ok, tt.want)
			}
		})
	}
}

func TestFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := filestore.NewFolder(dir)
	body := []byte("sealed content")
	if err := store.Put(t.Context(), "files/one", body); err != nil {
		t.Fatal(err)
	}
	read, err := store.Get(t.Context(), "files/one")
	if err != nil || !bytes.Equal(read, body) {
		t.Errorf("Get = %q, %v", read, err)
	}
	if err := store.Put(t.Context(), "files/one", []byte("other")); err == nil {
		t.Error("an existing name was taken again")
	}
	if left, err := os.ReadDir(filepath.Join(dir, "files")); err != nil || len(left) != 1 {
		t.Errorf("in the folder: %v, %v", left, err)
	}
	if err := store.Put(t.Context(), "../outside", body); err == nil {
		t.Error("a key left the folder")
	}
	// What a broken upload left goes with its key.
	if err := os.WriteFile(filepath.Join(dir, "files", "two.part"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"files/one", "files/one", "files/two"} {
		if err := store.Delete(t.Context(), key); err != nil {
			t.Errorf("Delete(%s) = %v", key, err)
		}
	}
	if left, err := os.ReadDir(filepath.Join(dir, "files")); err != nil || len(left) != 0 {
		t.Errorf("after the deletion: %v, %v", left, err)
	}
	if _, err := store.Get(t.Context(), "files/one"); !errors.Is(err, filestore.ErrNotFound) {
		t.Errorf("a missing file: %v", err)
	}
	there, _ := store.Check(t.Context())
	gone, _ := filestore.NewFolder(filepath.Join(dir, "none")).Check(t.Context())
	if there != filestore.Ready || gone != filestore.Unreachable {
		t.Errorf("wrong state of the folder: %s, %s", there, gone)
	}
}

// checked is a store whose state is set by the test.
type checked struct {
	filestore.Folder
	state filestore.State
	code  string
	calls int
}

func (c *checked) Check(context.Context) (filestore.State, string) {
	c.calls++
	return c.state, c.code
}

func TestMonitor(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	store := &checked{state: filestore.Ready}
	m := filestore.NewMonitor(store, slog.New(slog.NewJSONHandler(&log, nil)), func() time.Time { return now })
	want := func(state filestore.State, calls, warnings int) {
		t.Helper()
		if got := m.State(t.Context()); got != state || store.calls != calls || strings.Count(log.String(), `"level":"WARN"`) != warnings {
			t.Errorf("state %s after %d checks, want %s after %d:\n%s", got, store.calls, state, calls, log.String())
		}
	}
	want(filestore.Ready, 1, 0)
	store.state = filestore.Versioned
	now = now.Add(59 * time.Second)
	want(filestore.Ready, 1, 0)
	now = now.Add(time.Second)
	want(filestore.Versioned, 2, 1)
	if !strings.Contains(log.String(), "versioning_enabled") {
		t.Errorf("the log does not say why: %s", log.String())
	}
	now = now.Add(time.Minute)
	want(filestore.Versioned, 3, 1)
	store.state = filestore.Ready
	now = now.Add(time.Minute)
	want(filestore.Ready, 4, 2)

	// A store that answers again with a refusal is a new reason, although the state stays.
	store.state = filestore.Unreachable
	now = now.Add(time.Minute)
	want(filestore.Unreachable, 5, 3)
	store.code = "AccessDenied"
	now = now.Add(time.Minute)
	want(filestore.Unreachable, 6, 4)
	if !strings.Contains(log.String(), `"code":"AccessDenied"`) {
		t.Errorf("the log does not name the code: %s", log.String())
	}
	now = now.Add(time.Minute)
	want(filestore.Unreachable, 7, 4)

	if got := filestore.NewMonitor(nil, nil, nil).State(t.Context()); got != filestore.NotConfigured {
		t.Errorf("without a store: %s", got)
	}
}
