-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE public.pending_bank_sessions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL,
    bank_application_id uuid NOT NULL,
    -- Seal context survives removal of the connection.
    bank_connection_id uuid NOT NULL,
    session_id bytea,
    key_id text,
    superseded boolean NOT NULL DEFAULT false,
    claimed boolean NOT NULL DEFAULT false,
    due_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((session_id IS NULL) = (key_id IS NULL)),
    FOREIGN KEY (user_id, bank_application_id) REFERENCES public.bank_applications(user_id, id) ON DELETE NO ACTION
);
CREATE INDEX pending_bank_sessions_application ON public.pending_bank_sessions(user_id, bank_application_id);
CREATE INDEX pending_bank_sessions_due ON public.pending_bank_sessions(due_at, id);
ALTER TABLE public.pending_bank_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.pending_bank_sessions FORCE ROW LEVEL SECURITY;
CREATE POLICY own_pending_bank_sessions ON public.pending_bank_sessions
    USING (user_id = public.cashflut_current_user()) WITH CHECK (user_id = public.cashflut_current_user());
GRANT SELECT, INSERT, UPDATE, DELETE ON public.pending_bank_sessions TO cashflut_app;

CREATE FUNCTION public.cashflut_claim_bank_sessions(p_limit integer)
RETURNS TABLE (id uuid, user_id uuid, due_at timestamptz)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog
AS $$
    UPDATE public.pending_bank_sessions p
    SET claimed = true, due_at = now() + interval '2 minutes', updated_at = now()
    WHERE p.id IN (
        SELECT q.id FROM public.pending_bank_sessions q WHERE q.due_at <= now()
        ORDER BY q.due_at, q.id LIMIT greatest(0, least(p_limit, 10)) FOR UPDATE SKIP LOCKED
    )
    RETURNING p.id, p.user_id, p.due_at
$$;
REVOKE ALL ON FUNCTION public.cashflut_claim_bank_sessions(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.cashflut_claim_bank_sessions(integer) TO cashflut_app;

-- +goose Down
LOCK TABLE public.pending_bank_sessions IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM public.pending_bank_sessions) THEN
        RAISE EXCEPTION 'bank session cleanup is outstanding';
    END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION public.cashflut_claim_bank_sessions(integer);
DROP TABLE public.pending_bank_sessions;
