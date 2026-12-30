-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE recipient_groups (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id,id)
);
CREATE TABLE recipient_aliases (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL,
    group_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('name','iban')),
    value text NOT NULL CHECK (btrim(value) <> '' AND octet_length(value) <= 2000),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind='name' AND value=lower(btrim(value))) OR (kind='iban' AND value ~ '^[A-Z0-9]+$')),
    UNIQUE (user_id,kind,value),
    FOREIGN KEY(user_id,group_id) REFERENCES recipient_groups(user_id,id) ON DELETE CASCADE
);
CREATE INDEX recipient_aliases_group_idx ON recipient_aliases(user_id,group_id);
ALTER TABLE recipient_groups ENABLE ROW LEVEL SECURITY;
ALTER TABLE recipient_groups FORCE ROW LEVEL SECURITY;
ALTER TABLE recipient_aliases ENABLE ROW LEVEL SECURITY;
ALTER TABLE recipient_aliases FORCE ROW LEVEL SECURITY;
CREATE POLICY personal ON recipient_groups
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());
CREATE POLICY personal ON recipient_aliases
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());
GRANT SELECT, INSERT, UPDATE, DELETE ON recipient_groups TO cashflut_app;
GRANT SELECT, INSERT, DELETE ON recipient_aliases TO cashflut_app;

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
GRANT SELECT ON recipient_balances TO cashflut_app;

CREATE OR REPLACE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT b.user_id, 'person'::text AS view, b.id AS transaction_id, b.booking_date, b.currency,
           sign(b.amount) * b.personal AS amount,
           b.amount AS full_amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.personal_available AS adjusted,
           sign(b.amount) * (b.personal_available + b.private_amount) AS scoped, b.counterparty_iban
    FROM recipient_balances b
    UNION ALL
    SELECT b.user_id, 'household'::text, b.id, b.booking_date, b.currency, b.amount,
           b.amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.available, sign(b.amount) * b.available, b.counterparty_iban
    FROM recipient_balances b WHERE b.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, p.booking_date, p.currency, p.amount,
       CASE WHEN c.kind IN ('income', 'contribution') THEN 'income'
            WHEN c.kind = 'spending' THEN 'spending'
            WHEN c.kind = 'saving' THEN 'saved'
            WHEN p.full_amount > 0 THEN 'income'
            ELSE 'spending' END AS side,
       COALESCE(parent.id, c.id) AS main_id, COALESCE(parent.key, c.key) AS main_key,
       CASE WHEN parent.id IS NOT NULL THEN c.id END AS sub_id,
       CASE WHEN parent.id IS NOT NULL THEN c.key END AS sub_key,
       btrim(p.counterparty_name) AS counterparty_name, p.space_id, p.account_id, p.adjusted, p.scoped, p.counterparty_iban
FROM parts p
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');

-- +goose StatementBegin
CREATE FUNCTION cashflut_recipient(group_id uuid, party text, iban text, booking uuid)
RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT COALESCE('group:' || group_id::text, 'name:' || nullif(lower(btrim(party)), ''),
                    'iban:' || nullif(upper(replace(iban,' ','')), ''), 'booking:' || booking::text)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_recipient(uuid,text,text,uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_recipient(uuid,text,text,uuid) TO cashflut_app;

CREATE VIEW recipient_payments WITH (security_invoker = true) AS
SELECT v.user_id, v.view, v.transaction_id, v.currency, v.side, v.booking_date, v.adjusted,
       cashflut_recipient(g.id,v.counterparty_name,v.counterparty_iban,v.transaction_id) AS identity_key,
       COALESCE(g.name,nullif(v.counterparty_name,''),v.counterparty_iban) AS label
FROM counted_transactions v
LEFT JOIN recipient_aliases i ON i.user_id=v.user_id AND i.kind='iban' AND i.value=upper(replace(v.counterparty_iban,' ',''))
LEFT JOIN recipient_aliases n ON n.user_id=v.user_id AND n.kind='name' AND n.value=lower(v.counterparty_name)
LEFT JOIN recipient_groups g ON g.user_id=v.user_id AND g.id=COALESCE(i.group_id,n.group_id)
WHERE v.user_id=cashflut_current_user();
GRANT SELECT ON recipient_payments TO cashflut_app;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM recipient_groups) THEN
        RAISE EXCEPTION 'Cannot discard recipient groups';
    END IF;
END
$$;
-- +goose StatementEnd
DROP VIEW recipient_payments;
DROP FUNCTION cashflut_recipient(uuid,text,text,uuid);
DROP TABLE recipient_aliases, recipient_groups;
DROP VIEW counted_transactions;
DROP VIEW recipient_balances;
CREATE OR REPLACE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT b.user_id, 'person'::text AS view, b.id AS transaction_id, b.booking_date, b.currency,
           sign(b.amount) * b.personal AS amount,
           b.amount AS full_amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.personal_available AS adjusted,
           sign(b.amount) * (b.personal_available + b.private_amount) AS scoped
    FROM repayment_balances b
    UNION ALL
    SELECT b.user_id, 'household'::text, b.id, b.booking_date, b.currency, b.amount,
           b.amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.available, sign(b.amount) * b.available
    FROM repayment_balances b WHERE b.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, p.booking_date, p.currency, p.amount,
       CASE WHEN c.kind IN ('income', 'contribution') THEN 'income'
            WHEN c.kind = 'spending' THEN 'spending'
            WHEN c.kind = 'saving' THEN 'saved'
            WHEN p.full_amount > 0 THEN 'income'
            ELSE 'spending' END AS side,
       COALESCE(parent.id, c.id) AS main_id, COALESCE(parent.key, c.key) AS main_key,
       CASE WHEN parent.id IS NOT NULL THEN c.id END AS sub_id,
       CASE WHEN parent.id IS NOT NULL THEN c.key END AS sub_key,
       btrim(p.counterparty_name) AS counterparty_name, p.space_id, p.account_id, p.adjusted, p.scoped
FROM parts p
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');

GRANT SELECT ON counted_transactions TO cashflut_app;
