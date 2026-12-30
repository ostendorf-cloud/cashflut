-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE category_rules ADD COLUMN person_id uuid,
    ADD CONSTRAINT category_rules_person_fk FOREIGN KEY (space_id,person_id) REFERENCES household_people(space_id,id) ON DELETE CASCADE NOT VALID,
    ADD CONSTRAINT category_rules_target CHECK (person_id IS NULL OR (counterparty_iban IS NULL)) NOT VALID;
CREATE INDEX CONCURRENTLY category_rules_person_idx ON category_rules (space_id,person_id) WHERE person_id IS NOT NULL;
ALTER TABLE category_rules VALIDATE CONSTRAINT category_rules_person_fk, VALIDATE CONSTRAINT category_rules_target;
ALTER TABLE recurring_incomes ADD COLUMN person_id uuid,
    ADD CONSTRAINT recurring_incomes_person_fk FOREIGN KEY (space_id,person_id) REFERENCES household_people(space_id,id) ON DELETE CASCADE NOT VALID,
    ADD CONSTRAINT recurring_incomes_target CHECK (person_id IS NULL OR (billing_interval='monthly' AND counterparty_iban='' AND counterparty_name='')) NOT VALID;
CREATE INDEX CONCURRENTLY recurring_incomes_person_idx ON recurring_incomes (space_id,person_id) WHERE person_id IS NOT NULL;
ALTER TABLE recurring_incomes VALIDATE CONSTRAINT recurring_incomes_person_fk, VALIDATE CONSTRAINT recurring_incomes_target;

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

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM category_rules WHERE person_id IS NOT NULL)
        OR EXISTS (SELECT FROM recurring_incomes WHERE person_id IS NOT NULL) THEN
        RAISE EXCEPTION 'downgrade would remove contribution targets';
    END IF;
END
$$;

CREATE OR REPLACE VIEW contribution_matches WITH (security_invoker = true) AS
WITH candidates AS (
    SELECT transaction_id, user_id, NULL::uuid AS person_id FROM contribution_members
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

ALTER TABLE category_rules DROP COLUMN person_id;
ALTER TABLE recurring_incomes DROP COLUMN person_id;
-- +goose StatementEnd
