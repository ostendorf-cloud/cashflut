-- SPDX-License-Identifier: Elastic-2.0

-- name: ListDepotConnections :many
SELECT id, provider, client_id, state, error_code, last_attempt_at, last_success_at, next_due_at, retry_at,
       auth_state_expires_at, lease_expires_at, created_at
FROM depot_connections
WHERE user_id = sqlc.arg(user_id) AND deleted_at IS NULL
  AND (sqlc.narg('id')::uuid IS NULL OR id = sqlc.narg('id'))
  AND (sqlc.narg(after_id)::uuid IS NULL OR id > sqlc.narg(after_id))
ORDER BY id
LIMIT @max_rows::int;

-- name: InsertDepotConnection :exec
INSERT INTO depot_connections (id, user_id, provider, client_id) VALUES (@id, @user_id, @provider, @client_id);

-- name: LockDepotConnection :one
SELECT id, client_id, state, tokens, tokens_key_id, token_expires_at, retry_at, failures, next_due_at,
       error_code, last_attempt_at, lease_id, lease_expires_at
FROM depot_connections
WHERE user_id = @user_id AND id = @id AND deleted_at IS NULL
FOR UPDATE;

-- name: SetDepotConsent :exec
UPDATE depot_connections
SET auth_state_hash = @auth_state_hash, auth_state_expires_at = @auth_state_expires_at,
    verifier = @verifier, verifier_key_id = @verifier_key_id, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: TakeDepotConsent :one
-- A state works once.
WITH found AS (
    SELECT c.id, c.client_id, c.auth_state_expires_at, c.verifier, c.verifier_key_id FROM depot_connections c
    WHERE c.user_id = @user_id AND c.auth_state_hash = @auth_state_hash AND c.deleted_at IS NULL
    FOR UPDATE
)
UPDATE depot_connections b
SET auth_state_hash = NULL, auth_state_expires_at = NULL, verifier = NULL, verifier_key_id = NULL, updated_at = now()
FROM found
WHERE b.id = found.id
RETURNING b.id, found.client_id, found.auth_state_expires_at, found.verifier, found.verifier_key_id;

-- name: ActivateDepotConnection :execrows
-- A new consent ends the read that still runs with the old tokens: it no longer holds the lease.
UPDATE depot_connections
SET state = 'active', tokens = @tokens, tokens_key_id = @tokens_key_id, token_expires_at = @token_expires_at,
    next_due_at = @next_due_at, retry_at = NULL, failures = 0, error_code = NULL,
    lease_id = NULL, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND deleted_at IS NULL;

-- name: ClaimDueDepotConnection :one
SELECT id::uuid AS id, user_id::uuid AS user_id
FROM cashflut_claim_depot_connection(@now::timestamptz, @lease_seconds::integer, @lease_id::uuid);

-- name: TakeDepotLease :exec
UPDATE depot_connections SET lease_id = @lease_id, lease_expires_at = @lease_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id AND deleted_at IS NULL;

-- name: ReleaseDepotLease :exec
UPDATE depot_connections SET lease_id = NULL, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND lease_id = @lease_id;

-- name: StoreDepotTokens :execrows
UPDATE depot_connections
SET tokens = @tokens, tokens_key_id = @tokens_key_id, token_expires_at = @token_expires_at, updated_at = now()
WHERE user_id = @user_id AND id = @id AND lease_id = @lease_id AND deleted_at IS NULL;

-- name: QueueDepotRead :exec
UPDATE depot_connections SET next_due_at = @next_due_at, updated_at = now() WHERE user_id = @user_id AND id = @id;

-- name: FinishDepotRead :execrows
-- Only the holder of the lease has a result to store. Without tokens the state asks for a new consent.
UPDATE depot_connections
SET state = @state, error_code = sqlc.narg('error_code'), failures = @failures, last_attempt_at = @last_attempt_at,
    last_success_at = COALESCE(sqlc.narg('last_success_at'), last_success_at),
    next_due_at = sqlc.narg('next_due_at'), retry_at = sqlc.narg('retry_at'),
    tokens = CASE WHEN @state::text = 'reconnect' THEN NULL ELSE tokens END,
    tokens_key_id = CASE WHEN @state::text = 'reconnect' THEN NULL ELSE tokens_key_id END,
    token_expires_at = CASE WHEN @state::text = 'reconnect' THEN NULL ELSE token_expires_at END,
    lease_id = NULL, lease_expires_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = @id AND lease_id = @lease_id AND deleted_at IS NULL;

-- name: RemoveDepotConnection :exec
UPDATE depot_connections
SET state = 'disconnected', auth_state_hash = NULL, auth_state_expires_at = NULL, verifier = NULL, verifier_key_id = NULL,
    tokens = NULL, tokens_key_id = NULL, token_expires_at = NULL, lease_id = NULL, lease_expires_at = NULL,
    next_due_at = NULL, retry_at = NULL, error_code = NULL, deleted_at = @deleted_at, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: DeleteDepotConnectionsOfUser :exec
DELETE FROM depot_connections WHERE user_id = @user_id;

-- name: ListDepotMappings :many
SELECT a.enabled, m.portfolio_name, m.connection_id, m.link_id, m.portfolio_id, m.part_id, l.account_id, a.name AS account_name, a.managed_by, a.space_id,
       l.kind, l.currency, l.started_at, l.failed_at
FROM depot_mappings m
JOIN depot_links l ON l.id = m.link_id
JOIN accounts a ON a.id = l.account_id
WHERE m.user_id = sqlc.arg(user_id) AND l.ended_at IS NULL
  AND (sqlc.narg('connection_id')::uuid IS NULL OR m.connection_id = sqlc.narg('connection_id'))
  AND (sqlc.narg(ids)::uuid[] IS NULL OR m.connection_id = ANY(sqlc.narg(ids)::uuid[]))
  AND (sqlc.narg(after_id)::uuid IS NULL OR l.account_id > sqlc.narg(after_id))
ORDER BY l.account_id LIMIT 200;

-- name: CanReadPortfolio :one
SELECT COALESCE(bool_or(a.enabled), true)::boolean AS readable
FROM depot_mappings m
JOIN depot_links l ON l.id = m.link_id
JOIN accounts a ON a.id = l.account_id
WHERE m.user_id = @user_id AND m.connection_id = @connection_id AND l.ended_at IS NULL
  AND m.portfolio_id = @portfolio_id;

-- name: IsDepotLinked :one
SELECT EXISTS (SELECT 1 FROM depot_links WHERE account_id = @account_id AND ended_at IS NULL);

-- name: GetActiveDepotLink :one
SELECT id, kind, currency FROM depot_links WHERE account_id = @account_id AND ended_at IS NULL;

-- name: InsertDepotLink :exec
INSERT INTO depot_links (id, space_id, account_id, kind, currency, started_at)
VALUES (@id, @space_id, @account_id, @kind, @currency, @started_at);

-- name: InsertDepotMapping :execrows
INSERT INTO depot_mappings (id, user_id, connection_id, link_id, provider, portfolio_id, part_id)
VALUES (@id, @user_id, @connection_id, @link_id, @provider, @portfolio_id, @part_id)
ON CONFLICT (provider, portfolio_id, part_id) DO NOTHING;

-- name: LabelDepotPortfolio :exec
UPDATE depot_mappings SET portfolio_name = @portfolio_name, updated_at = now()
WHERE user_id = @user_id AND connection_id = @connection_id AND portfolio_id = @portfolio_id
  AND portfolio_name IS DISTINCT FROM @portfolio_name;

-- name: EndDepotLink :exec
-- The interval stays, so that the past keeps its values.
UPDATE depot_links SET ended_at = GREATEST(@ended_at::timestamptz, started_at), failed_at = NULL, updated_at = now()
WHERE id = @id AND ended_at IS NULL;

-- name: DeleteDepotMapping :exec
DELETE FROM depot_mappings WHERE user_id = @user_id AND link_id = @link_id;

-- name: SetDepotLinkFailed :exec
UPDATE depot_links SET failed_at = sqlc.narg('failed_at'), updated_at = now() WHERE id = ANY(@ids::uuid[]) AND ended_at IS NULL;

-- name: UpsertDepotValuation :one
-- The newer complete read of a day wins. No row comes back when a newer one is stored.
INSERT INTO depot_valuations AS v (id, space_id, account_id, link_id, as_of, currency, availability, amount, fetched_at, broker_at, quoted_at)
VALUES (@id, @space_id, @account_id, @link_id, CAST(CAST(@as_of AS text) AS date), @currency, 'complete',
    CAST(CAST(@amount AS text) AS numeric), @fetched_at, sqlc.narg('broker_at'), sqlc.narg('quoted_at'))
ON CONFLICT (link_id, as_of) DO UPDATE
SET availability = 'complete', amount = excluded.amount, fetched_at = excluded.fetched_at,
    broker_at = excluded.broker_at, quoted_at = excluded.quoted_at, updated_at = now()
WHERE v.availability = 'incomplete' OR v.fetched_at <= excluded.fetched_at
RETURNING v.id;

-- name: InsertIncompleteDepotValuation :exec
-- Keeps a complete snapshot of the same day.
INSERT INTO depot_valuations AS v (id, space_id, account_id, link_id, as_of, currency, availability, fetched_at)
SELECT uuidv7(), l.space_id, l.account_id, l.id, CAST(CAST(@as_of AS text) AS date), l.currency, 'incomplete', @fetched_at
FROM depot_links l WHERE l.id = ANY(@link_ids::uuid[]) AND l.ended_at IS NULL
ON CONFLICT (link_id, as_of) DO UPDATE SET fetched_at = excluded.fetched_at, updated_at = now()
WHERE v.availability = 'incomplete';

-- name: DeleteDepotPositions :exec
DELETE FROM depot_positions WHERE valuation_id = @valuation_id;

-- name: InsertDepotPositions :batchexec
INSERT INTO depot_positions (id, space_id, valuation_id, holding_id, name, isin, currency, quote_currency, shares,
    purchase_price, current_price, value, gain, quoted_at)
VALUES (@id, @space_id, @valuation_id, @holding_id, @name, sqlc.narg('isin'), @currency, sqlc.narg('quote_currency'),
    CAST(CAST(sqlc.narg('shares') AS text) AS numeric), CAST(CAST(sqlc.narg('purchase_price') AS text) AS numeric),
    CAST(CAST(sqlc.narg('current_price') AS text) AS numeric), CAST(CAST(sqlc.arg(value) AS text) AS numeric),
    CAST(CAST(sqlc.narg('gain') AS text) AS numeric), sqlc.narg('quoted_at'));

-- name: ListDepotPositions :many
-- The positions of one valuation, the largest first.
SELECT id, holding_id, name, isin, currency, quote_currency, COALESCE(shares::text, '')::text AS shares,
       COALESCE(purchase_price::text, '')::text AS purchase_price, COALESCE(current_price::text, '')::text AS current_price,
       value::text AS value, COALESCE(gain::text, '')::text AS gain, quoted_at
FROM depot_positions
WHERE valuation_id = @valuation_id
ORDER BY depot_positions.value DESC, id
LIMIT 2000;

-- name: CreatePortfolioAccount :exec
INSERT INTO accounts (id, space_id, managed_by, name, kind, currency, institution_name, institution_country)
VALUES (@id, @space_id, @managed_by, @name, @kind, @currency, @institution_name, @institution_country);

-- name: FillPortfolioInstitution :exec
UPDATE accounts a
SET institution_name = @institution_name, institution_country = @institution_country
WHERE a.id = @account_id AND a.enabled AND a.institution_name IS NULL AND a.institution_country IS NULL
  AND EXISTS (SELECT 1 FROM depot_links l WHERE l.id = @link_id AND l.account_id = a.id AND l.ended_at IS NULL);
