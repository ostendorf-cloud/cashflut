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

-- Only workers that can read sealed requests opt into attended work.
CREATE FUNCTION cashflut_claim_sync_run(p_lease_seconds integer, p_include_attended boolean)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.sync_runs r
    SET state = 'running', lease_expires_at = now() + make_interval(secs => p_lease_seconds),
        started_at = COALESCE(r.started_at, now()), updated_at = now()
    WHERE r.id = (
        SELECT q.id FROM public.sync_runs q
        WHERE (p_include_attended OR NOT q.attended)
          AND (q.state = 'queued' OR (q.state = 'running' AND q.lease_expires_at < now()))
        ORDER BY q.created_at, q.id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    )
    RETURNING r.id, r.user_id
$$;
REVOKE ALL ON FUNCTION cashflut_claim_sync_run(integer, boolean) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_claim_sync_run(integer, boolean) TO cashflut_app;

CREATE OR REPLACE FUNCTION cashflut_claim_sync_run(p_lease_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT r.id, r.user_id FROM public.cashflut_claim_sync_run(p_lease_seconds, false) r
$$;

-- Older instances can still cancel a run when replacing a session.
-- +goose StatementBegin
CREATE FUNCTION cashflut_clear_sync_request() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.request_data := NULL;
    NEW.request_key_id := NULL;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER clear_sync_request BEFORE UPDATE OF state ON sync_runs
    FOR EACH ROW WHEN (NEW.state IN ('succeeded', 'failed'))
    EXECUTE FUNCTION cashflut_clear_sync_request();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_idle_connections(p_idle_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.user_id
    FROM public.bank_connections c
    LEFT JOIN LATERAL (
        SELECT r.state, r.created_at, r.error_code, r.finished_at FROM public.sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 1
    ) latest ON true
    -- Apply the waits in scheduledAt before the batch limit. Manual reads can
    -- affect spacing but never consume a slot or replace an unattended refusal.
    LEFT JOIN LATERAL (
        SELECT recent.error_code, recent.finished_at, recent.retry_at,
               count(*) FILTER (WHERE recent.created_at > now() - interval '24 hours') OVER () AS reads,
               count(*) FILTER (WHERE recent.scheduled AND recent.created_at > now() - interval '24 hours') OVER () AS scheduled
        FROM (
            SELECT r.id, r.created_at, r.scheduled, r.error_code, r.finished_at, r.retry_at
            FROM public.sync_runs r
            WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id AND NOT r.attended
            ORDER BY r.created_at DESC, r.id DESC
            LIMIT 4
        ) recent
        ORDER BY recent.created_at DESC, recent.id DESC
        LIMIT 1
    ) unattended ON true
    WHERE c.state = 'active' AND c.deleted_at IS NULL
      AND (latest.state IS NULL
           OR (latest.state IN ('succeeded', 'failed')
               AND ((latest.error_code = 'bank_rate_limited' AND latest.finished_at IS NOT NULL)
                    OR latest.created_at <= now() - make_interval(secs => p_idle_seconds))))
      AND coalesce(unattended.reads, 0) < 4
      AND coalesce(unattended.scheduled, 0) < 3
      AND (unattended.error_code IS DISTINCT FROM 'bank_rate_limited'
           OR unattended.finished_at IS NULL
           OR coalesce(unattended.retry_at, unattended.finished_at + interval '6 hours') <= now())
    ORDER BY latest.created_at NULLS FIRST, c.id
    LIMIT 100
$$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER clear_sync_request ON sync_runs;
DROP FUNCTION cashflut_clear_sync_request();

CREATE OR REPLACE FUNCTION cashflut_claim_sync_run(p_lease_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.sync_runs r
    SET state = 'running', lease_expires_at = now() + make_interval(secs => p_lease_seconds),
        started_at = COALESCE(r.started_at, now()), updated_at = now()
    WHERE r.id = (
        SELECT q.id FROM public.sync_runs q
        WHERE q.state = 'queued' OR (q.state = 'running' AND q.lease_expires_at < now())
        ORDER BY q.created_at, q.id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    )
    RETURNING r.id, r.user_id
$$;
DROP FUNCTION cashflut_claim_sync_run(integer, boolean);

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
