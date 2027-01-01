-- SPDX-License-Identifier: Elastic-2.0

-- name: ListBudgets :many
-- The budgets of the spaces of a person with what is spent in the running month or year. A budget of
-- the personal space reads the view person and also counts the household category with the same key.
-- The carry over is the running sum of limit minus spent since its start, minus the lowest point of
-- that sum below zero.
WITH chosen AS (
    SELECT d.today, date_trunc('month', d.today)::date AS month, date_trunc('year', d.today)::date AS year,
           extract(day FROM d.today) = extract(day FROM date_trunc('month', d.today) + interval '1 month - 1 day') AS last_day
    FROM (SELECT CAST(CAST(@today AS text) AS date) AS today) d
), candidates AS (
    SELECT b.id, b.space_id, b.category_id, b.period, b.currency, b.carry_over_since, s.kind AS space_kind, c.position,
           CASE WHEN s.kind = 'personal' THEN 'person' ELSE 'household' END AS view,
           CASE WHEN b.period = 'monthly' THEN chosen.month ELSE chosen.year END AS start,
           ARRAY[b.category_id] || ARRAY(
               SELECT h.id FROM categories h
               JOIN space_members hm ON hm.space_id = h.space_id AND hm.user_id = @user_id AND hm.kind = 'household'
               WHERE s.kind = 'personal' AND h.key = c.key
           ) AS category_ids
    FROM budgets b
    JOIN spaces s ON s.id = b.space_id
    JOIN categories c ON c.id = b.category_id
    CROSS JOIN chosen
    WHERE b.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
      AND (sqlc.narg('space_id')::uuid IS NULL OR b.space_id = sqlc.narg('space_id'))
 ), own AS (
    SELECT b.id, b.space_id, b.category_id, b.period, b.currency, b.carry_over_since, b.space_kind,
           b.position, b.view, b.start, b.category_ids,
           CASE WHEN @report_eur::boolean THEN 'EUR' ELSE b.currency END AS unit
    FROM candidates b
    WHERE sqlc.narg('id')::uuid IS NULL OR b.id = sqlc.narg('id')
), bounds AS (
    -- The first day that any budget of a view and currency needs.
    SELECT o.view, o.unit AS currency, LEAST(
               min(o.carry_over_since),
               min(CASE WHEN o.period = 'monthly' THEN (chosen.month - interval '3 months')::date
                        ELSE (chosen.year - interval '1 year')::date END)) AS since
    FROM own o CROSS JOIN chosen
    GROUP BY o.view, o.unit
), counted AS MATERIALIZED (
    SELECT n.view, n.currency, v.booking_date, v.main_id, v.sub_id, v.transaction_id, v.currency AS booked_unit,
           CASE WHEN @report_eur::boolean THEN cashflut_eur(-v.adjusted, v.currency, v.booking_date) ELSE -v.adjusted END AS spent
    FROM bounds n
    JOIN counted_transactions v ON v.view = n.view AND (@report_eur::boolean OR v.currency = n.currency) AND v.booking_date >= n.since
    WHERE v.user_id = @user_id AND v.side = 'spending'
), oldest AS (
    SELECT n.view, n.currency, min(v.booking_date) AS day
    FROM bounds n
    JOIN counted_transactions v ON v.view = n.view AND (@report_eur::boolean OR v.currency = n.currency)
    WHERE v.user_id = @user_id
    GROUP BY n.view, n.currency
), matched AS (
    SELECT o.id, c.transaction_id, c.booking_date, c.spent
    FROM own o
    JOIN counted c ON c.view = o.view AND c.currency = o.unit
        AND (c.main_id = ANY(o.category_ids) OR c.sub_id = ANY(o.category_ids))
    WHERE c.booked_unit = o.currency OR (@report_eur::boolean AND o.currency = 'EUR' AND NOT EXISTS (
        SELECT FROM candidates other WHERE other.space_id = o.space_id AND other.category_id = o.category_id
        AND other.period = o.period AND other.currency = c.booked_unit
    ))
), excluded AS (
    SELECT DISTINCT m.id, m.transaction_id
    FROM matched m JOIN own o ON o.id = m.id CROSS JOIN chosen
    WHERE m.spent IS NULL AND m.booking_date >= LEAST(o.carry_over_since, o.start)
        AND m.booking_date < chosen.month + interval '1 month'
), sums AS (
    SELECT o.id,
           COALESCE(sum(m.spent) FILTER (WHERE m.booking_date >= o.start
               AND m.booking_date < chosen.month + interval '1 month'), 0) AS spent,
           COALESCE(sum(m.spent) FILTER (WHERE CASE
               WHEN o.period = 'monthly' THEN NOT chosen.last_day
                   AND m.booking_date >= chosen.month - interval '3 months' AND m.booking_date < chosen.month
                   AND extract(day FROM m.booking_date) > extract(day FROM chosen.today)
               ELSE m.booking_date > chosen.today - interval '1 year' AND m.booking_date < chosen.year
               END), 0) AS rest
    FROM own o CROSS JOIN chosen
    LEFT JOIN matched m ON m.id = o.id
    GROUP BY o.id
), by_month AS (
    -- Added up once, so that the months below do not each read every transaction.
    SELECT id, date_trunc('month', booking_date)::date AS month, sum(spent) AS spent
    FROM matched
    GROUP BY id, date_trunc('month', booking_date)::date
), months AS (
    -- The finished months since the carry over started, also those without a transaction.
    SELECT o.id, g.month::date AS month,
           CASE WHEN @report_eur::boolean THEN cashflut_eur(l.amount, o.currency, (g.month + interval '1 month - 1 day')::date)
                ELSE l.amount END - COALESCE(m.spent, 0) AS rest
    FROM own o
    CROSS JOIN chosen
    CROSS JOIN LATERAL generate_series(o.carry_over_since::timestamp, chosen.month - interval '1 month', interval '1 month') AS g (month)
    JOIN LATERAL (
        SELECT bl.amount FROM budget_limits bl
        WHERE bl.budget_id = o.id AND bl.valid_from <= g.month ORDER BY bl.valid_from DESC LIMIT 1
    ) l ON true
    LEFT JOIN by_month m ON m.id = o.id AND m.month = g.month::date
), running AS (
    SELECT id, month, sum(rest) OVER (PARTITION BY id ORDER BY month) AS total, bool_or(rest IS NULL) OVER (PARTITION BY id) AS missing FROM months
), carried AS (
    SELECT DISTINCT ON (id) id, missing, total - LEAST(0, min(total) OVER (PARTITION BY id)) AS amount
    FROM running
    ORDER BY id, month DESC
), figures AS (
    SELECT o.id, o.space_id, o.space_kind, o.category_id, o.category_ids, o.position, o.period, o.currency, l.amount, l.entered, COALESCE(k.missing,false) OR l.amount IS NULL AS missing,
           o.carry_over_since IS NOT NULL AS carry_over, COALESCE(k.amount, 0) AS carried,
           l.amount + COALESCE(k.amount, 0) AS available, x.spent,
           CASE WHEN o.period = 'monthly' AND h.day < chosen.month - interval '3 months' THEN round(x.spent + x.rest / 3, 2)
                WHEN o.period = 'yearly' AND h.day <= chosen.today - interval '1 year' THEN round(x.spent + x.rest, 2)
           END AS expected,
           o.start
    FROM own o
    CROSS JOIN chosen
    JOIN sums x ON x.id = o.id
    JOIN LATERAL (
        SELECT bl.amount AS entered, CASE WHEN @report_eur::boolean THEN cashflut_eur(bl.amount,o.currency,chosen.today) ELSE bl.amount END AS amount
        FROM budget_limits bl
        WHERE bl.budget_id = o.id AND bl.valid_from <= o.start ORDER BY bl.valid_from DESC LIMIT 1
    ) l ON true
    LEFT JOIN carried k ON k.id = o.id
    LEFT JOIN oldest h ON h.view = o.view AND h.currency = o.unit
)
SELECT f.id, f.space_id, f.category_id, f.category_ids::uuid[] AS category_ids, f.period,
       f.currency AS entered_currency, f.entered::text AS entered_amount, f.missing::boolean AS missing_limit,
       (SELECT count(*) FROM excluded e WHERE e.id = f.id)::bigint AS excluded_bookings,
       (SELECT count(DISTINCT e.transaction_id) FROM excluded e)::bigint AS total_excluded,
       CASE WHEN @report_eur::boolean THEN 'EUR' ELSE f.currency END::text AS currency,
       COALESCE(f.amount::numeric(23, 4)::text, '')::text AS amount, f.carry_over::boolean AS carry_over,
       f.carried::numeric(23, 4)::text AS carried, COALESCE(f.available::numeric(23, 4)::text, '')::text AS available,
       f.spent::numeric(23, 4)::text AS spent, COALESCE((f.available - f.spent)::numeric(23, 4)::text, '')::text AS remaining,
       COALESCE(f.expected::text, '')::text AS expected,
       (CASE WHEN f.spent > f.available THEN 'over' WHEN f.expected > f.available THEN 'tight' ELSE 'ok' END)::text AS state,
       to_char(f.start, 'YYYY-MM')::text AS from_month, to_char(chosen.month, 'YYYY-MM')::text AS to_month
FROM figures f CROSS JOIN chosen
ORDER BY f.space_kind DESC, f.position, f.period, f.id
LIMIT @max_rows;

-- name: FindBudget :one
-- The space and the period of a budget, for a change that needs no figures.
SELECT b.space_id, b.period FROM budgets b
WHERE b.id = @id AND b.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id);

-- name: CountBudgets :one
SELECT count(*) FROM budgets WHERE space_id = @space_id;

-- name: InsertBudget :exec
INSERT INTO budgets (id, space_id, category_id, period, currency, carry_over_since)
VALUES (@id, @space_id, @category_id, @period, @currency, CAST(CAST(sqlc.narg('carry_over_since') AS text) AS date));

-- name: SetBudgetCarryOver :exec
-- A carry over that is on keeps its start.
UPDATE budgets
SET carry_over_since = CASE WHEN @carry_over::boolean
        THEN COALESCE(carry_over_since, CAST(CAST(@month AS text) AS date)) END,
    updated_at = now()
WHERE id = @id AND space_id = @space_id;

-- name: SetBudgetLimit :exec
INSERT INTO budget_limits (id, space_id, budget_id, valid_from, amount)
VALUES (@id, @space_id, @budget_id, CAST(CAST(@valid_from AS text) AS date), CAST(CAST(@amount AS text) AS numeric))
ON CONFLICT (space_id, budget_id, valid_from) DO UPDATE SET amount = EXCLUDED.amount, updated_at = now();

-- name: DeleteBudget :exec
DELETE FROM budgets WHERE id = @id AND space_id = @space_id;
