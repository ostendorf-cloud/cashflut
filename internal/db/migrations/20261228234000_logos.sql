-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The bank or broker of an account. It is kept here and not read from the connection, which is
-- private to its owner and can be removed.
ALTER TABLE accounts
    ADD COLUMN institution_name text,
    ADD COLUMN institution_country text;
ALTER TABLE accounts
    ADD CONSTRAINT accounts_institution_check CHECK (
        (institution_name IS NULL) = (institution_country IS NULL)
        AND char_length(institution_name) BETWEEN 1 AND 200
        AND institution_country ~ '^[A-Z]{2}$'
    ) NOT VALID;
ALTER TABLE accounts VALIDATE CONSTRAINT accounts_institution_check;

UPDATE accounts a SET institution_name = c.bank_name, institution_country = c.bank_country
FROM account_links l
JOIN bank_connections c ON c.user_id = l.user_id AND c.id = l.bank_connection_id
WHERE l.account_id = a.id AND char_length(c.bank_name) BETWEEN 1 AND 200;

-- One row per bank that the provider lists, also without a logo. No data of a person.
CREATE TABLE bank_logos (
    id           uuid PRIMARY KEY,
    bank_country text NOT NULL CHECK (bank_country ~ '^[A-Z]{2}$'),
    bank_name    text NOT NULL,
    -- NULL when the provider names no usable address.
    source_url   text,
    content      bytea CHECK (octet_length(content) <= 262144),
    content_type text CHECK (content_type = 'image/png'),
    listed_at    timestamptz NOT NULL,
    -- The last attempt, and the last one that worked.
    checked_at   timestamptz,
    fetched_at   timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (bank_country, bank_name),
    CHECK (num_nonnulls(content, content_type, fetched_at) IN (0, 3))
);
REVOKE ALL ON bank_logos FROM cashflut_app;
GRANT SELECT, INSERT, UPDATE ON bank_logos TO cashflut_app;

-- The picture a person uploaded for an account. It follows the account: into another space, and away
-- when it goes.
CREATE TABLE account_pictures (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL,
    account_id   uuid NOT NULL,
    object_key   text NOT NULL UNIQUE,
    key_id       text NOT NULL,
    content_type text NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg')),
    size_bytes   integer NOT NULL CHECK (size_bytes BETWEEN 1 AND 1048576),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, account_id),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
GRANT SELECT, INSERT, UPDATE, DELETE ON account_pictures TO cashflut_app;

ALTER TABLE account_pictures ENABLE ROW LEVEL SECURITY;
ALTER TABLE account_pictures FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON account_pictures USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));

CREATE TRIGGER forget_file AFTER DELETE ON account_pictures FOR EACH ROW EXECUTE FUNCTION cashflut_forget_file();

-- +goose Down
-- Back up before downgrading. The chosen banks and the uploaded pictures are lost.

-- DROP TABLE runs no trigger, so the objects are listed to be deleted here.
DELETE FROM account_pictures;
DROP TABLE account_pictures;
DROP TABLE bank_logos;
ALTER TABLE accounts DROP CONSTRAINT accounts_institution_check;
ALTER TABLE accounts
    DROP COLUMN institution_name,
    DROP COLUMN institution_country;
