-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE OR REPLACE VIEW repayment_balances WITH (security_invoker = true) AS
SELECT t.id, t.space_id, t.account_id, t.currency, t.booking_date, t.amount, t.category_id, t.counterparty_name,
       m.user_id, m.kind, m.person_id,
       abs(t.amount) - COALESCE(r.allocated,0) - CASE WHEN m.kind = 'personal' THEN COALESCE(x.allocated,0) ELSE 0 END AS available,
       cashflut_purchase_share(-abs(t.amount), m.percent) AS personal,
       COALESCE(cashflut_purchase_share(-(abs(t.amount) - COALESCE(r.allocated,0)), m.percent),0)
         - COALESCE(x.allocated,0) AS personal_available,
       COALESCE(x.allocated,0) AS private_amount
FROM transactions t
JOIN LATERAL (
    SELECT member.user_id, member.kind, own.space_id AS person_id,
           CASE WHEN member.kind = 'personal' THEN 100 ELSE COALESCE(d.percent,sh.percent,0) END AS percent
    FROM space_members member
    LEFT JOIN space_members own ON own.user_id = member.user_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = member.user_id
    LEFT JOIN booking_attributions d ON d.transaction_id = t.id AND d.space_id = own.space_id
        AND d.verified AND d.account_kind = 'household'
    WHERE member.space_id = t.space_id
) m ON true
LEFT JOIN repayment_totals r ON r.transaction_id = t.id AND r.space_id = t.space_id AND NOT r.mixed
LEFT JOIN repayment_totals x ON x.transaction_id = t.id AND x.space_id = m.person_id AND x.mixed;

-- +goose Down
CREATE OR REPLACE VIEW repayment_balances WITH (security_invoker = true) AS
SELECT t.id, t.space_id, t.account_id, t.currency, t.booking_date, t.amount, t.category_id, t.counterparty_name,
       m.user_id, m.kind, m.person_id,
       abs(t.amount) - COALESCE(r.allocated,0) - CASE WHEN m.kind = 'personal' THEN COALESCE(x.allocated,0) ELSE 0 END AS available,
       cashflut_purchase_share(-abs(t.amount), m.percent) AS personal,
       COALESCE(cashflut_purchase_share(-(abs(t.amount) - COALESCE(r.allocated,0)), m.percent),0)
         - COALESCE(x.allocated,0) AS personal_available,
       COALESCE(x.allocated,0) AS private_amount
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
