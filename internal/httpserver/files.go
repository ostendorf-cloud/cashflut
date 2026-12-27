// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"

	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

// readFile reads the one part of the body into memory. The file is never written to disk as it
// is.
func readFile(body *multipart.Reader) (name string, content []byte, err error) {
	if body == nil {
		return "", nil, fault.Invalid
	}
	seen := false
	for {
		part, err := body.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", nil, badUpload(err)
		}
		if seen || part.FormName() != "file" {
			return "", nil, fault.Invalid
		}
		seen = true
		name = part.FileName()
		if content, err = io.ReadAll(io.LimitReader(part, filestore.MaxSize+1)); err != nil {
			return "", nil, badUpload(err)
		}
		if len(content) > filestore.MaxSize {
			return "", nil, fault.TooLarge
		}
	}
	if !seen {
		return "", nil, fault.Invalid
	}
	return name, content, nil
}

// writeFile answers with the file under its name. The generated types have one per content type and
// no name.
func writeFile(w http.ResponseWriter, x file.Content) error {
	h := w.Header()
	h.Set("Content-Type", x.ContentType)
	h.Set("Content-Disposition", *attachment(x.Name))
	h.Set("Content-Length", strconv.Itoa(len(x.Data)))
	w.WriteHeader(http.StatusOK)
	_, err := w.Write(x.Data) //nolint:gosec // An attachment of a checked type, with nosniff.
	return err
}
