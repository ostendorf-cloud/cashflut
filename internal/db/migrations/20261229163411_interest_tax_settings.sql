-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE interest_tax_settings (
    id uuid PRIMARY KEY,
    space_id uuid NOT NULL UNIQUE REFERENCES spaces(id) ON DELETE CASCADE,
    enabled boolean NOT NULL DEFAULT false,
    rate numeric(7,4) NOT NULL CHECK (rate BETWEEN 0 AND 100),
    annual_allowance numeric(19,2) NOT NULL CHECK (annual_allowance >= 0 AND annual_allowance < 'Infinity'),
    remaining_allowance numeric(19,2) NOT NULL CHECK (remaining_allowance BETWEEN 0 AND annual_allowance),
    remaining_year integer NOT NULL CHECK (remaining_year BETWEEN 1 AND 9999),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE interest_tax_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE interest_tax_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY interest_tax_settings_space ON interest_tax_settings
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE ON interest_tax_settings TO cashflut_app;

-- +goose Down
LOCK TABLE interest_tax_settings IN ACCESS EXCLUSIVE MODE;
SET LOCAL row_security = off;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM interest_tax_settings) THEN
        RAISE EXCEPTION 'Cannot remove interest tax settings';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE interest_tax_settings;
