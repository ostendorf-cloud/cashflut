// SPDX-License-Identifier: Elastic-2.0

package worker_test

import (
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/worker"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

type rateFeed struct {
	calls       atomic.Int32
	history     string
	interrupted bool
}

func (f *rateFeed) RoundTrip(req *http.Request) (*http.Response, error) {
	f.calls.Add(1)
	if req.Method != http.MethodGet || len(req.Header) != 0 || req.Body != nil {
		return nil, http.ErrNotSupported
	}
	quote := "1.25"
	switch req.URL.String() {
	case "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-hist.xml":
		if f.interrupted {
			return nil, io.ErrUnexpectedEOF
		}
		quote = f.history
	case "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml":
	default:
		return nil, http.ErrNotSupported
	}
	body := `<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01"><Cube><Cube time="2025-01-03"><Cube currency="USD" rate="` + quote + `"/></Cube></Cube></gesmes:Envelope>`
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestRateRefresh(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	url := dbtest.AppURL(t, dbtest.NewMigrated(t))
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	now := time.Date(2025, 1, 4, 18, 0, 0, 0, time.UTC)
	feed := &rateFeed{}
	refresh := func() error { return worker.RefreshRates(ctx, pool, feed, now) }
	check := func(want string) {
		t.Helper()
		amounts, err := sqlcgen.New(pool).ValueAmounts(ctx, sqlcgen.ValueAmountsParams{Amounts: []string{"-45", "100"}, Currencies: []string{"USD", "EUR"}, Days: []string{"2025-01-04", "2025-01-04"}})
		if err != nil || len(amounts) != 2 || amounts[0] != want || amounts[1] != "100.00" {
			t.Fatal("unexpected valuation", err)
		}
	}
	for _, invalid := range []string{"0", "1.26", "NaN", "-1", "1e4"} {
		feed.history = invalid
		if refresh() == nil {
			t.Fatal("invalid feed accepted")
		}
		check("")
	}
	feed.history = "1.250"
	feed.calls.Store(0)
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- refresh() }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	check("-36.00")
	if feed.calls.Load() != 2 {
		t.Fatal("unexpected repeated download")
	}

	// The latest quote stays on Friday even after a successful weekend refresh.
	if _, err := pool.Exec(ctx, "UPDATE exchange_rates SET updated_at = $1", now); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	feed.interrupted = true
	if refresh() == nil {
		t.Fatal("interrupted history accepted")
	}
	check("-36.00")
	feed.interrupted = false
	if err := refresh(); err != nil {
		t.Fatal(err)
	}
	restarted, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restarted.Close)
	if err := worker.RefreshRates(ctx, restarted, feed, now); err != nil {
		t.Fatal(err)
	}
	check("-36.00")
	if feed.calls.Load() != 6 {
		t.Fatal("expected one interrupted and one successful retry after the first refresh")
	}
}
