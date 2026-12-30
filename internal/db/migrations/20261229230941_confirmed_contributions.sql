-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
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

UPDATE transactions t
SET category_id = NULL, category_source = NULL, updated_at = now()
FROM categories c
WHERE c.id = t.category_id AND c.key = 'contributions'
  AND t.category_source = 'transfer' AND t.source = 'import' AND t.matched_key IS NULL;

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_household_contributions(p_space_id uuid) RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT t.id FROM public.transactions t
    WHERE t.space_id = p_space_id
      AND p_space_id IN (SELECT public.cashflut_current_spaces())
      AND public.cashflut_iban(t.counterparty_iban) IN (
          SELECT public.cashflut_iban(a.iban)
          FROM public.space_members h
          JOIN public.space_members p ON p.user_id = h.user_id AND p.kind = 'personal'
          JOIN public.accounts a ON a.space_id = p.space_id
          WHERE h.space_id = p_space_id AND h.kind = 'household' AND a.iban <> '')
$$;
-- +goose StatementEnd
