-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE overview_settings ADD COLUMN household_mode text NOT NULL DEFAULT 'share',
    ADD CONSTRAINT overview_settings_household_mode CHECK (household_mode IN ('share','contributions')) NOT VALID;
ALTER TABLE overview_settings VALIDATE CONSTRAINT overview_settings_household_mode;

-- +goose Down
LOCK TABLE overview_settings IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM overview_settings WHERE household_mode <> 'share') THEN
        RAISE EXCEPTION 'downgrade would remove household counting choices';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE overview_settings DROP COLUMN household_mode;
