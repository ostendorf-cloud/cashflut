-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- An older server writes the settings without naming the column.
ALTER TABLE overview_settings ADD COLUMN include_open boolean NOT NULL DEFAULT true;

-- +goose Down
LOCK TABLE overview_settings IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM overview_settings WHERE NOT include_open) THEN
        RAISE EXCEPTION 'downgrade would remove the choice about open payments';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE overview_settings DROP COLUMN include_open;
