// SPDX-License-Identifier: Elastic-2.0

// Package worker reads the banks. It claims a queued sync with a lease and works as the owner of
// the connection, under row-level security. No request to a bank runs inside a database
// transaction. No log line, metric or error holds an IBAN, a name, a purpose or an amount.
package worker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/metrics"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

const (
	// interval is how often the queue is read.
	interval = time.Second
	// lease is how long a run is taken without a sign of life. Every batch extends it.
	lease = 5 * time.Minute
	// scheduleEvery is how often the due scheduled syncs are queued.
	scheduleEvery = time.Minute
	// overlapDays is how far before the last sync a later one starts.
	overlapDays = 7
)

// The codes of a failed run.
const (
	codeExpired     = "consent_expired"
	codeRevoked     = "consent_revoked"
	codeUnavailable = "bank_unavailable"
	codeInternal    = "internal"
)

// errGone ends a run that was replaced, or whose connection was removed or is not active.
var errGone = errors.New("the sync has no active connection")

// Options are the inputs of a Worker.
type Options struct {
	Pool        *pgxpool.Pool
	Cipher      *seal.Cipher
	Connections *connection.Service
	Metrics     *metrics.Metrics
	Logger      *slog.Logger
	Now         func() time.Time
}

// Worker runs syncs.
type Worker struct {
	o      Options
	titles titlePass
}

// New builds a Worker.
func New(o Options) *Worker {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Worker{o: o}
}

// Run queues the due scheduled syncs, works on the queue and gives stored bookings their titles until
// ctx ends. A run that is cut off stays claimed until its lease ends, then it starts its window again.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	var scheduled time.Time
	for {
		if now := w.o.Now(); now.Sub(scheduled) >= scheduleEvery {
			scheduled = now
			if err := w.o.Connections.CleanupSessions(ctx); err != nil && ctx.Err() == nil {
				w.o.Logger.WarnContext(ctx, "bank session cleanup incomplete")
			}
			if err := w.o.Connections.QueueDue(ctx); err != nil && ctx.Err() == nil {
				w.o.Logger.ErrorContext(ctx, "scheduling the syncs failed", "error", err)
			}
		}
		for {
			worked, err := w.Once(ctx)
			if err != nil && ctx.Err() == nil {
				w.o.Logger.ErrorContext(ctx, "a sync failed", "error", err)
			}
			if !worked || ctx.Err() != nil {
				break
			}
		}
		// One batch a turn, so that a long history holds up no sync.
		if err := w.EnrichOnce(ctx); err != nil && ctx.Err() == nil {
			w.o.Logger.ErrorContext(ctx, "adding titles to stored entries failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type run struct {
	id, userID, connectionID uuid.UUID
	bankName, bankCountry    string
	// read are the accounts that were read to the end.
	read   []uuid.UUID
	client bank.Client
}

// Once claims and runs one sync. It reports whether there was one.
func (w *Worker) Once(ctx context.Context) (bool, error) {
	var claimed sqlcgen.ClaimSyncRunRow
	err := db.InTx(ctx, w.o.Pool, func(q *sqlcgen.Queries) (err error) {
		claimed, err = q.ClaimSyncRun(ctx, int32(lease/time.Second))
		return err
	})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim a sync: %w", err)
	}
	r := run{id: claimed.ID, userID: claimed.UserID, read: []uuid.UUID{}}
	err = w.sync(ctx, &r)
	if ctx.Err() != nil {
		return true, ctx.Err()
	}
	// Also after a failed sync: some batches may be stored.
	sortErr := db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockActivePerson(ctx, r.userID); err != nil {
			return fmt.Errorf("check active person: %w", err)
		}
		return category.SortPerson(ctx, q, r.userID)
	})
	if sortErr != nil {
		if err == nil {
			err = fmt.Errorf("sort the transactions: %w", sortErr)
		} else {
			w.o.Logger.WarnContext(ctx, "sorting after a sync failed", "sync_run_id", r.id, "error", sortErr)
		}
	}
	code, state := "", ""
	var retryAt *time.Time
	switch {
	case err == nil:
	case errors.Is(err, errGone):
		code = codeUnavailable
	case errors.Is(err, bank.ErrConsentExpired):
		code, state = codeExpired, "expired"
	case errors.Is(err, bank.ErrConsentRevoked):
		code, state = codeRevoked, "revoked"
	case errors.Is(err, bank.ErrRateLimited):
		code = connection.CodeRateLimited
		at := retryDeadline(w.o.Now(), err)
		retryAt = &at
	case errors.Is(err, bank.ErrRequestData):
		code = "bank_request_data_missing"
	case errors.Is(err, bank.ErrUnreadable):
		code = "bank_response_unreadable"
	case errors.Is(err, errBank):
		code = codeUnavailable
	default:
		code = codeInternal
	}
	if code != "" {
		w.o.Logger.WarnContext(ctx, "a sync ended with an error", "error", err)
	}
	if err := w.finish(ctx, r, code, state, retryAt); err != nil {
		return true, err
	}
	if code == "" {
		// The sync is done. Its result does not depend on a logo.
		if err := w.o.Connections.RefreshBank(ctx, r.userID, r.client, r.bankCountry, r.bankName); err != nil && ctx.Err() == nil {
			w.o.Logger.WarnContext(ctx, "listing the banks after a sync failed", "sync_run_id", r.id, "error", err)
		}
	}
	return true, nil
}

func (w *Worker) finish(ctx context.Context, r run, code, connectionState string, retryAt *time.Time) error {
	result, state := "succeeded", "succeeded"
	var errorCode *string
	if code != "" {
		result, state, errorCode = code, "failed", &code
	}
	return db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockActivePerson(ctx, r.userID); err != nil {
			return fmt.Errorf("check active person: %w", err)
		}
		// The lock orders this with a renewal, which ends a running sync as it stores the new session.
		// A removed connection has no row to lock.
		if _, err := q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: r.userID, ID: r.connectionID}); err != nil && !db.IsNoRows(err) {
			return fmt.Errorf("lock the connection: %w", err)
		}
		n, err := q.FinishSyncRun(ctx, sqlcgen.FinishSyncRunParams{UserID: r.userID, ID: r.id, State: state, ErrorCode: errorCode, RetryAt: retryAt})
		if err != nil {
			return fmt.Errorf("finish the sync: %w", err)
		}
		// A replaced run says nothing about the connection, which has a new session.
		if n == 0 {
			return nil
		}
		w.o.Metrics.Run(ctx, result)
		if code != "" {
			if err := q.SetLinksFailed(ctx, sqlcgen.SetLinksFailedParams{UserID: r.userID, BankConnectionID: r.connectionID, ReadAccountIds: r.read}); err != nil {
				return fmt.Errorf("set the state of the accounts: %w", err)
			}
		}
		if connectionState != "" {
			// The consent has ended, so no sync replaces the pending rows.
			if err := q.DeletePendingOfConnection(ctx, sqlcgen.DeletePendingOfConnectionParams{UserID: r.userID, BankConnectionID: r.connectionID, KeptAccountIds: []uuid.UUID{}}); err != nil {
				return fmt.Errorf("delete the pending entries: %w", err)
			}
			if err := q.SetConnectionState(ctx, sqlcgen.SetConnectionStateParams{UserID: r.userID, ID: r.connectionID, State: connectionState}); err != nil {
				return fmt.Errorf("set the state of the connection: %w", err)
			}
		}
		if code == "" {
			now := w.o.Now()
			if err := q.SetConnectionSynced(ctx, sqlcgen.SetConnectionSyncedParams{UserID: r.userID, ID: r.connectionID, LastSyncedAt: &now}); err != nil {
				return fmt.Errorf("set the time of the sync: %w", err)
			}
		}
		return events.Announce(ctx, q, r.userID)
	})
}

// errBank marks a failed request to a bank, so that it is told apart from a fault of Cashflut.
var errBank = errors.New("the bank request failed")

func fromBank(err error) error { return fmt.Errorf("%w: %w", errBank, err) }

func (w *Worker) sync(ctx context.Context, r *run) error {
	var conn sqlcgen.LockConnectionRow
	var job sqlcgen.GetSyncRunRow
	var links []sqlcgen.ListLinksRow
	err := db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockActivePerson(ctx, r.userID); err != nil {
			return fmt.Errorf("check active person: %w", err)
		}
		var err error
		if job, err = q.GetSyncRun(ctx, sqlcgen.GetSyncRunParams{UserID: r.userID, ID: r.id}); db.IsNoRows(err) {
			return errGone
		} else if err != nil {
			return fmt.Errorf("find the sync: %w", err)
		}
		r.connectionID = job.BankConnectionID
		// The lock waits for a renewal that stores a new session, so the links below are the new ones.
		conn, err = q.LockConnection(ctx, sqlcgen.LockConnectionParams{UserID: r.userID, ID: r.connectionID})
		if db.IsNoRows(err) {
			return errGone
		}
		if err != nil {
			return fmt.Errorf("lock the connection: %w", err)
		}
		r.bankName, r.bankCountry = conn.BankName, conn.BankCountry
		if conn.State != "active" || conn.KeyID == nil {
			return errGone
		}
		links, err = q.ListLinks(ctx, sqlcgen.ListLinksParams{UserID: r.userID, BankConnectionID: r.connectionID})
		return err
	})
	if err != nil {
		return err
	}
	if len(links) == 0 {
		return nil
	}
	if conn.ConsentExpiresAt != nil && !w.o.Now().Before(*conn.ConsentExpiresAt) {
		return bank.ErrConsentExpired
	}
	client, _, err := w.o.Connections.Client(ctx, r.userID, conn.BankApplicationID)
	if err != nil {
		return fmt.Errorf("load the bank application: %w", err)
	}
	if job.Attended {
		if job.RequestKeyID == nil {
			return bank.ErrRequestData
		}
		raw, err := w.o.Cipher.OpenBytes(job.RequestData, *job.RequestKeyID, connection.RequestContext(r.id))
		var data bank.RequestData
		if err != nil || json.Unmarshal(raw, &data) != nil {
			return bank.ErrRequestData
		}
		client, err = client.Attended(ctx, conn.BankCountry, conn.BankName, data)
		if err != nil {
			return fromBank(err)
		}
	}
	r.client = client
	for _, link := range links {
		if err := w.account(ctx, client, *r, link); err != nil {
			if errors.Is(err, errDisabled) {
				continue
			}
			return err
		}
		r.read = append(r.read, link.AccountID)
	}
	return nil
}

// fetch is what one read of an account brought, for the one log line about it.
type fetch struct {
	balances   bank.BalanceShape
	entries    bank.EntryShape
	pages      int
	unreadable int32
	complete   bool
}

// report logs the shape of what a bank sent. The bank is the public name from the list of the
// provider. Every other value is a count under a fixed name.
func (w *Worker) report(ctx context.Context, r run, f *fetch) {
	counts := func(values map[string]int) slog.Value {
		attrs := make([]slog.Attr, 0, len(values))
		for _, key := range slices.Sorted(maps.Keys(values)) {
			attrs = append(attrs, slog.Int(key, values[key]))
		}
		return slog.GroupValue(attrs...)
	}
	w.o.Logger.InfoContext(ctx, "read a bank account", "bank", r.bankName, "bank_country", r.bankCountry,
		"complete", f.complete, "balances", f.balances.Count, "balance_types", counts(f.balances.Types),
		"pages", f.pages, "entries", f.entries.Count, "booked", f.entries.Booked, "pending", f.entries.Pending,
		"unreadable", f.unreadable, "fields", counts(f.entries.Fields))
}

// account reads the balance and the transactions of one account. The first read asks for the
// longest history, a later one starts 7 days before the last.
func (w *Worker) account(ctx context.Context, client bank.Client, r run, link sqlcgen.ListLinksRow) error {
	check := func() error {
		return db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
			enabled, err := q.AccountEnabled(ctx, link.AccountID)
			if err != nil {
				return fmt.Errorf("check enabled account: %w", err)
			}
			if !enabled {
				return errDisabled
			}
			return nil
		})
	}
	var f fetch
	defer w.report(ctx, r, &f)
	today := w.o.Now().UTC().Format(time.DateOnly)
	from := ""
	if link.SyncedUntil != "" {
		last, err := time.Parse(time.DateOnly, link.SyncedUntil)
		if err != nil {
			return fmt.Errorf("read the last sync: %w", err)
		}
		from = last.AddDate(0, 0, -overlapDays).Format(time.DateOnly)
	}
	if link.NeedsKind {
		// Only accounts created by the bank before defaults were stored need this read.
		// An unavailable description must not prevent a balance or booking update.
		if err := check(); err != nil {
			return err
		}
		kind, uncertain, err := client.AccountKind(ctx, link.ProviderUid)
		if errors.Is(err, bank.ErrRequestData) || errors.Is(err, bank.ErrRateLimited) {
			return fromBank(err)
		}
		if err == nil {
			if err := w.write(ctx, r, link.AccountID, 0, func(q *sqlcgen.Queries, _ uuid.UUID) (int, error) {
				return 0, q.SetMissingBankKind(ctx, sqlcgen.SetMissingBankKindParams{ID: link.AccountID, ManagedBy: r.userID, Kind: &kind, KindUncertain: uncertain})
			}); err != nil {
				return err
			}
		}
	}
	if err := check(); err != nil {
		return err
	}
	balances, shape, err := client.Balances(ctx, link.ProviderUid, link.Currency)
	f.balances = shape
	if err != nil {
		return fromBank(err)
	}
	// How often each tuple came in this run, so that equal entries stay apart.
	seen := map[string]int{}
	var stored error
	// The pending entries of all pages. They replace the stored ones only after the last page.
	var pending []bank.Transaction
	booked := map[string]int{}
	latest := newEvidence(link.Currency)
	if err := check(); err != nil {
		return err
	}
	err = client.Transactions(ctx, link.ProviderUid, from, link.Currency, func(page bank.Page) error {
		f.pages++
		f.entries.Add(page.Shape)
		for _, shape := range page.Refused {
			f.unreadable++
			w.o.Logger.WarnContext(ctx, "skipped an unreadable bank entry", "json_type", shape.JSONType, "sign", shape.Sign,
				"whole_digits", shape.WholeDigits, "fraction_digits", shape.FractionDigits, "currency_empty", shape.CurrencyEmpty)
		}
		batch := page.Entries
		for _, t := range batch {
			latest.add(t)
			if !t.Booked {
				pending = append(pending, t)
			} else if t.BookingDate >= from {
				booked[paymentKey(t)]++
			}
		}
		stored = w.write(ctx, r, link.AccountID, len(batch), func(q *sqlcgen.Queries, spaceID uuid.UUID) (int, error) {
			return w.insert(ctx, q, spaceID, link.AccountID, from, batch, seen)
		})
		return stored
	})
	if stored != nil {
		return stored
	}
	if err != nil {
		return fromBank(err)
	}
	pending = remainingPending(pending, booked)
	err = w.write(ctx, r, link.AccountID, len(pending), func(q *sqlcgen.Queries, spaceID uuid.UUID) (int, error) {
		if err := replacePending(ctx, q, spaceID, link.AccountID, pending); err != nil {
			return 0, err
		}
		// A failed page must leave the previous balances intact.
		supplied := map[string]bool{}
		for _, balance := range balances {
			if err := storeBalance(ctx, q, spaceID, link.AccountID, balance, "bank"); err != nil {
				return 0, err
			}
			supplied[balance.Currency] = true
		}
		// An entry that could not be read may be the latest one.
		if f.unreadable == 0 {
			for _, balance := range latest.balances(supplied) {
				stored, err := fillBalance(ctx, q, spaceID, link.AccountID, balance)
				if err != nil {
					return 0, err
				}
				// When a better one stays, the manager can still correct it.
				if stored {
					supplied[balance.Currency] = true
				}
			}
		}
		return 0, q.SetSyncedUntil(ctx, sqlcgen.SetSyncedUntilParams{
			UserID: r.userID, ID: link.ID, SyncedUntil: today, UnreadableEntries: f.unreadable,
			// An empty list and never NULL.
			BalanceCurrencies: slices.AppendSeq([]string{}, maps.Keys(supplied)),
		})
	})
	f.complete = err == nil
	return err
}

// storeBalance stores a balance of the bank. What the manager entered for a later day, while the bank
// gave none, goes.
func storeBalance(ctx context.Context, q *sqlcgen.Queries, spaceID, accountID uuid.UUID, b bank.Balance, source string) error {
	if source == "bank" {
		if err := q.DropEnteredBalances(ctx, sqlcgen.DropEnteredBalancesParams{AccountID: accountID, Currency: b.Currency, AsOf: b.Date}); err != nil {
			return fmt.Errorf("replace an entered balance: %w", err)
		}
	}
	return q.UpsertBalance(ctx, sqlcgen.UpsertBalanceParams{
		ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, AccountID: accountID,
		AsOf: b.Date, Amount: b.Amount, Currency: b.Currency, Source: source,
	})
}

// fillBalance stores the balance after the latest booking, unless a newer one or one that the bank
// reported for that day is there. It returns whether it stored one.
func fillBalance(ctx context.Context, q *sqlcgen.Queries, spaceID, accountID uuid.UUID, b bank.Balance) (bool, error) {
	better, err := q.HasBetterBalance(ctx, sqlcgen.HasBetterBalanceParams{AccountID: accountID, Currency: b.Currency, AsOf: b.Date})
	if err != nil {
		return false, fmt.Errorf("look for a newer balance: %w", err)
	}
	if better {
		return false, nil
	}
	return true, storeBalance(ctx, q, spaceID, accountID, b, "transaction")
}

// replacePending stores what the bank has announced and not booked. These entries are never matched
// with booked ones, and their raw answer is not kept.
func replacePending(ctx context.Context, q *sqlcgen.Queries, spaceID, accountID uuid.UUID, entries []bank.Transaction) error {
	if err := q.DeletePendingOfAccount(ctx, accountID); err != nil {
		return fmt.Errorf("delete the pending entries: %w", err)
	}
	for _, t := range entries {
		if err := q.InsertPendingTransaction(ctx, sqlcgen.InsertPendingTransactionParams{
			ID: uuid.Must(uuid.NewV7()), SpaceID: spaceID, AccountID: accountID,
			EntryDate: t.BookingDate, Amount: t.Amount, Currency: t.Currency,
			CounterpartyName: clean(t.CounterpartyName), CounterpartyIban: clean(t.CounterpartyIBAN), Purpose: clean(t.Purpose),
			TitleFallback: fallback(t.TitleText), TitleKind: titleKind(t.TitleKind, t.Amount),
		}); err != nil {
			return fmt.Errorf("insert a pending entry: %w", err)
		}
	}
	return nil
}

// write runs fn in one transaction on the space the account is in now, and extends the lease. A
// batch changes rows that a sort changes too, so it takes the locks of the spaces first.
func (w *Worker) write(ctx context.Context, r run, accountID uuid.UUID, rows int, fn func(q *sqlcgen.Queries, spaceID uuid.UUID) (int, error)) error {
	inserted := 0
	err := db.InUserTx(ctx, w.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		if _, err := q.LockActivePerson(ctx, r.userID); err != nil {
			return fmt.Errorf("check active person: %w", err)
		}
		if err := account.LockSpaces(ctx, q, r.userID); err != nil {
			return err
		}
		spaceID, err := q.LockAccountSpace(ctx, accountID)
		if err != nil {
			return fmt.Errorf("lock the account: %w", err)
		}
		enabled, err := q.AccountEnabled(ctx, accountID)
		if err != nil {
			return fmt.Errorf("check enabled account: %w", err)
		}
		if !enabled {
			return errDisabled
		}
		if inserted, err = fn(q, spaceID); err != nil {
			return fmt.Errorf("store a batch of %d rows: %w", rows, err)
		}
		until := w.o.Now().Add(lease)
		n, err := q.ExtendLease(ctx, sqlcgen.ExtendLeaseParams{
			UserID: r.userID, ID: r.id, LeaseExpiresAt: &until,
			Inserted: int32(inserted), //nolint:gosec // A batch of one page.
		})
		if err != nil {
			return fmt.Errorf("extend the lease: %w", err)
		}
		if n == 0 {
			return errGone
		}
		return nil
	})
	if err == nil {
		w.o.Metrics.Inserted(ctx, inserted)
	}
	return err
}

func (w *Worker) insert(ctx context.Context, q *sqlcgen.Queries, spaceID, accountID uuid.UUID, from string, batch []bank.Transaction, seen map[string]int) (int, error) {
	inserted := 0
	// An imported row may stand for an entry of this batch.
	imported, err := q.HasUnmatchedImports(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("look for imported rows: %w", err)
	}
	for _, t := range batch {
		// Only booked entries are kept, and none before the start that was asked.
		if !t.Booked || (from != "" && t.BookingDate < from) {
			continue
		}
		tuple := Tuple(t)
		seen[tuple]++
		key := SourceKey(tuple, seen[tuple])
		if imported {
			matched, err := w.match(ctx, q, accountID, key, t)
			if err != nil {
				return 0, err
			}
			if matched {
				continue
			}
		}
		id := uuid.Must(uuid.NewV7())
		sealed, keyID, err := w.seal(id, t)
		if err != nil {
			return 0, err
		}
		n, err := q.InsertTransaction(ctx, sqlcgen.InsertTransactionParams{
			ID: id, SpaceID: spaceID, AccountID: accountID, SourceKey: key,
			BookingDate: t.BookingDate, ValueDate: valueDate(t), Amount: t.Amount, Currency: t.Currency,
			CounterpartyName: clean(t.CounterpartyName), CounterpartyIban: clean(t.CounterpartyIBAN), Purpose: clean(t.Purpose),
			BankCode: clean(t.BankCode), MerchantCategoryCode: clean(t.MerchantCategoryCode),
			RawPayload: sealed, KeyID: keyID, TitleFallback: fallback(t.TitleText), TitleKind: titleKind(t.TitleKind, t.Amount),
		})
		if err != nil {
			return 0, fmt.Errorf("insert an entry: %w", err)
		}
		inserted += int(n)
	}
	return inserted, nil
}

// match lets the oldest imported row with the day, amount and currency of an entry stand for it, so
// the booking is not stored twice. An entry that is already stored matches nothing.
func (w *Worker) match(ctx context.Context, q *sqlcgen.Queries, accountID uuid.UUID, key string, t bank.Transaction) (bool, error) {
	stored, err := q.IsKeyStored(ctx, sqlcgen.IsKeyStoredParams{AccountID: accountID, Key: key})
	if err != nil {
		return false, fmt.Errorf("look for an entry: %w", err)
	}
	if stored {
		return false, nil
	}
	id, err := q.FindUnmatchedImport(ctx, sqlcgen.FindUnmatchedImportParams{
		AccountID: accountID, BookingDate: t.BookingDate, Amount: t.Amount, Currency: t.Currency,
	})
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("look for an imported row: %w", err)
	}
	sealed, keyID, err := w.seal(id, t)
	if err != nil {
		return false, err
	}
	if err := q.MatchImport(ctx, sqlcgen.MatchImportParams{
		AccountID: accountID, ID: id, MatchedKey: key, ValueDate: valueDate(t),
		CounterpartyName: clean(t.CounterpartyName), CounterpartyIban: clean(t.CounterpartyIBAN), Purpose: clean(t.Purpose),
		BankCode: clean(t.BankCode), MerchantCategoryCode: clean(t.MerchantCategoryCode),
		RawPayload: sealed, KeyID: keyID, TitleFallback: fallback(t.TitleText), TitleKind: titleKind(t.TitleKind, t.Amount),
	}); err != nil {
		return false, fmt.Errorf("match an imported row: %w", err)
	}
	return true, nil
}

// seal seals what the bank sent for the row with this id.
func (w *Worker) seal(id uuid.UUID, t bank.Transaction) ([]byte, string, error) {
	raw := t.Raw
	if len(raw) == 0 {
		raw = json.RawMessage("{}")
	}
	sealed, keyID, err := w.o.Cipher.Seal(secret.String(raw), "transaction:"+id.String())
	if err != nil {
		return nil, "", fmt.Errorf("seal an entry: %w", err)
	}
	return sealed, keyID, nil
}

func valueDate(t bank.Transaction) *string {
	if t.ValueDate == "" {
		return nil
	}
	return &t.ValueDate
}

// clean removes the zero byte, which PostgreSQL does not store in text.
func clean(s string) string { return strings.ReplaceAll(s, "\x00", "") }

// canonical drops the zeros that end a decimal, so that equal amounts are equal texts.
func canonical(amount string) string {
	if strings.Contains(amount, ".") {
		return strings.TrimRight(strings.TrimRight(amount, "0"), ".")
	}
	return amount
}

func paymentKey(t bank.Transaction) string {
	if t.Reference == "" {
		t.Purpose = bank.ParsePurpose(t.Purpose).Purpose
	}
	return Tuple(t)
}

func remainingPending(entries []bank.Transaction, booked map[string]int) []bank.Transaction {
	return slices.DeleteFunc(entries, func(t bank.Transaction) bool {
		key := paymentKey(t)
		if booked[key] == 0 {
			return false
		}
		booked[key]--
		return true
	})
}

// Tuple is what makes two entries of a bank look the same: the reference, the booking date, the
// amount and the currency. Without a reference, the counterparty and the purpose take its place.
// The transaction id of Enable Banking may change with each call, so it is never part of it.
func Tuple(t bank.Transaction) string {
	parts := []string{t.Reference, t.BookingDate, canonical(t.Amount), t.Currency}
	if t.Reference == "" {
		parts = append(parts, t.CounterpartyName, t.Purpose)
	}
	// Strings always encode.
	encoded, _ := json.Marshal(parts)
	return string(encoded)
}

// SourceKey is the key of the n-th entry of a tuple within one run.
func SourceKey(tuple string, n int) string {
	sum := sha256.Sum256([]byte(tuple + "#" + strconv.Itoa(n)))
	return hex.EncodeToString(sum[:])
}

func retryDeadline(now time.Time, err error) time.Time {
	wait := connection.RateLimitWait
	var limit *bank.RateLimit
	if errors.As(err, &limit) && limit.RetryAfter > 0 && limit.RetryAfter <= 24*time.Hour {
		wait = limit.RetryAfter
	}
	return now.UTC().Add(wait)
}

var errDisabled = errors.New("account switched off")
