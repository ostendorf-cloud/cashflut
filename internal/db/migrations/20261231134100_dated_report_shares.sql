-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE VIEW report_balances WITH (security_invoker = true) AS
WITH visible AS MATERIALIZED (
    SELECT id, space_id, account_id, currency, booking_date, amount, category_id, counterparty_name, counterparty_iban,
           purpose, title_fallback, title_kind, merchant_category_code
    FROM enabled_transactions
), dated AS MATERIALIZED (
    SELECT transaction_id, space_id, percent
    FROM booking_attributions
    WHERE verified AND account_kind = 'household'
), links AS (
    SELECT r.payment_id, r.purchase_id, r.space_id, r.mixed, r.amount, r.id, r.created_at,
           CASE WHEN payment.space_id = r.space_id THEN purchase.id ELSE payment.id END AS shared_id
    FROM repayment_allocations r
    JOIN visible payment ON payment.id = r.payment_id
    JOIN visible purchase ON purchase.id = r.purchase_id
    WHERE r.ended_at IS NULL
), shared AS (
    SELECT transaction_id, sum(amount) AS allocated
    FROM (SELECT payment_id AS transaction_id, amount FROM links WHERE NOT mixed
          UNION ALL SELECT purchase_id, amount FROM links WHERE NOT mixed) ends
    GROUP BY transaction_id
), ranked AS (
    SELECT l.*, cashflut_purchase_share(-(abs(t.amount) - COALESCE(s.allocated,0)), COALESCE(d.percent, sh.percent)) AS capacity,
           sum(l.amount) OVER (PARTITION BY l.space_id,l.shared_id ORDER BY l.created_at,l.id
                               ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS reserved
    FROM links l
    JOIN visible t ON t.id = l.shared_id
    JOIN space_members own ON own.space_id = l.space_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = own.user_id
    LEFT JOIN dated d ON d.transaction_id = t.id AND d.space_id = l.space_id
    LEFT JOIN shared s ON s.transaction_id = t.id
    WHERE l.mixed
), offsets AS (
    SELECT payment_id, purchase_id, space_id, mixed, amount FROM links WHERE NOT mixed
    UNION ALL
    SELECT payment_id, purchase_id, space_id, mixed,
           least(amount, greatest(0, capacity - COALESCE(reserved,0)))
    FROM ranked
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
       COALESCE(x.allocated,0) AS private_amount, t.counterparty_iban,
       t.purpose, t.title_fallback, t.title_kind, t.merchant_category_code
FROM visible t
JOIN LATERAL (
    SELECT member.user_id, member.kind, own.space_id AS person_id,
           CASE WHEN member.kind = 'personal' THEN 100 ELSE COALESCE(d.percent,sh.percent,0) END AS percent
    FROM space_members member
    LEFT JOIN space_members own ON own.user_id = member.user_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = member.user_id
    LEFT JOIN dated d ON d.transaction_id = t.id AND d.space_id = own.space_id
    WHERE member.space_id = t.space_id
) m ON true
LEFT JOIN totals r ON r.transaction_id = t.id AND r.space_id = t.space_id AND NOT r.mixed
LEFT JOIN totals x ON x.transaction_id = t.id AND x.space_id = m.person_id AND x.mixed;

GRANT SELECT ON report_balances TO cashflut_app;

CREATE OR REPLACE VIEW recipient_balances WITH (security_invoker = true) AS
SELECT id, space_id, account_id, currency, booking_date, amount, category_id, counterparty_name,
       user_id, kind, person_id, available, personal, personal_available, private_amount, counterparty_iban
FROM report_balances;

-- +goose Down
CREATE OR REPLACE VIEW recipient_balances WITH (security_invoker = true) AS
WITH visible AS MATERIALIZED (
    SELECT id, space_id, account_id, currency, booking_date, amount, category_id, counterparty_name, counterparty_iban
    FROM enabled_transactions
), links AS (
    SELECT r.payment_id, r.purchase_id, r.space_id, r.mixed, r.amount, r.id, r.created_at,
           CASE WHEN payment.space_id = r.space_id THEN purchase.id ELSE payment.id END AS shared_id
    FROM repayment_allocations r
    JOIN visible payment ON payment.id = r.payment_id
    JOIN visible purchase ON purchase.id = r.purchase_id
    WHERE r.ended_at IS NULL
), shared AS (
    SELECT transaction_id, sum(amount) AS allocated
    FROM (SELECT payment_id AS transaction_id, amount FROM links WHERE NOT mixed
          UNION ALL SELECT purchase_id, amount FROM links WHERE NOT mixed) ends
    GROUP BY transaction_id
), ranked AS (
    SELECT l.*, cashflut_purchase_share(-(abs(t.amount) - COALESCE(s.allocated,0)), sh.percent) AS capacity,
           sum(l.amount) OVER (PARTITION BY l.space_id,l.shared_id ORDER BY l.created_at,l.id
                               ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS reserved
    FROM links l
    JOIN visible t ON t.id = l.shared_id
    JOIN space_members own ON own.space_id = l.space_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = own.user_id
    LEFT JOIN shared s ON s.transaction_id = t.id
    WHERE l.mixed
), offsets AS (
    SELECT payment_id, purchase_id, space_id, mixed, amount FROM links WHERE NOT mixed
    UNION ALL
    SELECT payment_id, purchase_id, space_id, mixed,
           least(amount, greatest(0, capacity - COALESCE(reserved,0)))
    FROM ranked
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
DROP VIEW report_balances;
