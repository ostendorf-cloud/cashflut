-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE bank_applications
    ADD COLUMN name text NOT NULL DEFAULT 'Enable Banking' CHECK (length(btrim(name)) > 0 AND length(name) <= 80),
    DROP CONSTRAINT bank_applications_user_id_provider_key,
    ADD UNIQUE (user_id, provider, application_id);
ALTER TABLE accounts DROP CONSTRAINT accounts_managed_by_external_id_key;
CREATE INDEX accounts_external_idx ON accounts (managed_by, external_id);

-- +goose Down
LOCK TABLE bank_applications, accounts IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM bank_applications WHERE name <> 'Enable Banking') THEN
        RAISE EXCEPTION 'Cannot remove custom access names';
    END IF;
END $$;
-- +goose StatementEnd
DROP INDEX accounts_external_idx;
ALTER TABLE accounts ADD UNIQUE (managed_by, external_id);
ALTER TABLE bank_applications
    DROP CONSTRAINT bank_applications_user_id_provider_application_id_key,
    ADD UNIQUE (user_id, provider),
    DROP COLUMN name;
