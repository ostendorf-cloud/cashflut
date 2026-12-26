-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The kinds a person adds to the fixed ones.
CREATE TABLE tax_kinds (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    name       text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 60),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, id)
);
CREATE UNIQUE INDEX tax_kinds_name_idx ON tax_kinds (user_id, lower(name));

-- What a person marked for their tax return. Only that person sees it. The last four columns before
-- the times are the booking as it was at the mark: they serve when the person no longer sees the
-- transaction.
CREATE TABLE tax_marks (
    id                uuid PRIMARY KEY,
    user_id           uuid NOT NULL REFERENCES users (id),
    transaction_id    uuid NOT NULL REFERENCES transactions (id) ON DELETE CASCADE,
    kind_key          text CHECK (kind_key IN ('work', 'home', 'insurance', 'health', 'donations', 'childcare', 'other')),
    kind_id           uuid,
    note              text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    -- Null follows the booking date.
    tax_year          integer CHECK (tax_year BETWEEN 1990 AND 2100),
    booking_date      date NOT NULL,
    amount            numeric(19, 4) NOT NULL,
    currency          text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    counterparty_name text NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(kind_key, kind_id) = 1),
    UNIQUE (user_id, id),
    UNIQUE (user_id, transaction_id),
    FOREIGN KEY (user_id, kind_id) REFERENCES tax_kinds (user_id, id)
);
CREATE INDEX tax_marks_transaction_idx ON tax_marks (transaction_id);
CREATE INDEX tax_marks_kind_idx ON tax_marks (user_id, kind_id);

CREATE TABLE tax_receipts (
    id           uuid PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users (id),
    tax_mark_id  uuid NOT NULL,
    object_key   text NOT NULL UNIQUE,
    key_id       text NOT NULL,
    name         text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 200),
    content_type text NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    size_bytes   integer NOT NULL CHECK (size_bytes BETWEEN 1 AND 10485760),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, tax_mark_id) REFERENCES tax_marks (user_id, id) ON DELETE CASCADE
);
CREATE INDEX tax_receipts_mark_idx ON tax_receipts (user_id, tax_mark_id);

-- Objects of the file store that nothing refers to. It names no person, so that it outlives the
-- deletion of one. A reserved object is being uploaded.
CREATE TABLE file_deletions (
    id         uuid PRIMARY KEY,
    object_key text NOT NULL UNIQUE,
    state      text NOT NULL CHECK (state IN ('reserved', 'due')),
    due_at     timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX file_deletions_due_idx ON file_deletions (due_at);

ALTER TABLE file_deletions ENABLE ROW LEVEL SECURITY;
ALTER TABLE file_deletions FORCE ROW LEVEL SECURITY;
CREATE POLICY nobody ON file_deletions USING (false) WITH CHECK (false);
REVOKE ALL ON file_deletions FROM cashflut_app;

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['tax_kinds', 'tax_marks', 'tax_receipts'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY owner ON %I USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user())',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- For every table with an object_key.
-- +goose StatementBegin
CREATE FUNCTION cashflut_forget_file() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    INSERT INTO public.file_deletions (id, object_key, state, due_at)
    VALUES (gen_random_uuid(), OLD.object_key, 'due', now());
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER forget_file AFTER DELETE ON tax_receipts FOR EACH ROW EXECUTE FUNCTION cashflut_forget_file();

CREATE FUNCTION cashflut_reserve_file(p_id uuid, p_object_key text) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    INSERT INTO public.file_deletions (id, object_key, state, due_at)
    VALUES (p_id, p_object_key, 'reserved', now() + interval '1 hour')
$$;

-- +goose StatementBegin
CREATE FUNCTION cashflut_keep_file(p_object_key text) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    DELETE FROM public.file_deletions WHERE object_key = p_object_key AND state = 'reserved';
    RETURN FOUND;
END
$$;
-- +goose StatementEnd

CREATE FUNCTION cashflut_claim_file_deletions(p_retry_seconds integer, p_limit integer)
RETURNS TABLE (id uuid, object_key text)
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    UPDATE public.file_deletions f
    SET state = 'due', due_at = now() + make_interval(secs => p_retry_seconds), updated_at = now()
    WHERE f.id IN (
        SELECT q.id FROM public.file_deletions q WHERE q.due_at <= now()
        ORDER BY q.due_at, q.id LIMIT p_limit FOR UPDATE SKIP LOCKED
    )
    RETURNING f.id, f.object_key
$$;

CREATE FUNCTION cashflut_finish_file_deletion(p_id uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$ DELETE FROM public.file_deletions WHERE id = p_id AND state = 'due' $$;

-- How many marks and receipts of everybody go with rows of accounts that the current person
-- manages: of one transaction, one import, one account, or of all with three nulls. It says not whose
-- they are.
CREATE FUNCTION cashflut_count_tax_marks(p_account_id uuid, p_import_id uuid, p_transaction_id uuid)
RETURNS TABLE (marks bigint, receipts bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT count(DISTINCT m.id), count(r.id)
    FROM public.tax_marks m
    JOIN public.transactions t ON t.id = m.transaction_id
    JOIN public.accounts a ON a.id = t.account_id
    LEFT JOIN public.tax_receipts r ON r.tax_mark_id = m.id
    WHERE (a.managed_by = public.cashflut_current_user()
           OR (num_nonnulls(p_account_id, p_import_id, p_transaction_id) = 0 AND m.user_id = public.cashflut_current_user()))
      AND (p_account_id IS NULL OR t.account_id = p_account_id)
      -- A row that the bank confirmed stays when the import is taken back.
      AND (p_import_id IS NULL OR (t.import_id = p_import_id AND t.matched_key IS NULL))
      AND (p_transaction_id IS NULL OR t.id = p_transaction_id)
$$;

-- +goose StatementBegin
DO $$
DECLARE
    f text;
BEGIN
    FOREACH f IN ARRAY ARRAY[
        'cashflut_forget_file()', 'cashflut_reserve_file(uuid, text)', 'cashflut_keep_file(text)',
        'cashflut_claim_file_deletions(integer, integer)', 'cashflut_finish_file_deletion(uuid)',
        'cashflut_count_tax_marks(uuid, uuid, uuid)'
    ] LOOP
        EXECUTE format('REVOKE ALL ON FUNCTION %s FROM PUBLIC', f);
    END LOOP;
    FOREACH f IN ARRAY ARRAY[
        'cashflut_reserve_file(uuid, text)', 'cashflut_keep_file(text)',
        'cashflut_claim_file_deletions(integer, integer)', 'cashflut_finish_file_deletion(uuid)',
        'cashflut_count_tax_marks(uuid, uuid, uuid)'
    ] LOOP
        EXECUTE format('GRANT EXECUTE ON FUNCTION %s TO cashflut_app', f);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down

DROP TABLE tax_receipts, tax_marks, tax_kinds, file_deletions;
DROP FUNCTION cashflut_count_tax_marks(uuid, uuid, uuid);
DROP FUNCTION cashflut_finish_file_deletion(uuid);
DROP FUNCTION cashflut_claim_file_deletions(integer, integer);
DROP FUNCTION cashflut_keep_file(text);
DROP FUNCTION cashflut_reserve_file(uuid, text);
DROP FUNCTION cashflut_forget_file();
