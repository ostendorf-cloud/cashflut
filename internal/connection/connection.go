// SPDX-License-Identifier: Elastic-2.0

// Package connection keeps the bank access of a person: the own application at the provider, the
// connections to banks and their consent. No request to a bank runs inside a database transaction,
// and no error or log line holds a key, a code or a session id.
package connection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/logo"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
	"github.com/ostendorf-cloud/cashflut/internal/token"
)

const (
	// CallbackPath is the path of the redirect address of the bank applications.
	CallbackPath = "/v1/bank-callback"
	// stateTTL is how long a started consent may take.
	stateTTL = 10 * time.Minute
	// maxConnections is the most connections of one person.
	maxConnections = 20
	// defaultCountry is asked when a new application is checked.
	defaultCountry = "DE"
	// codeRenewed and codeRemoved are the error codes of a running sync that a new session or the
	// removal of its connection ends.
	codeRenewed = "consent_renewed"
	codeRemoved = "bank_unavailable"
)

// The contexts that bind a sealed value to its row.

// ApplicationContext is the context of the private key of a bank application.
func ApplicationContext(id uuid.UUID) string { return "bank_application:" + id.String() }

// SessionContext is the context of the session id of a connection.
func SessionContext(id uuid.UUID) string { return "bank_connection:" + id.String() }

// Connection is a connection with what its syncs say.
type Connection struct {
	sqlcgen.ListConnectionsRow
	LastRun *sqlcgen.ListLatestRunsRow
	// NextSync is the end of a manual refusal wait.
	NextSync *time.Time
	// NextScheduled is when the next scheduled sync is due, which can be past. It is nil for a
	// connection that is not active and while a sync waits or runs.
	NextScheduled *time.Time
}

// Options are the inputs of a Service.
type Options struct {
	Pool     *pgxpool.Pool
	Cipher   *seal.Cipher
	Provider bank.Provider
	// Logos remembers the banks that the provider lists.
	Logos *logo.Service
	// PublicURL is the address of the API.
	PublicURL string
	Logger    *slog.Logger
	Now       func() time.Time
	// Allowed reports whether a person with this address is still admitted. The schedule skips the
	// others. Nil admits everyone.
	Allowed func(email string) bool
}

// Service keeps bank access.
type Service struct {
	o         Options
	mu        sync.Mutex
	countries map[countryKey]countryEntry
}

type (
	countryKey   struct{ person, registration uuid.UUID }
	countryEntry struct {
		codes   []string
		expires time.Time
	}
)

// New builds a Service.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Service{o: o, countries: make(map[countryKey]countryEntry)}
}

// RedirectURL is the address a person registers for their application.
func (s *Service) RedirectURL() string { return s.o.PublicURL + CallbackPath }

func (s *Service) tx(ctx context.Context, userID uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.o.Pool, userID, fn)
}

// bankError turns an error of a provider into a refusal. The cause is logged.
func (s *Service) bankError(ctx context.Context, what string, err error) error {
	switch {
	case errors.Is(err, bank.ErrRejected):
		return fault.ApplicationRejected
	case errors.Is(err, bank.ErrRateLimited):
		return fault.BankRateLimited
	case errors.Is(err, bank.ErrUnknownBank):
		return fault.UnknownBank
	}
	s.o.Logger.WarnContext(ctx, what, "error", err)
	return fault.BankUnavailable
}

// Applications lists the own applications.
func (s *Service) Applications(ctx context.Context, userID uuid.UUID, after *uuid.UUID, limit int32) (rows []sqlcgen.ListBankApplicationsRow, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListBankApplications(ctx, sqlcgen.ListBankApplicationsParams{UserID: userID, AfterID: after, MaxRows: limit})
		return err
	})
	return rows, err
}

// CreateApplication checks the pair with a request for the bank list, then stores the key sealed.
func (s *Service) CreateApplication(ctx context.Context, userID uuid.UUID, applicationID string, key secret.String, display *string) (row sqlcgen.InsertBankApplicationRow, err error) {
	applicationID = strings.TrimSpace(applicationID)
	if applicationID == "" || len(applicationID) > 100 || key == "" || len(key.Reveal()) > 10000 {
		return row, fault.Invalid
	}
	name := "Enable Banking"
	if display != nil {
		name = strings.TrimSpace(*display)
		if name == "" || len([]rune(name)) > 80 {
			return row, fault.Invalid
		}
	}
	client, err := s.o.Provider.Client(bank.Credentials{ApplicationID: applicationID, PrivateKey: key})
	if err != nil {
		return row, s.bankError(ctx, "reading a bank application failed", err)
	}
	if _, err := client.Banks(ctx, defaultCountry); err != nil {
		return row, s.bankError(ctx, "checking a bank application failed", err)
	}
	id := uuid.Must(uuid.NewV7())
	sealed, keyID, err := s.o.Cipher.Seal(key, ApplicationContext(id))
	if err != nil {
		return row, fmt.Errorf("seal the key: %w", err)
	}
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err = q.InsertBankApplication(ctx, sqlcgen.InsertBankApplicationParams{
			ID: id, UserID: userID, Provider: bank.ProviderEnableBanking, ApplicationID: applicationID, Name: name,
			PrivateKey: sealed, KeyID: keyID,
		})
		if db.IsUniqueViolation(err) {
			return fault.ApplicationExists
		}
		return err
	})
	return row, err
}

// RenameApplication changes the label without replacing credentials.
func (s *Service) RenameApplication(ctx context.Context, userID, id uuid.UUID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 80 {
		return fault.Invalid
	}
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		n, err := q.RenameBankApplication(ctx, sqlcgen.RenameBankApplicationParams{UserID: userID, ID: id, Name: name})
		if err != nil {
			return fmt.Errorf("rename access: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return nil
	})
}

// DeleteApplication removes an application that no connection uses.
func (s *Service) DeleteApplication(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		live, err := q.CountLiveConnectionsOfApplication(ctx, sqlcgen.CountLiveConnectionsOfApplicationParams{UserID: userID, BankApplicationID: &id})
		if err != nil {
			return fmt.Errorf("count the connections: %w", err)
		}
		pending, err := q.HasPendingBankSessions(ctx, sqlcgen.HasPendingBankSessionsParams{UserID: userID, Application: &id})
		if err != nil {
			return fmt.Errorf("check outstanding consents: %w", err)
		}
		if live > 0 || pending {
			return fault.ApplicationInUse
		}
		n, err := q.DeleteBankApplication(ctx, sqlcgen.DeleteBankApplicationParams{ID: id, UserID: userID})
		if db.IsForeignKeyViolation(err) {
			return fault.ApplicationInUse
		}
		if err == nil && n == 0 {
			return fault.NotFound
		}
		return err
	})
}

func (s *Service) connectionClient(ctx context.Context, userID, id uuid.UUID) (bank.Client, uuid.UUID, error) {
	row, err := s.find(ctx, userID, id)
	if err != nil {
		return nil, uuid.Nil, err
	}
	if row.BankApplicationID == nil {
		return nil, uuid.Nil, fault.ApplicationMissing
	}
	return s.Client(ctx, userID, row.BankApplicationID)
}

// Client returns the client of the own application of a person.
func (s *Service) Client(ctx context.Context, userID uuid.UUID, access *uuid.UUID) (bank.Client, uuid.UUID, error) {
	var row sqlcgen.GetBankApplicationRow
	err := s.tx(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		row, err = q.GetBankApplication(ctx, sqlcgen.GetBankApplicationParams{AccessID: access, UserID: userID, Provider: bank.ProviderEnableBanking})
		return err
	})
	if db.IsNoRows(err) {
		if access != nil {
			return nil, uuid.Nil, fault.NotFound
		}
		return nil, uuid.Nil, fault.ApplicationMissing
	}
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("find the bank application: %w", err)
	}
	key, err := s.o.Cipher.Open(row.PrivateKey, row.KeyID, ApplicationContext(row.ID))
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("open the key: %w", err)
	}
	client, err := s.o.Provider.Client(bank.Credentials{ApplicationID: row.ApplicationID, PrivateKey: key})
	if err != nil {
		return nil, uuid.Nil, s.bankError(ctx, "reading a bank application failed", err)
	}
	return client, row.ID, nil
}

// Countries checks the current registration even when its coverage is cached.
func (s *Service) Countries(ctx context.Context, userID uuid.UUID, access *uuid.UUID) ([]string, error) {
	client, id, err := s.Client(ctx, userID, access)
	if err != nil {
		return nil, err
	}
	key := countryKey{userID, id}
	if codes := s.cachedCountries(key); len(codes) > 0 {
		return codes, nil
	}

	codes, err := client.Countries(ctx)
	if err != nil {
		return nil, s.bankError(ctx, "listing bank countries failed", err)
	}
	// Empty coverage may be temporary. Let the person retry immediately.
	if len(codes) > 0 {
		s.mu.Lock()
		s.countries[key] = countryEntry{slices.Clone(codes), s.o.Now().Add(24 * time.Hour)}
		s.mu.Unlock()
	}
	return codes, nil
}

func (s *Service) cachedCountries(key countryKey) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.o.Now()
	maps.DeleteFunc(s.countries, func(_ countryKey, e countryEntry) bool { return !now.Before(e.expires) })
	return slices.Clone(s.countries[key].codes)
}

// Bank is a bank that can be connected.
type Bank struct {
	bank.Bank
	// LogoID is nil for a bank without a logo.
	LogoID *uuid.UUID
}

// Banks lists the banks of a country.
func (s *Service) Banks(ctx context.Context, userID uuid.UUID, country string, access *uuid.UUID) ([]Bank, error) {
	client, _, err := s.Client(ctx, userID, access)
	if err != nil {
		return nil, err
	}
	banks, err := client.Banks(ctx, country)
	if err != nil {
		return nil, s.bankError(ctx, "listing the banks failed", err)
	}
	logos, err := s.o.Logos.Remember(ctx, banks)
	if err != nil {
		return nil, err
	}
	out := make([]Bank, 0, len(banks))
	for _, b := range banks {
		item := Bank{Bank: b}
		if id, ok := logos[logo.Key{Country: b.Country, Name: b.Name}]; ok {
			item.LogoID = &id
		}
		out = append(out, item)
	}
	return out, nil
}

// RefreshBank lists the banks of a country when no list of the last 30 days named this one, so that
// a connection from before the logos gets its own.
func (s *Service) RefreshBank(ctx context.Context, userID uuid.UUID, client bank.Client, country, name string) error {
	listed, err := s.o.Logos.Listed(ctx, logo.Key{Country: country, Name: name})
	if err != nil || listed {
		return err
	}
	banks, err := client.Banks(ctx, country)
	if err != nil {
		return fmt.Errorf("list the banks: %w", err)
	}
	if _, err := s.o.Logos.Remember(ctx, banks); err != nil {
		return err
	}
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error { return events.Announce(ctx, q, userID) })
}

func (s *Service) list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, id, after *uuid.UUID, limit int32) ([]Connection, error) {
	rows, err := q.ListConnections(ctx, sqlcgen.ListConnectionsParams{UserID: userID, ID: id, AfterID: after, MaxRows: limit})
	if err != nil {
		return nil, fmt.Errorf("list the connections: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	runs, err := q.ListLatestRuns(ctx, sqlcgen.ListLatestRunsParams{UserID: userID, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("list the syncs: %w", err)
	}
	out := make([]Connection, 0, len(rows))
	for _, row := range rows {
		c := Connection{ListConnectionsRow: row}
		for i := range runs {
			if runs[i].BankConnectionID == row.ID {
				c.LastRun = &runs[i]
			}
		}
		recent, err := recentRuns(ctx, q, userID, row.ID)
		if err != nil {
			return nil, err
		}
		c.NextSync = s.pending(manualAt(recent))
		if row.State == "active" && !waiting(recent) {
			at := scheduledAt(recent)
			if at.IsZero() {
				at = s.o.Now()
			}
			at = at.UTC()
			c.NextScheduled = &at
		}
		out = append(out, c)
	}
	return out, nil
}

// Connections lists the own connections.
func (s *Service) Connections(ctx context.Context, userID uuid.UUID, after *uuid.UUID, limit int32) (out []Connection, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		out, err = s.list(ctx, q, userID, nil, after, limit)
		return err
	})
	return out, err
}

// Create adds a pending connection to a bank.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, name, country string, access *uuid.UUID) (c Connection, err error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 200 || len(country) != 2 || strings.ToUpper(country) != country {
		return c, fault.Invalid
	}
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		app, err := q.GetBankApplication(ctx, sqlcgen.GetBankApplicationParams{AccessID: access, UserID: userID, Provider: bank.ProviderEnableBanking})
		if db.IsNoRows(err) {
			if access != nil {
				return fault.NotFound
			}
			return fault.ApplicationMissing
		}
		if err != nil {
			return fmt.Errorf("find the bank application: %w", err)
		}
		n, err := q.CountConnections(ctx, userID)
		if err != nil {
			return fmt.Errorf("count the connections: %w", err)
		}
		if n >= maxConnections {
			return fault.Invalid
		}
		id := uuid.Must(uuid.NewV7())
		if err := q.InsertConnection(ctx, sqlcgen.InsertConnectionParams{
			ID: id, UserID: userID, BankApplicationID: &app.ID, BankName: name, BankCountry: country,
		}); err != nil {
			return fmt.Errorf("store the connection: %w", err)
		}
		all, err := s.list(ctx, q, userID, &id, nil, 1)
		if err != nil {
			return err
		}
		c = all[0]
		return nil
	})
	return c, err
}

func lockConnection(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockConnectionRow, error) {
	row, err := q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: userID, ID: id})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("lock the connection: %w", err)
	}
	return row, nil
}

// Authorize starts the consent of a connection, also to renew an expired one. It returns the
// address of the bank. The state carries the language to return to.
func (s *Service) Authorize(ctx context.Context, userID, id uuid.UUID, locale string) (string, error) {
	client, applicationID, err := s.connectionClient(ctx, userID, id)
	if err != nil {
		// Another person's connection is not told apart from a missing one.
		if _, ferr := s.find(ctx, userID, id); ferr != nil {
			return "", ferr
		}
		return "", err
	}
	state := locale + "." + token.New()
	expires := s.o.Now().Add(stateTTL)
	var row sqlcgen.LockConnectionRow
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if row, err = lockConnection(ctx, q, userID, id); err != nil {
			return err
		}
		if row.BankApplicationID == nil || *row.BankApplicationID != applicationID {
			return fault.ApplicationMissing
		}
		return q.SetAuthState(ctx, sqlcgen.SetAuthStateParams{
			UserID: userID, ID: id, AuthStateHash: token.Hash(state), AuthStateExpiresAt: &expires,
		})
	})
	if err != nil {
		return "", err
	}
	target, err := client.Authorize(ctx, bank.ConsentRequest{
		Bank: bank.Bank{Name: row.BankName, Country: row.BankCountry}, State: state, RedirectURL: s.RedirectURL(),
	})
	if err != nil {
		return "", s.bankError(ctx, "starting a consent failed", err)
	}
	return target, nil
}

func (s *Service) find(ctx context.Context, userID, id uuid.UUID) (c sqlcgen.ListConnectionsRow, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		rows, err := q.ListConnections(ctx, sqlcgen.ListConnectionsParams{UserID: userID, ID: &id, MaxRows: 1})
		if err != nil {
			return fmt.Errorf("find the connection: %w", err)
		}
		if len(rows) == 0 {
			return fault.NotFound
		}
		c = rows[0]
		return nil
	})
	return c, err
}

// The results of a return from a bank, which the page Bank access shows.
const (
	Connected = "connected"
	Refused   = "refused"
	Failed    = "failed"
	// DepotLinked says that the consent names an account that takes its value from a depot.
	DepotLinked = "depot_linked"
)

// Finish reserves work before contacting the bank so erasure keeps the credentials.
// Stage the response independently of the browser. Activation consumes that row
// and retires the previous session atomically. After either commit or rollback
// only the remaining row needs cleanup, even if the commit response was lost.
func (s *Service) Finish(ctx context.Context, userID uuid.UUID, state, code string) (string, error) {
	var id uuid.UUID
	err := s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := q.TakeAuthState(ctx, sqlcgen.TakeAuthStateParams{UserID: userID, AuthStateHash: token.Hash(state)})
		if err != nil {
			return err
		}
		if row.AuthStateExpiresAt == nil || !s.o.Now().Before(*row.AuthStateExpiresAt) {
			return nil
		}
		id = row.ID
		return nil
	})
	if db.IsNoRows(err) || (err == nil && id == uuid.Nil) {
		return Failed, nil
	}
	if err != nil {
		return Failed, fmt.Errorf("take the state: %w", err)
	}
	if code == "" {
		return Refused, nil
	}
	client, app, err := s.connectionClient(ctx, userID, id)
	if err != nil {
		return Failed, err
	}
	work, err := s.reserve(ctx, userID, id, app)
	if err != nil {
		return Failed, err
	}
	// A one-use authorization code cannot safely be retried.
	create, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	session, err := client.CreateSession(create, code)
	cancel()
	if err != nil {
		s.release(ctx, userID, work)
		return Failed, s.bankError(ctx, "creating a bank session failed", err)
	}
	if err := s.stage(ctx, userID, id, work, session.ID); err != nil {
		s.discardUnstaged(ctx, userID, id, client, session.ID)
		s.release(ctx, userID, work)
		return Failed, err
	}
	var retired uuid.UUID
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockActivePerson(ctx, userID); err != nil {
			return fmt.Errorf("check active person: %w", err)
		}
		// Lock before consuming work so cleanup can fence all outstanding
		// reservations for this connection without reversing the lock order.
		row, err := lockConnection(ctx, q, userID, id)
		if err != nil {
			return err
		}
		staged, err := q.ConsumeBankSession(ctx, work)
		if err != nil {
			return fmt.Errorf("take staged consent: %w", err)
		}
		retired, err = s.store(ctx, q, userID, row, staged, state, session)
		return err
	})
	if err != nil {
		s.cleanupNow(ctx, userID, work)
	}
	if retired != uuid.Nil {
		s.cleanupNow(ctx, userID, retired)
	}
	if err != nil {
		if errors.Is(err, fault.AccountDepotLinked) {
			return DepotLinked, nil
		}
		return Failed, err
	}
	return Connected, nil
}

// consentLocale returns the language that Authorize put into a state, or nil.
func consentLocale(state string) *string {
	locale, _, _ := strings.Cut(state, ".")
	if locale != "de-DE" && locale != "en-US" {
		return nil
	}
	return &locale
}

// StoredTitle reads the title of a stored entry as the provider sent it. It sends no request.
func (s *Service) StoredTitle(raw json.RawMessage) (text, kind string, err error) {
	return s.o.Provider.StoredTitle(raw)
}

// store keeps a new session and its accounts, and returns the retirement row for its predecessor.
func (s *Service) store(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, row sqlcgen.LockConnectionRow, staged sqlcgen.ConsumeBankSessionRow, state string, session bank.Session) (uuid.UUID, error) {
	id := staged.BankConnectionID
	if row.ID != id {
		return uuid.Nil, fault.NotFound
	}
	// A new account of the consent waits for the personal space, which a change that sorts holds
	// before it locks an account. So the spaces come first. The accounts are also those the new
	// consent does not name: their pending rows go below.
	if err := account.LockLinked(ctx, q, userID); err != nil {
		return uuid.Nil, err
	}
	if row.BankApplicationID == nil || *row.BankApplicationID != staged.BankApplicationID {
		return uuid.Nil, fault.ApplicationMissing
	}
	var retired uuid.UUID
	if row.SessionID != nil {
		old := s.openSession(id, row.SessionID, row.KeyID)
		if old == "" {
			return uuid.Nil, ErrConsentUnreadable
		}
		if old != session.ID {
			var err error
			retired, err = q.RetireBankSession(ctx, sqlcgen.RetireBankSessionParams{UserID: userID, BankApplicationID: staged.BankApplicationID, BankConnectionID: id, SessionID: row.SessionID, KeyID: row.KeyID})
			if err != nil {
				return uuid.Nil, fmt.Errorf("retire replaced consent: %w", err)
			}
		}
	}
	// Without an end date from the bank, the end of the consent is not known.
	var validUntil *time.Time
	if !session.ValidUntil.IsZero() {
		validUntil = &session.ValidUntil
	}
	if _, err := q.ActivateConnection(ctx, sqlcgen.ActivateConnectionParams{
		UserID: userID, ID: id, SessionID: staged.SessionID, KeyID: staged.KeyID, ConsentExpiresAt: validUntil, Locale: consentLocale(state),
	}); err != nil {
		return uuid.Nil, fmt.Errorf("activate the connection: %w", err)
	}
	personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "personal"})
	if err != nil {
		return uuid.Nil, fmt.Errorf("find the personal space: %w", err)
	}
	kept := []uuid.UUID{}
	for _, a := range session.Accounts {
		accountID, err := storeAccount(ctx, q, userID, id, personal.ID, bank.Bank{Name: row.BankName, Country: row.BankCountry}, a)
		if err != nil {
			return uuid.Nil, err
		}
		kept = append(kept, accountID)
		if err := q.UpsertLink(ctx, sqlcgen.UpsertLinkParams{
			ID: uuid.Must(uuid.NewV7()), UserID: userID, BankConnectionID: id, AccountID: accountID, ProviderUid: a.UID,
		}); err != nil {
			return uuid.Nil, fmt.Errorf("link an account: %w", err)
		}
	}
	// A running sync reads with the replaced session, so it ends and a new one takes its place. This
	// comes after the accounts: a batch of that sync locks its account first and its run second.
	renewed := codeRenewed
	if err := q.EndRunningSyncRun(ctx, sqlcgen.EndRunningSyncRunParams{UserID: userID, BankConnectionID: id, ErrorCode: &renewed}); err != nil {
		return uuid.Nil, fmt.Errorf("end the running sync: %w", err)
	}
	// No sync replaces the pending rows of an account the new consent does not name.
	if err := q.DeletePendingOfConnection(ctx, sqlcgen.DeletePendingOfConnectionParams{UserID: userID, BankConnectionID: id, KeptAccountIds: kept}); err != nil {
		return uuid.Nil, fmt.Errorf("remove old pending entries: %w", err)
	}
	if err := q.DeleteStaleLinks(ctx, sqlcgen.DeleteStaleLinksParams{UserID: userID, BankConnectionID: id, AccountIds: kept}); err != nil {
		return uuid.Nil, fmt.Errorf("remove old links: %w", err)
	}
	if _, err := account.SuggestNames(ctx, q, userID); err != nil {
		return uuid.Nil, err
	}
	recent, err := recentRuns(ctx, q, userID, id)
	if err != nil {
		return uuid.Nil, err
	}
	// Only the limit counts here, not the wait after a rate limit: many banks give old history only
	// right after the consent.
	disabled, err := q.AllBankAccountsDisabled(ctx, sqlcgen.AllBankAccountsDisabledParams{UserID: userID, BankConnectionID: id})
	if err != nil {
		return uuid.Nil, fmt.Errorf("read enabled accounts: %w", err)
	}
	if !disabled && s.pending(limitFrees(recent)) == nil {
		if _, err := q.InsertSyncRun(ctx, sqlcgen.InsertSyncRunParams{ID: uuid.Must(uuid.NewV7()), UserID: userID, BankConnectionID: id}); err != nil {
			return uuid.Nil, fmt.Errorf("queue the sync: %w", err)
		}
	}
	return retired, events.Announce(ctx, q, userID)
}

// storeAccount finds the row of an account by its identification hash, else by IBAN and currency,
// or adds it to the personal space. The account keeps the bank of the connection.
// The uid of a session never identifies an account.
func storeAccount(ctx context.Context, q *sqlcgen.Queries, userID, connectionID, personal uuid.UUID, institution bank.Bank, a bank.Account) (uuid.UUID, error) {
	var hash, iban *string
	if a.IdentificationHash != "" {
		hash = &a.IdentificationHash
	}
	if a.IBAN != "" {
		iban = &a.IBAN
	}
	var id uuid.UUID
	var err error
	found := false
	if hash != nil {
		var row sqlcgen.FindOwnAccountByExternalIDRow
		row, err = q.FindOwnAccountByExternalID(ctx, sqlcgen.FindOwnAccountByExternalIDParams{BankConnectionID: connectionID, ManagedBy: userID, ExternalID: hash})
		id, found = row.ID, err == nil
	}
	if !found && iban != nil && (err == nil || db.IsNoRows(err)) {
		var row sqlcgen.FindOwnAccountByIBANRow
		row, err = q.FindOwnAccountByIBAN(ctx, sqlcgen.FindOwnAccountByIBANParams{
			ManagedBy: userID, Iban: iban, Currency: a.Currency, ConnectionID: &connectionID, HasExternalID: hash != nil,
		})
		id, found = row.ID, err == nil
	}
	if err != nil && !db.IsNoRows(err) {
		return uuid.Nil, fmt.Errorf("look for the account: %w", err)
	}
	if !found {
		id = uuid.Must(uuid.NewV7())
	}
	if found {
		// One account never takes its value from a bank and a depot at once.
		if err := account.LockForBank(ctx, q, id); err != nil {
			return uuid.Nil, err
		}
		if err := q.UpdateBankAccount(ctx, sqlcgen.UpdateBankAccountParams{
			ID: id, ManagedBy: userID, Iban: iban, ExternalID: hash, Kind: &a.Kind, KindUncertain: a.KindUncertain,
			InstitutionName: &institution.Name, InstitutionCountry: &institution.Country,
		}); err != nil {
			return uuid.Nil, fmt.Errorf("update the account: %w", err)
		}
		return id, nil
	}
	// SuggestNames replaces the name in the same transaction, when all accounts are known.
	if err := q.InsertBankAccount(ctx, sqlcgen.InsertBankAccountParams{
		ID: id, SpaceID: personal, ManagedBy: userID, Name: a.Kind, Kind: a.Kind, KindUncertain: a.KindUncertain, Currency: a.Currency, Iban: iban, ExternalID: hash,
		InstitutionName: &institution.Name, InstitutionCountry: &institution.Country,
	}); err != nil {
		return uuid.Nil, fmt.Errorf("add the account: %w", err)
	}
	return id, nil
}

func (s *Service) openSession(id uuid.UUID, sealed []byte, keyID *string) secret.String {
	if len(sealed) == 0 || keyID == nil {
		return ""
	}
	session, err := s.o.Cipher.Open(sealed, *keyID, SessionContext(id))
	if err != nil {
		return ""
	}
	return session
}

// end ends a consent at the provider as far as it answers.
func (s *Service) end(ctx context.Context, client bank.Client, session secret.String) {
	err := client.EndSession(context.WithoutCancel(ctx), session)
	if err != nil && !errors.Is(err, bank.ErrConsentExpired) && !errors.Is(err, bank.ErrConsentRevoked) {
		s.o.Logger.WarnContext(ctx, "ending a consent failed", "error", err)
	}
}

// Delete ends the consent and removes the connection with its session. Accounts and transactions
// stay.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	row, err := s.find(ctx, userID, id)
	if err != nil {
		return err
	}
	if session := s.openSession(id, row.SessionID, row.KeyID); session != "" {
		client, _, err := s.connectionClient(ctx, userID, id)
		if err != nil {
			s.o.Logger.WarnContext(ctx, "ending a consent failed", "error", err)
		} else {
			s.end(ctx, client, session)
		}
	}
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if _, err := lockConnection(ctx, q, userID, id); err != nil {
			return err
		}
		if err := account.LockLinked(ctx, q, userID); err != nil {
			return err
		}
		// A running sync writes nothing more. The accounts come first, as in a batch of that sync.
		removed := codeRemoved
		if err := q.EndRunningSyncRun(ctx, sqlcgen.EndRunningSyncRunParams{UserID: userID, BankConnectionID: id, ErrorCode: &removed}); err != nil {
			return fmt.Errorf("end the running sync: %w", err)
		}
		// The links say which accounts these are, so this comes first.
		if err := q.DeletePendingOfConnection(ctx, sqlcgen.DeletePendingOfConnectionParams{UserID: userID, BankConnectionID: id, KeptAccountIds: []uuid.UUID{}}); err != nil {
			return fmt.Errorf("delete the pending entries: %w", err)
		}
		if err := q.DeleteLinksOfConnection(ctx, sqlcgen.DeleteLinksOfConnectionParams{UserID: userID, BankConnectionID: id}); err != nil {
			return fmt.Errorf("delete the links: %w", err)
		}
		if err := q.RemoveConnection(ctx, sqlcgen.RemoveConnectionParams{UserID: userID, ID: id}); err != nil {
			return fmt.Errorf("remove the connection: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}

// ErrConsentUnreadable means a stored session cannot be decrypted.
var ErrConsentUnreadable = errors.New("cannot read stored consent")

// ErrRevocation means the provider has not confirmed the end of a session.
var ErrRevocation = errors.New("bank revocation unconfirmed")

// RequestContext binds the sealed browser data to one run.
func RequestContext(id uuid.UUID) string { return "sync_run:" + id.String() }

// Sync queues a sync of a connection. One that already waits or runs stays the only one.
func (s *Service) Sync(ctx context.Context, userID, id uuid.UUID, data bank.RequestData) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := lockConnection(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if row.State != "active" {
			return fault.ConnectionNotActive
		}
		disabled, err := q.AllBankAccountsDisabled(ctx, sqlcgen.AllBankAccountsDisabledParams{UserID: userID, BankConnectionID: id})
		if err != nil {
			return fmt.Errorf("read enabled accounts: %w", err)
		}
		if disabled {
			return nil
		}
		recent, err := recentRuns(ctx, q, userID, id)
		if err != nil {
			return err
		}
		if waiting(recent) {
			return nil
		}
		if next := s.pending(manualAt(recent)); next != nil {
			return fault.SyncLimit(*next)
		}
		runID := uuid.Must(uuid.NewV7())
		raw, err := json.Marshal(data)
		if err != nil {
			return fmt.Errorf("encode request data: %w", err)
		}
		sealed, keyID, err := s.o.Cipher.SealBytes(raw, RequestContext(runID))
		if err != nil {
			return fmt.Errorf("seal request data: %w", err)
		}
		if _, err := q.InsertSyncRun(ctx, sqlcgen.InsertSyncRunParams{ID: runID, UserID: userID, BankConnectionID: id, Attended: true, RequestData: sealed, RequestKeyID: &keyID}); err != nil {
			return fmt.Errorf("queue the sync: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}

// StoredDetails reads additional fields without contacting the bank.
func (s *Service) StoredDetails(raw []byte) bank.Details { return s.o.Provider.StoredDetails(raw) }
