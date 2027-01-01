-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
-- An older server inserts rules without naming the column.
ALTER TABLE category_rules ADD COLUMN direction text NOT NULL DEFAULT 'both',
    ADD CONSTRAINT category_rules_direction CHECK (direction IN ('both', 'cost', 'income')) NOT VALID;
ALTER TABLE category_rules VALIDATE CONSTRAINT category_rules_direction;

-- Both views look up the targeted rule of a booking. Keep their conditions the same as SortSpace.
CREATE OR REPLACE VIEW contribution_matches WITH (security_invoker = true) AS
WITH candidates AS (
    SELECT transaction_id, user_id, NULL::uuid AS person_id FROM contribution_members
    UNION ALL
    SELECT t.id, p.user_id, CASE WHEN p.user_id IS NULL THEN p.id END
    FROM transactions t
    JOIN LATERAL (
        SELECT cr.person_id FROM category_rules cr
        WHERE cr.space_id=t.space_id AND cr.person_id IS NOT NULL
          AND (cr.counterparty IS NULL OR strpos(lower(cashflut_title(t.counterparty_name,t.purpose,t.title_fallback,t.title_kind,t.amount)),lower(cr.counterparty))>0)
          AND (cr.purpose IS NULL OR strpos(lower(t.purpose),lower(cr.purpose))>0)
          AND (cr.amount_min IS NULL OR abs(t.amount)>=cr.amount_min)
          AND (cr.amount_max IS NULL OR abs(t.amount)<=cr.amount_max)
          AND (cr.merchant_category_code IS NULL OR t.merchant_category_code=cr.merchant_category_code)
          AND (cr.direction = 'both' OR (cr.direction = 'cost' AND t.amount < 0) OR (cr.direction = 'income' AND t.amount > 0))
        ORDER BY cr.priority, cr.id DESC LIMIT 1
    ) winner ON true
    JOIN household_people p ON p.id=winner.person_id
    WHERE cashflut_iban(t.counterparty_iban)=''
    UNION ALL
    SELECT t.id, p.user_id, CASE WHEN p.user_id IS NULL THEN p.id END
    FROM transactions t
    JOIN household_person_ibans i ON i.space_id=t.space_id AND i.iban=cashflut_iban(t.counterparty_iban)
    JOIN household_people p ON p.id=i.person_id
    WHERE NOT EXISTS (SELECT FROM accounts a WHERE a.space_id=t.space_id AND cashflut_iban(a.iban)=i.iban)
)
SELECT transaction_id, min(user_id::text)::uuid AS user_id, min(person_id::text)::uuid AS person_id
FROM candidates
GROUP BY transaction_id
HAVING bool_and(user_id IS NOT NULL OR person_id IS NOT NULL)
   AND count(DISTINCT user_id)+count(DISTINCT person_id)=1;

CREATE OR REPLACE VIEW report_transactions WITH (security_invoker = true) AS
WITH destinations AS (
    SELECT cashflut_iban(a.iban) AS iban, min(a.id::text)::uuid AS account_id
    FROM accounts a JOIN spaces s ON s.id = a.space_id
    WHERE s.kind = 'household' AND a.enabled AND cashflut_iban(a.iban) <> ''
    GROUP BY cashflut_iban(a.iban) HAVING count(*) = 1
), personal AS (
    SELECT b.id, b.user_id, b.kind, b.booking_date, b.currency, b.amount, b.account_id, b.space_id,
           b.personal, b.available, b.personal_available, b.private_amount, b.category_id, b.counterparty_name,
           b.counterparty_iban, CASE WHEN b.kind = 'personal' THEN cashflut_iban(src.iban)
                                     ELSE cashflut_iban(b.counterparty_iban) END AS source_iban,
           o.household_mode IS NOT DISTINCT FROM 'contributions' AS payments,
           CASE WHEN b.kind = 'personal' THEN d.account_id
                WHEN c.kind = 'contribution' AND b.user_id = cashflut_current_user()
                  AND (m.user_id = b.user_id OR hp.user_id = b.user_id)
                  AND cashflut_iban(b.counterparty_iban) NOT IN (SELECT iban FROM disabled_personal_ibans)
                  AND (m.transaction_id IS NULL OR m.user_id IS NOT DISTINCT FROM b.user_id)
                  AND (hp.id IS NULL OR hp.user_id IS NOT DISTINCT FROM b.user_id) THEN b.account_id END AS destination,
           CASE WHEN b.kind = 'personal' THEN b.amount ELSE -b.amount END AS flow
    FROM report_balances b
    JOIN accounts src ON src.id = b.account_id
    LEFT JOIN overview_settings o ON o.user_id = b.user_id
    LEFT JOIN destinations d ON d.iban = cashflut_iban(b.counterparty_iban)
    LEFT JOIN categories c ON c.id = b.category_id
    LEFT JOIN contribution_members m ON m.transaction_id = b.id
    LEFT JOIN household_person_ibans i ON i.space_id = b.space_id AND i.iban = cashflut_iban(b.counterparty_iban)
        AND NOT EXISTS (SELECT FROM accounts a WHERE a.space_id = b.space_id AND cashflut_iban(a.iban) = i.iban)
    LEFT JOIN household_people hp ON hp.space_id = b.space_id AND hp.id = CASE
        WHEN cashflut_iban(b.counterparty_iban) <> '' THEN i.person_id
        ELSE (SELECT cr.person_id FROM category_rules cr
              WHERE cr.space_id = b.space_id AND cr.person_id IS NOT NULL
                AND (cr.counterparty IS NULL OR strpos(lower(cashflut_title(b.counterparty_name,b.purpose,b.title_fallback,b.title_kind,b.amount)),lower(cr.counterparty))>0)
                AND (cr.purpose IS NULL OR strpos(lower(b.purpose),lower(cr.purpose))>0)
                AND (cr.amount_min IS NULL OR abs(b.amount)>=cr.amount_min)
                AND (cr.amount_max IS NULL OR abs(b.amount)<=cr.amount_max)
                AND (cr.merchant_category_code IS NULL OR b.merchant_category_code=cr.merchant_category_code)
                AND (cr.direction = 'both' OR (cr.direction = 'cost' AND b.amount < 0) OR (cr.direction = 'income' AND b.amount > 0))
              ORDER BY cr.priority, cr.id DESC LIMIT 1) END
), paired AS (
    SELECT p.id, p.user_id, p.kind, p.booking_date, p.currency, p.amount, p.account_id, p.space_id,
           p.personal, p.available, p.personal_available, p.private_amount, p.category_id, p.counterparty_name,
           p.counterparty_iban, p.payments, p.flow, p.destination,
           count(*) FILTER (WHERE kind = 'personal') OVER payment AS own_count,
           count(*) FILTER (WHERE kind = 'household') OVER (payment ORDER BY id) AS receipt_number
    FROM personal p
    WHERE NOT payments OR kind = 'personal' OR destination IS NOT NULL
    WINDOW payment AS (PARTITION BY user_id, destination, source_iban, booking_date, currency, flow)
), parts AS (
    SELECT b.user_id, 'person'::text AS view, b.id AS transaction_id, b.booking_date, b.currency,
           CASE WHEN b.payments THEN b.flow ELSE sign(b.amount) * b.personal END::numeric AS amount,
           b.amount AS full_amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           CASE WHEN b.payments THEN sign(b.flow) * (b.available + CASE WHEN b.kind = 'personal' THEN b.private_amount ELSE 0 END)
                ELSE sign(b.amount) * b.personal_available END::numeric AS adjusted,
           sign(b.amount) * (b.personal_available + b.private_amount) AS scoped, b.counterparty_iban,
           b.payments AND b.destination IS NOT NULL AS contribution
    FROM paired b
    WHERE (NOT b.payments AND b.destination IS NULL)
       OR (b.payments AND (b.kind = 'personal' OR b.receipt_number > b.own_count))
    UNION ALL
    SELECT b.user_id, 'scoped'::text, b.id, b.booking_date, b.currency, sign(b.amount) * b.personal,
           b.amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.personal_available, sign(b.amount) * (b.personal_available + b.private_amount),
           b.counterparty_iban, false
    FROM recipient_balances b
    UNION ALL
    SELECT b.user_id, 'household'::text, b.id, b.booking_date, b.currency, b.amount,
           b.amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.available, sign(b.amount) * b.available, b.counterparty_iban, false
    FROM recipient_balances b WHERE b.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, p.booking_date, p.currency, p.amount,
       CASE WHEN p.contribution THEN 'spending'
            WHEN c.kind IN ('income', 'contribution') THEN 'income'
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
WHERE p.amount <> 0 AND (p.contribution OR (c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution')));

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    LOCK TABLE category_rules IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT FROM category_rules WHERE direction <> 'both') THEN
        RAISE EXCEPTION 'downgrade would widen rules for one direction';
    END IF;
END
$$;

CREATE OR REPLACE VIEW contribution_matches WITH (security_invoker = true) AS
WITH candidates AS (
    SELECT transaction_id, user_id, NULL::uuid AS person_id FROM contribution_members
    UNION ALL
    SELECT t.id, p.user_id, CASE WHEN p.user_id IS NULL THEN p.id END
    FROM transactions t
    JOIN LATERAL (
        SELECT cr.person_id FROM category_rules cr
        WHERE cr.space_id=t.space_id AND cr.person_id IS NOT NULL
          AND (cr.counterparty IS NULL OR strpos(lower(cashflut_title(t.counterparty_name,t.purpose,t.title_fallback,t.title_kind,t.amount)),lower(cr.counterparty))>0)
          AND (cr.purpose IS NULL OR strpos(lower(t.purpose),lower(cr.purpose))>0)
          AND (cr.amount_min IS NULL OR abs(t.amount)>=cr.amount_min)
          AND (cr.amount_max IS NULL OR abs(t.amount)<=cr.amount_max)
          AND (cr.merchant_category_code IS NULL OR t.merchant_category_code=cr.merchant_category_code)
        ORDER BY cr.priority, cr.id DESC LIMIT 1
    ) winner ON true
    JOIN household_people p ON p.id=winner.person_id
    WHERE cashflut_iban(t.counterparty_iban)=''
    UNION ALL
    SELECT t.id, p.user_id, CASE WHEN p.user_id IS NULL THEN p.id END
    FROM transactions t
    JOIN household_person_ibans i ON i.space_id=t.space_id AND i.iban=cashflut_iban(t.counterparty_iban)
    JOIN household_people p ON p.id=i.person_id
    WHERE NOT EXISTS (SELECT FROM accounts a WHERE a.space_id=t.space_id AND cashflut_iban(a.iban)=i.iban)
)
SELECT transaction_id, min(user_id::text)::uuid AS user_id, min(person_id::text)::uuid AS person_id
FROM candidates
GROUP BY transaction_id
HAVING bool_and(user_id IS NOT NULL OR person_id IS NOT NULL)
   AND count(DISTINCT user_id)+count(DISTINCT person_id)=1;

CREATE OR REPLACE VIEW report_transactions WITH (security_invoker = true) AS
WITH destinations AS (
    SELECT cashflut_iban(a.iban) AS iban, min(a.id::text)::uuid AS account_id
    FROM accounts a JOIN spaces s ON s.id = a.space_id
    WHERE s.kind = 'household' AND a.enabled AND cashflut_iban(a.iban) <> ''
    GROUP BY cashflut_iban(a.iban) HAVING count(*) = 1
), personal AS (
    SELECT b.id, b.user_id, b.kind, b.booking_date, b.currency, b.amount, b.account_id, b.space_id,
           b.personal, b.available, b.personal_available, b.private_amount, b.category_id, b.counterparty_name,
           b.counterparty_iban, CASE WHEN b.kind = 'personal' THEN cashflut_iban(src.iban)
                                     ELSE cashflut_iban(b.counterparty_iban) END AS source_iban,
           o.household_mode IS NOT DISTINCT FROM 'contributions' AS payments,
           CASE WHEN b.kind = 'personal' THEN d.account_id
                WHEN c.kind = 'contribution' AND b.user_id = cashflut_current_user()
                  AND (m.user_id = b.user_id OR hp.user_id = b.user_id)
                  AND cashflut_iban(b.counterparty_iban) NOT IN (SELECT iban FROM disabled_personal_ibans)
                  AND (m.transaction_id IS NULL OR m.user_id IS NOT DISTINCT FROM b.user_id)
                  AND (hp.id IS NULL OR hp.user_id IS NOT DISTINCT FROM b.user_id) THEN b.account_id END AS destination,
           CASE WHEN b.kind = 'personal' THEN b.amount ELSE -b.amount END AS flow
    FROM report_balances b
    JOIN accounts src ON src.id = b.account_id
    LEFT JOIN overview_settings o ON o.user_id = b.user_id
    LEFT JOIN destinations d ON d.iban = cashflut_iban(b.counterparty_iban)
    LEFT JOIN categories c ON c.id = b.category_id
    LEFT JOIN contribution_members m ON m.transaction_id = b.id
    LEFT JOIN household_person_ibans i ON i.space_id = b.space_id AND i.iban = cashflut_iban(b.counterparty_iban)
        AND NOT EXISTS (SELECT FROM accounts a WHERE a.space_id = b.space_id AND cashflut_iban(a.iban) = i.iban)
    LEFT JOIN household_people hp ON hp.space_id = b.space_id AND hp.id = CASE
        WHEN cashflut_iban(b.counterparty_iban) <> '' THEN i.person_id
        ELSE (SELECT cr.person_id FROM category_rules cr
              WHERE cr.space_id = b.space_id AND cr.person_id IS NOT NULL
                AND (cr.counterparty IS NULL OR strpos(lower(cashflut_title(b.counterparty_name,b.purpose,b.title_fallback,b.title_kind,b.amount)),lower(cr.counterparty))>0)
                AND (cr.purpose IS NULL OR strpos(lower(b.purpose),lower(cr.purpose))>0)
                AND (cr.amount_min IS NULL OR abs(b.amount)>=cr.amount_min)
                AND (cr.amount_max IS NULL OR abs(b.amount)<=cr.amount_max)
                AND (cr.merchant_category_code IS NULL OR b.merchant_category_code=cr.merchant_category_code)
              ORDER BY cr.priority, cr.id DESC LIMIT 1) END
), paired AS (
    SELECT p.id, p.user_id, p.kind, p.booking_date, p.currency, p.amount, p.account_id, p.space_id,
           p.personal, p.available, p.personal_available, p.private_amount, p.category_id, p.counterparty_name,
           p.counterparty_iban, p.payments, p.flow, p.destination,
           count(*) FILTER (WHERE kind = 'personal') OVER payment AS own_count,
           count(*) FILTER (WHERE kind = 'household') OVER (payment ORDER BY id) AS receipt_number
    FROM personal p
    WHERE NOT payments OR kind = 'personal' OR destination IS NOT NULL
    WINDOW payment AS (PARTITION BY user_id, destination, source_iban, booking_date, currency, flow)
), parts AS (
    SELECT b.user_id, 'person'::text AS view, b.id AS transaction_id, b.booking_date, b.currency,
           CASE WHEN b.payments THEN b.flow ELSE sign(b.amount) * b.personal END::numeric AS amount,
           b.amount AS full_amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           CASE WHEN b.payments THEN sign(b.flow) * (b.available + CASE WHEN b.kind = 'personal' THEN b.private_amount ELSE 0 END)
                ELSE sign(b.amount) * b.personal_available END::numeric AS adjusted,
           sign(b.amount) * (b.personal_available + b.private_amount) AS scoped, b.counterparty_iban,
           b.payments AND b.destination IS NOT NULL AS contribution
    FROM paired b
    WHERE (NOT b.payments AND b.destination IS NULL)
       OR (b.payments AND (b.kind = 'personal' OR b.receipt_number > b.own_count))
    UNION ALL
    SELECT b.user_id, 'scoped'::text, b.id, b.booking_date, b.currency, sign(b.amount) * b.personal,
           b.amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.personal_available, sign(b.amount) * (b.personal_available + b.private_amount),
           b.counterparty_iban, false
    FROM recipient_balances b
    UNION ALL
    SELECT b.user_id, 'household'::text, b.id, b.booking_date, b.currency, b.amount,
           b.amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.available, sign(b.amount) * b.available, b.counterparty_iban, false
    FROM recipient_balances b WHERE b.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, p.booking_date, p.currency, p.amount,
       CASE WHEN p.contribution THEN 'spending'
            WHEN c.kind IN ('income', 'contribution') THEN 'income'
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
WHERE p.amount <> 0 AND (p.contribution OR (c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution')));

ALTER TABLE category_rules DROP COLUMN direction;
-- +goose StatementEnd
