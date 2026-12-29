-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- What the bank says about a booking without a name or a purpose. title_kind is set for every row
-- that was read, so a null one still waits for that.
ALTER TABLE transactions ADD COLUMN title_fallback text, ADD COLUMN title_kind text;
ALTER TABLE pending_transactions ADD COLUMN title_fallback text, ADD COLUMN title_kind text;
ALTER TABLE transactions ADD CONSTRAINT transactions_title_kind_check
    CHECK (title_kind IN ('interest', 'card_payment', 'transfer', 'buy', 'sell', 'income', 'expense')) NOT VALID;
ALTER TABLE pending_transactions ADD CONSTRAINT pending_transactions_title_kind_check
    CHECK (title_kind IN ('interest', 'card_payment', 'transfer', 'buy', 'sell', 'income', 'expense')) NOT VALID;
ALTER TABLE transactions VALIDATE CONSTRAINT transactions_title_kind_check;
ALTER TABLE pending_transactions VALIDATE CONSTRAINT pending_transactions_title_kind_check;

-- The title that a search and a rule compare. internal/title resolves the same one for a person. A
-- kind stands in both languages, so that a rule keeps working after a change of the language.
-- The blanks are those that Go trims.
-- +goose StatementBegin
CREATE FUNCTION cashflut_title(p_counterparty text, p_purpose text, p_fallback text, p_kind text, p_amount numeric) RETURNS text
LANGUAGE sql IMMUTABLE
AS $$
    SELECT COALESCE(
        NULLIF(btrim(p_counterparty, E' \t\n\v\f\r\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000'), ''),
        NULLIF(btrim(p_purpose, E' \t\n\v\f\r\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000'), ''),
        NULLIF(btrim(p_fallback, E' \t\n\v\f\r\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000'), ''),
        CASE COALESCE(p_kind, CASE WHEN p_amount < 0 THEN 'expense' ELSE 'income' END)
            WHEN 'interest' THEN E'Interest\nZinsen'
            WHEN 'card_payment' THEN E'Card payment\nKartenzahlung'
            WHEN 'transfer' THEN E'Transfer\nÜberweisung'
            WHEN 'buy' THEN E'Buy\nKauf'
            WHEN 'sell' THEN E'Sell\nVerkauf'
            WHEN 'income' THEN E'Income\nEinnahme'
            ELSE E'Expense\nAusgabe'
        END)
$$;
-- +goose StatementEnd
GRANT EXECUTE ON FUNCTION cashflut_title(text, text, text, text, numeric) TO cashflut_app;

ALTER TABLE accounts ADD COLUMN kind_confirmation_needed boolean NOT NULL DEFAULT false;

-- The language of the last consent, in which the names of its accounts are kept.
ALTER TABLE bank_connections ADD COLUMN locale text;
ALTER TABLE bank_connections ADD CONSTRAINT bank_connections_locale_check CHECK (locale IN ('en-US', 'de-DE')) NOT VALID;
ALTER TABLE bank_connections VALIDATE CONSTRAINT bank_connections_locale_check;

-- What the last read of the bank said about the balances of an account.
ALTER TABLE account_links
    ADD COLUMN fetch_state text NOT NULL DEFAULT 'waiting',
    ADD COLUMN balance_currencies text[] NOT NULL DEFAULT '{}';
ALTER TABLE account_links ADD CONSTRAINT account_links_fetch_state_check
    CHECK (fetch_state IN ('waiting', 'complete', 'failed')) NOT VALID;
ALTER TABLE account_links VALIDATE CONSTRAINT account_links_fetch_state_check;

-- Null means that the balance is older than this column.
ALTER TABLE balances ADD COLUMN source text;
ALTER TABLE additional_bank_balances ADD COLUMN source text;
ALTER TABLE balances ADD CONSTRAINT balances_source_check
    CHECK (source IN ('bank', 'transaction', 'manual', 'import')) NOT VALID;
ALTER TABLE additional_bank_balances ADD CONSTRAINT additional_bank_balances_source_check
    CHECK (source IN ('bank', 'transaction', 'manual', 'import')) NOT VALID;
ALTER TABLE balances VALIDATE CONSTRAINT balances_source_check;
ALTER TABLE additional_bank_balances VALIDATE CONSTRAINT additional_bank_balances_source_check;

CREATE OR REPLACE VIEW balance_history WITH (security_invoker = true) AS
SELECT DISTINCT ON (account_id, as_of, currency) account_id, as_of, currency, amount, source
FROM (
    SELECT account_id, as_of, currency, amount, source, updated_at, true AS original FROM balances
    UNION ALL
    SELECT account_id, as_of, currency, amount, source, updated_at, false FROM additional_bank_balances
) snapshots
ORDER BY account_id, as_of, currency, updated_at DESC, original DESC;

-- A balance entered by hand or taken from a booking tells about its own currency only, so the other
-- booking currencies stay available for entry.
-- Bank, import and legacy snapshots still determine the group as before.
CREATE OR REPLACE VIEW account_currencies WITH (security_invoker = true) AS
WITH stored AS (
    SELECT account_id, currency, bool_or(source IS NULL OR source NOT IN ('manual', 'transaction')) AS authoritative
    FROM balance_history WHERE currency <> 'XXX'
    GROUP BY account_id, currency
), units AS (
    SELECT account_id, currency FROM stored
    UNION
    SELECT t.account_id, t.currency FROM transactions t
    WHERE t.currency <> 'XXX' AND NOT EXISTS (SELECT 1 FROM stored h WHERE h.account_id = t.account_id AND h.authoritative)
)
SELECT a.id AS account_id, COALESCE(u.currency, NULLIF(NULLIF(a.currency, 'XXX'), ''), 'EUR')::text AS currency
FROM accounts a LEFT JOIN units u ON u.account_id = a.id AND a.currency IN ('', 'XXX');

-- +goose Down

-- The titles come back from the sealed payloads. A balance that was taken from a booking, or that a
-- person entered beside a bank, would pass for one of the bank and cannot be told apart again.
LOCK TABLE balances, additional_bank_balances, account_links IN ACCESS EXCLUSIVE MODE;
SET LOCAL row_security = off;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM (
            SELECT account_id, source FROM balances UNION ALL SELECT account_id, source FROM additional_bank_balances
        ) b
        WHERE b.source = 'transaction'
           OR (b.source = 'manual' AND EXISTS (SELECT 1 FROM account_links l WHERE l.account_id = b.account_id))
    ) THEN
        RAISE EXCEPTION 'Cannot remove the origin of balances the bank did not report';
    END IF;
END
$$;
-- +goose StatementEnd

DROP VIEW account_currencies, balance_history;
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

ALTER TABLE balances DROP COLUMN source;
ALTER TABLE additional_bank_balances DROP COLUMN source;
ALTER TABLE account_links DROP COLUMN fetch_state, DROP COLUMN balance_currencies;
ALTER TABLE bank_connections DROP COLUMN locale;
ALTER TABLE accounts DROP COLUMN kind_confirmation_needed;
DROP FUNCTION cashflut_title(text, text, text, text, numeric);
ALTER TABLE transactions DROP COLUMN title_fallback, DROP COLUMN title_kind;
ALTER TABLE pending_transactions DROP COLUMN title_fallback, DROP COLUMN title_kind;
