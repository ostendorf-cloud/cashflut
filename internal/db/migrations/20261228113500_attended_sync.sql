-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE sync_runs
    ADD COLUMN attended boolean NOT NULL DEFAULT false,
    ADD COLUMN request_data bytea,
    ADD COLUMN request_key_id text,
    ADD COLUMN retry_at timestamptz,
    ADD CONSTRAINT sync_runs_origin CHECK (NOT (scheduled AND attended)) NOT VALID,
    ADD CONSTRAINT sync_runs_request CHECK (
        (request_data IS NULL AND request_key_id IS NULL) OR
        (attended AND request_data IS NOT NULL AND request_key_id IS NOT NULL)
    ) NOT VALID;
ALTER TABLE sync_runs VALIDATE CONSTRAINT sync_runs_origin;
ALTER TABLE sync_runs VALIDATE CONSTRAINT sync_runs_request;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_idle_connections(p_idle_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.user_id
    FROM public.bank_connections c
    LEFT JOIN LATERAL (
        SELECT r.state, r.created_at, r.error_code FROM public.sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 1
    ) latest ON true
    WHERE c.state = 'active' AND c.deleted_at IS NULL
      AND (latest.state IS NULL
           OR (latest.state IN ('succeeded', 'failed')
               AND (latest.error_code = 'bank_rate_limited' OR latest.created_at <= now() - make_interval(secs => p_idle_seconds))))
    ORDER BY latest.created_at NULLS FIRST, c.id
    LIMIT 100
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_idle_connections(p_idle_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.user_id
    FROM public.bank_connections c
    LEFT JOIN LATERAL (
        SELECT r.state, r.created_at FROM public.sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 1
    ) latest ON true
    WHERE c.state = 'active' AND c.deleted_at IS NULL
      AND (latest.state IS NULL
           OR (latest.state IN ('succeeded', 'failed')
               AND latest.created_at <= now() - make_interval(secs => p_idle_seconds)))
    ORDER BY latest.created_at NULLS FIRST, c.id
    LIMIT 100
$$;
-- +goose StatementEnd
ALTER TABLE sync_runs DROP COLUMN attended, DROP COLUMN request_data, DROP COLUMN request_key_id, DROP COLUMN retry_at;
