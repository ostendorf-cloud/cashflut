-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION cashflut_private_matches(p_space_id uuid)
RETURNS TABLE(transaction_id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY INVOKER SET search_path = pg_catalog, public
AS $$
    WITH owners AS (
        SELECT public.cashflut_iban(a.iban) AS iban, CASE WHEN count(DISTINCT h.user_id) = 1
            THEN min(h.user_id::text)::uuid END AS member_id
        FROM public.space_members h
        JOIN public.space_members p ON p.user_id = h.user_id AND p.kind = 'personal'
        JOIN public.accounts a ON a.space_id = p.space_id
        WHERE h.space_id = p_space_id AND h.kind = 'household'
          AND public.cashflut_iban(a.iban) <> ''
        GROUP BY public.cashflut_iban(a.iban)
    )
    SELECT t.id, o.member_id
    FROM public.transactions t JOIN owners o ON public.cashflut_iban(t.counterparty_iban) = o.iban
    WHERE t.space_id = p_space_id
      AND (t.source = 'bank' OR (t.source = 'import' AND t.matched_key IS NOT NULL))
      AND NOT EXISTS (
          SELECT 1 FROM public.accounts a
          WHERE a.space_id = p_space_id AND public.cashflut_iban(a.iban) = o.iban)
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION cashflut_private_matches(uuid) FROM PUBLIC, cashflut_app;

-- +goose StatementBegin
CREATE FUNCTION cashflut_contribution_members(p_space_id uuid)
RETURNS TABLE(transaction_id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT m.transaction_id, m.user_id
    FROM public.cashflut_private_matches(p_space_id) AS m
    WHERE p_space_id IN (SELECT public.cashflut_current_spaces())
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_contribution_members(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_contribution_members(uuid) TO cashflut_app;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_household_contributions(p_space_id uuid) RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT transaction_id FROM public.cashflut_contribution_members(p_space_id) WHERE user_id IS NOT NULL
$$;
-- +goose StatementEnd

CREATE VIEW contribution_members WITH (security_invoker = true) AS
SELECT m.transaction_id::uuid AS transaction_id, m.user_id::uuid AS user_id
FROM spaces s CROSS JOIN LATERAL cashflut_contribution_members(s.id) AS m(transaction_id, user_id)
WHERE s.kind = 'household';

-- The previous lookup accepted any owner. Recheck automatic categories
-- as the migration owner, who has no current household.
WITH matched AS MATERIALIZED (
    SELECT m.transaction_id FROM spaces s
    CROSS JOIN LATERAL cashflut_private_matches(s.id) m
    WHERE s.kind='household' AND m.user_id IS NOT NULL
)
UPDATE transactions t SET category_id=NULL, category_source=NULL, updated_at=now()
FROM categories c
WHERE c.id=t.category_id AND c.key='contributions' AND t.category_source='transfer'
  AND NOT EXISTS (SELECT FROM matched WHERE transaction_id=t.id);

-- +goose Down
DROP VIEW contribution_members;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_household_contributions(p_space_id uuid) RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT t.id FROM public.transactions t
    WHERE t.space_id = p_space_id
      AND (t.source = 'bank' OR (t.source = 'import' AND t.matched_key IS NOT NULL))
      AND p_space_id IN (SELECT public.cashflut_current_spaces())
      AND public.cashflut_iban(t.counterparty_iban) IN (
          SELECT public.cashflut_iban(a.iban)
          FROM public.space_members h
          JOIN public.space_members p ON p.user_id = h.user_id AND p.kind = 'personal'
          JOIN public.accounts a ON a.space_id = p.space_id
          WHERE h.space_id = p_space_id AND h.kind = 'household' AND a.iban <> '')
$$;
-- +goose StatementEnd
DROP FUNCTION cashflut_contribution_members(uuid);
DROP FUNCTION cashflut_private_matches(uuid);
