// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/depot"
)

// mountByHand registers the routes the generator leaves out: redirects, cookies and a stream.
func (s *server) mountByHand(mux *guardedMux) {
	if s.Auth != nil {
		accounts := s.Auth.Handler()
		for _, route := range []string{"GET " + auth.CallbackPath, accountRoutes, pictureRoute} {
			mux.HandleFunc(route, accounts.ServeHTTP)
		}
	}
	mux.HandleFunc("GET "+connection.CallbackPath, s.finishBankConsent)
	mux.HandleFunc("GET "+depot.CallbackPath, s.finishDepotConsent)
	mux.HandleFunc("GET /v1/events", s.streamEvents)
}

func locale(value string) string {
	if value == "de-DE" {
		return value
	}
	return "en-US"
}

// finishBankConsent is where the bank sends the browser back. It needs the session of the person
// who started the consent and the open state.
func (s *server) finishBankConsent(w http.ResponseWriter, r *http.Request) {
	s.finishConsent(w, r, "result", s.Connections.Finish)
}

// finishDepotConsent is where the depot provider sends the browser back.
func (s *server) finishDepotConsent(w http.ResponseWriter, r *http.Request) {
	s.finishConsent(w, r, "depot", s.Depots.Finish)
}

// finishConsent needs the session of the person who started the consent and the open state. The
// browser goes on to the page Bank access with the result alone, under the given name.
func (s *server) finishConsent(w http.ResponseWriter, r *http.Request, name string, finish func(ctx context.Context, userID uuid.UUID, state, code string) (string, error)) {
	if ok, retry := s.limits.consent.Allow(s.clientKey(r)); !ok {
		writeRateLimited(w, retry)
		return
	}
	query := r.URL.Query()
	state := query.Get("state")
	prefix, _, _ := strings.Cut(state, ".")
	language := locale(prefix)
	user, err := s.Auth.Authenticate(r.Context(), r)
	if errors.Is(err, auth.ErrUnauthenticated) {
		http.Redirect(w, r, s.AppURL+"/"+language+"/sign-in", http.StatusFound) //nolint:gosec // The configured web app; language is one of two.
		return
	}
	if err != nil {
		writeInternal(w, r, "checking the session failed", err)
		return
	}
	code := query.Get("code")
	if query.Get("error") != "" {
		code = ""
	}
	result, err := finish(r.Context(), user.ID, state, code)
	if err != nil {
		loggerFrom(r.Context()).WarnContext(r.Context(), "a consent failed", "error", err)
	}
	http.Redirect(w, r, s.AppURL+"/"+language+"/bank-access?"+url.Values{name: {result}}.Encode(), http.StatusFound) //nolint:gosec // The configured web app.
}

// writeDeadline is how long one write to the event stream may take.
const writeDeadline = 10 * time.Second

// streamEvents says when something of the person changed. The stream ends when the client goes,
// when the shutdown begins or when the person may no longer read.
func (s *server) streamEvents(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	// Every write has a deadline: a client that stops reading must not hold the stream for ever.
	write := func(text string) error {
		_ = rc.SetWriteDeadline(time.Now().Add(writeDeadline))
		if _, err := io.WriteString(w, text); err != nil {
			return err
		}
		return rc.Flush()
	}
	ctx := r.Context()
	changes := s.Events.Subscribe(ctx, userFrom(ctx).ID)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	// The server has a read timeout, which would end the stream.
	_ = rc.SetReadDeadline(time.Time{})
	if err := write(": connected\n\n"); err != nil {
		return
	}
	ticker := time.NewTicker(s.KeepAlive)
	defer ticker.Stop()
	for {
		var err error
		select {
		case <-ctx.Done():
			return
		case <-s.Lifecycle.Done():
			return
		case <-ticker.C:
			// The session may have ended or the address left the list since the stream began.
			if _, aerr := s.Auth.Authenticate(ctx, r); aerr != nil {
				return
			}
			err = write(": keep-alive\n\n")
		case _, open := <-changes:
			if !open {
				return
			}
			err = write("event: accounts\ndata: {}\n\n")
		}
		if err != nil {
			return
		}
	}
}
