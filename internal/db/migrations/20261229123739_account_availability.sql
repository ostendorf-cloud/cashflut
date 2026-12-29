-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- Check at transaction time. A caller cannot probe another member's sync history
-- by asking for the status at a chosen instant.
-- +goose StatementBegin
CREATE FUNCTION cashflut_account_availability(p_account uuid, p_currency text)
RETURNS text LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog
AS $$
    SELECT CASE
        WHEN l.id IS NULL THEN CASE
            WHEN latest.source IN ('manual', 'import') THEN 'manual'
            WHEN a.bank_kind IS NOT NULL OR a.external_id IS NOT NULL OR a.bank_name IS NOT NULL
              OR EXISTS (SELECT FROM public.balance_history b WHERE b.account_id = a.id AND b.source IN ('bank', 'transaction'))
              OR EXISTS (SELECT FROM public.transactions t WHERE t.account_id = a.id AND (t.source = 'bank' OR t.matched_key IS NOT NULL))
            THEN 'disconnected'
            -- An old snapshot without a source may also be from a removed link.
            WHEN latest.as_of IS NOT NULL AND latest.source IS NULL THEN 'unknown_source'
            ELSE 'manual' END
        WHEN c.deleted_at IS NOT NULL OR c.state <> 'active' OR c.consent_expires_at <= now() THEN 'expired'
        WHEN c.last_synced_at IS NULL THEN 'never_synced'
        WHEN c.last_synced_at <= now() - interval '24 hours' THEN 'stale'
        WHEN l.fetch_state <> 'complete' THEN 'incomplete'
        WHEN NOT (p_currency = ANY(l.balance_currencies)) THEN
            CASE WHEN latest.source = 'manual' THEN 'manual' ELSE 'missing' END
        ELSE 'current'
    END
    FROM public.accounts a
    LEFT JOIN LATERAL (
        SELECT b.source, b.as_of FROM public.balance_history b
        WHERE b.account_id = a.id AND b.currency = p_currency
        ORDER BY b.as_of DESC LIMIT 1
    ) latest ON true
    LEFT JOIN public.account_links l ON l.account_id = a.id AND l.user_id = a.managed_by
    LEFT JOIN public.bank_connections c ON c.user_id = l.user_id AND c.id = l.bank_connection_id
    WHERE a.id = p_account AND EXISTS (
        SELECT FROM public.space_members m
        WHERE m.space_id = a.space_id AND m.user_id = public.cashflut_current_user()
    ) AND CASE WHEN a.currency NOT IN ('', 'XXX') THEN a.currency = p_currency
    ELSE EXISTS (
        SELECT FROM public.account_currencies u WHERE u.account_id = a.id AND u.currency = p_currency
    ) END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_account_availability(uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_account_availability(uuid, text) TO cashflut_app;

-- +goose Down
REVOKE EXECUTE ON FUNCTION cashflut_account_availability(uuid, text) FROM cashflut_app;
DROP FUNCTION cashflut_account_availability(uuid, text);
