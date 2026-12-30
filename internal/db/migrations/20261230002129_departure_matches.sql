-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_leave_space(p_space_id uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM 1 FROM public.spaces WHERE id = p_space_id FOR UPDATE;
    DELETE FROM public.space_members WHERE space_id = p_space_id AND user_id = public.cashflut_current_user();
    IF NOT FOUND THEN RETURN; END IF;
    IF NOT EXISTS (SELECT FROM public.space_members WHERE space_id = p_space_id) THEN
        DELETE FROM public.spaces WHERE id = p_space_id;
        RETURN;
    END IF;

    -- The caller can no longer read the household. Resolve competing IBANs
    -- here, after the membership and its linked registrations have gone.
    WITH candidates AS (
        SELECT transaction_id, user_id, NULL::uuid AS person_id
        FROM public.cashflut_private_matches(p_space_id)
        UNION ALL
        SELECT t.id, p.user_id, CASE WHEN p.user_id IS NULL THEN p.id END
        FROM public.transactions t
        JOIN public.household_person_ibans i ON i.space_id=t.space_id AND i.iban=public.cashflut_iban(t.counterparty_iban)
        JOIN public.household_people p ON p.id=i.person_id
        WHERE t.space_id=p_space_id AND NOT EXISTS (
            SELECT FROM public.accounts a WHERE a.space_id=p_space_id AND public.cashflut_iban(a.iban)=i.iban)
    ), matched AS (
        SELECT transaction_id FROM candidates GROUP BY transaction_id
        HAVING bool_and(user_id IS NOT NULL OR person_id IS NOT NULL)
           AND count(DISTINCT user_id)+count(DISTINCT person_id)=1
    )
    UPDATE public.transactions t SET category_id=c.id, category_source='transfer', updated_at=now()
    FROM public.categories c, matched m
    WHERE t.id=m.transaction_id AND t.space_id=p_space_id AND c.space_id=p_space_id AND c.key='contributions'
      AND (t.category_source IS NULL OR t.category_source IN ('ai','transfer'))
      AND t.category_id IS DISTINCT FROM c.id;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_leave_space(p_space_id uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
BEGIN
    PERFORM 1 FROM public.spaces WHERE id = p_space_id FOR UPDATE;
    DELETE FROM public.space_members WHERE space_id = p_space_id AND user_id = public.cashflut_current_user();
    IF FOUND AND NOT EXISTS (SELECT FROM public.space_members WHERE space_id = p_space_id) THEN
        DELETE FROM public.spaces WHERE id = p_space_id;
    END IF;
END
$$;
-- +goose StatementEnd
