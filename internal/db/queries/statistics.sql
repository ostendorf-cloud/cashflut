-- SPDX-License-Identifier: Elastic-2.0

-- name: ListMonthlySums :many
-- The chosen period and the 12 before it, per currency, from the period of the oldest transaction on.
-- starts are the first days, ascending. last_day ends the chosen period, and month is its name. A
-- booking before the first start falls into period 0.
WITH periods AS (
    SELECT CAST(p.start AS date) AS start, p.n::int AS n
    FROM unnest(@starts::text[]) WITH ORDINALITY AS p (start, n)
), chosen AS (
    SELECT CAST(@starts::text[] AS date[]) AS starts, cardinality(@starts::text[]) AS n,
           CAST(CAST(@last_day AS text) AS date) AS last_day, CAST(CAST(@month AS text) AS date) AS month
), counted AS (
    SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency,
           v.transaction_id, v.booking_date, width_bucket(v.booking_date, chosen.starts) AS period, v.side,
           CASE WHEN @report_eur::boolean THEN cashflut_eur(v.adjusted, v.currency, v.booking_date) ELSE v.adjusted END AS amount
    FROM counted_transactions v, chosen
    WHERE v.user_id = @user_id AND v.view = @view AND v.booking_date <= chosen.last_day
      AND (sqlc.narg('account_id')::uuid IS NULL OR v.account_id = sqlc.narg('account_id'))
), currencies AS (
    -- full_months is how many periods the average of ListCategorySums covers: keep both the same.
    SELECT c.currency, c.first_period,
           (SELECT LEAST(12, count(*)) FROM periods p WHERE p.n < chosen.n AND p.start > c.oldest) AS full_months
    FROM (SELECT currency, min(period) AS first_period, max(period) AS last_period, min(booking_date) AS oldest
          FROM counted GROUP BY currency) c, chosen
    WHERE c.last_period >= 1
), sums AS (
    SELECT u.currency, u.full_months, p.n,
           count(DISTINCT c.transaction_id) FILTER (WHERE c.amount IS NULL) AS excluded,
           count(c.amount) AS valued,
           COALESCE(sum(c.amount) FILTER (WHERE c.side = 'income'), 0) AS income,
           COALESCE(-sum(c.amount) FILTER (WHERE c.side = 'spending'), 0) AS spending,
           COALESCE(-sum(c.amount) FILTER (WHERE c.side = 'saved'), 0) AS saved
    FROM periods p
    JOIN currencies u ON u.first_period <= p.n
    LEFT JOIN counted c ON c.currency = u.currency AND c.period = p.n
    GROUP BY u.currency, u.full_months, p.n
)
SELECT currency, excluded::bigint AS excluded, valued::bigint AS valued,
       to_char(chosen.month - make_interval(months => chosen.n - sums.n), 'YYYY-MM')::text AS month, income::text AS income, spending::text AS spending,
       (income - spending)::text AS remaining, saved::text AS saved, (income - spending - saved)::text AS after_saving,
       COALESCE(CASE WHEN income > 0 THEN round((income - spending) * 100 / income, 1) END::text, '')::text AS savings_rate,
       full_months::int AS average_months
FROM sums CROSS JOIN chosen
ORDER BY currency, sums.n
LIMIT 1000;

-- name: ListCategorySums :many
-- The spending of the chosen period per category with the periods to compare, which starts holds as in
-- ListMonthlySums. A main category has a row with is_main and one per subcategory. Categories of two
-- spaces with the same key are one.
WITH periods AS (
    SELECT CAST(p.start AS date) AS start, p.n::int AS n
    FROM unnest(@starts::text[]) WITH ORDINALITY AS p (start, n)
), chosen AS (
    SELECT CAST(@starts::text[] AS date[]) AS starts, cardinality(@starts::text[]) AS n,
           CAST(CAST(@last_day AS text) AS date) AS last_day
), counted AS (
    SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency,
           v.transaction_id, v.booking_date, width_bucket(v.booking_date, chosen.starts) AS period, v.side,
           CASE WHEN @report_eur::boolean THEN cashflut_eur(v.adjusted, v.currency, v.booking_date) ELSE v.adjusted END AS amount, v.main_id, v.sub_id,
           COALESCE(v.main_key, v.main_id::text, '') AS main, COALESCE(v.sub_key, v.sub_id::text) AS sub
    FROM counted_transactions v, chosen
    WHERE v.user_id = @user_id AND v.view = @view AND v.booking_date <= chosen.last_day
      AND (sqlc.narg('account_id')::uuid IS NULL OR v.account_id = sqlc.narg('account_id'))
), spans AS (
    -- The period of the oldest transaction is seldom complete, so the average starts after it.
    SELECT f.currency, f.first_period,
           (SELECT LEAST(12, count(*)) FROM periods p WHERE p.n < chosen.n AND p.start > f.oldest) AS full_months
    FROM (SELECT currency, min(period) AS first_period, min(booking_date) AS oldest FROM counted GROUP BY currency) f, chosen
), sums AS (
    SELECT c.currency, c.main, c.sub, GROUPING(c.sub) = 1 AS is_main,
           array_remove(array_agg(DISTINCT c.main_id), NULL) AS main_ids, array_remove(array_agg(DISTINCT c.sub_id), NULL) AS sub_ids,
           COALESCE(-sum(c.amount) FILTER (WHERE c.period = chosen.n), 0) AS spent,
           COALESCE(-sum(c.amount) FILTER (WHERE c.period = chosen.n - 1), 0) AS previous,
           COALESCE(-sum(c.amount) FILTER (WHERE c.period = chosen.n - 12), 0) AS last_year,
           COALESCE(-sum(c.amount) FILTER (WHERE c.period < chosen.n AND c.period >= chosen.n - s.full_months), 0) AS total
    FROM counted c JOIN spans s ON s.currency = c.currency CROSS JOIN chosen
    WHERE c.side = 'spending' AND c.amount IS NOT NULL AND c.period >= 1
    GROUP BY c.currency, c.main, GROUPING SETS ((), (c.sub))
)
SELECT x.currency, x.is_main::boolean AS is_main, x.main::text AS main,
       (CASE WHEN x.is_main THEN x.main_ids ELSE x.sub_ids END)::uuid[] AS category_ids, x.spent::text AS spent,
       COALESCE(CASE WHEN chosen.n - 1 >= s.first_period THEN x.previous END::text, '')::text AS previous_month,
       COALESCE(CASE WHEN chosen.n - 12 >= s.first_period THEN x.last_year END::text, '')::text AS same_month_last_year,
       COALESCE(CASE WHEN s.full_months > 0 THEN round(x.total / s.full_months, 2) END::text, '')::text AS average
FROM sums x JOIN spans s ON s.currency = x.currency CROSS JOIN chosen
WHERE x.is_main OR x.sub IS NOT NULL
ORDER BY x.currency, x.spent DESC, x.main, x.is_main DESC, x.sub
LIMIT 5000;

-- name: ListCounterpartySums :many
-- The 10 counterparties with the most spending in the chosen days, per currency. The case of a name does not
-- count, and the newest spelling is shown.
WITH named AS (
    SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency,
           lower(v.counterparty_name) AS key,
           -sum(CASE WHEN @report_eur::boolean THEN cashflut_eur(v.adjusted,v.currency,v.booking_date) ELSE v.adjusted END) AS spent,
           (array_agg(v.counterparty_name ORDER BY v.booking_date DESC, v.transaction_id DESC))[1] AS name
    FROM counted_transactions v
    WHERE v.user_id = @user_id AND v.view = @view AND v.side = 'spending' AND v.counterparty_name <> ''
      AND v.booking_date >= CAST(CAST(@first_day AS text) AS date)
      AND v.booking_date <= CAST(CAST(@last_day AS text) AS date)
    GROUP BY 1, lower(v.counterparty_name)
), ranked AS (
    SELECT *, row_number() OVER (PARTITION BY currency ORDER BY spent DESC, key) AS place FROM named WHERE spent > 0
)
SELECT currency, name::text AS name, spent::text AS spent FROM ranked
WHERE place <= 10
ORDER BY currency, place
LIMIT 500;

-- name: ListBalanceCourse :many
-- The balance at the end of the chosen month and the preceding 12 months or all history, through today.
-- period_ends, both or neither with period_months, replace the last days of these months.
-- With a stored balance on that day or later, it is the next one minus the transactions in between.
-- Depot links take precedence over stored balances. Keep this calculation in sync with
-- ListDailyBalances in interest.sql and the latest balance in ListAccounts.
-- A depot has no course between its values: it keeps the last one until the next.
-- A row with an empty account_id is the total of a month. A row with one is that account in the chosen
-- month. balance is the sum with the stored signs. net is the one of the net worth, where a loan is
-- always a minus, and assets and debts are its parts above and below zero.
WITH chosen AS (
    SELECT CAST(CAST(@month AS text) AS date) AS month, CAST(CAST(@today AS text) AS date) AS today
), own AS (
    SELECT a.id, units.currency, a.name, a.kind,
           CASE WHEN @view::text = 'household' OR s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END AS percent,
           (SELECT min(b.as_of) FROM balance_history b WHERE b.account_id = a.id AND b.currency = units.currency) AS first_stored,
           (SELECT min(t.booking_date) FROM enabled_transactions t WHERE t.account_id = a.id AND t.currency = units.currency) AS first_booked
    FROM accounts a JOIN account_currencies units ON units.account_id = a.id AND a.enabled
    JOIN spaces s ON s.id = a.space_id
    JOIN space_members m ON m.space_id = a.space_id AND m.user_id = @user_id
    LEFT JOIN account_shares sh ON sh.account_id = a.id AND sh.user_id = m.user_id
    WHERE (@view::text = 'household' AND s.kind = 'household')
       OR (@view::text = 'person' AND (s.kind = 'personal' OR NOT EXISTS (
           SELECT FROM overview_settings o WHERE o.user_id = @user_id AND o.household_mode = 'contributions'
       )))
), bounds AS (
    SELECT CASE WHEN @all_history::boolean THEN
        (SELECT min(least(o.first_stored,o.first_booked,
            (SELECT min(v.as_of) FROM depot_valuations v WHERE v.account_id=o.id AND v.currency=o.currency)))
         FROM own o WHERE o.percent > 0) END AS earliest
), days AS (
    SELECT m.month::date AS month, LEAST(COALESCE(
               CAST((sqlc.narg('period_ends')::text[])[array_position(sqlc.narg('period_months')::text[], to_char(m.month, 'YYYY-MM-DD'))] AS date),
               (m.month + interval '1 month')::date - 1), chosen.today) AS day
    FROM chosen CROSS JOIN bounds CROSS JOIN generate_series(least(chosen.month,coalesce(date_trunc('month',bounds.earliest::timestamp),chosen.month - interval '12 months')), chosen.month, interval '1 month') AS m (month)
    WHERE m.month <= chosen.today OR to_char(m.month, 'YYYY-MM-DD') = ANY (sqlc.narg('period_months')::text[])
), anchors AS (
    SELECT o.currency, o.id, o.name, o.kind, d.month, d.day, o.percent,
           d.day < o.first_stored AND NOT v.from_depot AS computed,
           CASE WHEN v.from_depot THEN v.amount
                WHEN d.day < LEAST(o.first_stored, o.first_booked) THEN NULL
                WHEN n.as_of IS NOT NULL THEN n.amount
                ELSE v.amount END AS amount,
           CASE WHEN v.covered THEN d.day
                ELSE COALESCE(n.as_of, v.booked_until, d.day) END AS anchor_day,
           v.from_depot, v.covered, v.as_of, v.valuation_id,
           (v.failed OR (v.failed_now AND d.day = chosen.today)) AS failed,
           -- The limits of days are those of internal/account/valuation.go: keep both the same.
           v.covered AND v.amount IS NOT NULL AND (v.failed OR (v.failed_now AND d.day = chosen.today) OR v.as_of < d.day - 1
               OR COALESCE((v.quoted_at AT TIME ZONE 'UTC')::date < d.day - 3, false)
               OR COALESCE((v.broker_at AT TIME ZONE 'UTC')::date < d.day - 3, false)) AS stale
    FROM own o CROSS JOIN days d CROSS JOIN chosen
    CROSS JOIN LATERAL cashflut_account_value(o.id, o.currency, d.day) AS v
        (from_depot, covered, amount, as_of, booked_until, valuation_id, fetched_at, broker_at, quoted_at, failed, failed_now, source)
    LEFT JOIN LATERAL (
        SELECT b.as_of, b.amount FROM balance_history b WHERE b.account_id = o.id AND b.currency = o.currency AND b.as_of >= d.day AND (o.kind <> 'depot' OR b.as_of = d.day)
          -- A balance from after the start of a later link says nothing about a day before it.
          AND NOT EXISTS (
              SELECT 1 FROM depot_links k
              WHERE k.account_id = o.id AND k.currency = o.currency AND (k.started_at AT TIME ZONE 'UTC')::date > d.day
                AND ((k.started_at AT TIME ZONE 'UTC')::date < b.as_of
                     OR ((k.started_at AT TIME ZONE 'UTC')::date = b.as_of AND b.written_at >= k.started_at)))
        ORDER BY b.as_of LIMIT 1
    ) n ON NOT v.from_depot
    WHERE o.percent > 0
), spans AS (
    SELECT id, currency, min(least(day, anchor_day)) AS start_day, max(greatest(day, anchor_day)) AS end_day
    FROM anchors WHERE amount IS NOT NULL AND day <> anchor_day
    GROUP BY id, currency
), events AS (
    -- Include both endpoints even on days without bookings. Each booking enters the running totals once.
    SELECT id, currency, day, 0::numeric AS booked, 0::numeric AS manual FROM anchors
    UNION ALL
    SELECT id, currency, anchor_day, 0, 0 FROM anchors
    UNION ALL
    SELECT t.account_id, t.currency, t.booking_date, t.amount,
           CASE WHEN t.source <> 'bank' AND t.matched_key IS NULL THEN t.amount ELSE 0 END
    FROM spans r JOIN enabled_transactions t ON t.account_id = r.id AND t.currency = r.currency
        AND t.booking_date > r.start_day AND t.booking_date <= r.end_day
), running AS (
    SELECT id, currency, day, sum(sum(booked)) OVER timeline AS booked, sum(sum(manual)) OVER timeline AS manual
    FROM events
    GROUP BY id, currency, day
    WINDOW timeline AS (PARTITION BY id, currency ORDER BY day)
), points AS (
    SELECT a.currency, a.month, a.day, a.id, a.name, a.kind, a.percent, a.computed, a.from_depot, a.covered,
           a.as_of, a.valuation_id, a.failed, a.stale,
           -- Work back from the next balance with all bookings, forward only with unmatched manual entries.
           a.amount + CASE WHEN a.anchor_day > a.day THEN d.booked - b.booked
                           ELSE d.manual - b.manual END AS balance
    FROM anchors a
    JOIN running d ON d.id = a.id AND d.currency = a.currency AND d.day = a.day
    JOIN running b ON b.id = a.id AND b.currency = a.currency AND b.day = a.anchor_day
), parts AS (
    SELECT currency, month, day, id, name, kind, computed, from_depot, covered, as_of, valuation_id, failed, stale,
           CASE WHEN percent = 100 THEN balance ELSE round(balance * percent / 100, 2) END AS part
    FROM points
), valued AS MATERIALIZED (
    SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE currency END::text AS currency,
           month, id, name, kind, computed, from_depot, covered, as_of, valuation_id, failed, stale,
           CASE WHEN @report_eur::boolean THEN cashflut_eur(part,currency,day) ELSE part END AS part
    FROM parts
), counted AS (
    SELECT currency, month, id, name, kind, computed, from_depot, covered, as_of, valuation_id, failed, stale, part,
           CASE WHEN kind = 'loan' THEN -abs(part) ELSE part END AS net
    FROM valued
), sums AS (
    SELECT currency, month, id, name, kind, GROUPING(id) = 1 AS is_total,
           sum(part) AS balance, sum(net) AS net,
           COALESCE(sum(net) FILTER (WHERE net > 0), 0) AS assets,
           COALESCE(sum(net) FILTER (WHERE net < 0), 0) AS debts,
           COALESCE(bool_or(computed) FILTER (WHERE part IS NOT NULL), false) AS computed,
           count(*) FILTER (WHERE part IS NULL) AS accounts_missing,
           count(*) FILTER (WHERE stale) AS accounts_stale,
           COALESCE(bool_or(from_depot), false) AS from_depot, COALESCE(bool_or(covered), false) AS depot_linked,
           COALESCE(bool_or(failed), false) AS depot_failed, max(as_of) AS valued_on,
           -- One row per account and month, so this is its valuation.
           (array_agg(valuation_id))[1] AS valuation_id
    FROM counted
    GROUP BY GROUPING SETS ((currency, month), (currency, month, id, name, kind))
), changes AS (
    SELECT currency, month, id, name, kind, is_total, balance, net, assets, debts, computed,
           accounts_missing, accounts_stale, from_depot, depot_linked, depot_failed, valued_on, valuation_id,
           lag(net) OVER series AS previous,
           CASE WHEN accounts_missing=0 THEN net - lag(CASE WHEN accounts_missing=0 THEN net END) OVER series END AS change,
           CASE WHEN accounts_missing=0 THEN net - lag(CASE WHEN accounts_missing=0 THEN net END,12) OVER series END AS year_change
    FROM sums
    WINDOW series AS (PARTITION BY currency,id ORDER BY month)
)
SELECT COALESCE(s.previous::text,'')::text AS previous, COALESCE(s.change::text,'')::text AS change,
       COALESCE(s.year_change::text,'')::text AS year_change, s.currency, to_char(s.month, 'YYYY-MM')::text AS month, COALESCE(s.id::text, '')::text AS account_id,
       COALESCE(s.name, '')::text AS account_name, COALESCE(s.kind, '')::text AS account_kind,
       COALESCE(s.balance::text, '')::text AS balance, COALESCE(s.net::text, '')::text AS net,
       s.assets::text AS assets, s.debts::text AS debts, s.computed::boolean AS computed,
       s.accounts_missing::int AS accounts_missing, s.accounts_stale::int AS accounts_stale,
       s.from_depot::boolean AS from_depot, s.depot_linked::boolean AS depot_linked, s.depot_failed::boolean AS depot_failed,
       COALESCE(s.valued_on::text, '')::text AS valued_on, d.day::text AS day, val.fetched_at, val.broker_at, val.quoted_at
FROM changes s
JOIN days d ON d.month = s.month
LEFT JOIN depot_valuations val ON val.id = s.valuation_id AND NOT s.is_total
WHERE s.is_total OR s.month = CAST(CAST(@month AS text) AS date)
ORDER BY s.currency, s.month, s.is_total DESC, s.name, s.id
LIMIT CASE WHEN @all_history::boolean THEN NULL ELSE 5000 END;

-- name: ListCountedTransactions :many
-- The transactions behind a figure, newest first, each with what it counts.
WITH eligible AS NOT MATERIALIZED (
SELECT v.transaction_id,
       COALESCE(CASE WHEN @report_eur::boolean THEN cashflut_eur(
           CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END,
           v.currency, v.booking_date)::text END, '')::text AS counted_eur,
       (CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END)::text AS counted_amount, v.booking_date AS booked
FROM report_transactions v
WHERE v.user_id = @user_id AND v.view = CASE WHEN sqlc.narg('space_id')::uuid IS NOT NULL AND @view::text = 'person' THEN 'scoped' ELSE @view::text END AND (@report_eur::boolean OR @currency::text = '' OR v.currency = @currency) AND v.side = ANY(@sides::text[])
  AND (sqlc.narg('account_id')::uuid IS NULL OR v.account_id = sqlc.narg('account_id'))
  AND v.booking_date >= CAST(CAST(@first_day AS text) AS date)
  AND v.booking_date <= CAST(CAST(@last_day AS text) AS date)
  AND (sqlc.narg('category_ids')::uuid[] IS NULL
       OR v.main_id = ANY(sqlc.narg('category_ids')::uuid[]) OR v.sub_id = ANY(sqlc.narg('category_ids')::uuid[]))
  AND (NOT @unsorted::boolean OR v.main_id IS NULL)
  AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('counterparty')::text IS NULL OR lower(v.counterparty_name) = lower(btrim(sqlc.narg('counterparty')::text)))
  AND (sqlc.narg('budget_id')::uuid IS NULL OR EXISTS (
      SELECT FROM budgets b JOIN spaces s ON s.id = b.space_id JOIN categories c ON c.id = b.category_id
      WHERE b.id = sqlc.narg('budget_id') AND v.side = 'spending'
        AND v.view = CASE WHEN s.kind = 'personal' THEN 'person' ELSE 'household' END
        AND (b.category_id IN (v.main_id,v.sub_id) OR (s.kind = 'personal' AND EXISTS (
            SELECT FROM categories h JOIN space_members m ON m.space_id = h.space_id
            WHERE m.user_id = @user_id AND m.kind = 'household' AND h.key = c.key AND h.id IN (v.main_id,v.sub_id))))
        AND (b.currency = v.currency OR (b.currency = 'EUR' AND NOT EXISTS (
            SELECT FROM budgets other WHERE other.space_id = b.space_id AND other.category_id = b.category_id
            AND other.period = b.period AND other.currency = v.currency)))
  ))
)
SELECT v.transaction_id, v.counted_eur, v.counted_amount, v.booked::text AS booking_date,
       CASE WHEN @report_eur::boolean THEN (SELECT count(DISTINCT e.transaction_id) FROM eligible e WHERE e.counted_eur = '') ELSE 0 END::bigint AS excluded_bookings
FROM eligible v
WHERE (sqlc.narg('after_date')::text IS NULL
       OR (v.booked, v.transaction_id) < (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
ORDER BY v.booked DESC, v.transaction_id DESC
LIMIT @max_rows;

-- name: ListPeriodCategorySums :many
-- The sums of whole months per category and side, with those of a second period to compare. A main
-- category has a row with is_main and one per subcategory, as in ListCategorySums.
WITH bounds AS (
    SELECT CAST(CAST(@from_month AS text) AS date) AS a, (CAST(CAST(@to_month AS text) AS date) + interval '1 month')::date AS b,
           CAST(CAST(sqlc.narg('compare_from') AS text) AS date) AS c,
           (CAST(CAST(sqlc.narg('compare_to') AS text) AS date) + interval '1 month')::date AS d
), counted AS (
    SELECT v.transaction_id, CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency, v.side, COALESCE(v.main_key, v.main_id::text, '') AS main, COALESCE(v.sub_key, v.sub_id::text) AS sub,
           v.main_id, v.sub_id, v.space_id, CASE WHEN v.side = 'income' THEN (CASE WHEN @report_eur::boolean THEN cashflut_eur((CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END),v.currency,v.booking_date) ELSE (CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END) END) ELSE -(CASE WHEN @report_eur::boolean THEN cashflut_eur((CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END),v.currency,v.booking_date) ELSE (CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END) END) END AS amount,
           v.booking_date >= bounds.a AND v.booking_date < bounds.b AS chosen,
           COALESCE(v.booking_date >= bounds.c AND v.booking_date < bounds.d, false) AS compared
    FROM report_transactions v CROSS JOIN bounds
    WHERE v.user_id = @user_id AND v.view = CASE WHEN sqlc.narg('space_id')::uuid IS NOT NULL AND @view::text = 'person' THEN 'scoped' ELSE @view::text END
      AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
      AND (sqlc.narg('category_ids')::uuid[] IS NULL
           OR v.main_id = ANY(sqlc.narg('category_ids')::uuid[]) OR v.sub_id = ANY(sqlc.narg('category_ids')::uuid[]))
      AND v.booking_date >= LEAST(bounds.a, bounds.c) AND v.booking_date < GREATEST(bounds.b, bounds.d)
), sums AS (
    SELECT currency, side, main, sub, GROUPING(sub) = 1 AS is_main,
           array_remove(array_agg(DISTINCT main_id), NULL) AS main_ids, array_remove(array_agg(DISTINCT sub_id), NULL) AS sub_ids,
           array_agg(DISTINCT space_id) AS space_ids,
           COALESCE(sum(amount) FILTER (WHERE chosen), 0) AS amount, COALESCE(sum(amount) FILTER (WHERE compared), 0) AS compared
    FROM counted WHERE (chosen OR compared) AND amount IS NOT NULL
    GROUP BY currency, side, main, GROUPING SETS ((), (sub))
)
SELECT currency, side::text AS side, is_main::boolean AS is_main, main::text AS main,
       (CASE WHEN is_main THEN main_ids ELSE sub_ids END)::uuid[] AS category_ids, space_ids::uuid[] AS space_ids,
       amount::text AS amount, compared::text AS compared, (amount - compared)::text AS difference,
       COALESCE(round((amount - compared) * 100 / NULLIF(abs(compared), 0), 1)::text, '')::text AS change_percent
FROM sums WHERE is_main OR sub IS NOT NULL
ORDER BY currency, side, amount DESC, main, is_main DESC, sub
LIMIT 5000;

-- name: ListPeriodTotals :many
-- The figures of the same periods and filters per currency. The database does every sum and
-- difference.
WITH bounds AS (
    SELECT CAST(CAST(@from_month AS text) AS date) AS a, (CAST(CAST(@to_month AS text) AS date) + interval '1 month')::date AS b,
           CAST(CAST(sqlc.narg('compare_from') AS text) AS date) AS c,
           (CAST(CAST(sqlc.narg('compare_to') AS text) AS date) + interval '1 month')::date AS d
), counted AS (
    SELECT v.transaction_id, CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency, v.side, (CASE WHEN @report_eur::boolean THEN cashflut_eur((CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END),v.currency,v.booking_date) ELSE (CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END) END) AS amount, v.space_id,
           v.booking_date >= bounds.a AND v.booking_date < bounds.b AS chosen,
           COALESCE(v.booking_date >= bounds.c AND v.booking_date < bounds.d, false) AS compared
    FROM report_transactions v CROSS JOIN bounds
    WHERE v.user_id = @user_id AND v.view = CASE WHEN sqlc.narg('space_id')::uuid IS NOT NULL AND @view::text = 'person' THEN 'scoped' ELSE @view::text END
      AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
      AND (sqlc.narg('category_ids')::uuid[] IS NULL
           OR v.main_id = ANY(sqlc.narg('category_ids')::uuid[]) OR v.sub_id = ANY(sqlc.narg('category_ids')::uuid[]))
      AND v.booking_date >= LEAST(bounds.a, bounds.c) AND v.booking_date < GREATEST(bounds.b, bounds.d)
), sums AS (
    SELECT currency, array_agg(DISTINCT space_id) AS space_ids,
           COALESCE(sum(amount) FILTER (WHERE chosen AND side = 'income'), 0) AS income,
           COALESCE(-sum(amount) FILTER (WHERE chosen AND side = 'spending'), 0) AS spending,
           COALESCE(-sum(amount) FILTER (WHERE chosen AND side = 'saved'), 0) AS saved,
           COALESCE(sum(amount) FILTER (WHERE compared AND side = 'income'), 0) AS income_compared,
           COALESCE(-sum(amount) FILTER (WHERE compared AND side = 'spending'), 0) AS spending_compared,
           COALESCE(-sum(amount) FILTER (WHERE compared AND side = 'saved'), 0) AS saved_compared
    FROM counted WHERE chosen OR compared
    GROUP BY currency
), figures AS (
    SELECT currency, space_ids, 'income'::text AS figure, 1 AS place, (income)::numeric AS amount, (income_compared)::numeric AS compared FROM sums
    UNION ALL
    SELECT currency, space_ids, 'spending'::text AS figure, 2 AS place, (spending)::numeric AS amount, (spending_compared)::numeric AS compared FROM sums
    UNION ALL
    SELECT currency, space_ids, 'remaining'::text AS figure, 3 AS place, (income - spending)::numeric AS amount, (income_compared - spending_compared)::numeric AS compared FROM sums
    UNION ALL
    SELECT currency, space_ids, 'saved'::text AS figure, 4 AS place, (saved)::numeric AS amount, (saved_compared)::numeric AS compared FROM sums
)
SELECT (SELECT count(DISTINCT transaction_id) FROM counted WHERE (chosen OR compared) AND amount IS NULL)::bigint AS excluded,
       (SELECT count(*) FROM counted WHERE (chosen OR compared) AND amount IS NOT NULL)::bigint AS valued,
       currency, figure::text AS figure, space_ids::uuid[] AS space_ids,
       amount::text AS amount, compared::text AS compared, (amount - compared)::text AS difference,
       COALESCE(round((amount - compared) * 100 / NULLIF(abs(compared), 0), 1)::text, '')::text AS change_percent
FROM figures
ORDER BY currency, place
LIMIT 500;

-- name: SumFoundTransactions :many
-- What all payments that a search matches add up to in the selected view
-- and without transfers. The matching IDs are read once: a join back to transactions would make the
-- planner read them for each row.
SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency,
       count(DISTINCT v.transaction_id) FILTER (WHERE @report_eur::boolean AND cashflut_eur(v.adjusted,v.currency,v.booking_date) IS NULL) AS excluded,
       count(*)::bigint AS payments,
       COALESCE(-sum((CASE WHEN @report_eur::boolean THEN cashflut_eur((CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END),v.currency,v.booking_date) ELSE (CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END) END)) FILTER (WHERE v.side = 'spending'), 0)::text AS spent,
       COALESCE(sum((CASE WHEN @report_eur::boolean THEN cashflut_eur((CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END),v.currency,v.booking_date) ELSE (CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END) END)) FILTER (WHERE v.side = 'income'), 0)::text AS received,
       COALESCE(-sum((CASE WHEN @report_eur::boolean THEN cashflut_eur((CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END),v.currency,v.booking_date) ELSE (CASE WHEN sqlc.narg('space_id')::uuid IS NULL THEN v.adjusted ELSE v.scoped END) END)) FILTER (WHERE v.side = 'saved'), 0)::text AS saved,
       array_agg(DISTINCT v.space_id)::uuid[] AS space_ids
FROM report_transactions v
WHERE v.user_id = @user_id AND v.view = CASE WHEN sqlc.narg('space_id')::uuid IS NOT NULL AND @view::text = 'person' THEN 'scoped' ELSE @view::text END
  AND (sqlc.narg('space_id')::uuid IS NULL OR v.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('from_date')::text IS NULL OR v.booking_date >= CAST(CAST(sqlc.narg('from_date') AS text) AS date))
  AND (sqlc.narg('to_date')::text IS NULL OR v.booking_date <= CAST(CAST(sqlc.narg('to_date') AS text) AS date))
  AND v.transaction_id = ANY(ARRAY(
      SELECT t.id FROM enabled_transactions t
      WHERE t.space_id = sqlc.narg('space_id')::uuid
        AND (t.counterparty_name ILIKE @search::text OR t.purpose ILIKE @search::text
             OR cashflut_title(t.counterparty_name, t.purpose, t.title_fallback, t.title_kind, t.amount) ILIKE @search::text)))
GROUP BY 1
ORDER BY 1
LIMIT 200;

-- name: RecipientSeed :one
SELECT g.id AS group_id, COALESCE(g.name,nullif(btrim(t.counterparty_name),''),t.counterparty_iban)::text AS label,
       cashflut_recipient(g.id,t.counterparty_name,t.counterparty_iban,t.id)::text AS identity_key,
       lower(btrim(t.counterparty_name))::text AS normalized_name, upper(replace(t.counterparty_iban,' ',''))::text AS iban
FROM enabled_transactions t
LEFT JOIN recipient_aliases i ON i.user_id = @user_id AND i.kind='iban' AND i.value=upper(replace(t.counterparty_iban,' ',''))
LEFT JOIN recipient_aliases n ON n.user_id = @user_id AND n.kind='name' AND n.value=lower(btrim(t.counterparty_name))
LEFT JOIN recipient_groups g ON g.user_id = @user_id AND g.id=COALESCE(i.group_id,n.group_id)
WHERE t.id = @id AND t.space_id IN (SELECT space_id FROM space_members WHERE user_id = @user_id);

-- name: RecipientGroups :many
SELECT g.id,g.name,a.id AS alias_id,COALESCE(a.kind,'')::text AS kind,COALESCE(a.value,'')::text AS value
FROM recipient_groups g
LEFT JOIN recipient_aliases a ON a.group_id=g.id AND a.user_id=g.user_id AND EXISTS (
    SELECT FROM enabled_transactions t JOIN space_members m ON m.space_id=t.space_id AND m.user_id=g.user_id
    WHERE (a.kind='name' AND a.value=lower(btrim(t.counterparty_name)))
       OR (a.kind='iban' AND a.value=upper(replace(t.counterparty_iban,' ',''))))
WHERE g.user_id = @user_id AND (sqlc.narg('group_id')::uuid IS NULL OR g.id=sqlc.narg('group_id'))
ORDER BY g.name,g.id,a.kind,a.value;

-- name: RecipientGroupCounts :one
SELECT (SELECT count(*) FROM recipient_groups g WHERE g.user_id = @user_id) AS groups_count,
       (SELECT count(*) FROM recipient_aliases a WHERE a.user_id = @user_id) AS aliases_count;

-- name: CreateRecipientGroup :one
INSERT INTO recipient_groups (user_id,name) VALUES (@user_id,@name) RETURNING id;

-- name: RenameRecipientGroup :execrows
UPDATE recipient_groups SET name = @name,updated_at=now() WHERE user_id = @user_id AND id = @id;

-- name: DeleteRecipientGroup :execrows
DELETE FROM recipient_groups WHERE user_id = @user_id AND id = @id;

-- name: AddRecipientAlias :execrows
INSERT INTO recipient_aliases (user_id,group_id,kind,value) VALUES (@user_id,@group_id,@kind,@value)
ON CONFLICT (user_id,kind,value) DO NOTHING;

-- name: RemoveRecipientAliases :exec
DELETE FROM recipient_aliases WHERE user_id = @user_id AND group_id = @group_id AND id=ANY(@ids::uuid[]);

-- name: TopRecipients :many
WITH totals AS (
    SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency,
      v.side,v.identity_key,count(*)::int AS payments,
      sum(CASE WHEN @report_eur::boolean THEN cashflut_eur(v.adjusted,v.currency,v.booking_date) ELSE v.adjusted END) AS total,
      COALESCE(mode() WITHIN GROUP (ORDER BY t.category_id),'00000000-0000-0000-0000-000000000000'::uuid)::uuid AS category_id,
      (array_agg(v.label ORDER BY v.booking_date DESC,v.transaction_id DESC))[1] AS label,
      (array_agg(v.transaction_id ORDER BY v.booking_date DESC,v.transaction_id DESC))[1] AS seed
    FROM recipient_payments v
    JOIN transactions t ON t.id=v.transaction_id
    WHERE v.user_id = @user_id AND v.view = @view AND v.side IN ('income','spending') AND v.label<>''
      AND v.booking_date>=CAST(@first_day::text AS date) AND v.booking_date<=CAST(@last_day::text AS date)
    GROUP BY 1,v.side,v.identity_key
), ranked AS (
    SELECT *,row_number() OVER (PARTITION BY currency,side ORDER BY abs(total) DESC,identity_key) AS place FROM totals WHERE total IS NOT NULL
)
SELECT currency,side,payments,category_id,total::text AS total,label::text AS name,seed::uuid AS transaction_id
FROM ranked WHERE place<=10 ORDER BY currency,side,place LIMIT 20000;

-- name: RecipientCourse :many
WITH months AS (
    SELECT d::date AS month
    FROM generate_series(CAST(@from_month::text AS date),CAST(@to_month::text AS date),interval '1 month') d
), history AS (
    SELECT min(booking_date) AS first_day FROM counted_transactions x
    WHERE x.user_id = @user_id AND x.view = @view AND (@report_eur::boolean OR x.currency = @currency)
), sums AS (
    SELECT date_trunc('month',v.booking_date)::date AS month, sum(CASE WHEN @report_eur::boolean THEN cashflut_eur(v.adjusted,v.currency,v.booking_date) ELSE v.adjusted END) AS total, count(*) AS payments,
           count(DISTINCT v.transaction_id) FILTER (WHERE @report_eur::boolean AND cashflut_eur(v.adjusted,v.currency,v.booking_date) IS NULL) AS excluded
    FROM recipient_payments v
    WHERE v.user_id = @user_id AND v.view = @view AND (@report_eur::boolean OR v.currency = @currency) AND v.side = @side AND v.identity_key = @identity_key::text
      AND v.booking_date>=CAST(@from_month::text AS date) AND v.booking_date<CAST(@to_month::text AS date)+interval '1 month'
    GROUP BY 1
), course AS (
    SELECT m.month,COALESCE(s.excluded,0) AS excluded,CASE WHEN s.payments IS NULL THEN 0 ELSE s.total END AS total,COALESCE(s.payments,0) AS payments,
      COALESCE(m.month>h.first_day AND m.month<CAST(@current_month::text AS date),false) AS eligible
    FROM months m CROSS JOIN history h LEFT JOIN sums s ON s.month=m.month
)
SELECT to_char(month,'YYYY-MM')::text AS month,COALESCE(total::text,'')::text AS total,eligible::boolean AS eligible,
       (sum(excluded) OVER ())::int AS excluded_bookings,(sum(payments) OVER ())::int AS payments,CASE WHEN sum(payments) OVER () > 0 AND sum(payments) OVER () = sum(excluded) OVER ()
         THEN '' ELSE (sum(total) OVER ())::text END::text AS overall,
       COALESCE(round(avg(total) FILTER (WHERE eligible) OVER (),2)::text,'')::text AS average
FROM course ORDER BY month LIMIT 120;

-- name: ListRecipientPayments :many
SELECT v.transaction_id, COALESCE(CASE WHEN @report_eur::boolean THEN cashflut_eur(v.adjusted,v.currency,v.booking_date)::text END,'')::text AS counted_eur,
       v.adjusted::text AS counted_amount, v.booking_date::text AS booking_date
FROM recipient_payments v
WHERE v.user_id = @user_id AND v.view = @view AND (@report_eur::boolean OR v.currency = @currency) AND v.side = @side AND v.identity_key = @identity_key::text
  AND v.booking_date>=CAST(@from_month::text AS date) AND v.booking_date<CAST(@to_month::text AS date)+interval '1 month'
  AND (sqlc.narg('after_date')::text IS NULL
       OR (v.booking_date,v.transaction_id)<(CAST(sqlc.narg('after_date')::text AS date),sqlc.narg('after_id')::uuid))
ORDER BY v.booking_date DESC,v.transaction_id DESC LIMIT @max_rows;
