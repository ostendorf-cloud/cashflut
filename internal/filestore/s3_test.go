// SPDX-License-Identifier: Elastic-2.0

package filestore_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

const secretKey = "s3-secret-that-must-not-show" //nolint:gosec // Made up.

// fakeS3 answers the calls the adapter makes, for one bucket. Its fields say how it misbehaves.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte

	versioned, noVersioningCall bool
}

func (f *fakeS3) fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, code)
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	switch {
	case bucket != "files" || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 "):
		f.fail(w, http.StatusForbidden, "AccessDenied")
	case r.URL.Query().Has("versioning"):
		if f.noVersioningCall {
			f.fail(w, http.StatusNotImplemented, "NotImplemented")
			return
		}
		status := ""
		if f.versioned {
			status = "<Status>Enabled</Status>"
		}
		_, _ = fmt.Fprintf(w, "<VersioningConfiguration>%s</VersioningConfiguration>", status)
	case r.Method == http.MethodPut:
		body, err := io.ReadAll(r.Body)
		sum := sha256.Sum256(body)
		if err != nil || r.Header.Get("X-Amz-Checksum-Sha256") != base64.StdEncoding.EncodeToString(sum[:]) {
			f.fail(w, http.StatusBadRequest, "BadDigest")
			return
		}
		f.objects[key] = body
	case r.Method == http.MethodDelete:
		if _, ok := f.objects[key]; !ok {
			f.fail(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		body, ok := f.objects[key]
		if !ok {
			f.fail(w, http.StatusNotFound, "NoSuchKey")
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		w.Header().Set("Etag", `"0"`)
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	}
}

func s3(t *testing.T, endpoint string) *filestore.S3 {
	t.Helper()
	store, err := filestore.NewS3(filestore.S3Options{
		Endpoint: endpoint, Region: "us-east-1", Bucket: "files", AccessKey: "access", SecretKey: secretKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func serve(t *testing.T, fake *fakeS3) *filestore.S3 {
	t.Helper()
	fake.objects = map[string][]byte{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return s3(t, server.URL)
}

func TestS3(t *testing.T) {
	t.Parallel()
	fake := &fakeS3{}
	store := serve(t, fake)
	body := []byte("sealed content")
	if err := store.Put(t.Context(), "files/one", body); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(t.Context(), "files/one")
	if err != nil || !bytes.Equal(got, body) {
		t.Errorf("Get = %q, %v", got, err)
	}
	for range 2 {
		if err := store.Delete(t.Context(), "files/one"); err != nil {
			t.Errorf("Delete = %v", err)
		}
	}
	if len(fake.objects) != 0 {
		t.Errorf("%d objects left", len(fake.objects))
	}
	if _, err := store.Get(t.Context(), "files/one"); !errors.Is(err, filestore.ErrNotFound) {
		t.Errorf("a missing object: %v", err)
	}
}

func TestS3Check(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		fake *fakeS3
		want filestore.State
	}{
		"without versioning":       {&fakeS3{}, filestore.Ready},
		"with versioning":          {&fakeS3{versioned: true}, filestore.Versioned},
		"a store without the call": {&fakeS3{noVersioningCall: true}, filestore.Ready},
	} {
		if got := serve(t, tt.fake).Check(t.Context()); got != tt.want {
			t.Errorf("%s: Check = %s, want %s", name, got, tt.want)
		}
	}
}

func TestS3WithoutAnAnswer(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	gone := s3(t, server.URL)
	if got := gone.Check(t.Context()); got != filestore.Unreachable {
		t.Errorf("Check = %s", got)
	}
	_, getErr := gone.Get(t.Context(), "files/one")
	for _, err := range []error{gone.Put(t.Context(), "files/one", []byte("x")), getErr, gone.Delete(t.Context(), "files/one")} {
		if err == nil || strings.Contains(err.Error(), secretKey) || strings.Contains(err.Error(), "http://") {
			t.Errorf("without a store: %v", err)
		}
	}
}
