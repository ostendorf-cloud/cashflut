// SPDX-License-Identifier: Elastic-2.0

package logo_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/logo"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

// provider has a picture per address and refuses every other one.
type provider struct {
	mu       sync.Mutex
	pictures map[string]string
	fetches  int
	// hold makes each fetch report itself and wait.
	reached chan struct{}
	release chan struct{}
}

func (p *provider) Client(bank.Credentials) (bank.Client, error) {
	return nil, errors.New("no client in this test")
}

func (p *provider) StoredDetails([]byte) bank.Details { return bank.Details{} }

func (p *provider) StoredTitle(json.RawMessage) (string, string, error) {
	return "", "", bank.ErrUnreadable
}

func (p *provider) Logo(_ context.Context, address string) ([]byte, error) {
	if p.reached != nil {
		p.reached <- struct{}{}
		<-p.release
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fetches++
	if picture, ok := p.pictures[address]; ok {
		return []byte(picture), nil
	}
	return nil, errors.New("no logo")
}

func (p *provider) set(address, picture string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if picture == "" {
		delete(p.pictures, address)
		return
	}
	p.pictures[address] = picture
}

type setup struct {
	provider *provider
	service  *logo.Service
	now      time.Time
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dbtest.AppURL(t, dbtest.NewMigrated(t)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := &setup{provider: &provider{pictures: map[string]string{}}, now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	s.service = logo.New(logo.Options{
		Pool: pool, Provider: s.provider, Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return s.now },
	})
	return s
}

func (s *setup) remember(t *testing.T, banks ...bank.Bank) map[logo.Key]uuid.UUID {
	t.Helper()
	ids, err := s.service.Remember(t.Context(), banks)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// shows expects a picture, or none for an empty one, and how many fetches there were so far.
func (s *setup) shows(t *testing.T, id uuid.UUID, picture string, fetches int) {
	t.Helper()
	got, err := s.service.Content(t.Context(), id)
	switch {
	case picture == "" && !errors.Is(err, fault.NotFound):
		t.Errorf("got %q, %v, want not found", got.Data, err)
	case picture != "" && (err != nil || string(got.Data) != picture || got.ContentType != "image/png"):
		t.Errorf("got %q, %v, want %q", got.Data, err, picture)
	}
	if s.provider.fetches != fetches {
		t.Errorf("%d fetches, want %d", s.provider.fetches, fetches)
	}
}

var key = logo.Key{Country: "DE", Name: "Bank"}

func listed(address string) bank.Bank {
	return bank.Bank{Country: key.Country, Name: key.Name, LogoURL: address}
}

func TestALogoIsFetchedOnceAndRefreshed(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.provider.set("a", "first")
	id := s.remember(t, listed("a"))[key]
	s.shows(t, id, "first", 1)
	s.shows(t, id, "first", 1)

	s.provider.set("a", "second")
	s.now = s.now.Add(30 * 24 * time.Hour)
	s.shows(t, id, "first", 1)
	s.now = s.now.Add(time.Second)
	s.shows(t, id, "second", 2)

	// A refresh that fails keeps the old picture and is tried again after an hour.
	s.provider.set("a", "")
	s.now = s.now.Add(31 * 24 * time.Hour)
	s.shows(t, id, "second", 3)
	s.now = s.now.Add(59 * time.Minute)
	s.shows(t, id, "second", 3)
	s.provider.set("a", "third")
	s.now = s.now.Add(time.Minute)
	s.shows(t, id, "third", 4)
}

func TestAFailedFetchWaitsAnHour(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	id := s.remember(t, listed("a"))[key]
	s.shows(t, id, "", 1)
	s.provider.set("a", "late")
	s.now = s.now.Add(59 * time.Minute)
	s.remember(t, listed("a"))
	s.shows(t, id, "", 1)
	s.now = s.now.Add(time.Minute)
	s.shows(t, id, "late", 2)
	s.shows(t, uuid.New(), "", 2)
}

func TestAChangedAddressIsFetchedAgain(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.provider.set("a", "first")
	id := s.remember(t, listed("a"))[key]
	s.shows(t, id, "first", 1)
	s.now = s.now.Add(time.Minute)
	if got := s.remember(t, listed("b"))[key]; got != id {
		t.Errorf("the bank has another id: %s", got)
	}
	s.shows(t, id, "first", 2)
	s.provider.set("b", "second")
	s.now = s.now.Add(time.Hour)
	s.shows(t, id, "second", 3)
	if ids := s.remember(t, listed("")); len(ids) != 0 {
		t.Errorf("a logo without an address: %v", ids)
	}
}

func TestRememberTakesOddLists(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	ids := s.remember(
		t, listed(""), listed("a"), listed(""),
		bank.Bank{Country: "AT", Name: "Bank", LogoURL: "at"},
		bank.Bank{Country: "de", Name: "Bank", LogoURL: "x"},
		bank.Bank{Country: "DE", LogoURL: "x"},
		bank.Bank{Country: "DE", Name: "a\x00", LogoURL: "x"},
		bank.Bank{Country: "DE", Name: strings.Repeat("a", 201), LogoURL: "x"},
	)
	if len(ids) != 2 || ids[key] == uuid.Nil || ids[logo.Key{Country: "AT", Name: "Bank"}] == uuid.Nil {
		t.Errorf("ids = %v", ids)
	}
	if ids := s.remember(t); len(ids) != 0 {
		t.Errorf("ids of an empty list = %v", ids)
	}
	for bank, want := range map[logo.Key]bool{key: true, {Country: "DE", Name: "Other"}: false} {
		if got, err := s.service.Listed(t.Context(), bank); err != nil || got != want {
			t.Errorf("listed = %t, %v", got, err)
		}
	}
	s.now = s.now.Add(30*24*time.Hour + time.Second)
	if got, err := s.service.Listed(t.Context(), key); err != nil || got {
		t.Errorf("listed after 30 days = %t, %v", got, err)
	}
}

// Many people look at once: a logo is fetched once, and at most four at a time.
func TestFetchesAtOnce(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.provider.reached, s.provider.release = make(chan struct{}), make(chan struct{})
	var banks []bank.Bank
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		banks = append(banks, bank.Bank{Country: "DE", Name: name, LogoURL: name})
		s.provider.set(name, name)
	}
	var views sync.WaitGroup
	for k, id := range s.remember(t, banks...) {
		for range 3 {
			views.Go(func() {
				if got, err := s.service.Content(context.WithoutCancel(t.Context()), id); err != nil || string(got.Data) != k.Name {
					t.Errorf("got %q, %v", got.Data, err)
				}
			})
		}
	}
	for range 4 {
		<-s.provider.reached
	}
	select {
	case <-s.provider.reached:
		t.Error("a fifth fetch at once")
	default:
	}
	s.provider.release <- struct{}{}
	<-s.provider.reached
	close(s.provider.release)
	views.Wait()
	if s.provider.fetches != 5 {
		t.Errorf("%d fetches for 5 logos", s.provider.fetches)
	}
}
