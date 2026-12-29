// SPDX-License-Identifier: Elastic-2.0

package filestore_test

import (
	"bytes"
	"context"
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

	versioned, noVersioningCall, refusesVersioning bool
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
		if f.refusesVersioning {
			f.fail(w, http.StatusForbidden, "AccessDenied")
			return
		}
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
		code string
	}{
		"without versioning":       {&fakeS3{}, filestore.Ready, ""},
		"with versioning":          {&fakeS3{versioned: true}, filestore.Versioned, ""},
		"a store without the call": {&fakeS3{noVersioningCall: true}, filestore.Ready, ""},
		"a key that may not ask":   {&fakeS3{refusesVersioning: true}, filestore.Unreachable, "AccessDenied"},
	} {
		if got, code := serve(t, tt.fake).Check(t.Context()); got != tt.want || code != tt.code {
			t.Errorf("%s: Check = %s %q, want %s %q", name, got, code, tt.want, tt.code)
		}
	}
}

func TestS3WithoutAnAnswer(t *testing.T) {
	t.Parallel()
	drop := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }))
	t.Cleanup(drop.Close)
	if got, code := s3(t, drop.URL).Check(t.Context()); got != filestore.Unreachable || code != "" {
		t.Errorf("Check = %s %q", got, code)
	}
}

// The errors go into the log, so they hold no address, no key and no text of the store.
func TestS3ErrorsHoldNoAddress(t *testing.T) {
	t.Parallel()
	answer := func(code string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusForbidden)
			_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>http://store.invalid/files/files/one</Message></Error>", code)
		}
	}
	start := func(handler http.HandlerFunc, serve func(http.Handler) *httptest.Server) string {
		server := serve(handler)
		t.Cleanup(server.Close)
		return server.URL
	}
	drop := func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }
	for name, tt := range map[string]struct{ endpoint, want string }{
		"a dropped connection": {start(drop, httptest.NewServer), "the connection failed"},
		// A label of more than 63 characters is refused without a question to a DNS server.
		"an unknown name":        {"http://" + strings.Repeat("a", 64) + ".invalid", "the name of the store was not resolved"},
		"an unknown certificate": {start(drop, httptest.NewTLSServer), "the certificate of the store is not trusted"},
		"a refusal":              {start(answer("AccessDenied"), httptest.NewServer), "the store answered AccessDenied with status 403"},
		"a code that is a text":  {start(answer("no files/one"), httptest.NewServer), "the store answered with status 403"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := s3(t, tt.endpoint)
			_, getErr := store.Get(t.Context(), "files/one")
			for prefix, err := range map[string]error{
				"upload to":   store.Put(t.Context(), "files/one", []byte("x")),
				"read from":   getErr,
				"delete from": store.Delete(t.Context(), "files/one"),
			} {
				if want := prefix + " the file store: " + tt.want; err == nil || err.Error() != want {
					t.Errorf("error = %v, want %s", err, want)
				}
			}
		})
	}
}

func TestS3KeepsTheErrorOfTheContext(t *testing.T) {
	t.Parallel()
	store := serve(t, &fakeS3{})
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	for want, ctx := range map[error]context.Context{context.Canceled: canceled, context.DeadlineExceeded: expired} {
		_, getErr := store.Get(ctx, "files/one")
		for _, err := range []error{store.Put(ctx, "files/one", []byte("x")), getErr, store.Delete(ctx, "files/one")} {
			if !errors.Is(err, want) {
				t.Errorf("error = %v, want %v", err, want)
			}
		}
	}
}

func TestNewS3HidesTheEndpoint(t *testing.T) {
	t.Parallel()
	for _, endpoint := range []string{"no-address", "https://bad_host!.example.com", "https://s3.example.com:port"} {
		_, err := filestore.NewS3(filestore.S3Options{Endpoint: endpoint, Region: "us-east-1", Bucket: "files"})
		if err == nil || err.Error() != "the endpoint of the file store is no address" {
			t.Errorf("%s: %v", endpoint, err)
		}
	}
}
