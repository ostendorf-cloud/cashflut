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
SELECT r.n::bigint AS position, COALESCE(cashflut_eur((@amounts::text[])[n]::numeric, (@currencies::text[])[n], (@days::text[])[n]::date)::text, '')::text AS eur
FROM generate_subscripts(@amounts::text[], 1) AS r(n)
ORDER BY r.n;
