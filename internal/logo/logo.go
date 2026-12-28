// SPDX-License-Identifier: Elastic-2.0

// Package logo keeps the logos of the banks and the pictures that people upload for their accounts.
// The server fetches a logo from the bank provider when somebody looks at it, stores it and serves
// it itself, so that no browser calls a third party.
//
// The name of a bank says where a person has an account: no log line or error holds one.
package logo

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/singleflight"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/file"
	"github.com/ostendorf-cloud/cashflut/internal/filestore"
)

const (
	// maxAge is how long a fetched logo and a list of banks count.
	maxAge = 30 * 24 * time.Hour
	// retry is how long a failed fetch waits before the next one.
	retry = time.Hour
	// fetchesAtOnce is the most requests for logos at one time.
	fetchesAtOnce = 4
	// maxWait is how long a fetch waits for its turn.
	maxWait = 20 * time.Second
	// maxBankName is the longest name an account can keep.
	maxBankName = 200
)

// Options are the inputs of a Service.
type Options struct {
	Pool     *pgxpool.Pool
	Provider bank.Provider
	// Files stores the uploaded pictures.
	Files  *file.Service
	Logger *slog.Logger
	Now    func() time.Time
}

// Service keeps logos and pictures.
type Service struct {
	o        Options
	turns    chan struct{}
	fetching singleflight.Group
}

// New builds a Service.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Service{o: o, turns: make(chan struct{}, fetchesAtOnce)}
}

// Key names a bank.
type Key struct{ Country, Name string }

// Remember stores a list of banks and returns the ids of the logos, for the banks that have one.
func (s *Service) Remember(ctx context.Context, banks []bank.Bank) (map[Key]uuid.UUID, error) {
	params := sqlcgen.RememberBanksParams{ListedAt: s.o.Now()}
	for _, b := range banks {
		// The provider names the banks, and one odd name must not fail the whole list.
		if len(b.Country) != 2 || strings.Trim(b.Country, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" ||
			b.Name == "" || utf8.RuneCountInString(b.Name) > maxBankName || strings.ContainsRune(b.Name, 0) {
			continue
		}
		params.Ids = append(params.Ids, uuid.Must(uuid.NewV7()))
		params.Countries = append(params.Countries, b.Country)
		params.Names = append(params.Names, b.Name)
		params.SourceUrls = append(params.SourceUrls, b.LogoURL)
	}
	out := map[Key]uuid.UUID{}
	if len(params.Ids) == 0 {
		return out, nil
	}
	err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		rows, err := q.RememberBanks(ctx, params)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.HasLogo {
				out[Key{Country: row.BankCountry, Name: row.BankName}] = row.ID
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("store the banks: %w", err)
	}
	return out, nil
}

// Listed reports whether a list of the last 30 days named the bank.
func (s *Service) Listed(ctx context.Context, bank Key) (listed bool, err error) {
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		at, err := q.GetBankListedAt(ctx, sqlcgen.GetBankListedAtParams{BankCountry: bank.Country, BankName: bank.Name})
		if db.IsNoRows(err) {
			return nil
		}
		listed = err == nil && s.o.Now().Sub(at) <= maxAge
		return err
	})
	if err != nil {
		return false, fmt.Errorf("find the bank: %w", err)
	}
	return listed, nil
}

func (s *Service) stored(ctx context.Context, id uuid.UUID) (row sqlcgen.GetBankLogoRow, err error) {
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetBankLogo(ctx, id)
		return err
	})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("find the logo: %w", err)
	}
	return row, nil
}

// due reports whether the logo has to be fetched now.
func (s *Service) due(row sqlcgen.GetBankLogoRow) bool {
	if row.SourceUrl == nil {
		return false
	}
	// Never tried at this address.
	if row.CheckedAt == nil {
		return true
	}
	now := s.o.Now()
	if row.FetchedAt == nil || row.CheckedAt.After(*row.FetchedAt) {
		return now.Sub(*row.CheckedAt) >= retry
	}
	return now.Sub(*row.FetchedAt) > maxAge
}

// Content returns the logo of a bank, which it fetches first when there is none or an old one.
func (s *Service) Content(ctx context.Context, id uuid.UUID) (file.Content, error) {
	row, err := s.stored(ctx, id)
	if err != nil {
		return file.Content{}, err
	}
	if s.due(row) {
		// Requests for one logo share a fetch. It goes on when the person leaves the page, so that the
		// next view finds the logo.
		background := context.WithoutCancel(ctx)
		done := s.fetching.DoChan(id.String(), func() (any, error) { return nil, s.fetch(background, id) })
		select {
		case <-ctx.Done():
			return file.Content{}, ctx.Err()
		case result := <-done:
			if result.Err != nil {
				return file.Content{}, result.Err
			}
		}
		if row, err = s.stored(ctx, id); err != nil {
			return file.Content{}, err
		}
	}
	if row.Content == nil {
		return file.Content{}, fault.NotFound
	}
	return file.Content{Name: "logo.png", ContentType: filestore.TypePNG, Data: row.Content}, nil
}

// fetch reads one logo from the provider and stores it, or the time of the failed attempt. No
// transaction is open while the provider answers.
func (s *Service) fetch(ctx context.Context, id uuid.UUID) error {
	timer := time.NewTimer(maxWait)
	defer timer.Stop()
	select {
	case s.turns <- struct{}{}:
		defer func() { <-s.turns }()
	case <-timer.C:
		return nil
	}
	// Another request may have fetched it since.
	row, err := s.stored(ctx, id)
	if err != nil || !s.due(row) {
		return err
	}
	content, fetchErr := s.o.Provider.Logo(ctx, *row.SourceUrl)
	at := s.o.Now()
	if fetchErr != nil {
		s.o.Logger.WarnContext(ctx, "fetching the logo of a bank failed", "error", fetchErr)
	}
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		if fetchErr != nil {
			return q.MissBankLogo(ctx, sqlcgen.MissBankLogoParams{ID: id, SourceUrl: *row.SourceUrl, At: at})
		}
		return q.StoreBankLogo(ctx, sqlcgen.StoreBankLogoParams{ID: id, SourceUrl: *row.SourceUrl, Content: content, At: at})
	})
	if err != nil {
		return fmt.Errorf("store the logo: %w", err)
	}
	return nil
}
