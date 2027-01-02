// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"net/http"
	"slices"
	"strings"

	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/depot"
)

const headerDocumentSet = "X-Document-Set"

var (
	corsMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	corsHeaders = []string{"Content-Type", auth.CSRFHeader, headerDocumentSet}
	// callbackPaths are the addresses that a provider sends the browser to. The state and the cookies
	// bind them to the person, not the origin.
	callbackPaths = []string{auth.CallbackPath, connection.CallbackPath, depot.CallbackPath}
)

// corsMiddleware lets the web app on its own host call the API with the cookies of the API. Another
// host of the same site also sends these cookies, so every other origin is refused here.
func corsMiddleware(appURL string, a *auth.Service) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, "/v1/") || slices.Contains(callbackPaths, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Add("Vary", "Origin")
			origins := r.Header.Values("Origin")
			if len(origins) == 0 {
				// An image, or a program that is no browser. A write needs the origin: see guard.
				next.ServeHTTP(w, r)
				return
			}
			if len(origins) != 1 || origins[0] != appURL {
				writeForbidden(w, "This origin is not allowed.")
				return
			}
			h.Set("Access-Control-Allow-Origin", appURL)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Expose-Headers", strings.Join([]string{auth.CSRFHeader, headerRequestID, "Retry-After"}, ", "))
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				preflight(w, r)
				return
			}
			if a == nil {
				next.ServeHTTP(w, r)
				return
			}
			proof := &proofWriter{ResponseWriter: w, auth: a, request: r}
			next.ServeHTTP(proof, r)
			proof.show()
		})
	}
}

// preflight answers the question of the browser before a request. It has no cookies, so it says
// nothing about a session.
func preflight(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Add("Vary", "Access-Control-Request-Method")
	h.Add("Vary", "Access-Control-Request-Headers")
	known := slices.Contains(corsMethods, r.Header.Get("Access-Control-Request-Method"))
	for name := range strings.SplitSeq(strings.Join(r.Header.Values("Access-Control-Request-Headers"), ","), ",") {
		name = strings.TrimSpace(name)
		known = known && (name == "" || slices.ContainsFunc(corsHeaders, func(allowed string) bool { return strings.EqualFold(allowed, name) }))
	}
	if !known {
		writeForbidden(w, "This method or header is not allowed.")
		return
	}
	h.Set("Access-Control-Allow-Methods", strings.Join(corsMethods, ", "))
	h.Set("Access-Control-Allow-Headers", strings.Join(corsHeaders, ", "))
	h.Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

// proofWriter shows the web app the CSRF value, whose cookie it cannot read on another host: the
// value that the answer stores, or else the one that the browser sent. An empty value means that
// the web app has to forget its copy.
type proofWriter struct {
	http.ResponseWriter
	auth    *auth.Service
	request *http.Request
	done    bool
}

// Unwrap lets http.ResponseController reach the real writer.
func (w *proofWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *proofWriter) show() {
	if w.done {
		return
	}
	w.done = true
	h := w.Header()
	value, issued := w.auth.IssuedCSRF(h)
	if !issued {
		// A cache could give an old value back, and the guard has set an empty one without a session.
		if len(h.Values(auth.CSRFHeader)) > 0 || !strings.Contains(h.Get("Cache-Control"), "no-store") {
			return
		}
		value = w.auth.PresentedCSRF(w.request)
	}
	h.Set(auth.CSRFHeader, value)
}

func (w *proofWriter) WriteHeader(status int) {
	if status >= http.StatusOK {
		w.show()
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *proofWriter) Write(b []byte) (int, error) {
	w.show()
	return w.ResponseWriter.Write(b)
}
