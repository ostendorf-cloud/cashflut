-- SPDX-License-Identifier: Elastic-2.0

-- name: LockRateImport :one
SELECT pg_try_advisory_xact_lock(832591745) AS acquired;

-- name: LastRateImport :one
SELECT COALESCE(max(updated_at), 'epoch'::timestamptz)::timestamptz AS refreshed FROM exchange_rates;

-- name: InsertRates :exec
INSERT INTO exchange_rates(currency, rate_date, units_per_eur)
SELECT unnest(@currencies::text[]), unnest(@days::text[])::date, unnest(@rates::text[])::numeric
ON CONFLICT (currency, rate_date) DO NOTHING;

-- name: MarkRateImport :exec
UPDATE exchange_rates SET updated_at = now()
WHERE id = (SELECT e.id FROM exchange_rates e ORDER BY e.rate_date DESC, e.currency LIMIT 1);

-- name: ValueAmounts :many
WITH inputs AS (
    SELECT unnest(@amounts::text[]) AS amount, unnest(@currencies::text[]) AS currency,
           unnest(@days::text[]) AS day, generate_series(1,cardinality(@amounts::text[])) AS n
)
SELECT COALESCE(cashflut_eur(i.amount::numeric,i.currency,i.day::date)::text,'')::text AS eur
FROM inputs i ORDER BY i.n;
