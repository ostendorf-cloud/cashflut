-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE account_arrangement_settings (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 0),
    settings jsonb NOT NULL CHECK (jsonb_typeof(settings) = 'object'
        AND settings ? 'arrangements' AND jsonb_typeof(settings->'arrangements') = 'array'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE account_arrangement_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE account_arrangement_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY own_arrangements ON account_arrangement_settings
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());
GRANT SELECT, INSERT, UPDATE ON account_arrangement_settings TO cashflut_app;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM account_arrangement_settings) THEN
        RAISE EXCEPTION 'Cannot remove populated account arrangements';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE account_arrangement_settings;
