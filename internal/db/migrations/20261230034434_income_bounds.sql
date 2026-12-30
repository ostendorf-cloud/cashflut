-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE recurring_incomes ADD COLUMN starts_on date, ADD COLUMN ends_on date,
    ADD CONSTRAINT income_bounds CHECK (starts_on <= ends_on);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM recurring_incomes WHERE starts_on IS NOT NULL OR ends_on IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot remove populated income dates';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE recurring_incomes DROP COLUMN starts_on, DROP COLUMN ends_on;
