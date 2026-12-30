-- SPDX-License-Identifier: Elastic-2.0

-- name: ListBankApplications :many
SELECT a.id, a.provider, a.application_id, a.created_at, a.name,
       (SELECT count(*) FROM bank_connections c WHERE c.user_id = a.user_id AND c.bank_application_id = a.id AND c.deleted_at IS NULL)::int AS connection_count
FROM bank_applications a WHERE a.user_id = @user_id AND (sqlc.narg(after_id)::uuid IS NULL OR a.id > sqlc.narg(after_id))
ORDER BY a.id LIMIT @max_rows::int;

-- name: RenameBankApplication :execrows
UPDATE bank_applications SET name = @name, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: GetBankApplication :one
SELECT id, application_id, private_key, key_id FROM bank_applications
WHERE bank_applications.user_id = @user_id AND bank_applications.provider = @provider
  AND (sqlc.narg(access_id)::uuid IS NULL OR id = sqlc.narg(access_id))
  AND (sqlc.narg(access_id)::uuid IS NOT NULL OR
       (SELECT count(*) FROM bank_applications b WHERE b.user_id = @user_id AND b.provider = @provider) = 1);

-- name: InsertBankApplication :one
INSERT INTO bank_applications (id, user_id, provider, application_id, private_key, key_id, name)
VALUES (@id, @user_id, @provider, @application_id, @private_key, @key_id, @name)
RETURNING id, provider, application_id, created_at, name;

-- name: DeleteBankApplication :execrows
DELETE FROM bank_applications WHERE id = @id AND user_id = @user_id;

-- name: CountLiveConnectionsOfApplication :one
SELECT count(*) FROM bank_connections
WHERE user_id = @user_id AND bank_application_id = @bank_application_id AND deleted_at IS NULL;

-- name: ListConnections :many
SELECT c.id, c.bank_application_id, c.bank_name, c.bank_country, c.state, c.session_id, c.key_id, c.consent_expires_at,
       c.last_synced_at, logo.id AS logo_id
FROM bank_connections c
LEFT JOIN bank_logos logo ON logo.bank_country = c.bank_country AND logo.bank_name = c.bank_name AND logo.source_url IS NOT NULL
WHERE c.user_id = sqlc.arg(user_id) AND c.deleted_at IS NULL
  AND (sqlc.narg('id')::uuid IS NULL OR c.id = sqlc.narg('id'))
  AND (sqlc.narg(after_id)::uuid IS NULL OR (c.bank_name,c.id) >
      (SELECT b.bank_name,b.id FROM bank_connections b WHERE b.user_id = @user_id AND b.id = sqlc.narg(after_id)))
ORDER BY c.bank_name, c.id
LIMIT @max_rows::int;

-- name: LockConnection :one
SELECT id, bank_application_id, bank_name, bank_country, state, session_id, key_id, consent_expires_at, last_synced_at
FROM bank_connections
WHERE user_id = @user_id AND id = @id AND deleted_at IS NULL
FOR UPDATE;

-- name: CountConnections :one
SELECT count(*) FROM bank_connections WHERE user_id = @user_id AND deleted_at IS NULL;

-- name: InsertConnection :exec
INSERT INTO bank_connections (id, user_id, bank_application_id, bank_name, bank_country)
VALUES (@id, @user_id, @bank_application_id, @bank_name, @bank_country);

-- name: SetAuthState :exec
UPDATE bank_connections
SET auth_state_hash = @auth_state_hash, auth_state_expires_at = @auth_state_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: TakeAuthState :one
-- A state works once.
WITH found AS (
    SELECT c.id, c.auth_state_expires_at FROM bank_connections c
    WHERE c.user_id = @user_id AND c.auth_state_hash = @auth_state_hash AND c.deleted_at IS NULL
    FOR UPDATE
)
UPDATE bank_connections b SET auth_state_hash = NULL, auth_state_expires_at = NULL, updated_at = now()
FROM found
WHERE b.id = found.id
RETURNING b.id, found.auth_state_expires_at;

-- name: ActivateConnection :execrows
UPDATE bank_connections
SET state = 'active', session_id = @session_id, key_id = @key_id, consent_expires_at = @consent_expires_at,
    locale = COALESCE(sqlc.narg('locale'), locale), updated_at = now()
WHERE user_id = @user_id AND id = @id AND deleted_at IS NULL;

-- name: SetConnectionState :exec
UPDATE bank_connections SET state = @state, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: SetConnectionSynced :exec
UPDATE bank_connections SET last_synced_at = @last_synced_at, failure_notified_at = NULL, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: RemoveConnection :exec
UPDATE bank_connections
SET state = 'revoked', session_id = NULL, key_id = NULL, auth_state_hash = NULL, auth_state_expires_at = NULL,
    deleted_at = now(), updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: DeleteLinksOfConnection :exec
DELETE FROM account_links WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id;

-- name: DeleteSyncRunsOfUser :exec
DELETE FROM sync_runs WHERE user_id = @user_id;

-- name: DeleteConnectionsOfUser :exec
DELETE FROM bank_connections WHERE user_id = @user_id;

-- name: DeleteBankApplicationsOfUser :exec
DELETE FROM bank_applications WHERE user_id = @user_id;

-- name: ListLinks :many
SELECT l.id, l.account_id, l.provider_uid, COALESCE(l.synced_until::text, '')::text AS synced_until,
       a.space_id, a.currency, (a.bank_kind IS NULL AND NOT a.kind_overridden)::boolean AS needs_kind
FROM account_links l
JOIN accounts a ON a.id = l.account_id
WHERE l.user_id = @user_id AND l.bank_connection_id = @bank_connection_id AND a.enabled
ORDER BY l.account_id
LIMIT 200;

-- name: LockLinkedAccounts :many
-- Held while a connection loses accounts or its session, and while the suggested names change, which
-- depend on each other. A batch of a running sync locks its account first, so an open one has
-- committed once this returns. By id, so that two holders cannot deadlock.
SELECT a.id FROM accounts a
JOIN account_links l ON l.account_id = a.id
WHERE l.user_id = @user_id
ORDER BY a.id
LIMIT 4000
FOR UPDATE OF a;

-- name: FindOwnAccountByExternalID :one
SELECT id, space_id FROM accounts WHERE managed_by = @managed_by AND external_id = @external_id
  AND id IN (SELECT account_id FROM account_links WHERE bank_connection_id = @bank_connection_id AND user_id = @managed_by);

-- name: FindOwnAccountByIBAN :one
-- Only for an account that one of the two sides knows without a hash.
SELECT id, space_id FROM accounts
WHERE managed_by = sqlc.arg(managed_by) AND iban = sqlc.arg(iban) AND currency = sqlc.arg(currency)
  AND (sqlc.narg(connection_id)::uuid IS NULL OR id IN (
    SELECT account_id FROM account_links WHERE bank_connection_id = sqlc.narg(connection_id) AND user_id = @managed_by))
  AND (external_id IS NULL OR sqlc.arg(has_external_id)::boolean = false)
ORDER BY id
LIMIT 1;

-- name: InsertAccount :exec
INSERT INTO accounts (id, space_id, managed_by, name, kind, currency, iban, external_id)
VALUES (@id, @space_id, @managed_by, @name, @kind, @currency, @iban, @external_id);

-- name: InsertBankAccount :exec
INSERT INTO accounts (id, space_id, managed_by, name, kind, currency, iban, external_id,
    bank_name, bank_kind, name_overridden, kind_overridden, kind_confirmation_needed, institution_name, institution_country)
VALUES (@id, @space_id, @managed_by, @name, @kind, @currency, @iban, @external_id,
    @name, @kind, false, false, @kind_uncertain, @institution_name, @institution_country);

-- name: SetMissingBankKind :exec
UPDATE accounts SET bank_kind = @kind, kind = CASE WHEN kind_overridden THEN kind ELSE @kind END,
    kind_confirmation_needed = @kind_uncertain::boolean AND NOT kind_overridden, updated_at = now()
WHERE id = @id AND managed_by = @managed_by AND bank_kind IS NULL;

-- name: UpdateBankAccount :exec
UPDATE accounts
SET bank_kind = @kind, kind = CASE WHEN kind_overridden THEN kind ELSE @kind END,
    kind_confirmation_needed = @kind_uncertain::boolean AND NOT kind_overridden,
    institution_name = @institution_name, institution_country = @institution_country,
    iban = CASE WHEN kind_overridden AND kind IN ('cash', 'depot') THEN iban
                ELSE COALESCE(sqlc.narg('iban'), iban) END,
    external_id = COALESCE(sqlc.narg('external_id'), external_id), updated_at = now()
WHERE id = sqlc.arg(id) AND managed_by = sqlc.arg(managed_by);

-- name: SetBankLabels :exec
UPDATE accounts AS a
SET bank_name = l.label, name = CASE WHEN a.name_overridden THEN a.name ELSE l.label END, updated_at = now()
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@labels::text[]) AS label) AS l
WHERE a.id = l.id AND a.managed_by = @managed_by;

-- name: ListLinkedAccounts :many
-- What the suggested names of all connected accounts of a person are made of.
SELECT a.id, a.kind, COALESCE(a.iban, '')::text AS iban, COALESCE(a.bank_name, '')::text AS label,
       c.bank_name, c.bank_country, COALESCE(c.locale, '')::text AS locale
FROM account_links l
JOIN accounts a ON a.id = l.account_id
JOIN bank_connections c ON c.id = l.bank_connection_id
WHERE l.user_id = @user_id AND a.managed_by = @user_id
ORDER BY a.id
LIMIT 4000;

-- name: UpsertLink :exec
INSERT INTO account_links (id, user_id, bank_connection_id, account_id, provider_uid)
VALUES (@id, @user_id, @bank_connection_id, @account_id, @provider_uid)
ON CONFLICT (account_id) DO UPDATE
SET bank_connection_id = excluded.bank_connection_id, provider_uid = excluded.provider_uid,
    fetch_state = 'waiting', balance_currencies = '{}', updated_at = now()
WHERE account_links.user_id = excluded.user_id;

-- name: SetSyncedUntil :exec
UPDATE account_links SET unreadable_entries = @unreadable_entries, fetch_state = 'complete',
    balance_currencies = @balance_currencies::text[],
    synced_until = CASE WHEN @unreadable_entries::integer = 0 THEN CAST(CAST(@synced_until AS text) AS date) ELSE synced_until END,
    updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: SetLinksFailed :exec
-- The accounts that a failed run did not read to the end.
UPDATE account_links SET fetch_state = 'failed', updated_at = now()
WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id AND account_id IN (SELECT id FROM accounts WHERE enabled) AND NOT (account_id = ANY(@read_account_ids::uuid[]));

-- name: DropEnteredBalances :exec
-- A balance of the bank takes the place of what a person entered for a later day while it gave none.
WITH later AS (
    DELETE FROM balances b
    WHERE b.account_id = @account_id AND b.currency = @currency AND b.source = 'manual' AND b.as_of > CAST(CAST(@as_of AS text) AS date)
)
DELETE FROM additional_bank_balances b
WHERE b.account_id = @account_id AND b.currency = @currency AND b.source = 'manual' AND b.as_of > CAST(CAST(@as_of AS text) AS date);

-- name: HasBetterBalance :one
-- Whether a balance is stored that one taken from a booking of this day must not replace.
SELECT EXISTS (
    SELECT 1 FROM balance_history h
    WHERE h.account_id = @account_id AND h.currency = @currency
      AND (h.as_of > CAST(CAST(@as_of AS text) AS date)
           OR (h.as_of = CAST(CAST(@as_of AS text) AS date) AND COALESCE(h.source, 'bank') IN ('bank', 'import')))
);

-- name: UpsertBalance :exec
WITH daily AS (
    INSERT INTO balances (id, space_id, account_id, as_of, amount, currency, source)
    VALUES (@id, @space_id, @account_id, CAST(CAST(@as_of AS text) AS date), CAST(CAST(@amount AS text) AS numeric), @currency, @source::text)
    ON CONFLICT (account_id, as_of) DO UPDATE
    SET amount = excluded.amount, currency = excluded.currency, source = excluded.source, import_id = NULL, updated_at = now()
    WHERE balances.currency = excluded.currency
    RETURNING id
)
INSERT INTO additional_bank_balances (id, space_id, account_id, as_of, amount, currency, source)
SELECT @id::uuid, @space_id::uuid, @account_id::uuid, CAST(CAST(@as_of AS text) AS date),
       CAST(CAST(@amount AS text) AS numeric), @currency::text, @source::text
WHERE NOT EXISTS (SELECT 1 FROM daily)
ON CONFLICT (account_id, as_of, currency) DO UPDATE SET amount = excluded.amount, source = excluded.source, updated_at = now();

-- name: InsertTransaction :execrows
-- A key that exists stays as it is, also as the key that an imported row stands for.
INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, value_date, amount, currency,
    counterparty_name, counterparty_iban, purpose, bank_code, merchant_category_code, raw_payload, key_id,
    title_fallback, title_kind)
SELECT sqlc.arg(id)::uuid, sqlc.arg(space_id)::uuid, sqlc.arg(account_id)::uuid, sqlc.arg(source_key)::text,
    CAST(CAST(sqlc.arg(booking_date) AS text) AS date), CAST(CAST(sqlc.narg('value_date') AS text) AS date),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency)::text, sqlc.arg(counterparty_name)::text,
    sqlc.arg(counterparty_iban)::text, sqlc.arg(purpose)::text, sqlc.arg(bank_code)::text,
    sqlc.arg(merchant_category_code)::text, sqlc.arg(raw_payload)::bytea, sqlc.arg(key_id)::text,
    sqlc.narg(title_fallback)::text, sqlc.arg(title_kind)::text
WHERE NOT EXISTS (
    SELECT 1 FROM transactions t WHERE t.account_id = sqlc.arg(account_id) AND t.matched_key = sqlc.arg(source_key)::text
)
ON CONFLICT (account_id, source_key) DO NOTHING;

-- name: LockAccountSpace :one
-- Held while a batch of rows is written, so the account does not move to another space in between.
SELECT space_id FROM accounts WHERE id = @id FOR UPDATE;

-- name: InsertSyncRun :execrows
INSERT INTO sync_runs (id, user_id, bank_connection_id, scheduled, attended, request_data, request_key_id)
VALUES (@id, @user_id, @bank_connection_id, @scheduled, @attended, sqlc.narg(request_data), sqlc.narg(request_key_id))
ON CONFLICT (bank_connection_id) WHERE state IN ('queued', 'running') DO NOTHING;

-- name: ListRecentRuns :many
SELECT created_at, scheduled, attended, state, error_code, finished_at, retry_at FROM (
(SELECT id, created_at, scheduled, attended, state, error_code, finished_at, retry_at FROM sync_runs r
WHERE r.user_id = @user_id AND r.bank_connection_id = @bank_connection_id AND r.attended = true
ORDER BY created_at DESC, id DESC
LIMIT 1)
UNION ALL
(SELECT id, created_at, scheduled, attended, state, error_code, finished_at, retry_at FROM sync_runs r
WHERE r.user_id = @user_id AND r.bank_connection_id = @bank_connection_id AND r.attended = false
ORDER BY created_at DESC, id DESC
LIMIT @max_rows)
) recent ORDER BY created_at DESC, id DESC LIMIT 5;

-- name: ListIdleConnections :many
-- Without a person: the active connections that had no sync for a while, and whose they are.
SELECT id::uuid AS id, user_id::uuid AS user_id FROM cashflut_idle_connections(@idle_seconds::integer);

-- name: ListLatestRuns :many
SELECT DISTINCT ON (bank_connection_id) bank_connection_id, state, error_code, inserted, finished_at
FROM sync_runs
WHERE user_id = @user_id AND bank_connection_id = ANY(@ids::uuid[])
ORDER BY bank_connection_id, created_at DESC, id DESC
LIMIT 201;

-- name: ClaimSyncRun :one
SELECT id::uuid AS id, user_id::uuid AS user_id FROM cashflut_claim_sync_run(@lease_seconds::integer, true);

-- name: GetSyncRun :one
SELECT bank_connection_id, attended, request_data, request_key_id FROM sync_runs WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: ExtendLease :execrows
UPDATE sync_runs SET lease_expires_at = @lease_expires_at, inserted = inserted + @inserted, updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: EndRunningSyncRun :exec
-- The session the run reads with is replaced or removed, so it writes nothing more. A queued run
-- reads the connection again and stays.
UPDATE sync_runs
SET state = 'failed', error_code = @error_code, request_data = NULL, request_key_id = NULL, lease_expires_at = NULL, finished_at = now(), updated_at = now()
WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id AND state = 'running';

-- name: FinishSyncRun :execrows
-- Only a run that still runs has a result to store.
UPDATE sync_runs
SET state = @state, retry_at = sqlc.narg(retry_at), error_code = @error_code, request_data = NULL, request_key_id = NULL, lease_expires_at = NULL, finished_at = now(), updated_at = now()
WHERE user_id = @user_id AND id = @id AND state = 'running';

-- name: DeleteStaleLinks :exec
-- The accounts a renewed consent no longer names.
DELETE FROM account_links
WHERE user_id = @user_id AND bank_connection_id = @bank_connection_id AND NOT (account_id = ANY(@account_ids::uuid[]));

-- name: DeletePendingOfAccount :exec
DELETE FROM pending_transactions WHERE account_id = @account_id;

-- name: InsertPendingTransaction :exec
INSERT INTO pending_transactions (id, space_id, account_id, entry_date, amount, currency,
    counterparty_name, counterparty_iban, purpose, title_fallback, title_kind)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), CAST(CAST(sqlc.arg(entry_date) AS text) AS date),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency), sqlc.arg(counterparty_name),
    sqlc.arg(counterparty_iban), sqlc.arg(purpose), sqlc.narg(title_fallback), sqlc.arg(title_kind)::text);

-- name: DeletePendingOfConnection :exec
-- The pending rows of the accounts a connection reads, except the kept ones. kept_account_ids is an
-- empty list and never NULL, which would delete nothing.
DELETE FROM pending_transactions p
WHERE p.account_id IN (SELECT l.account_id FROM account_links l
                       WHERE l.user_id = @user_id AND l.bank_connection_id = @bank_connection_id)
  AND NOT (p.account_id = ANY(@kept_account_ids::uuid[]));

-- name: NextUser :one
-- The people in a stable order, for work on the rows of each.
SELECT id FROM users WHERE id > @after ORDER BY id LIMIT 1;

-- name: ListUntitledTransactions :many
-- The bookings of a bank that were stored before their title was, on the accounts a person manages.
SELECT t.id, t.raw_payload, t.key_id, t.amount::text AS amount
FROM transactions t
JOIN accounts a ON a.id = t.account_id
WHERE a.managed_by = @managed_by AND t.title_kind IS NULL AND (t.source = 'bank' OR t.matched_key IS NOT NULL)
  AND t.id > @after
ORDER BY t.id
LIMIT @max_rows;

-- name: SetTitles :execrows
-- An empty fallback means none. A row that got a title or another payload meanwhile keeps it.
UPDATE transactions t
SET title_fallback = NULLIF(n.fallback, ''), title_kind = n.kind, updated_at = now()
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@fallbacks::text[]) AS fallback, unnest(@kinds::text[]) AS kind) AS n
WHERE t.id = n.id AND t.title_kind IS NULL AND (t.source = 'bank' OR t.matched_key IS NOT NULL);

-- name: StoredBankSessions :many
SELECT id, bank_application_id, session_id, key_id FROM bank_connections
WHERE user_id = @user_id AND session_id IS NOT NULL AND id > @after_id ORDER BY id LIMIT 50;

-- name: HasPendingBankSessions :one
SELECT EXISTS (SELECT FROM pending_bank_sessions WHERE user_id = @user_id
    AND (sqlc.narg(application)::uuid IS NULL OR bank_application_id = sqlc.narg(application)));

-- name: ReserveBankSession :one
INSERT INTO pending_bank_sessions (user_id, bank_application_id, bank_connection_id, due_at)
SELECT @user_id, @bank_application_id, @bank_connection_id, clock_timestamp() + interval '2 minutes'
WHERE NOT EXISTS (
    SELECT FROM pending_bank_sessions
    WHERE bank_connection_id = @bank_connection_id AND due_at > clock_timestamp()
      AND (claimed OR (superseded AND session_id IS NULL))
)
RETURNING id;

-- name: ReleaseBankReservation :exec
DELETE FROM pending_bank_sessions WHERE id = @id AND session_id IS NULL AND NOT claimed;

-- name: StageBankSession :execrows
UPDATE pending_bank_sessions SET session_id = @session_id, key_id = @key_id, updated_at = now()
WHERE id = @id AND session_id IS NULL AND NOT claimed AND due_at > clock_timestamp();

-- name: SupersedeBankReservations :exec
-- A response still in flight may name the session about to be ended.
-- It must still be staged for cleanup, but can no longer become active.
UPDATE pending_bank_sessions SET superseded = true, updated_at = now()
WHERE bank_connection_id = @bank_connection_id AND NOT claimed AND NOT superseded;

-- name: ConsumeBankSession :one
DELETE FROM pending_bank_sessions
WHERE id = @id AND NOT claimed AND NOT superseded AND due_at > clock_timestamp() AND session_id IS NOT NULL
RETURNING bank_connection_id, bank_application_id, session_id, key_id;

-- name: RetireBankSession :one
INSERT INTO pending_bank_sessions (user_id, bank_application_id, bank_connection_id, session_id, key_id)
VALUES (@user_id, @bank_application_id, @bank_connection_id, @session_id, @key_id)
RETURNING id;

-- name: ClaimBankSessions :many
SELECT c.id::uuid AS id, c.user_id::uuid AS user_id, c.due_at::timestamptz AS due_at
FROM cashflut_claim_bank_sessions(sqlc.arg(max_rows)::integer) AS c
ORDER BY c.id LIMIT 10;

-- name: ClaimBankSession :one
UPDATE pending_bank_sessions SET claimed = true, due_at = now() + interval '2 minutes', updated_at = now()
WHERE id = @id AND ((NOT claimed AND session_id IS NOT NULL) OR due_at <= now())
RETURNING due_at;

-- name: LockClaimedBankSession :one
SELECT bank_connection_id, bank_application_id, session_id, key_id
FROM pending_bank_sessions WHERE id = @id AND claimed AND due_at = @due_at AND due_at > clock_timestamp()
FOR UPDATE;

-- name: FinishBankClaim :execrows
DELETE FROM pending_bank_sessions WHERE id = @id AND claimed AND due_at = @due_at AND due_at > clock_timestamp();

-- name: RetryBankClaim :exec
UPDATE pending_bank_sessions SET due_at = now(), updated_at = now()
WHERE id = @id AND claimed AND due_at = @due_at AND due_at > clock_timestamp();

-- name: PendingBankSessions :many
SELECT id FROM pending_bank_sessions WHERE user_id = @user_id AND id > @after_id ORDER BY id LIMIT 50;

-- name: AllBankAccountsDisabled :one
SELECT COALESCE(bool_and(NOT a.enabled), false)::boolean AS disabled
FROM account_links l JOIN accounts a ON a.id = l.account_id
WHERE l.user_id = @user_id AND l.bank_connection_id = @bank_connection_id;
