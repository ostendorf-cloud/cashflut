-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

CREATE TABLE recurring_incomes (
    id                uuid PRIMARY KEY,
    space_id          uuid NOT NULL,
    account_id        uuid NOT NULL,
    name              text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 100),
    amount            numeric(19, 4) NOT NULL CHECK (amount > 0),
    currency          text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    billing_interval  text NOT NULL,
    interval_count    integer,
    interval_unit     text,
    CHECK ((billing_interval IN ('monthly', 'quarterly', 'yearly') AND interval_count IS NULL AND interval_unit IS NULL)
        OR (billing_interval = 'custom' AND interval_count IS NOT NULL AND interval_count BETWEEN 1 AND 1200
            AND interval_unit IS NOT NULL AND interval_unit IN ('week', 'month'))),
    due_on            date NOT NULL,
    counterparty_name text NOT NULL DEFAULT '',
    counterparty_iban text NOT NULL DEFAULT '' CHECK (counterparty_iban ~ '^[A-Z0-9]*$'),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX recurring_incomes_account_idx ON recurring_incomes (space_id, account_id);

-- The suggestions a person rejected. The row describes the series, so that it stays away when new
-- payments arrive.
CREATE TABLE income_rejections (
    id                uuid PRIMARY KEY,
    space_id          uuid NOT NULL,
    account_id        uuid NOT NULL,
    counterparty_name text NOT NULL DEFAULT '',
    counterparty_iban text NOT NULL DEFAULT '' CHECK (counterparty_iban ~ '^[A-Z0-9]*$'),
    amount            numeric(19, 4) NOT NULL CHECK (amount > 0),
    currency          text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    billing_interval  text NOT NULL,
    interval_count    integer,
    interval_unit     text,
    CHECK ((billing_interval IN ('monthly', 'quarterly', 'yearly') AND interval_count IS NULL AND interval_unit IS NULL)
        OR (billing_interval = 'custom' AND interval_count IS NOT NULL AND interval_count BETWEEN 1 AND 1200
            AND interval_unit IS NOT NULL AND interval_unit IN ('week', 'month'))),
    income_id         uuid UNIQUE REFERENCES recurring_incomes(id) ON DELETE CASCADE,
    last_received_on    date NOT NULL,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    CHECK (counterparty_name <> '' OR counterparty_iban <> ''),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX income_rejections_account_idx ON income_rejections (space_id, account_id);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['recurring_incomes', 'income_rejections'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY member ON %I USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()))',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

CREATE TABLE overview_settings (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    horizon text NOT NULL DEFAULT 'month_end' CHECK (horizon IN ('month_end','salary')),
    salary_income_id uuid REFERENCES recurring_incomes(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX overview_settings_income_idx ON overview_settings(salary_income_id);

CREATE TABLE overview_account_choices (
    id uuid PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    included boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, account_id)
);
CREATE INDEX overview_choices_account_idx ON overview_account_choices(account_id);

ALTER TABLE overview_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE overview_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY personal ON overview_settings USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());

ALTER TABLE overview_account_choices ENABLE ROW LEVEL SECURITY;
ALTER TABLE overview_account_choices FORCE ROW LEVEL SECURITY;
CREATE POLICY personal ON overview_account_choices USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());

-- +goose Down

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM overview_settings) OR EXISTS (SELECT FROM overview_account_choices)
        OR EXISTS (SELECT FROM recurring_incomes) OR EXISTS (SELECT FROM income_rejections) THEN
        RAISE EXCEPTION 'Cannot drop recurring income and personal settings while in use';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE overview_settings, overview_account_choices, income_rejections, recurring_incomes;
