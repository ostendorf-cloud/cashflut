// SPDX-License-Identifier: Elastic-2.0

// Package filestore keeps objects in an S3 store, or in a folder for development. It knows nothing
// of what they hold: the caller seals them first.
package filestore

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// MaxSize is the size of the largest file a person can store.
const MaxSize = 10 << 20

// maxObject leaves room for what sealing adds to a file.
const maxObject = MaxSize + 1<<10

// ErrNotFound is a key the store does not hold.
var ErrNotFound = errors.New("filestore: no such file")

// State says whether files can be stored, and why not.
type State string

// The states.
const (
	Ready         State = "ready"
	NotConfigured State = "not_configured"
	Unreachable   State = "unreachable"
	// Versioned is a bucket that keeps old versions, so a delete would not delete.
	Versioned State = "versioning_enabled"
)

// Store keeps objects.
type Store interface {
	// Put stores a new object.
	Put(ctx context.Context, key string, body []byte) error
	// Get reads an object. It returns ErrNotFound for one the store does not hold.
	Get(ctx context.Context, key string) ([]byte, error)
	// Delete removes an object. One that is missing counts as removed.
	Delete(ctx context.Context, key string) error
	// Check looks at the store now. The code is the error code of a store that refused the check,
	// and empty otherwise. It holds no address and no key.
	Check(ctx context.Context) (state State, code string)
}

// The types of the files a person can store.
const (
	TypePDF  = "application/pdf"
	TypeJPEG = "image/jpeg"
	TypePNG  = "image/png"
)

// DetectType tells the type of a file from its content. A name or a type that a client sends
// decides nothing.
func DetectType(b []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return TypePDF, true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return TypePNG, true
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return TypeJPEG, true
	}
	return "", false
}

// stateTTL is how long a checked state counts.
const stateTTL = time.Minute

// Monitor holds the store with its state. The state is checked when it is asked for and the last
// check is older than a minute. No goroutine runs.
type Monitor struct {
	store  Store
	logger *slog.Logger
	now    func() time.Time

	mu      sync.Mutex
	state   State
	code    string
	checked time.Time
}

// NewMonitor watches store, which is nil when none is configured. now is time.Now when nil.
func NewMonitor(store Store, logger *slog.Logger, now func() time.Time) *Monitor {
	if now == nil {
		now = time.Now
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Monitor{store: store, logger: logger, now: now}
}

// Store returns the store, which is nil when none is configured.
func (m *Monitor) Store() Store { return m.store }

// State returns the state of the store. A change of it, or of the error code, is logged.
func (m *Monitor) State(ctx context.Context) State {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if m.state != "" && now.Sub(m.checked) < stateTTL {
		return m.state
	}
	state, code := NotConfigured, ""
	if m.store != nil {
		// A request that goes away must not leave "unreachable" behind for the next minute.
		state, code = m.store.Check(context.WithoutCancel(ctx))
		if (state != m.state || code != m.code) && (m.state != "" || state != Ready) {
			m.logger.WarnContext(ctx, "file store state changed",
				"state", string(state), "before", string(m.state), "code", code)
		}
	}
	m.state, m.code, m.checked = state, code, now
	return state
}
