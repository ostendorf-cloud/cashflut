// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/depot"
)

const (
	accountRoutes = auth.Mount + "/v1/"
	pictureRoute  = "PUT " + auth.Mount + "/v1/accounts/current/profile/picture"
)

// publicRoutes need no session before they run. Every route that is not listed here needs one.
var publicRoutes = []string{
	"GET /healthz",
	"GET /readyz",
	// accounts-go and internal/auth check the session, the origin and the CSRF value themselves.
	"GET " + auth.CallbackPath,
	accountRoutes,
	pictureRoute,
	// The browser comes from the bank or the depot provider. The handler checks the session and redirects without one.
	"GET " + connection.CallbackPath,
	"GET " + depot.CallbackPath,
}

// guardedMux registers every route behind the check of who calls.
type guardedMux struct {
	mux    *http.ServeMux
	server *server
}

func (g *guardedMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	if pattern == "PUT /v1/account-arrangements" {
		h = checkArrangementBody(h)
	}
	g.mux.HandleFunc(pattern, g.server.guard(pattern, h))
}

func (g *guardedMux) ServeHTTP(w http.ResponseWriter, r *http.Request) { g.mux.ServeHTTP(w, r) }

type (
	userKey struct{}
	syncKey struct{}
)

func requestData(r *http.Request, proxy, appURL string) bank.RequestData {
	field := func(name string) string {
		values := r.Header.Values(name)
		if len(values) != 1 || len(values[0]) > 2048 {
			return ""
		}
		for _, c := range values[0] {
			if c < 32 || c > 126 {
				return ""
			}
		}
		return strings.TrimSpace(values[0])
	}
	d := bank.RequestData{UserAgent: field("User-Agent"), Accept: field("Accept"), Charset: field("Accept-Charset"), Encoding: field("Accept-Encoding"), Language: field("Accept-Language")}
	if addr := auth.ClientAddress(r, proxy); addr.IsValid() {
		d.IP = addr.String()
	}
	if len(r.Header.Values("Referer")) == 0 {
		// The web app sends no Referer to another host. The guard has checked its origin.
		d.Referer = appURL + "/"
	} else if ref := field("Referer"); ref != "" {
		if u, err := url.Parse(ref); err == nil && u.Scheme+"://"+u.Host == appURL && u.User == nil && u.RawQuery == "" && u.Fragment == "" {
			d.Referer = ref
		}
	}
	return d
}

type extendKey struct{}

// extendDownload gives the answer of a download route its full time again, counted from now. A
// handler calls it after it waited.
func extendDownload(ctx context.Context) {
	if extend, ok := ctx.Value(extendKey{}).(func()); ok {
		extend()
	}
}

func userFrom(ctx context.Context) auth.User {
	u, _ := ctx.Value(userKey{}).(auth.User)
	return u
}

func writing(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func (s *server) clientKey(r *http.Request) string { return auth.ClientKey(r, s.TrustedProxyHeader) }

// guard lets a request reach its route when the caller may call it. Whether a person may see an
// object is decided by the queries and by row-level security, which answer 404.
func (s *server) guard(pattern string, next http.HandlerFunc) http.HandlerFunc {
	if slices.Contains(publicRoutes, pattern) {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && origin != s.AppURL || len(r.Header.Values("Origin")) > 1 {
			writeForbidden(w, "This origin is not allowed.")
			return
		}
		user, err := s.Auth.Authenticate(r.Context(), r)
		if errors.Is(err, auth.ErrUnauthenticated) {
			if s.split() {
				w.Header().Set(auth.CSRFHeader, "")
			}
			writeUnauthenticated(w)
			return
		}
		if err != nil {
			writeInternal(w, r, "checking the session failed", err)
			return
		}
		// A browser names the origin of every writing request, so one without it is not the app.
		if writing(r.Method) && origin == "" {
			writeForbidden(w, "The Origin header is missing.")
			return
		}
		if writing(r.Method) && !s.Auth.CheckCSRF(r, user) {
			writeForbidden(w, "The "+auth.CSRFHeader+" header does not match the session.")
			return
		}
		if slices.Contains(uploadRoutes, pattern) {
			// A file takes longer than the timeouts of the server allow. Only a signed-in person
			// gets the longer ones.
			rc := http.NewResponseController(w)
			_ = rc.SetReadDeadline(time.Now().Add(uploadReadTimeout))
			_ = rc.SetWriteDeadline(time.Now().Add(uploadWriteTimeout))
		}
		ctx := context.WithValue(r.Context(), userKey{}, user)
		if pattern == "POST /v1/bank-connections/{id}/sync" {
			ctx = context.WithValue(ctx, syncKey{}, requestData(r, s.TrustedProxyHeader, s.AppURL))
		}
		if slices.Contains(downloadRoutes, pattern) {
			rc := http.NewResponseController(w)
			extend := func() { _ = rc.SetWriteDeadline(time.Now().Add(uploadWriteTimeout)) }
			extend()
			ctx = context.WithValue(ctx, extendKey{}, extend)
		}
		next(w, r.WithContext(ctx))
	}
}

func writeRateLimited(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(retry/time.Second)+1))
	WriteProblem(w, http.StatusTooManyRequests, gen.RateLimited, "Too many requests", "")
}

// A person has few requests that compute at once, so that the database connections and the memory
// stay free for the others. The page of the contracts sends three, so some wait.
// The forecast takes the same turns.
const (
	computingAtOnce  = 2
	computingWaiting = 10
)

// One statistics, net worth, budget or project request of a person runs at once, and ten wait:
// statistics, budgets and projects compute from the counted transactions, net worth from the balances. Each holds a database
// connection: with the two contract or forecast requests a person holds at most three. The queries of a running
// question take no turn here, so they can hold a fourth for a moment, and the smallest default pool
// has four.
const (
	statisticsAtOnce  = 1
	statisticsWaiting = 10
)

// limits are the rate limits of the process.
type limits struct {
	consent, application, upload, export *auth.Limiter
	// question holds the questions to the own data: each asks the model several times.
	question *auth.Limiter
	// contract holds the requests that compute from all transactions of a person, the forecast too. The page of the
	// contracts sends three, and sends them again after a change.
	contract *auth.Limiter
	// depot holds the requests that read the depot provider while the person waits.
	depot *auth.Limiter
	// computing bounds how many of these requests of a person run at once: each holds a database
	// connection while it loads the transactions, and the memory for them until it is done.
	computing *auth.Gate
	// statistics bounds the statistics, net worth, budget and project requests of a person that run at
	// once.
	statistics *auth.Gate
	// yearExport lets one export of a year of a person run at once: it holds a file in memory.
	yearExport *auth.Gate
}

func newLimits(now func() time.Time) limits {
	return limits{
		consent:     auth.NewLimiter(20, time.Minute, now),
		application: auth.NewLimiter(10, time.Minute, now),
		upload:      auth.NewLimiter(30, time.Minute, now),
		export:      auth.NewLimiter(10, time.Minute, now),
		question:    auth.NewLimiter(10, time.Minute, now),
		contract:    auth.NewLimiter(120, time.Minute, now),
		depot:       auth.NewLimiter(20, time.Minute, now),
		computing:   auth.NewGate(computingAtOnce, computingWaiting),
		statistics:  auth.NewGate(statisticsAtOnce, statisticsWaiting),
		yearExport:  auth.NewGate(1, 1),
	}
}

func securityHeadersMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Strict-Transport-Security", "max-age=31536000")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			h.Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		})
	}
}

// hostMiddleware answers only the configured hosts, which stops DNS rebinding. The probes are
// called by address. No list means no check.
func hostMiddleware(allowed []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			probe := r.URL.Path == "/healthz" || r.URL.Path == "/readyz"
			if len(allowed) > 0 && !probe && !hostAllowed(allowed, r.Host) {
				WriteProblem(w, http.StatusMisdirectedRequest, gen.InvalidRequest, "This host is not served", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hostAllowed compares a Host header with the list. An entry without a port allows every port.
func hostAllowed(allowed []string, host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	return slices.ContainsFunc(allowed, func(a string) bool {
		return strings.EqualFold(a, host) || strings.EqualFold(a, name)
	})
}

// oldCookieMiddleware removes the cookies of the sign-in before accounts-go.
func oldCookieMiddleware(a *auth.Service) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a != nil {
				a.ExpireOldCookies(w, r)
			}
			next.ServeHTTP(w, r)
		})
	}
}
