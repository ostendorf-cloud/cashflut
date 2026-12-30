-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE accounts ADD COLUMN enabled boolean NOT NULL DEFAULT true;
ALTER TABLE depot_mappings ADD COLUMN portfolio_name text;

CREATE VIEW enabled_transactions WITH (security_invoker = true) AS
SELECT t.* FROM transactions t JOIN accounts a ON a.id = t.account_id WHERE a.enabled;
GRANT SELECT ON enabled_transactions TO cashflut_app;

-- Keep raw repayment capacity reserved while a side is hidden. Only reporting drops the offset.
CREATE OR REPLACE VIEW recipient_balances WITH (security_invoker = true) AS
WITH visible AS MATERIALIZED (
    SELECT id, space_id, account_id, currency, booking_date, amount, category_id, counterparty_name, counterparty_iban
    FROM enabled_transactions
), offsets AS (
    SELECT r.payment_id, r.purchase_id, r.space_id, r.mixed, r.amount
    FROM repayment_allocations r
    JOIN visible payment ON payment.id = r.payment_id
    JOIN visible purchase ON purchase.id = r.purchase_id
    WHERE r.ended_at IS NULL
), totals AS (
    SELECT e.transaction_id, e.space_id, e.mixed, sum(e.amount) AS allocated FROM (
        SELECT payment_id AS transaction_id, space_id, mixed, amount FROM offsets
        UNION ALL
        SELECT purchase_id, space_id, mixed, amount FROM offsets
    ) e GROUP BY e.transaction_id, e.space_id, e.mixed
)
SELECT t.id, t.space_id, t.account_id, t.currency, t.booking_date, t.amount, t.category_id, t.counterparty_name,
       m.user_id, m.kind, m.person_id,
       abs(t.amount) - COALESCE(r.allocated,0) - CASE WHEN m.kind = 'personal' THEN COALESCE(x.allocated,0) ELSE 0 END AS available,
       cashflut_purchase_share(-abs(t.amount), m.percent) AS personal,
       COALESCE(cashflut_purchase_share(-(abs(t.amount) - COALESCE(r.allocated,0)), m.percent),0)
         - COALESCE(x.allocated,0) AS personal_available,
       COALESCE(x.allocated,0) AS private_amount, t.counterparty_iban
FROM visible t
JOIN LATERAL (
    SELECT member.user_id, member.kind, own.space_id AS person_id,
           CASE WHEN member.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent,0) END AS percent
    FROM space_members member
    LEFT JOIN space_members own ON own.user_id = member.user_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = member.user_id
    WHERE member.space_id = t.space_id
) m ON true
LEFT JOIN totals r ON r.transaction_id = t.id AND r.space_id = t.space_id AND NOT r.mixed
LEFT JOIN totals x ON x.transaction_id = t.id AND x.space_id = m.person_id AND x.mixed;

-- +goose Down
LOCK TABLE accounts IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM accounts WHERE NOT enabled) THEN
        RAISE EXCEPTION 'Cannot remove disabled account state';
    END IF;
END $$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW recipient_balances WITH (security_invoker = true) AS
SELECT t.id, t.space_id, t.account_id, t.currency, t.booking_date, t.amount, t.category_id, t.counterparty_name,
       m.user_id, m.kind, m.person_id,
       abs(t.amount) - COALESCE(r.allocated,0) - CASE WHEN m.kind = 'personal' THEN COALESCE(x.allocated,0) ELSE 0 END AS available,
       cashflut_purchase_share(-abs(t.amount), m.percent) AS personal,
       COALESCE(cashflut_purchase_share(-(abs(t.amount) - COALESCE(r.allocated,0)), m.percent),0)
         - COALESCE(x.allocated,0) AS personal_available,
       COALESCE(x.allocated,0) AS private_amount, t.counterparty_iban
FROM transactions t
JOIN LATERAL (
    SELECT member.user_id, member.kind, own.space_id AS person_id,
           CASE WHEN member.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent,0) END AS percent
    FROM space_members member
    LEFT JOIN space_members own ON own.user_id = member.user_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = member.user_id
    WHERE member.space_id = t.space_id
) m ON true
LEFT JOIN repayment_totals r ON r.transaction_id = t.id AND r.space_id = t.space_id AND NOT r.mixed
LEFT JOIN repayment_totals x ON x.transaction_id = t.id AND x.space_id = m.person_id AND x.mixed;
DROP VIEW enabled_transactions;
ALTER TABLE depot_mappings DROP COLUMN portfolio_name;
ALTER TABLE accounts DROP COLUMN enabled;
