-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE household_people (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL,
    kind text NOT NULL DEFAULT 'household' CHECK (kind = 'household'),
    name text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 100),
    color text CHECK (color IN ('blue', 'green', 'red', 'orange')),
    user_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, id),
    UNIQUE (space_id, user_id),
    FOREIGN KEY (space_id, kind) REFERENCES spaces (id, kind) ON DELETE CASCADE,
    FOREIGN KEY (space_id, user_id) REFERENCES space_members (space_id, user_id) ON DELETE CASCADE
);
CREATE INDEX household_people_space_idx ON household_people (space_id, kind);

CREATE TABLE household_person_ibans (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL,
    person_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    iban text NOT NULL CHECK (iban ~ '^[A-Z0-9]+$'),
    UNIQUE (space_id, iban),
    FOREIGN KEY (space_id, person_id) REFERENCES household_people (space_id, id) ON DELETE CASCADE
);
CREATE INDEX household_person_ibans_person_idx ON household_person_ibans (space_id, person_id);

CREATE TABLE household_person_shares (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL,
    person_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    account_id uuid NOT NULL,
    percent numeric(5,2) NOT NULL CHECK (percent BETWEEN 0 AND 100),
    UNIQUE (space_id, account_id, person_id),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON DELETE CASCADE,
    FOREIGN KEY (space_id, person_id) REFERENCES household_people (space_id, id) ON DELETE CASCADE
);
CREATE INDEX household_person_shares_person_idx ON household_person_shares (space_id, person_id);

CREATE TABLE household_person_pictures (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL,
    person_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    object_key text NOT NULL UNIQUE,
    key_id text NOT NULL,
    content_type text NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg')),
    size_bytes integer NOT NULL CHECK (size_bytes BETWEEN 1 AND 1048576),
    UNIQUE (space_id, person_id),
    FOREIGN KEY (space_id, person_id) REFERENCES household_people (space_id, id) ON DELETE CASCADE
);

CREATE TRIGGER forget_file AFTER DELETE ON household_person_pictures FOR EACH ROW EXECUTE FUNCTION cashflut_forget_file();

ALTER TABLE household_people ENABLE ROW LEVEL SECURITY;
ALTER TABLE household_people FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON household_people
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON household_people TO cashflut_app;

ALTER TABLE household_person_ibans ENABLE ROW LEVEL SECURITY;
ALTER TABLE household_person_ibans FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON household_person_ibans
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON household_person_ibans TO cashflut_app;

ALTER TABLE household_person_shares ENABLE ROW LEVEL SECURITY;
ALTER TABLE household_person_shares FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON household_person_shares
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON household_person_shares TO cashflut_app;

ALTER TABLE household_person_pictures ENABLE ROW LEVEL SECURITY;
ALTER TABLE household_person_pictures FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON household_person_pictures
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON household_person_pictures TO cashflut_app;

ALTER TABLE transactions ADD COLUMN withhold_text boolean NOT NULL DEFAULT false;
ALTER TABLE categories ADD COLUMN withhold_text boolean NOT NULL DEFAULT false;
ALTER TABLE contracts ADD COLUMN withhold_text boolean NOT NULL DEFAULT false;
ALTER TABLE conversation_questions ADD COLUMN withhold_text boolean NOT NULL DEFAULT false;

-- +goose StatementBegin
CREATE FUNCTION cashflut_withhold_household_text() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
    affected uuid[];
    members uuid[];
BEGIN
    IF TG_TABLE_NAME = 'space_members' THEN
        IF OLD.kind <> 'household' OR NOT EXISTS (
            SELECT FROM public.household_people WHERE space_id = OLD.space_id
        ) THEN
            RETURN OLD;
        END IF;
        members := ARRAY[OLD.user_id];
    ELSE
        SELECT array_agg(user_id) INTO members FROM public.space_members WHERE space_id = OLD.space_id;
    END IF;
    SELECT array_agg(space_id) INTO affected FROM public.space_members
    WHERE kind = 'personal' AND user_id = ANY(members);
    IF TG_TABLE_NAME = 'household_people' THEN
        affected := array_append(affected, OLD.space_id);
    END IF;
    UPDATE public.transactions SET withhold_text = true, updated_at = now()
        WHERE space_id = ANY(affected) AND NOT withhold_text;
    UPDATE public.contracts SET withhold_text = true, updated_at = now()
        WHERE space_id = ANY(affected) AND NOT withhold_text;
    UPDATE public.categories SET withhold_text = true, updated_at = now()
        WHERE space_id = ANY(affected) AND name IS NOT NULL AND NOT withhold_text;
    UPDATE public.conversation_questions SET withhold_text = true, updated_at = now()
        WHERE user_id = ANY(members) AND NOT withhold_text;
    RETURN OLD;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_withhold_household_text() FROM PUBLIC;
CREATE TRIGGER withhold_on_leave BEFORE DELETE ON space_members
    FOR EACH ROW EXECUTE FUNCTION cashflut_withhold_household_text();
CREATE TRIGGER withhold_on_removal BEFORE DELETE ON household_people
    FOR EACH ROW EXECUTE FUNCTION cashflut_withhold_household_text();
CREATE TRIGGER withhold_on_rename AFTER UPDATE OF name ON household_people
    FOR EACH ROW WHEN (OLD.name IS DISTINCT FROM NEW.name) EXECUTE FUNCTION cashflut_withhold_household_text();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM household_people)
        OR EXISTS (SELECT FROM transactions WHERE withhold_text)
        OR EXISTS (SELECT FROM categories WHERE withhold_text)
        OR EXISTS (SELECT FROM contracts WHERE withhold_text)
        OR EXISTS (SELECT FROM conversation_questions WHERE withhold_text)
    THEN
        RAISE EXCEPTION 'downgrade would remove household entries';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TRIGGER withhold_on_leave ON space_members;
DROP TRIGGER withhold_on_removal ON household_people;
DROP TRIGGER withhold_on_rename ON household_people;
DROP FUNCTION cashflut_withhold_household_text();
ALTER TABLE transactions DROP COLUMN withhold_text;
ALTER TABLE categories DROP COLUMN withhold_text;
ALTER TABLE contracts DROP COLUMN withhold_text;
ALTER TABLE conversation_questions DROP COLUMN withhold_text;
DROP TABLE household_person_pictures, household_person_shares, household_person_ibans;
DROP TABLE household_people;
