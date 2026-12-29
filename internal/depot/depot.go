// SPDX-License-Identifier: Elastic-2.0

// Package depot keeps the access of a person to their portfolios at a depot provider, links parts of
// them to accounts and reads their values once a day. No request to the provider runs inside a
// database transaction, and no error or log line holds a token, a code, a name or an amount.
package depot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/oauth2"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
	"github.com/ostendorf-cloud/cashflut/internal/token"
)

const (
	// CallbackPath is the path of the redirect address at the provider.
	CallbackPath = "/v1/depot-callback"
	// stateTTL is how long a started consent may take.
	stateTTL = 10 * time.Minute
	// maxConnections is the most connections of one person.
	maxConnections = 10
)

// The states of a connection.
const (
	StatePending   = "pending"
	StateActive    = "active"
	StatePaused    = "paused"
	StateReconnect = "reconnect"
)

// The results of a return from the provider, which the page Bank access shows.
const (
	Connected = "connected"
	Refused   = "refused"
	Failed    = "failed"
)

// The contexts that bind a sealed value to its row.
func tokensContext(id uuid.UUID) string   { return "depot_connection_tokens:" + id.String() }
func verifierContext(id uuid.UUID) string { return "depot_connection_verifier:" + id.String() }

// Connection is a connection with the accounts that take their value from it.
type Connection struct {
	sqlcgen.ListDepotConnectionsRow
	Links []sqlcgen.ListDepotMappingsRow
	// Reading is true while Cashflut reads the provider.
	Reading bool
}

// Options are the inputs of a Service.
type Options struct {
	Pool     *pgxpool.Pool
	Cipher   *seal.Cipher
	Provider Provider
	// PublicURL is the address of the API.
	PublicURL string
	Logger    *slog.Logger
	Now       func() time.Time
	// Allowed reports whether a person with this address is still admitted. The daily read skips the
	// others. Nil admits everyone.
	Allowed func(email string) bool
	// Patience is how long a request waits for another read of the same connection, 5 seconds when zero.
	Patience time.Duration
}

// Service keeps depot connections.
type Service struct{ o Options }

// New builds a Service.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Patience == 0 {
		o.Patience = 5 * time.Second
	}
	return &Service{o: o}
}

// RedirectURL is the address a person registers for their integration.
func (s *Service) RedirectURL() string { return s.o.PublicURL + CallbackPath }

func (s *Service) now() time.Time { return s.o.Now().UTC() }

func (s *Service) tx(ctx context.Context, userID uuid.UUID, fn func(q *sqlcgen.Queries) error) error {
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockActivePerson(ctx, userID); err != nil {
			return fmt.Errorf("check active person: %w", err)
		}
		return fn(q)
	})
}

func (s *Service) list(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, id *uuid.UUID) ([]Connection, error) {
	rows, err := q.ListDepotConnections(ctx, sqlcgen.ListDepotConnectionsParams{UserID: userID, ID: id})
	if err != nil {
		return nil, fmt.Errorf("list the depot connections: %w", err)
	}
	links, err := q.ListDepotMappings(ctx, sqlcgen.ListDepotMappingsParams{UserID: userID, ConnectionID: id})
	if err != nil {
		return nil, fmt.Errorf("list the depot links: %w", err)
	}
	now := s.now()
	out := make([]Connection, 0, len(rows))
	for _, row := range rows {
		c := Connection{ListDepotConnectionsRow: row, Reading: held(row.LeaseExpiresAt, now)}
		if row.RetryAt != nil && !row.RetryAt.After(now) {
			c.RetryAt = nil
		}
		for _, l := range links {
			if l.ConnectionID == row.ID {
				c.Links = append(c.Links, l)
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func held(until *time.Time, now time.Time) bool { return until != nil && until.After(now) }

func (s *Service) one(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (Connection, error) {
	all, err := s.list(ctx, q, userID, &id)
	if err != nil {
		return Connection{}, err
	}
	if len(all) == 0 {
		return Connection{}, fault.NotFound
	}
	return all[0], nil
}

// List returns the own connections.
func (s *Service) List(ctx context.Context, userID uuid.UUID) (out []Connection, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		out, err = s.list(ctx, q, userID, nil)
		return err
	})
	return out, err
}

// Get returns an own connection.
func (s *Service) Get(ctx context.Context, userID, id uuid.UUID) (c Connection, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		c, err = s.one(ctx, q, userID, id)
		return err
	})
	return c, err
}

var clientIDPattern = regexp.MustCompile(`^[!-~]{1,200}$`)

// Create adds a pending connection with the client id of the integration of the person.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, clientID string) (c Connection, err error) {
	clientID = strings.TrimSpace(clientID)
	if !clientIDPattern.MatchString(clientID) {
		return c, fault.Invalid
	}
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		// Two requests at once count one after the other.
		if _, err := q.LockUser(ctx, userID); err != nil {
			return fmt.Errorf("lock the account: %w", err)
		}
		all, err := s.list(ctx, q, userID, nil)
		if err != nil {
			return err
		}
		if len(all) >= maxConnections {
			return fault.DepotLimit
		}
		id := uuid.Must(uuid.NewV7())
		if err := q.InsertDepotConnection(ctx, sqlcgen.InsertDepotConnectionParams{
			ID: id, UserID: userID, Provider: ProviderParqet, ClientID: clientID,
		}); err != nil {
			return fmt.Errorf("store the depot connection: %w", err)
		}
		c, err = s.one(ctx, q, userID, id)
		return err
	})
	return c, err
}

func lockConnection(ctx context.Context, q *sqlcgen.Queries, userID, id uuid.UUID) (sqlcgen.LockDepotConnectionRow, error) {
	row, err := q.LockDepotConnection(ctx, sqlcgen.LockDepotConnectionParams{UserID: userID, ID: id})
	if db.IsNoRows(err) {
		return row, fault.NotFound
	}
	if err != nil {
		return row, fmt.Errorf("lock the depot connection: %w", err)
	}
	return row, nil
}

// Authorize starts the consent of a connection, also to renew a refused one. It returns the page of
// the provider. The state carries the language to return to.
func (s *Service) Authorize(ctx context.Context, userID, id uuid.UUID, locale string) (string, error) {
	state, verifier := locale+"."+token.New(), oauth2.GenerateVerifier()
	sealed, keyID, err := s.o.Cipher.Seal(secret.String(verifier), verifierContext(id))
	if err != nil {
		return "", fmt.Errorf("seal the verifier: %w", err)
	}
	expires := s.now().Add(stateTTL)
	var row sqlcgen.LockDepotConnectionRow
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if row, err = lockConnection(ctx, q, userID, id); err != nil {
			return err
		}
		return q.SetDepotConsent(ctx, sqlcgen.SetDepotConsentParams{
			UserID: userID, ID: id, AuthStateHash: token.Hash(state), AuthStateExpiresAt: &expires,
			Verifier: sealed, VerifierKeyID: &keyID,
		})
	})
	if err != nil {
		return "", err
	}
	return s.o.Provider.ConsentURL(row.ClientID, s.RedirectURL(), state, verifier), nil
}

// Finish completes a consent: it takes the open state of the person, stores the tokens sealed and
// makes the first read due.
func (s *Service) Finish(ctx context.Context, userID uuid.UUID, state, code string) (string, error) {
	var row sqlcgen.TakeDepotConsentRow
	err := s.tx(ctx, userID, func(q *sqlcgen.Queries) (err error) {
		row, err = q.TakeDepotConsent(ctx, sqlcgen.TakeDepotConsentParams{UserID: userID, AuthStateHash: token.Hash(state)})
		return err
	})
	if db.IsNoRows(err) {
		return Failed, nil
	}
	if err != nil {
		return Failed, fmt.Errorf("take the state: %w", err)
	}
	if row.AuthStateExpiresAt == nil || !s.now().Before(*row.AuthStateExpiresAt) || row.VerifierKeyID == nil {
		return Failed, nil
	}
	if code == "" {
		return Refused, nil
	}
	verifier, err := s.o.Cipher.Open(row.Verifier, *row.VerifierKeyID, verifierContext(row.ID))
	if err != nil {
		return Failed, fmt.Errorf("open the verifier: %w", err)
	}
	tokens, err := s.o.Provider.Exchange(ctx, row.ClientID, s.RedirectURL(), code, verifier.Reveal())
	if err != nil {
		return Failed, fmt.Errorf("exchange the code: %w", err)
	}
	sealed, keyID, err := s.sealTokens(row.ID, tokens)
	if err != nil {
		return Failed, err
	}
	now := s.now()
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		n, err := q.ActivateDepotConnection(ctx, sqlcgen.ActivateDepotConnectionParams{
			UserID: userID, ID: row.ID, Tokens: sealed, TokensKeyID: &keyID, TokenExpiresAt: expiry(tokens), NextDueAt: &now,
		})
		if err != nil {
			return fmt.Errorf("activate the depot connection: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Tell(ctx, q, userID)
	})
	if err != nil {
		return Failed, err
	}
	return Connected, nil
}

type storedTokens struct {
	Access  string `json:"access"`
	Refresh string `json:"refresh"`
}

func (s *Service) sealTokens(id uuid.UUID, t Tokens) (sealed []byte, keyID string, err error) {
	raw, err := json.Marshal(storedTokens{Access: t.Access.Reveal(), Refresh: t.Refresh.Reveal()})
	if err != nil {
		return nil, "", errors.New("encode the tokens")
	}
	if sealed, keyID, err = s.o.Cipher.SealBytes(raw, tokensContext(id)); err != nil {
		return nil, "", fmt.Errorf("seal the tokens: %w", err)
	}
	return sealed, keyID, nil
}

func (s *Service) openTokens(id uuid.UUID, sealed []byte, keyID *string, expires *time.Time) (t Tokens, err error) {
	if keyID == nil {
		return t, ErrReconnect
	}
	raw, err := s.o.Cipher.OpenBytes(sealed, *keyID, tokensContext(id))
	if err != nil {
		return t, fmt.Errorf("open the tokens: %w", err)
	}
	var stored storedTokens
	if json.Unmarshal(raw, &stored) != nil {
		return t, errors.New("read the tokens")
	}
	t.Access, t.Refresh = secret.String(stored.Access), secret.String(stored.Refresh)
	if expires != nil {
		t.ExpiresAt = *expires
	}
	return t, nil
}

func expiry(t Tokens) *time.Time {
	if t.ExpiresAt.IsZero() {
		return nil
	}
	return &t.ExpiresAt
}

// Sync makes the daily read due now. One that already runs stays the only one.
func (s *Service) Sync(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := lockConnection(ctx, q, userID, id)
		if err != nil {
			return err
		}
		now := s.now()
		switch {
		case row.State != StateActive && row.State != StatePaused:
			return fault.ConnectionNotActive
		case held(row.LeaseExpiresAt, now):
			return nil
		case held(row.RetryAt, now):
			return fault.DepotLimited(*row.RetryAt)
		}
		if err := q.QueueDepotRead(ctx, sqlcgen.QueueDepotReadParams{UserID: userID, ID: id, NextDueAt: &now}); err != nil {
			return fmt.Errorf("queue the read: %w", err)
		}
		return events.Tell(ctx, q, userID)
	})
}

// endLink ends the link of an account. Its values of the past stay.
func endLink(ctx context.Context, q *sqlcgen.Queries, userID, linkID uuid.UUID, now time.Time) error {
	if err := q.EndDepotLink(ctx, sqlcgen.EndDepotLinkParams{ID: linkID, EndedAt: now}); err != nil {
		return fmt.Errorf("end the depot link: %w", err)
	}
	if err := q.DeleteDepotMapping(ctx, sqlcgen.DeleteDepotMappingParams{UserID: userID, LinkID: linkID}); err != nil {
		return fmt.Errorf("remove the mapping: %w", err)
	}
	return nil
}

// Unlink ends the link of an account. A read that runs stores nothing for it any more.
func (s *Service) Unlink(ctx context.Context, userID, id, accountID uuid.UUID) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if _, err := lockConnection(ctx, q, userID, id); err != nil {
			return err
		}
		if err := account.LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		if _, err := account.LockManaged(ctx, q, userID, accountID); err != nil {
			return err
		}
		links, err := q.ListDepotMappings(ctx, sqlcgen.ListDepotMappingsParams{UserID: userID, ConnectionID: &id})
		if err != nil {
			return fmt.Errorf("list the depot links: %w", err)
		}
		for _, l := range links {
			if l.AccountID == accountID {
				if err := endLink(ctx, q, userID, l.LinkID, s.now()); err != nil {
					return err
				}
				return events.Announce(ctx, q, userID)
			}
		}
		return fault.NotFound
	})
}

// Delete removes a connection with its tokens and ends its links. Accounts and their values of the
// past stay. The provider has no way to end a consent from here.
func (s *Service) Delete(ctx context.Context, userID, id uuid.UUID) error {
	return s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if _, err := lockConnection(ctx, q, userID, id); err != nil {
			return err
		}
		if err := account.LockSpaces(ctx, q, userID); err != nil {
			return err
		}
		links, err := q.ListDepotMappings(ctx, sqlcgen.ListDepotMappingsParams{UserID: userID, ConnectionID: &id})
		if err != nil {
			return fmt.Errorf("list the depot links: %w", err)
		}
		now := s.now()
		for _, l := range links {
			if _, err := account.LockManaged(ctx, q, userID, l.AccountID); err != nil {
				return err
			}
			if err := endLink(ctx, q, userID, l.LinkID, now); err != nil {
				return err
			}
		}
		if err := q.RemoveDepotConnection(ctx, sqlcgen.RemoveDepotConnectionParams{UserID: userID, ID: id, DeletedAt: &now}); err != nil {
			return fmt.Errorf("remove the depot connection: %w", err)
		}
		return events.Announce(ctx, q, userID)
	})
}
