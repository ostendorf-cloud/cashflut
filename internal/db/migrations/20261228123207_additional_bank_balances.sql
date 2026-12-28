-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE additional_bank_balances (
    id uuid PRIMARY KEY,
    space_id uuid NOT NULL,
    account_id uuid NOT NULL,
    as_of date NOT NULL,
    amount numeric(19, 4) NOT NULL,
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$' AND currency <> 'XXX'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (account_id, as_of, currency),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX additional_bank_balances_account_idx ON additional_bank_balances (space_id, account_id);
ALTER TABLE additional_bank_balances ENABLE ROW LEVEL SECURITY;
ALTER TABLE additional_bank_balances FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON additional_bank_balances USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON additional_bank_balances TO cashflut_app;

CREATE VIEW balance_history WITH (security_invoker = true) AS
SELECT DISTINCT ON (account_id, as_of, currency) account_id, as_of, currency, amount
FROM (
    SELECT account_id, as_of, currency, amount, updated_at, true AS original FROM balances
    UNION ALL
    SELECT account_id, as_of, currency, amount, updated_at, false FROM additional_bank_balances
) snapshots
ORDER BY account_id, as_of, currency, updated_at DESC, original DESC;

CREATE VIEW account_currencies WITH (security_invoker = true) AS
WITH stored AS (
    SELECT DISTINCT account_id, currency FROM balance_history WHERE currency <> 'XXX'
), units AS (
    SELECT account_id, currency FROM stored
    UNION
    SELECT t.account_id, t.currency FROM transactions t
    WHERE t.currency <> 'XXX' AND NOT EXISTS (SELECT 1 FROM stored h WHERE h.account_id = t.account_id)
)
SELECT a.id AS account_id, COALESCE(u.currency, NULLIF(NULLIF(a.currency, 'XXX'), ''), 'EUR')::text AS currency
FROM accounts a LEFT JOIN units u ON u.account_id = a.id AND a.currency IN ('', 'XXX');
GRANT SELECT ON balance_history, account_currencies TO cashflut_app;

-- +goose Down
LOCK TABLE additional_bank_balances IN ACCESS EXCLUSIVE MODE;
SET LOCAL row_security = off;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM additional_bank_balances) THEN
        RAISE EXCEPTION 'Cannot remove additional bank balance history';
    END IF;
END
$$;
-- +goose StatementEnd
DROP VIEW account_currencies, balance_history;
DROP TABLE additional_bank_balances;
