-- SPDX-License-Identifier: Elastic-2.0

-- name: ListInterestTerms :many
-- Interest terms of the accounts the person sees, newest first per account and kind.
SELECT t.id, t.space_id, t.account_id, t.kind, t.valid_from::text AS valid_from,
       trim_scale(t.rate)::text AS rate, t.payout,
       COALESCE(t.ends_on::text, '')::text AS ends_on,
       COALESCE(trim_scale(t.amount_limit)::text, '')::text AS amount_limit,
       COALESCE(trim_scale(t.base_rate)::text, '')::text AS base_rate
FROM interest_terms t
WHERE t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('account_id')::uuid IS NULL OR t.account_id = sqlc.narg('account_id'))
  AND (sqlc.narg('kind')::text IS NULL OR t.kind = sqlc.narg('kind'))
ORDER BY t.account_id, t.kind, t.valid_from DESC, t.id DESC
LIMIT 10000;

-- name: CountInterestTerms :one
SELECT count(*) FROM interest_terms WHERE account_id = @account_id;

-- name: InsertInterestTerm :exec
INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on, amount_limit, base_rate)
VALUES (
    @id, @space_id, @account_id, @kind,
    CAST(CAST(@valid_from AS text) AS date),
    CAST(CAST(@rate AS text) AS numeric),
    @payout,
    CAST(CAST(sqlc.narg('ends_on') AS text) AS date),
    CAST(CAST(sqlc.narg('amount_limit') AS text) AS numeric),
    CAST(CAST(sqlc.narg('base_rate') AS text) AS numeric)
);

-- name: UpdateInterestTerm :execrows
UPDATE interest_terms
SET valid_from = CAST(CAST(@valid_from AS text) AS date),
    rate = CAST(CAST(@rate AS text) AS numeric),
    payout = @payout,
    ends_on = CAST(CAST(sqlc.narg('ends_on') AS text) AS date),
    amount_limit = CAST(CAST(sqlc.narg('amount_limit') AS text) AS numeric),
    base_rate = CAST(CAST(sqlc.narg('base_rate') AS text) AS numeric),
    updated_at = now()
WHERE id = @id AND account_id = @account_id AND kind = @kind;

-- name: DeleteInterestTerm :execrows
DELETE FROM interest_terms WHERE id = @id AND account_id = @account_id AND kind = @kind;

-- name: ListInterestBookings :many
-- Transactions that count as interest bookings: category income.interest, or uncategorized with
-- title_kind interest or the ISO bank_code part INTR between hyphens.
SELECT t.id, t.account_id, t.booking_date::text AS booking_date, t.amount::text AS amount, t.currency
FROM transactions t
LEFT JOIN categories c ON c.space_id = t.space_id AND c.id = t.category_id
WHERE t.account_id = ANY(@account_ids::uuid[])
  AND t.booking_date >= CAST(CAST(@since AS text) AS date)
  AND (c.key = 'income.interest'
       OR (t.category_id IS NULL AND (t.title_kind = 'interest' OR 'INTR' = ANY(string_to_array(upper(t.bank_code), '-')))))
ORDER BY t.account_id, t.booking_date, t.id
LIMIT 50000;

-- name: ListDailyBalances :many
-- Daily end-of-day balances of the given accounts between from_day and to_day (both inclusive).
-- Follows the same rule as ListAccounts and ListBalanceCourse in statistics.sql: keep all three the same.
WITH bounds AS (
    SELECT CAST(CAST(@from_day AS text) AS date) AS from_day,
           CAST(CAST(@to_day AS text) AS date) AS to_day
), days AS (
    SELECT g.day::date AS day
    FROM bounds CROSS JOIN generate_series(bounds.from_day, bounds.to_day, interval '1 day') AS g (day)
), own AS (
    SELECT a.id, units.currency, a.kind,
           (SELECT min(b.as_of) FROM balance_history b WHERE b.account_id = a.id AND b.currency = units.currency) AS first_stored,
           (SELECT min(t.booking_date) FROM transactions t WHERE t.account_id = a.id AND t.currency = units.currency) AS first_booked
    FROM accounts a
    JOIN account_currencies units ON units.account_id = a.id
    WHERE a.id = ANY(@account_ids::uuid[])
), tx_daily AS (
    SELECT t.account_id, t.currency, t.booking_date,
           sum(t.amount) AS all_amount,
           COALESCE(sum(t.amount) FILTER (WHERE t.source <> 'bank' AND t.matched_key IS NULL), 0) AS manual_amount
    FROM transactions t
    JOIN own o ON o.id = t.account_id AND o.currency = t.currency
    GROUP BY t.account_id, t.currency, t.booking_date
), tx_cum AS (
    SELECT account_id, currency, booking_date,
           sum(all_amount) OVER (PARTITION BY account_id, currency ORDER BY booking_date) AS cum_all,
           sum(manual_amount) OVER (PARTITION BY account_id, currency ORDER BY booking_date) AS cum_manual
    FROM tx_daily
), bal AS (
    SELECT b.account_id, b.currency, b.as_of, b.amount,
           COALESCE((SELECT c.cum_all FROM tx_cum c WHERE c.account_id = b.account_id AND c.currency = b.currency AND c.booking_date <= b.as_of ORDER BY c.booking_date DESC LIMIT 1), 0) AS cum_all,
           COALESCE((SELECT c.cum_manual FROM tx_cum c WHERE c.account_id = b.account_id AND c.currency = b.currency AND c.booking_date <= b.as_of ORDER BY c.booking_date DESC LIMIT 1), 0) AS cum_manual
    FROM balance_history b
    JOIN own o ON o.id = b.account_id AND o.currency = b.currency
), points AS (
    SELECT o.id AS account_id, o.currency::text AS currency, d.day,
           CASE WHEN d.day < LEAST(o.first_stored, o.first_booked) THEN NULL
                WHEN n.as_of IS NOT NULL THEN n.amount - (n.cum_all - COALESCE(td.cum_all, 0))
                ELSE l.amount + (COALESCE(td.cum_manual, 0) - l.cum_manual)
           END AS balance
    FROM own o CROSS JOIN days d
    LEFT JOIN LATERAL (
        SELECT b.as_of, b.amount, b.cum_all FROM bal b
        WHERE b.account_id = o.id AND b.currency = o.currency AND b.as_of >= d.day AND (o.kind <> 'depot' OR b.as_of = d.day)
        ORDER BY b.as_of LIMIT 1
    ) n ON true
    LEFT JOIN LATERAL (
        SELECT b.as_of, b.amount, b.cum_manual FROM bal b
        WHERE b.account_id = o.id AND b.currency = o.currency AND b.as_of < d.day
        ORDER BY b.as_of DESC LIMIT 1
    ) l ON true
    LEFT JOIN LATERAL (
        SELECT c.cum_all, c.cum_manual FROM tx_cum c
        WHERE c.account_id = o.id AND c.currency = o.currency AND c.booking_date <= d.day
        ORDER BY c.booking_date DESC LIMIT 1
    ) td ON true
)
SELECT account_id, currency, day::text AS day, balance::text AS balance
FROM points
WHERE balance IS NOT NULL
ORDER BY account_id, currency, day
LIMIT 100000;
