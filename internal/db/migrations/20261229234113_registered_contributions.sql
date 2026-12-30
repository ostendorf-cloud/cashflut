-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE VIEW contribution_matches WITH (security_invoker = true) AS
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

-- +goose Down
DROP VIEW contribution_matches;
