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
-- Use depot values during a link and until a stored balance replaces them. Keep this rule in
-- sync with ListAccounts and the historical calculation in ListBalanceCourse (statistics.sql).
WITH bounds AS (
    SELECT CAST(CAST(@from_day AS text) AS date) AS from_day,
           CAST(CAST(@to_day AS text) AS date) AS to_day
), days AS (
    SELECT g.day::date AS day
    FROM bounds CROSS JOIN generate_series(bounds.from_day, bounds.to_day, interval '1 day') AS g (day)
), own AS (
    SELECT a.id AS account_id, units.currency, a.kind
    FROM accounts a
    JOIN account_currencies units ON units.account_id = a.id AND a.enabled
    WHERE a.id = ANY(@account_ids::uuid[])
), stored AS (
    SELECT account_id, currency, as_of, amount, written_at
    FROM balance_history WHERE account_id = ANY(@account_ids::uuid[])
), booked AS (
    SELECT account_id, currency, booking_date, sum(amount) AS total,
           sum(amount) FILTER (WHERE source <> 'bank' AND matched_key IS NULL) AS extra
    FROM transactions WHERE account_id = ANY(@account_ids::uuid[])
    GROUP BY account_id, currency, booking_date
), links AS (
    -- On a day with several changes the last link decides coverage, but the
    -- first start already stops a later balance from carrying back.
    SELECT DISTINCT ON (account_id, currency, (started_at AT TIME ZONE 'UTC')::date)
           account_id, currency, id, (started_at AT TIME ZONE 'UTC')::date AS started_on,
           min(started_at) OVER (PARTITION BY account_id, currency, (started_at AT TIME ZONE 'UTC')::date) AS first_start,
           ended_at, (ended_at AT TIME ZONE 'UTC')::date AS ended_on
    FROM depot_links WHERE account_id = ANY(@account_ids::uuid[])
    ORDER BY account_id, currency, (started_at AT TIME ZONE 'UTC')::date, started_at DESC, id DESC
), valuations AS (
    SELECT account_id, currency, link_id, as_of, amount, fetched_at
    FROM depot_valuations WHERE account_id = ANY(@account_ids::uuid[]) AND availability = 'complete'
), snapshots AS (
    SELECT DISTINCT ON (account_id, currency, as_of) account_id, currency, as_of, amount
    FROM valuations ORDER BY account_id, currency, as_of, fetched_at DESC
), dates AS (
    -- Include events outside the requested days so both ends of a booking
    -- interval have a running total, even for a balance after to_day.
    SELECT account_id, currency, day FROM own CROSS JOIN days
    UNION SELECT account_id, currency, as_of FROM stored
    UNION SELECT account_id, currency, booking_date FROM booked
    UNION SELECT account_id, currency, started_on FROM links
    UNION SELECT account_id, currency, ended_on FROM links WHERE ended_on IS NOT NULL
    UNION SELECT account_id, currency, as_of FROM snapshots
), timeline AS (
    SELECT d.account_id, d.currency, d.day, b.amount, b.written_at, s.amount AS snapshot, l.id AS link_id, l.ended_at,
           COALESCE(sum(t.total) OVER past, 0) AS total,
           COALESCE(sum(t.extra) OVER past, 0) AS extra,
           max(t.booking_date) OVER past AS last_booking,
           max(b.as_of) OVER past AS previous_balance,
           min(b.as_of) OVER future AS next_balance,
           max(s.as_of) OVER past AS last_snapshot,
           max(l.started_on) OVER past AS last_link,
           min(l.first_start) OVER (backwards ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS next_start
    FROM dates d
    LEFT JOIN stored b ON b.account_id = d.account_id AND b.currency = d.currency AND b.as_of = d.day
    LEFT JOIN booked t ON t.account_id = d.account_id AND t.currency = d.currency AND t.booking_date = d.day
    LEFT JOIN snapshots s ON s.account_id = d.account_id AND s.currency = d.currency AND s.as_of = d.day
    LEFT JOIN links l ON l.account_id = d.account_id AND l.currency = d.currency AND l.started_on = d.day
    WINDOW series AS (PARTITION BY d.account_id, d.currency ORDER BY d.day),
           past AS (series ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW),
           backwards AS (PARTITION BY d.account_id, d.currency ORDER BY d.day DESC),
           future AS (backwards ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW)
), anchors AS (
    -- Each stored balance starts a group going forward and one going
    -- backward. Carry its amount adjusted by the running total just once.
    SELECT t.account_id, t.currency, t.day, t.last_booking, t.previous_balance, t.next_balance,
           t.last_snapshot, t.next_start, t.extra, t.total,
           first_value(t.amount - t.extra) OVER previous AS forward_amount,
           first_value(t.written_at) OVER previous AS previous_write,
           first_value(t.amount - t.total) OVER following_balance AS backward_amount,
           first_value(t.written_at) OVER following_balance AS next_write,
           first_value(t.snapshot) OVER snapshot_group AS depot_amount,
           first_value(t.link_id) OVER link_group AS active_link,
           first_value(t.ended_at) OVER link_group AS ended_at
    FROM timeline t
    WINDOW previous AS (PARTITION BY t.account_id, t.currency, t.previous_balance ORDER BY t.day),
           following_balance AS (PARTITION BY t.account_id, t.currency, t.next_balance ORDER BY t.day DESC),
           snapshot_group AS (PARTITION BY t.account_id, t.currency, t.last_snapshot ORDER BY t.day),
           link_group AS (PARTITION BY t.account_id, t.currency, t.last_link ORDER BY t.day)
), linked_values AS (
    -- A snapshot can predate the link. On its first day take the latest such snapshot.
    SELECT DISTINCT ON (v.link_id, GREATEST(v.as_of, l.started_on))
           v.link_id, GREATEST(v.as_of, l.started_on) AS effective_day, v.amount
    FROM valuations v JOIN links l ON l.id = v.link_id
    ORDER BY v.link_id, GREATEST(v.as_of, l.started_on), v.as_of DESC
), changes AS (
    SELECT a.account_id, a.currency, a.day, a.last_booking, a.previous_balance, a.next_balance,
           a.last_snapshot, a.next_start, a.extra, a.total, a.forward_amount, a.previous_write,
           a.backward_amount, a.next_write, a.depot_amount, a.active_link, a.ended_at,
           (a.ended_at AT TIME ZONE 'UTC')::date AS ended_on, v.amount AS linked_amount,
           max(v.effective_day) OVER (PARTITION BY a.active_link ORDER BY a.day) AS linked_day
    FROM anchors a
    LEFT JOIN linked_values v ON v.link_id = a.active_link AND v.effective_day = a.day
), values_by_day AS (
    -- Once a link ends, add only unmatched bookings after the later of
    -- the end date and the last complete snapshot.
    SELECT c.account_id, c.currency, c.day, c.last_booking, c.previous_balance, c.next_balance,
           c.last_snapshot, c.next_start, c.extra, c.total, c.forward_amount, c.previous_write,
           c.backward_amount, c.next_write, c.depot_amount, c.active_link, c.ended_at, c.ended_on,
           first_value(c.linked_amount) OVER (PARTITION BY c.active_link, c.linked_day ORDER BY c.day) AS covered_amount,
           first_value(c.extra) OVER (PARTITION BY c.account_id, c.currency,
                                      GREATEST(c.last_snapshot, CASE WHEN c.day >= c.ended_on THEN c.ended_on END)
                                      ORDER BY c.day) AS booked_at_end
    FROM changes c
), points AS (
    SELECT d.account_id, d.currency, d.day,
           CASE WHEN d.active_link IS NOT NULL AND (d.ended_on IS NULL OR d.day < d.ended_on) THEN d.covered_amount
                WHEN d.active_link IS NOT NULL AND d.last_snapshot IS NOT NULL AND
                     (d.previous_balance IS NULL OR d.previous_balance < d.last_snapshot
                      OR (d.previous_balance = d.last_snapshot AND d.previous_write < d.ended_at))
                    THEN d.depot_amount + d.extra - d.booked_at_end
                WHEN d.previous_balance IS NULL AND d.last_booking IS NULL THEN NULL
                WHEN d.next_balance IS NOT NULL AND (o.kind <> 'depot' OR d.next_balance = d.day)
                     AND (d.next_start IS NULL OR d.next_balance < (d.next_start AT TIME ZONE 'UTC')::date
                          OR (d.next_balance = (d.next_start AT TIME ZONE 'UTC')::date AND d.next_write < d.next_start))
                    THEN d.backward_amount + d.total
                ELSE d.forward_amount + d.extra
           END AS balance
    FROM values_by_day d
    JOIN own o ON o.account_id = d.account_id AND o.currency = d.currency
    JOIN bounds ON d.day BETWEEN bounds.from_day AND bounds.to_day
)
SELECT account_id, currency::text AS currency, day::text AS day, balance::text AS balance
FROM points
WHERE balance IS NOT NULL
ORDER BY account_id, currency, day
LIMIT 100000;

-- name: ListInterestTaxSettings :many
SELECT s.id AS space_id, s.kind, COALESCE(t.enabled, false)::boolean AS enabled,
       COALESCE(trim_scale(t.rate)::text, '26.375')::text AS rate,
       COALESCE(trim_scale(t.annual_allowance)::text, '1000')::text AS annual_allowance,
       COALESCE(trim_scale(t.remaining_allowance)::text, '1000')::text AS remaining_allowance,
       COALESCE(t.remaining_year, 0)::integer AS remaining_year
FROM spaces s JOIN space_members m ON m.space_id = s.id
LEFT JOIN interest_tax_settings t ON t.space_id = s.id
WHERE m.user_id = @user_id
ORDER BY s.id LIMIT 2;

-- name: SetInterestTaxSettings :exec
INSERT INTO interest_tax_settings (id, space_id, enabled, rate, annual_allowance, remaining_allowance, remaining_year)
VALUES (@id, @space_id, @enabled, CAST(CAST(@rate AS text) AS numeric), CAST(CAST(@annual_allowance AS text) AS numeric),
        CAST(CAST(@remaining_allowance AS text) AS numeric), @remaining_year)
ON CONFLICT (space_id) DO UPDATE SET enabled = excluded.enabled, rate = excluded.rate,
    annual_allowance = excluded.annual_allowance, remaining_allowance = excluded.remaining_allowance,
    remaining_year = excluded.remaining_year, updated_at = now();
