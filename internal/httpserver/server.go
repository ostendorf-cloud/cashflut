// SPDX-License-Identifier: Elastic-2.0

// Package httpserver builds the HTTP side of the server: the router, the middleware, who may call
// which route, the operations of the contract, the probes and the life cycle of the listeners.
package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/budget"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/depot"
	"github.com/ostendorf-cloud/cashflut/internal/document"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/forecast"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/household"
	"github.com/ostendorf-cloud/cashflut/internal/importer"
	"github.com/ostendorf-cloud/cashflut/internal/interest"
	"github.com/ostendorf-cloud/cashflut/internal/logo"
	"github.com/ostendorf-cloud/cashflut/internal/model"
	"github.com/ostendorf-cloud/cashflut/internal/project"
	"github.com/ostendorf-cloud/cashflut/internal/push"
	"github.com/ostendorf-cloud/cashflut/internal/question"
	"github.com/ostendorf-cloud/cashflut/internal/statement"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
	"github.com/ostendorf-cloud/cashflut/internal/suggestion"
	"github.com/ostendorf-cloud/cashflut/internal/tax"
)

const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	readTimeout       = 30 * time.Second
	// writeTimeout leaves room for a request that waits for a bank.
	writeTimeout = 60 * time.Second
	// maxBodyBytes is the largest request body the server reads.
	maxBodyBytes = 1 << 16
	// maxUploadBytes is the largest body of an upload: the file and the fields beside it.
	maxUploadBytes     = importer.MaxBytes + maxBodyBytes
	uploadReadTimeout  = 2 * time.Minute
	uploadWriteTimeout = 3 * time.Minute
)

// uploadRoutes take a file.
var uploadRoutes = []string{"POST /v1/accounts/{id}/import-preview", "POST /v1/accounts/{id}/imports", "POST /v1/tax-marks/{id}/receipts", "POST /v1/contracts/{id}/documents", "PUT /v1/accounts/{id}/picture", "PUT /v1/household-people/{id}/picture", pictureRoute}

// downloadRoutes answer with a file that a slow client needs longer for, or that waits for the file
// store before its first byte.
var downloadRoutes = []string{"GET /v1/tax-receipts/{id}/content", "GET /v1/contract-documents/{id}/content", "GET /v1/account-pictures/{id}/content", "GET /v1/exports/tax-years/{year}"}

// Options are the inputs of the router.
type Options struct {
	// Logger writes the request log. The default is slog.Default().
	Logger *slog.Logger
	// MeterProvider measures the requests. The default measures nothing.
	MeterProvider metric.MeterProvider
	// Lifecycle tells /readyz about the shutdown. The default never ends.
	Lifecycle *Lifecycle
	// NewID makes a request ID. The default is 16 random bytes in hex.
	NewID func() string

	Pool        *pgxpool.Pool
	Auth        *auth.Service
	Households  *household.Service
	Accounts    *account.Service
	Interests   *interest.Service
	Connections *connection.Service
	Depots      *depot.Service
	Statements  *statement.Service
	Exports     *export.Service
	Push        *push.Service
	Categories  *category.Service
	Statistics  *statistics.Service
	Contracts   *contract.Service
	Budgets     *budget.Service
	Goals       *goal.Service
	Projects    *project.Service
	Forecasts   *forecast.Service
	Models      *model.Service
	Suggestions *suggestion.Service
	Questions   *question.Service
	Taxes       *tax.Service
	Documents   *document.Service
	Logos       *logo.Service
	// Files says whether files can be stored.
	Files *file.Service
	// Events feeds the event stream.
	Events *events.Bus
	// KeepAlive is how often the event stream sends a comment line and checks the session again, 20
	// seconds when zero.
	KeepAlive time.Duration
	// Now is the clock, time.Now when nil.
	Now func() time.Time

	// AppURL is the address of the web app, which is also the allowed origin.
	AppURL string
	// PublicURL is the address of the API. Empty or equal to AppURL means one origin for both.
	PublicURL string
	// AllowedHosts are the values of the Host header that are answered, besides the probes.
	AllowedHosts       []string
	TrustedProxyHeader string
}

type server struct {
	Options
	limits limits
}

// split reports whether the web app calls the API on another origin.
func (s *server) split() bool { return s.PublicURL != "" && s.PublicURL != s.AppURL }

// New builds the handler of the API with its middleware: telemetry, request ID, request log,
// recovery from a panic, security headers, the check of the host, CORS for a web app on another
// host and a limit on the body.
// Every route needs a session unless access.go says otherwise.
func New(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.MeterProvider == nil {
		opts.MeterProvider = noop.NewMeterProvider()
	}
	if opts.Lifecycle == nil {
		opts.Lifecycle = NewLifecycle()
	}
	if opts.NewID == nil {
		opts.NewID = newRequestID
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.KeepAlive == 0 {
		opts.KeepAlive = 20 * time.Second
	}
	s := &server{Options: opts, limits: newLimits(opts.Now)}

	mux := http.NewServeMux()
	guarded := &guardedMux{mux: mux, server: s}
	var ping func(context.Context) error
	if opts.Pool != nil {
		ping = opts.Pool.Ping
	}
	guarded.HandleFunc("GET /healthz", healthz)
	guarded.HandleFunc("GET /readyz", readyz(opts.Lifecycle, ping))
	s.mountByHand(guarded)

	strict := gen.NewStrictHandlerWithOptions(&api{s}, nil, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  requestError,
		ResponseErrorHandlerFunc: responseError,
	})
	gen.HandlerWithOptions(strict, gen.StdHTTPServerOptions{BaseRouter: guarded, ErrorHandlerFunc: requestError})

	// Directly around the mux, so the matched route reaches the metrics.
	routed := otelhttp.RouteMiddleware(mux)
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern == "" {
			notMatched(mux, w, r)
			return
		}
		routed.ServeHTTP(w, r)
	})
	route := func(r *http.Request) string {
		if _, pattern := mux.Handler(r); pattern != "" {
			return pattern
		}
		return "unmatched"
	}

	cors := func(next http.Handler) http.Handler { return next }
	if s.split() {
		cors = corsMiddleware(opts.AppURL, opts.Auth)
	}
	return chain(router,
		telemetryMiddleware(opts.MeterProvider),
		requestIDMiddleware(opts.Logger, opts.NewID),
		logMiddleware(route),
		recoverMiddleware(),
		securityHeadersMiddleware(),
		hostMiddleware(opts.AllowedHosts),
		cors,
		oldCookieMiddleware(opts.Auth),
		bodyLimitMiddleware(route),
	)
}

// telemetryMiddleware measures every request and reads the trace of an incoming traceparent.
func telemetryMiddleware(provider metric.MeterProvider) Middleware {
	return func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "api",
			otelhttp.WithRouteTracking(),
			otelhttp.WithMeterProvider(provider),
			otelhttp.WithPropagators(propagation.TraceContext{}),
		)
	}
}

// NewServer wraps a handler in an http.Server with the timeouts every server of the process uses.
func NewServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}
