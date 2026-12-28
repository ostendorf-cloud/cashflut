-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The access of a person to a depot provider. Only the owner sees it. The row stays after a
-- disconnect, without its secrets.
CREATE TABLE depot_connections (
    id                    uuid PRIMARY KEY,
    user_id               uuid NOT NULL REFERENCES users (id),
    provider              text NOT NULL CHECK (provider IN ('parqet')),
    client_id             text NOT NULL CHECK (client_id ~ '\S' AND length(client_id) <= 200),
    state                 text NOT NULL DEFAULT 'pending'
                          CHECK (state IN ('pending', 'active', 'paused', 'reconnect', 'disconnected')),
    auth_state_hash       bytea UNIQUE,
    auth_state_expires_at timestamptz,
    verifier              bytea,
    verifier_key_id       text,
    tokens                bytea,
    tokens_key_id         text,
    token_expires_at      timestamptz,
    last_attempt_at       timestamptz,
    last_success_at       timestamptz,
    next_due_at           timestamptz,
    -- Nothing is read before this time, because the provider asked for it.
    retry_at              timestamptz,
    failures              integer NOT NULL DEFAULT 0 CHECK (failures >= 0),
    error_code            text CHECK (error_code IN ('provider_unavailable', 'provider_rate_limited', 'provider_unreadable',
                                                     'account_unavailable', 'reconnect_required', 'internal')),
    lease_id              uuid,
    lease_expires_at      timestamptz,
    deleted_at            timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, id),
    CONSTRAINT depot_connections_consent CHECK (
        num_nonnulls(auth_state_hash, auth_state_expires_at, verifier, verifier_key_id) IN (0, 4)),
    CONSTRAINT depot_connections_tokens CHECK (
        (tokens IS NULL) = (tokens_key_id IS NULL) AND (state NOT IN ('active', 'paused') OR tokens IS NOT NULL)),
    CONSTRAINT depot_connections_lease CHECK ((lease_id IS NULL) = (lease_expires_at IS NULL)),
    CONSTRAINT depot_connections_deleted CHECK (
        (deleted_at IS NULL) = (state <> 'disconnected')
        AND (deleted_at IS NULL OR num_nonnulls(auth_state_hash, tokens, lease_id, next_due_at) = 0))
);
CREATE INDEX depot_connections_due_idx ON depot_connections (next_due_at, id) WHERE next_due_at IS NOT NULL;

-- The times in which an account takes its value from a depot. Everybody who sees the account sees
-- them. Which part of which portfolio it is stays private in depot_mappings.
CREATE TABLE depot_links (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL,
    account_id uuid NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('securities', 'clearing', 'savings')),
    currency   text NOT NULL CHECK (currency ~ '^[A-Z]{3}$' AND currency <> 'XXX'),
    started_at timestamptz NOT NULL,
    ended_at   timestamptz CHECK (ended_at >= started_at),
    -- The last read brought no complete value. A complete one clears it.
    failed_at  timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (id, account_id),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX depot_links_account_idx ON depot_links (space_id, account_id);
CREATE INDEX depot_links_start_idx ON depot_links (account_id, started_at DESC);
CREATE UNIQUE INDEX depot_links_active_idx ON depot_links (account_id) WHERE ended_at IS NULL;

-- The part of a portfolio behind an active link. The end of the link deletes the row.
CREATE TABLE depot_mappings (
    id            uuid PRIMARY KEY,
    user_id       uuid NOT NULL REFERENCES users (id),
    connection_id uuid NOT NULL,
    link_id       uuid NOT NULL UNIQUE REFERENCES depot_links (id) ON DELETE CASCADE,
    provider      text NOT NULL CHECK (provider IN ('parqet')),
    portfolio_id  text NOT NULL CHECK (portfolio_id ~ '\S'),
    -- The securities of a portfolio are one part with a fixed name. A cash part has its own ID.
    part_id       text NOT NULL CHECK (part_id ~ '\S'),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    -- Across people too, so that a household never counts one part twice.
    UNIQUE (provider, portfolio_id, part_id),
    FOREIGN KEY (user_id, connection_id) REFERENCES depot_connections (user_id, id) ON DELETE CASCADE
);
CREATE INDEX depot_mappings_connection_idx ON depot_mappings (user_id, connection_id);

CREATE TABLE depot_valuations (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL,
    account_id   uuid NOT NULL,
    link_id      uuid NOT NULL,
    as_of        date NOT NULL,
    currency     text NOT NULL CHECK (currency ~ '^[A-Z]{3}$' AND currency <> 'XXX'),
    availability text NOT NULL CHECK (availability IN ('complete', 'incomplete')),
    amount       numeric(19, 4),
    fetched_at   timestamptz NOT NULL,
    -- When the provider last read the broker, and the oldest price of the positions. NULL is unknown.
    broker_at    timestamptz,
    quoted_at    timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, id),
    -- One snapshot of a link and day counts. A later complete read replaces it.
    UNIQUE (link_id, as_of),
    CHECK ((availability = 'complete') = (amount IS NOT NULL)),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (link_id, account_id) REFERENCES depot_links (id, account_id) ON DELETE CASCADE
);
CREATE INDEX depot_valuations_space_idx ON depot_valuations (space_id, account_id);
CREATE INDEX depot_valuations_link_idx ON depot_valuations (link_id, account_id);
CREATE INDEX depot_valuations_day_idx ON depot_valuations (account_id, currency, as_of DESC);

CREATE TABLE depot_positions (
    id             uuid PRIMARY KEY,
    space_id       uuid NOT NULL,
    valuation_id   uuid NOT NULL,
    holding_id     text NOT NULL CHECK (holding_id ~ '\S'),
    name           text NOT NULL DEFAULT '',
    isin           text,
    -- The currency of the amounts, and the one of the price before the provider converted it.
    currency       text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    quote_currency text,
    shares         numeric,
    purchase_price numeric,
    current_price  numeric,
    value          numeric NOT NULL,
    gain           numeric,
    quoted_at      timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (valuation_id, holding_id),
    FOREIGN KEY (space_id, valuation_id) REFERENCES depot_valuations (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX depot_positions_valuation_idx ON depot_positions (space_id, valuation_id);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['depot_connections', 'depot_mappings'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY owner ON %I USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user())',
            t);
    END LOOP;
    FOREACH t IN ARRAY ARRAY['depot_links', 'depot_valuations', 'depot_positions'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY member ON %I USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()))',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

GRANT SELECT, INSERT, UPDATE, DELETE ON depot_connections, depot_mappings, depot_positions TO cashflut_app;
GRANT SELECT, INSERT, UPDATE ON depot_links, depot_valuations TO cashflut_app;
-- The default privileges give this. Links and valuations are history: they go only with their account.
REVOKE DELETE ON depot_links, depot_valuations FROM cashflut_app;

-- The worker knows no person before it has work. It learns only the connection and its person.
CREATE FUNCTION cashflut_claim_depot_connection(p_now timestamptz, p_lease_seconds integer, p_lease_id uuid)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.depot_connections c
    SET lease_id = p_lease_id, lease_expires_at = p_now + make_interval(secs => p_lease_seconds), updated_at = now()
    WHERE c.id = (
        SELECT d.id FROM public.depot_connections d
        WHERE d.next_due_at <= p_now AND d.state IN ('active', 'paused')
          AND (d.lease_expires_at IS NULL OR d.lease_expires_at <= p_now)
          AND (d.retry_at IS NULL OR d.retry_at <= p_now)
        ORDER BY d.next_due_at, d.id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    )
    RETURNING c.id, c.user_id
$$;
REVOKE ALL ON FUNCTION cashflut_claim_depot_connection(timestamptz, integer, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_claim_depot_connection(timestamptz, integer, uuid) TO cashflut_app;

-- written_at tells a balance from before a link apart from one of the same day after it.
CREATE OR REPLACE VIEW balance_history WITH (security_invoker = true) AS
SELECT DISTINCT ON (account_id, as_of, currency) account_id, as_of, currency, amount, source, updated_at AS written_at
FROM (
    SELECT account_id, as_of, currency, amount, source, updated_at, true AS original FROM balances
    UNION ALL
    SELECT account_id, as_of, currency, amount, source, updated_at, false FROM additional_bank_balances
) snapshots
ORDER BY account_id, as_of, currency, updated_at DESC, original DESC;

-- The one rule for where the value of an account on a day starts. While a link covers the day, only
-- its latest complete snapshot up to that day counts, and without one the value is not known. After
-- the end of a link the last snapshot stands until a later balance replaces it. Bookings count from
-- the day after booked_until, and never while a link covers the day.
-- It has the rights of its caller, so row-level security binds it.
CREATE FUNCTION cashflut_account_value(p_account_id uuid, p_currency text, p_day date)
RETURNS TABLE (
    from_depot boolean, covered boolean, amount numeric, as_of date, booked_until date, valuation_id uuid,
    fetched_at timestamptz, broker_at timestamptz, quoted_at timestamptz, failed boolean, failed_now boolean, source text
)
LANGUAGE sql STABLE
AS $$
    WITH link AS (
        SELECT l.id, l.ended_at, (l.ended_at AT TIME ZONE 'UTC')::date AS ended_on, l.failed_at,
               (l.ended_at IS NULL OR p_day < (l.ended_at AT TIME ZONE 'UTC')::date) AS covered
        FROM depot_links l
        WHERE l.account_id = p_account_id AND l.currency = p_currency AND (l.started_at AT TIME ZONE 'UTC')::date <= p_day
        ORDER BY l.started_at DESC, l.id DESC
        LIMIT 1
    ), snapshot AS (
        SELECT v.id, v.amount, v.as_of, v.fetched_at, v.broker_at, v.quoted_at
        FROM link JOIN depot_valuations v ON v.account_id = p_account_id AND v.currency = p_currency
        WHERE v.as_of <= p_day AND v.availability = 'complete' AND (NOT link.covered OR v.link_id = link.id)
        ORDER BY v.as_of DESC, v.fetched_at DESC
        LIMIT 1
    ), stored AS (
        SELECT h.amount, h.as_of, h.written_at, h.source FROM balance_history h
        WHERE h.account_id = p_account_id AND h.currency = p_currency AND h.as_of <= p_day
          AND NOT EXISTS (SELECT 1 FROM link WHERE link.covered)
        ORDER BY h.as_of DESC
        LIMIT 1
    ), chosen AS (
        SELECT COALESCE(link.covered, false) AS covered, link.ended_on, link.failed_at, link.id AS link_id,
               COALESCE(link.covered OR (snapshot.id IS NOT NULL AND (stored.as_of IS NULL OR stored.as_of < snapshot.as_of
                   OR (stored.as_of = snapshot.as_of AND stored.written_at < link.ended_at))), false) AS from_depot
        FROM (SELECT 1) one LEFT JOIN link ON true LEFT JOIN snapshot ON true LEFT JOIN stored ON true
    )
    SELECT c.from_depot, c.covered,
           CASE WHEN c.from_depot THEN s.amount ELSE b.amount END,
           CASE WHEN c.from_depot THEN s.as_of ELSE b.as_of END,
           CASE WHEN c.from_depot THEN GREATEST(s.as_of, c.ended_on) ELSE b.as_of END,
           CASE WHEN c.from_depot THEN s.id END, CASE WHEN c.from_depot THEN s.fetched_at END,
           CASE WHEN c.from_depot THEN s.broker_at END, CASE WHEN c.from_depot THEN s.quoted_at END,
           c.covered AND EXISTS (
               SELECT 1 FROM depot_valuations v
               WHERE v.link_id = c.link_id AND v.availability = 'incomplete' AND v.as_of <= p_day
                 AND (s.as_of IS NULL OR v.as_of > s.as_of)),
           c.covered AND c.failed_at IS NOT NULL,
           -- Where a stored balance comes from. A value of a depot has none.
           CASE WHEN NOT c.from_depot THEN b.source END
    FROM chosen c LEFT JOIN snapshot s ON true LEFT JOIN stored b ON true
$$;
REVOKE ALL ON FUNCTION cashflut_account_value(uuid, text, date) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_account_value(uuid, text, date) TO cashflut_app;

-- +goose Down
LOCK TABLE depot_connections, depot_links, depot_mappings, depot_valuations, depot_positions IN ACCESS EXCLUSIVE MODE;
SET LOCAL row_security = off;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM depot_connections) OR EXISTS (SELECT 1 FROM depot_links) THEN
        RAISE EXCEPTION 'Cannot remove depot connections and their history';
    END IF;
END
$$;
-- +goose StatementEnd
DROP FUNCTION cashflut_account_value(uuid, text, date);
DROP FUNCTION cashflut_claim_depot_connection(timestamptz, integer, uuid);
DROP TABLE depot_positions, depot_valuations, depot_mappings, depot_links, depot_connections;

DROP VIEW account_currencies, balance_history;
CREATE VIEW balance_history WITH (security_invoker = true) AS
SELECT DISTINCT ON (account_id, as_of, currency) account_id, as_of, currency, amount, source
FROM (
    SELECT account_id, as_of, currency, amount, source, updated_at, true AS original FROM balances
    UNION ALL
    SELECT account_id, as_of, currency, amount, source, updated_at, false FROM additional_bank_balances
) snapshots
ORDER BY account_id, as_of, currency, updated_at DESC, original DESC;

-- A balance entered by hand or taken from a booking tells about its own currency only, so the other
-- booking currencies stay available for entry.
-- Bank, import and legacy snapshots still determine the group as before.
CREATE VIEW account_currencies WITH (security_invoker = true) AS
WITH stored AS (
    SELECT account_id, currency, bool_or(source IS NULL OR source NOT IN ('manual', 'transaction')) AS authoritative
    FROM balance_history WHERE currency <> 'XXX'
    GROUP BY account_id, currency
), units AS (
    SELECT account_id, currency FROM stored
    UNION
    SELECT t.account_id, t.currency FROM transactions t
    WHERE t.currency <> 'XXX' AND NOT EXISTS (SELECT 1 FROM stored h WHERE h.account_id = t.account_id AND h.authoritative)
)
SELECT a.id AS account_id, COALESCE(u.currency, NULLIF(NULLIF(a.currency, 'XXX'), ''), 'EUR')::text AS currency
FROM accounts a LEFT JOIN units u ON u.account_id = a.id AND a.currency IN ('', 'XXX');
GRANT SELECT ON balance_history, account_currencies TO cashflut_app;
