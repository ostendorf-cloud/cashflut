// SPDX-License-Identifier: Elastic-2.0

package depot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

const (
	// interval is how often the daily reads that are due are looked for.
	interval = time.Second
	// lease is how long a connection is taken without a result. It is longer than readTimeout, so a
	// read has ended before another one begins.
	lease = 2 * time.Minute
	// readTimeout bounds one read with all its requests.
	readTimeout = 45 * time.Second
	// storeAttempts is how often new tokens are written, because the old ones no longer work.
	storeAttempts = 3
	// tokenMargin renews a token that is about to end.
	tokenMargin = time.Minute
	day         = 24 * time.Hour
	// rateLimitWait is the wait when the provider names none, and maxWait the longest one it can ask
	// for.
	rateLimitWait = time.Hour
	maxWait       = day
)

// retries are the waits after failed reads in a row. After the last one, the daily read goes on.
var retries = []time.Duration{15 * time.Minute, time.Hour, 4 * time.Hour}

// The codes of a failed read.
const (
	codeUnavailable = "provider_unavailable"
	codeRateLimited = "provider_rate_limited"
	codeUnreadable  = "provider_unreadable"
	codeSuspended   = "account_unavailable"
	codeReconnect   = "reconnect_required"
	codeInternal    = "internal"
)

// errLost ends an operation whose connection was removed, got a new consent or was taken by another
// one.
var errLost = errors.New("the depot connection is no longer taken")

// session is a connection that one operation holds alone.
type session struct {
	s                   *Service
	userID, id, leaseID uuid.UUID
	clientID            string
	tokens              Tokens
	catalog             []Portfolio
}

// take takes a connection for a request of the person. It waits a moment for another operation.
func (s *Service) take(ctx context.Context, userID, id uuid.UUID) (*session, error) {
	deadline := time.Now().Add(s.o.Patience)
	for {
		c, err := s.tryTake(ctx, userID, id)
		if !errors.Is(err, fault.DepotBusy) || !time.Now().Before(deadline) {
			return c, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (s *Service) tryTake(ctx context.Context, userID, id uuid.UUID) (c *session, err error) {
	leaseID := uuid.Must(uuid.NewV7())
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		row, err := lockConnection(ctx, q, userID, id)
		if err != nil {
			return err
		}
		now := s.now()
		switch {
		case row.State != StateActive && row.State != StatePaused:
			return fault.ConnectionNotActive
		case held(row.LeaseExpiresAt, now):
			return fault.DepotBusy
		case held(row.RetryAt, now):
			return fault.DepotLimited(*row.RetryAt)
		}
		until := now.Add(lease)
		if err := q.TakeDepotLease(ctx, sqlcgen.TakeDepotLeaseParams{UserID: userID, ID: id, LeaseID: &leaseID, LeaseExpiresAt: &until}); err != nil {
			return fmt.Errorf("take the depot connection: %w", err)
		}
		c, err = s.open(userID, leaseID, row)
		return err
	})
	return c, err
}

func (s *Service) open(userID, leaseID uuid.UUID, row sqlcgen.LockDepotConnectionRow) (*session, error) {
	tokens, err := s.openTokens(row.ID, row.Tokens, row.TokensKeyID, row.TokenExpiresAt)
	if err != nil {
		return nil, err
	}
	return &session{s: s, userID: userID, id: row.ID, leaseID: leaseID, clientID: row.ClientID, tokens: tokens}, nil
}

// lock locks the connection for a write and checks that the operation still holds it.
func (c *session) lock(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.LockDepotConnectionRow, error) {
	row, err := lockConnection(ctx, q, c.userID, c.id)
	if errors.Is(err, fault.NotFound) {
		return row, errLost
	}
	if err == nil && (row.LeaseID == nil || *row.LeaseID != c.leaseID || !held(row.LeaseExpiresAt, c.s.now())) {
		return row, errLost
	}
	return row, err
}

// refresh renews the tokens and stores them before anything else uses them: the old refresh token
// may work only once.
func (c *session) refresh(ctx context.Context) error {
	if c.tokens.Refresh == "" {
		return ErrReconnect
	}
	tokens, err := c.s.o.Provider.Refresh(ctx, c.clientID, c.tokens.Refresh)
	if errors.Is(err, ErrExpired) {
		return ErrReconnect
	}
	if err != nil {
		return err
	}
	sealed, keyID, err := c.s.sealTokens(c.id, tokens)
	if err != nil {
		return err
	}
	// A canceled request must not lose the only tokens that still work.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	var stored int64
	for range storeAttempts {
		err = c.s.tx(ctx, c.userID, func(q *sqlcgen.Queries) (err error) {
			stored, err = q.StoreDepotTokens(ctx, sqlcgen.StoreDepotTokensParams{
				UserID: c.userID, ID: c.id, LeaseID: &c.leaseID, Tokens: sealed, TokensKeyID: &keyID, TokenExpiresAt: expiry(tokens),
			})
			return err
		})
		if err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("store the new tokens: %w", err)
	}
	if stored == 0 {
		return errLost
	}
	c.tokens = tokens
	return nil
}

// with runs a request with a token that works. A refused token is renewed once.
func (c *session) with(ctx context.Context, request func(access secret.String) error) error {
	renewed := false
	if e := c.tokens.ExpiresAt; !e.IsZero() && !e.After(c.s.now().Add(tokenMargin)) {
		if err := c.refresh(ctx); err != nil {
			return err
		}
		renewed = true
	}
	err := request(c.tokens.Access)
	if !errors.Is(err, ErrExpired) {
		return err
	}
	if renewed {
		return ErrReconnect
	}
	if err := c.refresh(ctx); err != nil {
		return err
	}
	if err = request(c.tokens.Access); errors.Is(err, ErrExpired) {
		return ErrReconnect
	}
	return err
}

func (c *session) portfolios(ctx context.Context) (out []Portfolio, err error) {
	err = c.with(ctx, func(access secret.String) error {
		out, err = c.s.o.Provider.Portfolios(ctx, access)
		return err
	})
	return out, err
}

func (c *session) parts(ctx context.Context, portfolioID, currency string) (out []Part, err error) {
	err = c.with(ctx, func(access secret.String) error {
		out, err = c.s.o.Provider.Parts(ctx, access, portfolioID, currency)
		return err
	})
	return out, err
}

// outcome is what a read says about its connection.
type outcome struct {
	err error
	// daily is true for the scheduled read, which plans the next one. A request of the person only
	// stores what stops later requests.
	daily bool
	// partial says that the provider answered without a complete value for a linked part.
	partial bool
}

func code(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrReconnect):
		return codeReconnect
	case errors.Is(err, ErrSuspended):
		return codeSuspended
	case errors.Is(err, ErrRateLimited):
		return codeRateLimited
	case errors.Is(err, ErrUnreadable):
		return codeUnreadable
	case errors.Is(err, ErrUnavailable), errors.Is(err, ErrNotFound), errors.Is(err, ErrExpired),
		errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return codeUnavailable
	}
	return codeInternal
}

// settle stores the outcome and gives the connection back. The caller holds the lock of the row.
func (c *session) settle(ctx context.Context, q *sqlcgen.Queries, row sqlcgen.LockDepotConnectionRow, o outcome) error {
	now := c.s.now()
	reason := code(o.err)
	lasting := reason == codeReconnect || reason == codeSuspended || reason == codeRateLimited
	if !o.daily && !lasting {
		if err := q.ReleaseDepotLease(ctx, sqlcgen.ReleaseDepotLeaseParams{UserID: c.userID, ID: c.id, LeaseID: &c.leaseID}); err != nil {
			return fmt.Errorf("give the depot connection back: %w", err)
		}
		return nil
	}
	in := sqlcgen.FinishDepotReadParams{
		UserID: c.userID, ID: c.id, LeaseID: &c.leaseID, State: row.State, LastAttemptAt: &now, NextDueAt: row.NextDueAt,
	}
	if reason != "" {
		in.ErrorCode = &reason
	}
	next := now.Add(day)
	switch {
	case reason == "" && !o.partial:
		in.State, in.LastSuccessAt, in.NextDueAt = StateActive, &now, &next
	case reason == codeReconnect:
		in.State, in.NextDueAt = StateReconnect, nil
	case reason == codeSuspended:
		in.State, in.NextDueAt = StatePaused, &next
	case reason == codeRateLimited:
		wait := rateLimitWait
		var limited *RateLimit
		if errors.As(o.err, &limited) && limited.RetryAfter > 0 {
			wait = min(limited.RetryAfter, maxWait)
		}
		at := now.Add(wait)
		in.RetryAt = &at
		if in.NextDueAt == nil || in.NextDueAt.Before(at) {
			in.NextDueAt = &at
		}
	default:
		if reason == "" {
			in.State = StateActive
		}
		if n := int(row.Failures); n < len(retries) {
			next = now.Add(retries[n])
			in.Failures = row.Failures + 1
		}
		in.NextDueAt = &next
	}
	if _, err := q.FinishDepotRead(ctx, in); err != nil {
		return fmt.Errorf("store the result of the read: %w", err)
	}
	return nil
}

// end gives a connection back after a request of the person. The request may already be over.
func (c *session) end(ctx context.Context, cause error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err := c.s.tx(ctx, c.userID, func(q *sqlcgen.Queries) error {
		row, err := c.lock(ctx, q)
		if err != nil {
			return err
		}
		if err := c.settle(ctx, q, row, outcome{err: cause}); err != nil {
			return err
		}
		return events.Tell(ctx, q, c.userID)
	})
	if err != nil && !errors.Is(err, errLost) {
		c.s.o.Logger.WarnContext(ctx, "giving a depot connection back failed", "error", err)
	}
}

// refusal turns an error of a request of the person into an answer. The cause is logged.
func (s *Service) refusal(ctx context.Context, what string, err error) error {
	var known *fault.Error
	if errors.As(err, &known) {
		return err
	}
	switch code(err) {
	case codeReconnect:
		return fault.ConnectionNotActive
	case codeSuspended:
		return fault.DepotAccountUnavailable
	case codeRateLimited:
		wait := rateLimitWait
		var limited *RateLimit
		if errors.As(err, &limited) && limited.RetryAfter > 0 {
			wait = min(limited.RetryAfter, maxWait)
		}
		return fault.DepotLimited(s.now().Add(wait))
	case codeInternal:
		if errors.Is(err, errLost) {
			return fault.DepotBusy
		}
		return err
	}
	s.o.Logger.WarnContext(ctx, what, "error", err)
	return fault.DepotUnavailable
}

// store keeps a complete snapshot of a part for today. The caller holds the lock of the account.
func store(ctx context.Context, q *sqlcgen.Queries, linkID, accountID, spaceID uuid.UUID, part Part, now time.Time) error {
	valuationID, err := q.UpsertDepotValuation(ctx, sqlcgen.UpsertDepotValuationParams{
		ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, AccountID: accountID, LinkID: linkID, AsOf: now.Format(time.DateOnly),
		Currency: part.Currency, Amount: part.Amount, FetchedAt: now, BrokerAt: part.BrokerAt, QuotedAt: part.QuotedAt,
	})
	if db.IsNoRows(err) {
		// A newer read of the day is stored.
		return nil
	}
	if err != nil {
		return fmt.Errorf("store a valuation: %w", err)
	}
	if err := q.DeleteDepotPositions(ctx, valuationID); err != nil {
		return fmt.Errorf("replace the positions: %w", err)
	}
	rows := make([]sqlcgen.InsertDepotPositionsParams, 0, len(part.Positions))
	for _, p := range part.Positions {
		rows = append(rows, sqlcgen.InsertDepotPositionsParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, ValuationID: valuationID, HoldingID: p.HoldingID, Name: p.Name,
			Isin: p.ISIN, Currency: p.Currency, QuoteCurrency: p.QuoteCurrency, Shares: p.Shares, PurchasePrice: p.PurchasePrice,
			CurrentPrice: p.CurrentPrice, Value: p.Value, Gain: p.Gain, QuotedAt: p.QuotedAt,
		})
	}
	var failed error
	q.InsertDepotPositions(ctx, rows).Exec(func(_ int, err error) {
		if err != nil && failed == nil {
			failed = fmt.Errorf("store a position: %w", err)
		}
	})
	return failed
}

func find(parts []Part, id string) (Part, bool) {
	for _, p := range parts {
		if p.ID == id {
			return p, true
		}
	}
	return Part{}, false
}

// Run reads the connections that are due until ctx ends. A read that is cut off is due again when
// its lease ends.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		for {
			worked, err := s.Once(ctx)
			if err != nil && ctx.Err() == nil {
				s.o.Logger.ErrorContext(ctx, "reading a depot failed", "error", err)
			}
			if !worked || err != nil || ctx.Err() != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Once claims and reads one connection that is due. It reports whether there was one.
func (s *Service) Once(ctx context.Context) (bool, error) {
	leaseID := uuid.Must(uuid.NewV7())
	var claimed sqlcgen.ClaimDueDepotConnectionRow
	err := db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) (err error) {
		claimed, err = q.ClaimDueDepotConnection(ctx, sqlcgen.ClaimDueDepotConnectionParams{
			Now: s.now(), LeaseSeconds: int32(lease / time.Second), LeaseID: leaseID,
		})
		return err
	})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim a depot connection: %w", err)
	}
	c := &session{s: s, userID: claimed.UserID, id: claimed.ID, leaseID: leaseID}
	return true, c.run(ctx, false)
}

func (c *session) run(ctx context.Context, initial bool) error {
	s := c.s
	links, allowed, err := c.prepare(ctx)
	if _, enabled := enabledPortfolios(links); !initial && err == nil && !enabled {
		allowed = false
	}
	read := map[string][]Part{}
	if err == nil && allowed {
		reading, cancel := context.WithTimeout(ctx, readTimeout)
		read, err = c.read(reading, links)
		cancel()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, errLost) && !initial {
		return nil
	}
	if err != nil {
		s.o.Logger.WarnContext(ctx, "a depot read ended with an error", "depot_connection_id", c.id, "error", err)
	}
	if publishErr := c.publish(ctx, links, read, err, allowed); publishErr != nil {
		if errors.Is(publishErr, errLost) && !initial {
			return nil
		}
		return publishErr
	}
	if initial && (err != nil || !allowed) {
		return ErrUnavailable
	}
	return nil
}

// prepare opens the tokens and lists the links. allowed is false for a person who may no longer sign
// in to stop the reads.
func (c *session) prepare(ctx context.Context) (links []sqlcgen.ListDepotMappingsRow, allowed bool, err error) {
	err = c.s.tx(ctx, c.userID, func(q *sqlcgen.Queries) error {
		row, err := c.lock(ctx, q)
		if err != nil {
			return err
		}
		email, err := q.GetUserEmail(ctx, c.userID)
		if err != nil {
			return fmt.Errorf("find the person: %w", err)
		}
		if allowed = c.s.o.Allowed == nil || c.s.o.Allowed(email); !allowed {
			return nil
		}
		if links, err = db.ListDepotMappings(ctx, q, sqlcgen.ListDepotMappingsParams{UserID: c.userID, ConnectionID: &c.id}); err != nil {
			return fmt.Errorf("list the depot links: %w", err)
		}
		opened, err := c.s.open(c.userID, c.leaseID, row)
		if err != nil {
			return err
		}
		*c = *opened
		return nil
	})
	return links, allowed, err
}

func (c *session) canReadPortfolio(ctx context.Context, portfolio string) (bool, error) {
	var readable bool
	err := c.s.tx(ctx, c.userID, func(q *sqlcgen.Queries) error {
		var err error
		readable, err = q.CanReadPortfolio(ctx, sqlcgen.CanReadPortfolioParams{UserID: c.userID, ConnectionID: c.id, PortfolioID: portfolio})
		return err
	})
	return readable, err
}

func enabledPortfolios(links []sqlcgen.ListDepotMappingsRow) (map[string]bool, bool) {
	active := map[string]bool{}
	anyEnabled := len(links) == 0
	for _, l := range links {
		active[l.PortfolioID] = active[l.PortfolioID] || l.Enabled
		anyEnabled = anyEnabled || l.Enabled
	}
	return active, anyEnabled
}

// read skips portfolios whose known accounts are all off.
func (c *session) read(ctx context.Context, links []sqlcgen.ListDepotMappingsRow) (map[string][]Part, error) {
	out := map[string][]Part{}
	active, anyEnabled := enabledPortfolios(links)
	if !anyEnabled {
		return out, nil
	}
	portfolios, err := c.portfolios(ctx)
	if err != nil {
		return nil, err
	}
	c.catalog = portfolios
	for _, p := range portfolios {
		if on, known := active[p.ID]; known && !on {
			continue
		}
		readable, err := c.canReadPortfolio(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if !readable {
			continue
		}
		parts, err := c.parts(ctx, p.ID, p.Currency)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		out[p.ID] = parts
	}
	return out, nil
}

// publish stores all values of a read at once, for the links that are still the ones it began with.
func (c *session) publish(ctx context.Context, before []sqlcgen.ListDepotMappingsRow, read map[string][]Part, cause error, allowed bool) error {
	return c.s.tx(ctx, c.userID, func(q *sqlcgen.Queries) error {
		row, err := c.lock(ctx, q)
		if err != nil {
			return err
		}
		if !allowed {
			next := c.s.now().Add(day)
			if err := q.QueueDepotRead(ctx, sqlcgen.QueueDepotReadParams{UserID: c.userID, ID: c.id, NextDueAt: &next}); err != nil {
				return fmt.Errorf("plan the next read: %w", err)
			}
			return c.settle(ctx, q, row, outcome{})
		}
		if err := account.LockSpaces(ctx, q, c.userID); err != nil {
			return err
		}
		current, err := db.ListDepotMappings(ctx, q, sqlcgen.ListDepotMappingsParams{UserID: c.userID, ConnectionID: &c.id})
		if err != nil {
			return fmt.Errorf("list the depot links: %w", err)
		}
		known := map[uuid.UUID]bool{}
		for _, l := range before {
			known[l.LinkID] = l.Enabled
		}
		if cause == nil {
			if err := c.discover(ctx, q, current, read); err != nil {
				return err
			}
			current, err = db.ListDepotMappings(ctx, q, sqlcgen.ListDepotMappingsParams{UserID: c.userID, ConnectionID: &c.id})
			if err != nil {
				return fmt.Errorf("read discovered links: %w", err)
			}
			for _, l := range current {
				if _, exists := known[l.LinkID]; !exists {
					known[l.LinkID] = l.Enabled
				}
			}
		}
		now := c.s.now()
		failed, complete := []uuid.UUID{}, []uuid.UUID{}
		for _, l := range current {
			// A mapping never changes: another part makes another link.
			if !l.Enabled || !known[l.LinkID] {
				continue
			}
			// The account may have moved to another space, so its row says where the value belongs.
			a, err := account.LockManaged(ctx, q, c.userID, l.AccountID)
			if errors.Is(err, fault.NotManager) || errors.Is(err, fault.NotFound) {
				continue
			}
			if err != nil {
				return err
			}
			part, ok := find(read[l.PortfolioID], l.PartID)
			if cause != nil || !ok || part.Amount == "" || part.Currency != l.Currency {
				failed = append(failed, l.LinkID)
				continue
			}
			if err := store(ctx, q, l.LinkID, l.AccountID, a.SpaceID, part, now); err != nil {
				return err
			}
			complete = append(complete, l.LinkID)
		}
		if err := markLinks(ctx, q, failed, complete, now); err != nil {
			return err
		}
		if err := c.settle(ctx, q, row, outcome{err: cause, daily: true, partial: len(failed) > 0}); err != nil {
			return err
		}
		return events.Announce(ctx, q, c.userID)
	})
}

// markLinks notes for which links the read brought no complete value.
func markLinks(ctx context.Context, q *sqlcgen.Queries, failed, complete []uuid.UUID, now time.Time) error {
	if len(failed) > 0 {
		if err := q.InsertIncompleteDepotValuation(ctx, sqlcgen.InsertIncompleteDepotValuationParams{
			AsOf: now.Format(time.DateOnly), FetchedAt: now, LinkIds: failed,
		}); err != nil {
			return fmt.Errorf("note an incomplete read: %w", err)
		}
		if err := q.SetDepotLinkFailed(ctx, sqlcgen.SetDepotLinkFailedParams{Ids: failed, FailedAt: &now}); err != nil {
			return fmt.Errorf("note a failed read: %w", err)
		}
	}
	if len(complete) > 0 {
		if err := q.SetDepotLinkFailed(ctx, sqlcgen.SetDepotLinkFailedParams{Ids: complete}); err != nil {
			return fmt.Errorf("clear a failed read: %w", err)
		}
	}
	return nil
}
