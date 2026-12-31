// SPDX-License-Identifier: Elastic-2.0

package worker

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func publicationDay(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 17, 0, 0, 0, time.UTC)
}

// RunRates checks on startup and after the daily publication window at 17 UTC.
func RunRates(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) {
	for ctx.Err() == nil {
		now := time.Now()
		if err := RefreshRates(ctx, pool, http.DefaultTransport, now); err != nil && ctx.Err() == nil {
			logger.WarnContext(ctx, "ECB refresh failed")
		}
		next := publicationDay(time.Now())
		if !next.After(time.Now()) {
			next = next.AddDate(0, 0, 1)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(next)):
		}
	}
}

// RefreshRates rechecks the publication window after claiming the import across replicas.
// A failure leaves the prior snapshot intact until the next scheduled attempt.
func RefreshRates(ctx context.Context, pool *pgxpool.Pool, transport http.RoundTripper, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		acquired, err := q.LockRateImport(ctx)
		if err != nil || !acquired {
			return err
		}
		last, err := q.LastRateImport(ctx)
		if err != nil {
			return err
		}
		day := publicationDay(now)
		if now.Before(day) {
			day = day.AddDate(0, 0, -1)
		}
		if !last.Before(day) {
			return nil
		}
		client := &http.Client{Transport: transport, Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		quotes := make(map[quoteDate]string)
		for _, file := range []string{"daily", "hist"} {
			if err := fetchQuotes(ctx, client, file, quotes, now); err != nil {
				return err
			}
		}
		var batch sqlcgen.InsertRatesParams
		for key, value := range quotes {
			batch.Currencies = append(batch.Currencies, key.unit)
			batch.Days = append(batch.Days, key.day)
			batch.Rates = append(batch.Rates, value)
		}
		if err := q.InsertRates(ctx, batch); err != nil {
			return err
		}
		return q.MarkRateImport(ctx)
	})
	if err != nil {
		return fmt.Errorf("refresh rates: %w", err)
	}
	return nil
}

type quoteDate struct{ unit, day string }

var (
	rateCode   = regexp.MustCompile("^[A-Z]{3}$")
	rateNumber = regexp.MustCompile(`^[0-9]{1,16}(\.[0-9]{1,16})?$`)
	errRates   = errors.New("invalid ECB reference rates")
)

func fetchQuotes(ctx context.Context, client *http.Client, file string, quotes map[quoteDate]string, now time.Time) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-"+file+".xml", nil)
	if err != nil {
		return errRates
	}
	resp, err := client.Do(req)
	if err != nil {
		return errRates
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return errRates
	}
	var doc struct {
		XMLName xml.Name `xml:"http://www.gesmes.org/xml/2002-08-01 Envelope"`
		Days    []struct {
			Day   string `xml:"time,attr"`
			Rates []struct {
				Unit string `xml:"currency,attr"`
				Rate string `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube>Cube"`
	}
	reader := &io.LimitedReader{R: resp.Body, N: 32 << 20}
	decoder := xml.NewDecoder(reader)
	if decoder.Decode(&doc) != nil || len(doc.Days) == 0 || file == "daily" && len(doc.Days) != 1 {
		return errRates
	}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		data, ok := token.(xml.CharData)
		if err != nil || !ok || strings.TrimSpace(string(data)) != "" {
			return errRates
		}
	}
	if reader.N == 0 {
		return errRates
	}
	for _, d := range doc.Days {
		date, err := time.Parse(time.DateOnly, d.Day)
		if err != nil || date.After(now) || date.Year() < 1999 || len(d.Rates) == 0 {
			return errRates
		}
		for _, r := range d.Rates {
			if r.Unit == "EUR" || !rateCode.MatchString(r.Unit) || !rateNumber.MatchString(r.Rate) || strings.Trim(r.Rate, "0.") == "" {
				return errRates
			}
			key := quoteDate{r.Unit, d.Day}
			value := strings.TrimLeft(r.Rate, "0")
			if strings.Contains(value, ".") {
				value = strings.TrimRight(strings.TrimRight(value, "0"), ".")
			}
			if previous, ok := quotes[key]; ok && previous != value {
				return errRates
			}
			quotes[key] = value
		}
	}
	return nil
}
