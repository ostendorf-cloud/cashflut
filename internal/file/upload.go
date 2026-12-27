// SPDX-License-Identifier: Elastic-2.0

package file

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

// maxName is the most characters of a file name that the database takes.
const maxName = 200

// Content is a file with its name and type.
type Content struct {
	Name, ContentType string
	Data              []byte
}

// Prepare reads a file that is about to be saved and checks it: the store has to be ready before
// anything is read, the size has a limit, and the type is told from the content. fallback is the name
// of a file whose own name holds nothing to keep.
func (s *Service) Prepare(ctx context.Context, read func() (string, []byte, error), fallback string) (Content, error) {
	if s.State(ctx) != filestore.Ready {
		return Content{}, fault.FileStorageUnavailable
	}
	name, data, err := read()
	if err != nil {
		return Content{}, err
	}
	if len(data) > filestore.MaxSize {
		return Content{}, fault.TooLarge
	}
	contentType, ok := filestore.DetectType(data)
	if !ok {
		return Content{}, fault.FileTypeUnsupported
	}
	return Content{Name: CleanName(name, fallback), ContentType: contentType, Data: data}, nil
}

// Load opens a stored file for a download. A file that is lost is fault.NotFound, and an
// installation without a store is fault.FileStorageUnavailable.
func (s *Service) Load(ctx context.Context, objectKey, keyID, name, contentType string) (Content, error) {
	data, err := s.Open(ctx, objectKey, keyID)
	switch {
	case errors.Is(err, ErrNotConfigured):
		return Content{}, fault.FileStorageUnavailable
	case errors.Is(err, ErrMissing):
		return Content{}, fault.NotFound
	case err != nil:
		return Content{}, err
	}
	return Content{Name: name, ContentType: contentType, Data: data}, nil
}

// CleanName keeps a file name without path and control characters, cut to what the database takes.
func CleanName(name, fallback string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name))
	if runes := []rune(name); len(runes) > maxName {
		name = strings.TrimSpace(string(runes[:maxName]))
	}
	if name == "" || name == "." || name == ".." {
		return fallback
	}
	return name
}
