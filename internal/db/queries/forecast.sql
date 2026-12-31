-- SPDX-License-Identifier: Elastic-2.0

-- name: ListUsualFlows :many
-- What usually changes the balance of the given accounts per month, without the excluded
-- transactions (scheduled payments and interest bookings of accounts with a rate in force):
-- the average of up to 12 full months before the running one, per currency. net holds
-- every booking, so it also has the transfers and contributions that counted_transactions leaves
-- out. moved is that part. rest is the part of net after this day of the month. variance is the one
-- of net between the months.
WITH chosen AS (
    SELECT d.today, date_trunc('month', d.today)::date AS month,
           extract(day FROM d.today) = extract(day FROM date_trunc('month', d.today) + interval '1 month - 1 day') AS last_day
    FROM (SELECT CAST(CAST(@today AS text) AS date) AS today) d
), own AS (
    SELECT a.id, units.currency,
           CASE WHEN @view::text = 'household' OR s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END AS percent
    FROM accounts a JOIN account_currencies units ON units.account_id = a.id AND a.enabled
    JOIN spaces s ON s.id = a.space_id
    LEFT JOIN account_shares sh ON sh.account_id = a.id AND sh.user_id = @user_id
    WHERE a.id::text || '/' || units.currency = ANY(@account_units::text[])
), activity AS (
    SELECT o.id, o.currency, date_trunc('month', t.booking_date)::date AS booked_month
    FROM own o JOIN transactions t ON t.account_id = o.id AND t.currency = o.currency
    CROSS JOIN chosen
    WHERE o.percent > 0 AND t.booking_date <= chosen.today
    GROUP BY o.id, o.currency, date_trunc('month', t.booking_date)::date
), coverage AS (
    -- An account contributes through the first gap, excluding its oldest month.
    SELECT a.currency, a.id, COALESCE(min(g.n - 1) FILTER (
        WHERE b.id IS NULL OR b.booked_month = a.first_month), 12)::int AS covered
    FROM (SELECT id, currency, min(booked_month) AS first_month FROM activity GROUP BY id, currency) a
    CROSS JOIN chosen CROSS JOIN generate_series(1, 12) AS g(n)
    LEFT JOIN activity b ON b.id = a.id AND b.currency = a.currency
        AND b.booked_month = chosen.month - make_interval(months => g.n)
    GROUP BY a.currency, a.id
), spans AS (
    SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE currency END::text AS currency,
           min(covered)::int AS full_months FROM coverage GROUP BY 1
), selected AS MATERIALIZED (
    SELECT v.transaction_id, v.booking_date, v.currency, v.amount, v.side,
           o.id IS NULL AS receipt
    FROM counted_transactions v
    LEFT JOIN own o ON o.id = v.account_id AND o.currency = v.currency
    CROSS JOIN chosen
    WHERE v.user_id = @user_id AND v.view = @view AND v.transaction_id <> ALL(@excluded_ids::uuid[])
      AND v.booking_date >= chosen.month - interval '12 months' AND v.booking_date < chosen.month
      AND (o.id IS NOT NULL OR (@view = 'person' AND EXISTS (
          SELECT FROM spaces s JOIN overview_settings pref ON pref.user_id = @user_id
          WHERE s.id = v.space_id AND s.kind = 'household' AND pref.household_mode = 'contributions'
      )))
), flows AS (
    SELECT t.id AS transaction_id, t.currency, t.booking_date,
           CASE WHEN @view = 'household' THEN t.amount ELSE sign(t.amount) * t.personal END AS amount
    FROM own o CROSS JOIN chosen
    JOIN report_balances t ON t.account_id = o.id AND t.currency = o.currency
        AND t.booking_date >= chosen.month - interval '12 months' AND t.booking_date < chosen.month
    WHERE t.user_id = @user_id AND t.id <> ALL(@excluded_ids::uuid[])
    UNION ALL
    SELECT transaction_id, currency, booking_date, amount FROM selected WHERE receipt
), valued AS MATERIALIZED (
    SELECT transaction_id, CASE WHEN @report_eur::boolean THEN 'EUR' ELSE currency END::text AS currency, booking_date,
           CASE WHEN @report_eur::boolean THEN cashflut_eur(amount,currency,booking_date) ELSE amount END AS amount
    FROM flows
), booked AS (
    SELECT t.currency, date_trunc('month', t.booking_date)::date AS month,
           sum(t.amount) AS net, sum(t.amount)
               FILTER (WHERE NOT chosen.last_day AND extract(day FROM t.booking_date) > extract(day FROM chosen.today)) AS rest
    FROM valued t CROSS JOIN chosen
    GROUP BY t.currency, date_trunc('month', t.booking_date)::date
), months AS (
    -- Also the months without a booking.
    SELECT p.currency, p.full_months, COALESCE(b.net, 0) AS net, COALESCE(b.rest, 0) AS rest
    FROM spans p CROSS JOIN chosen
    CROSS JOIN LATERAL generate_series(chosen.month - make_interval(months => p.full_months), chosen.month - interval '1 month', interval '1 month') AS g (month)
    LEFT JOIN booked b ON b.currency = p.currency AND b.month = g.month::date
), counted AS (
    SELECT p.currency,
           COALESCE(sum(v.amount) FILTER (WHERE v.side = 'income'), 0) / p.full_months AS income,
           COALESCE(-sum(v.amount) FILTER (WHERE v.side = 'spending'), 0) / p.full_months AS spending,
           COALESCE(-sum(v.amount) FILTER (WHERE v.side = 'saved'), 0) / p.full_months AS saved
    FROM spans p CROSS JOIN chosen
    JOIN (
        SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE currency END::text AS currency, booking_date, side,
               CASE WHEN @report_eur::boolean THEN cashflut_eur(amount,currency,booking_date) ELSE amount END AS amount
        FROM selected
    ) v ON v.currency = p.currency
        AND v.booking_date >= chosen.month - make_interval(months => p.full_months)
    WHERE p.full_months > 0
    GROUP BY p.currency, p.full_months
), sums AS (
    SELECT currency, full_months, avg(net) AS net, avg(rest) AS rest, COALESCE(var_samp(net), 0) AS variance
    FROM months GROUP BY currency, full_months
)
SELECT s.currency, s.full_months::int AS full_months,
       (SELECT count(DISTINCT v.transaction_id) FROM valued v CROSS JOIN chosen
        WHERE @report_eur::boolean AND v.amount IS NULL AND v.booking_date >= chosen.month - make_interval(months => s.full_months))::bigint AS excluded_bookings, s.net::text AS net, s.rest::text AS rest, s.variance::text AS variance,
       COALESCE(c.income, 0)::text AS income, COALESCE(c.spending, 0)::text AS spending, COALESCE(c.saved, 0)::text AS saved,
       (s.net - COALESCE(c.income - c.spending - c.saved, 0))::text AS moved
FROM sums s LEFT JOIN counted c ON c.currency = s.currency
ORDER BY s.currency
LIMIT 500;
