// SPDX-License-Identifier: Elastic-2.0

package file_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

func TestCleanName(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ in, want string }{
		"plain":          {"lease.pdf", "lease.pdf"},
		"path":           {`C:\Users\a/../lease.pdf`, "lease.pdf"},
		"control":        {" le\x00ase\u202e.pdf\n", "lease.pdf"},
		"not UTF-8":      {"a\xffb", "ab"},
		"long":           {strings.Repeat("領", 300), strings.Repeat("領", 200)},
		"nothing left":   {"a/ \x01 ", "document"},
		"the own folder": {"a/..", "document"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := file.CleanName(tc.in, "document"); got != tc.want {
				t.Errorf("CleanName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestPrepare(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	broken := errors.New("broken body")
	for name, tc := range map[string]struct {
		content string
		err     error
		want    error
	}{
		"a PDF":         {content: "%PDF-1.7"},
		"another type":  {content: "<html>", want: fault.FileTypeUnsupported},
		"empty":         {content: "", want: fault.FileTypeUnsupported},
		"too large":     {content: "%PDF-" + strings.Repeat("x", filestore.MaxSize), want: fault.TooLarge},
		"a failed read": {err: broken, want: broken},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := s.service.Prepare(t.Context(), func() (string, []byte, error) {
				return "/tmp/a.pdf", []byte(tc.content), tc.err
			}, "receipt")
			if !errors.Is(err, tc.want) {
				t.Fatalf("Prepare = %v, want %v", err, tc.want)
			}
			if tc.want == nil && (got.Name != "a.pdf" || got.ContentType != filestore.TypePDF || string(got.Data) != tc.content) {
				t.Errorf("Prepare = %+v", got)
			}
		})
	}
	// Without a store nothing is read.
	_, err := s.with(nil).Prepare(t.Context(), func() (string, []byte, error) {
		t.Error("the body was read")
		return "", nil, nil
	}, "receipt")
	if !errors.Is(err, fault.FileStorageUnavailable) {
		t.Errorf("Prepare without a store = %v", err)
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	key, keyID, err := s.save(t, "the content", nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.service.Load(t.Context(), key, keyID, "a.pdf", filestore.TypePDF)
	if err != nil || got.Name != "a.pdf" || got.ContentType != filestore.TypePDF || string(got.Data) != "the content" {
		t.Errorf("Load = %+v, %v", got, err)
	}
	if _, err := s.service.Load(t.Context(), "files/none", keyID, "a.pdf", filestore.TypePDF); !errors.Is(err, fault.NotFound) {
		t.Errorf("a missing file: %v", err)
	}
	if _, err := s.with(nil).Load(t.Context(), key, keyID, "a.pdf", filestore.TypePDF); !errors.Is(err, fault.FileStorageUnavailable) {
		t.Errorf("without a store: %v", err)
	}
}
