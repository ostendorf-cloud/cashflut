-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE OR REPLACE VIEW open_purchases WITH (security_invoker = true) AS
SELECT b.id,b.user_id,b.space_id,b.booking_date,b.counterparty_name,b.currency,-b.amount AS booked,
       b.available,e.payer
FROM recipient_balances b JOIN repayment_expectations e ON e.purchase_id = b.id AND e.space_id = b.space_id
WHERE b.amount < 0 AND b.available > 0 AND NOT e.cleared;

-- Check the bank details even if a rule overrode the category.
CREATE OR REPLACE VIEW repayment_candidates WITH (security_invoker = true) AS
SELECT t.id,t.space_id,t.amount,t.currency,t.booking_date,t.counterparty_name,t.purpose,t.created_at,
       encode(sha256(convert_to(jsonb_build_array(t.id,public.cashflut_iban(t.counterparty_iban),
              lower(btrim(t.counterparty_name)))::text,'UTF8')),'hex') AS payer_reference,
       cashflut_payer(t.counterparty_iban,t.counterparty_name) AS identity,
       lower(btrim(t.counterparty_name)) AS label, b.available,b.personal_available,b.person_id,b.user_id,
       lower(btrim(e.payer)) AS expected
FROM enabled_transactions t
JOIN recipient_balances b ON b.id = t.id
LEFT JOIN repayment_expectations e ON e.purchase_id = t.id AND e.space_id = t.space_id
LEFT JOIN categories c ON c.id = t.category_id
WHERE (b.available > 0 OR b.personal_available > 0)
  AND (c.kind IS NULL OR c.kind NOT IN ('transfer','contribution'))
  AND NOT COALESCE(e.cleared,false)
  AND (t.counterparty_iban = '' OR (
      NOT EXISTS (SELECT 1 FROM accounts a WHERE a.enabled AND a.iban <> '' AND (a.space_id = t.space_id OR t.space_id = b.person_id)
                    AND cashflut_iban(a.iban) = cashflut_iban(t.counterparty_iban))
      AND t.id NOT IN (SELECT x.id FROM cashflut_household_contributions(t.space_id) AS x(id))));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_idle_connections(p_idle_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.user_id
    FROM public.bank_connections c
    LEFT JOIN LATERAL (
        SELECT r.state, r.created_at, r.error_code, r.finished_at FROM public.sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 1
    ) latest ON true
    -- Apply the waits in scheduledAt before the batch limit. Manual reads can
    -- affect spacing but never consume a slot or replace an unattended refusal.
    LEFT JOIN LATERAL (
        SELECT recent.error_code, recent.finished_at, recent.retry_at,
               count(*) FILTER (WHERE recent.created_at > now() - interval '24 hours') OVER () AS reads,
               count(*) FILTER (WHERE recent.scheduled AND recent.created_at > now() - interval '24 hours') OVER () AS scheduled
        FROM (
            SELECT r.id, r.created_at, r.scheduled, r.error_code, r.finished_at, r.retry_at
            FROM public.sync_runs r
            WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id AND NOT r.attended
            ORDER BY r.created_at DESC, r.id DESC
            LIMIT 4
        ) recent
        ORDER BY recent.created_at DESC, recent.id DESC
        LIMIT 1
    ) unattended ON true
    WHERE c.state = 'active' AND c.deleted_at IS NULL
      AND NOT EXISTS (
          SELECT 1 FROM public.account_links l JOIN public.accounts a ON a.id = l.account_id
          WHERE l.user_id = c.user_id AND l.bank_connection_id = c.id
          GROUP BY l.bank_connection_id HAVING bool_and(NOT a.enabled))
      AND (latest.state IS NULL
           OR (latest.state IN ('succeeded', 'failed')
               AND ((latest.error_code = 'bank_rate_limited' AND latest.finished_at IS NOT NULL)
                    OR latest.created_at <= now() - make_interval(secs => p_idle_seconds))))
      AND coalesce(unattended.reads, 0) < 4
      AND coalesce(unattended.scheduled, 0) < 3
      AND (unattended.error_code IS DISTINCT FROM 'bank_rate_limited'
           OR unattended.finished_at IS NULL
           OR coalesce(unattended.retry_at, unattended.finished_at + interval '6 hours') <= now())
    ORDER BY latest.created_at NULLS FIRST, c.id
    LIMIT 100
$$;
-- +goose StatementEnd

-- +goose Down
CREATE OR REPLACE VIEW open_purchases WITH (security_invoker = true) AS
SELECT b.id,b.user_id,b.space_id,b.booking_date,b.counterparty_name,b.currency,-b.amount AS booked,
       b.available,e.payer
FROM repayment_balances b JOIN repayment_expectations e ON e.purchase_id = b.id AND e.space_id = b.space_id
WHERE b.amount < 0 AND b.available > 0 AND NOT e.cleared;

-- Check the bank details even if a rule overrode the category.
CREATE OR REPLACE VIEW repayment_candidates WITH (security_invoker = true) AS
SELECT t.id,t.space_id,t.amount,t.currency,t.booking_date,t.counterparty_name,t.purpose,t.created_at,
       encode(sha256(convert_to(jsonb_build_array(t.id,public.cashflut_iban(t.counterparty_iban),
              lower(btrim(t.counterparty_name)))::text,'UTF8')),'hex') AS payer_reference,
       cashflut_payer(t.counterparty_iban,t.counterparty_name) AS identity,
       lower(btrim(t.counterparty_name)) AS label, b.available,b.personal_available,b.person_id,b.user_id,
       lower(btrim(e.payer)) AS expected
FROM transactions t
JOIN repayment_balances b ON b.id = t.id
LEFT JOIN repayment_expectations e ON e.purchase_id = t.id AND e.space_id = t.space_id
LEFT JOIN categories c ON c.id = t.category_id
WHERE (b.available > 0 OR b.personal_available > 0)
  AND (c.kind IS NULL OR c.kind NOT IN ('transfer','contribution'))
  AND NOT COALESCE(e.cleared,false)
  AND (t.counterparty_iban = '' OR (
      NOT EXISTS (SELECT 1 FROM accounts a WHERE a.iban <> '' AND (a.space_id = t.space_id OR t.space_id = b.person_id)
                    AND cashflut_iban(a.iban) = cashflut_iban(t.counterparty_iban))
      AND t.id NOT IN (SELECT x.id FROM cashflut_household_contributions(t.space_id) AS x(id))));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_idle_connections(p_idle_seconds integer)
RETURNS TABLE (id uuid, user_id uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    SELECT c.id, c.user_id
    FROM public.bank_connections c
    LEFT JOIN LATERAL (
        SELECT r.state, r.created_at, r.error_code, r.finished_at FROM public.sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 1
    ) latest ON true
    -- Apply the waits in scheduledAt before the batch limit. Manual reads can
    -- affect spacing but never consume a slot or replace an unattended refusal.
    LEFT JOIN LATERAL (
        SELECT recent.error_code, recent.finished_at, recent.retry_at,
               count(*) FILTER (WHERE recent.created_at > now() - interval '24 hours') OVER () AS reads,
               count(*) FILTER (WHERE recent.scheduled AND recent.created_at > now() - interval '24 hours') OVER () AS scheduled
        FROM (
            SELECT r.id, r.created_at, r.scheduled, r.error_code, r.finished_at, r.retry_at
            FROM public.sync_runs r
            WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id AND NOT r.attended
            ORDER BY r.created_at DESC, r.id DESC
            LIMIT 4
        ) recent
        ORDER BY recent.created_at DESC, recent.id DESC
        LIMIT 1
    ) unattended ON true
    WHERE c.state = 'active' AND c.deleted_at IS NULL
      AND (latest.state IS NULL
           OR (latest.state IN ('succeeded', 'failed')
               AND ((latest.error_code = 'bank_rate_limited' AND latest.finished_at IS NOT NULL)
                    OR latest.created_at <= now() - make_interval(secs => p_idle_seconds))))
      AND coalesce(unattended.reads, 0) < 4
      AND coalesce(unattended.scheduled, 0) < 3
      AND (unattended.error_code IS DISTINCT FROM 'bank_rate_limited'
           OR unattended.finished_at IS NULL
           OR coalesce(unattended.retry_at, unattended.finished_at + interval '6 hours') <= now())
    ORDER BY latest.created_at NULLS FIRST, c.id
    LIMIT 100
$$;
-- +goose StatementEnd
