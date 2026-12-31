-- SPDX-License-Identifier: Elastic-2.0

-- name: ListRecurringIncomes :many
-- The recurring_incomes of the spaces of a person, each with the own share of its account. A personal
-- account counts in full. The order is the one the recurring_incomes are followed in.
SELECT COALESCE(c.starts_on::text,'')::text AS starts_on, COALESCE(c.ends_on::text,'')::text AS ends_on, c.id, c.category_id, COALESCE(k.name,k.key,'')::text AS category_name, c.space_id, c.person_id, hp.user_id AS member_id, c.account_id, s.kind AS space_kind, c.name, c.amount::text AS amount, c.currency,
       c.billing_interval, c.interval_count, c.interval_unit, c.due_on::text AS due_on,
       c.counterparty_name, c.counterparty_iban,
       (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END)::numeric(5, 2)::text AS my_share_percent
FROM recurring_incomes c
JOIN accounts a ON a.id = c.account_id AND (a.enabled OR sqlc.arg(include_disabled)::boolean)
LEFT JOIN household_people hp ON hp.id=c.person_id
JOIN spaces s ON s.id = c.space_id
LEFT JOIN categories k ON k.id=c.category_id AND k.space_id=c.space_id
LEFT JOIN account_shares sh ON sh.account_id = c.account_id AND sh.user_id = sqlc.arg(user_id)
WHERE c.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
ORDER BY c.id
LIMIT 2000;

-- name: ListIncomeRejections :many
SELECT r.id, r.income_id, r.space_id, r.account_id, r.counterparty_name, r.counterparty_iban, r.amount::text AS amount,
       r.currency, r.billing_interval, r.interval_count, r.interval_unit, r.last_received_on::text AS last_received_on
FROM income_rejections r
WHERE r.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
ORDER BY r.id
LIMIT 5000;

-- name: CountRecurringIncomes :one
SELECT count(*) FROM recurring_incomes WHERE space_id = @space_id;

-- name: InsertRecurringIncome :exec
INSERT INTO recurring_incomes (person_id,category_id,id, space_id, account_id, name, amount, currency, billing_interval, interval_count, interval_unit, due_on,
    counterparty_name, counterparty_iban)
VALUES (sqlc.narg(person_id),sqlc.narg(category_id),sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), sqlc.arg(name),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency), sqlc.arg(billing_interval), sqlc.narg(interval_count), sqlc.narg(interval_unit),
    CAST(CAST(sqlc.arg(due_on) AS text) AS date),
    sqlc.arg(counterparty_name), sqlc.arg(counterparty_iban));

-- name: UpdateRecurringIncome :execrows
UPDATE recurring_incomes
SET person_id=sqlc.narg(person_id), category_id = CASE WHEN @clear_category::boolean THEN NULL ELSE COALESCE(sqlc.narg(category_id)::uuid,category_id) END, space_id = sqlc.arg(space_id), account_id = sqlc.arg(account_id), name = sqlc.arg(name),
    amount = CAST(CAST(sqlc.arg(amount) AS text) AS numeric), currency = sqlc.arg(currency),
    billing_interval = sqlc.arg(billing_interval), interval_count = sqlc.narg(interval_count), interval_unit = sqlc.narg(interval_unit), due_on = CAST(CAST(sqlc.arg(due_on) AS text) AS date),
    counterparty_name = sqlc.arg(counterparty_name), counterparty_iban = sqlc.arg(counterparty_iban), updated_at = now()
WHERE id = sqlc.arg(id) AND account_id = sqlc.arg(account_id);

-- name: DeleteRecurringIncome :execrows
DELETE FROM recurring_incomes WHERE id = @id;


-- name: InsertIncomeRejection :exec
INSERT INTO income_rejections (id, space_id, account_id, income_id, counterparty_name, counterparty_iban, amount,
    currency, billing_interval, last_received_on)
VALUES (@id, @space_id, @account_id, sqlc.narg(income_id), @counterparty_name,
    @counterparty_iban, CAST(@amount::text AS numeric), @currency,
    @billing_interval, CAST(@last_received_on::text AS date));

-- name: DeleteIncomeRejection :execrows
DELETE FROM income_rejections WHERE id = @id AND income_id IS NULL;

-- name: GetOverviewSettings :one
SELECT s.horizon, i.id AS salary_income_id
FROM overview_settings s LEFT JOIN recurring_incomes i ON i.id = s.salary_income_id
    AND EXISTS (SELECT 1 FROM accounts a WHERE a.id = i.account_id AND (a.enabled OR sqlc.arg(include_disabled)::boolean))
    AND (EXISTS (SELECT FROM spaces sp WHERE sp.id = i.space_id AND sp.kind = 'personal')
         OR EXISTS (SELECT FROM account_shares sh WHERE sh.account_id = i.account_id AND sh.user_id = s.user_id AND sh.percent > 0))
WHERE s.user_id = @user_id;

-- name: ListOverviewChoices :many
SELECT c.account_id, c.included FROM overview_account_choices c
JOIN accounts a ON a.id = c.account_id WHERE c.user_id = @user_id
ORDER BY c.account_id LIMIT 5000;

-- name: SetOverviewSettings :exec
INSERT INTO overview_settings (id, user_id, horizon, salary_income_id)
VALUES (@id, @user_id, @horizon, sqlc.narg(salary_income_id))
ON CONFLICT (user_id) DO UPDATE SET horizon = excluded.horizon, salary_income_id = excluded.salary_income_id, updated_at = now();

-- name: ClearOverviewChoices :exec
DELETE FROM overview_account_choices WHERE user_id = @user_id;

-- name: AddOverviewChoices :execrows
-- Joining accounts checks membership under RLS. The caller rolls back the
-- replacement if any requested account was missing.
INSERT INTO overview_account_choices (id, user_id, account_id, included)
SELECT input.id, @user_id, a.id, input.included
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@account_ids::uuid[]) AS account_id,
             unnest(@included::boolean[]) AS included) AS input
JOIN accounts a ON a.id = input.account_id;

-- name: ContributionReceipts :many
-- Older dues need a monthly sum. Keep individual bookings for pairing and forecast exclusions.
WITH schedules AS (
    SELECT r.person_id, r.account_id, r.currency, date_trunc('month', min(r.due_on))::date AS first_month
    FROM recurring_incomes r JOIN accounts a ON a.id=r.account_id AND a.enabled
    WHERE r.person_id IS NOT NULL
    GROUP BY r.person_id, r.account_id, r.currency
), credits AS (
    SELECT p.id AS person_id, v.account_id, v.currency, v.adjusted,
           CASE WHEN v.booking_date >= CAST(@detail_from::text AS date) THEN v.booking_date
                ELSE date_trunc('month', v.booking_date)::date END AS day,
           CASE WHEN v.booking_date >= CAST(@detail_from::text AS date) THEN v.transaction_id END AS booking,
           CASE WHEN NOT @household::boolean AND v.booking_date >= CAST(@current_month::text AS date) THEN cashflut_iban(v.counterparty_iban) ELSE '' END AS source_iban
    FROM counted_transactions v
    JOIN schedules s ON s.account_id=v.account_id AND s.currency=v.currency
    JOIN household_people p ON p.id=s.person_id AND p.space_id=v.space_id
    WHERE v.user_id = @user_id AND v.view='household' AND v.main_key='contributions' AND v.adjusted>0
      AND v.booking_date >= s.first_month AND v.booking_date < CAST(@current_month::text AS date) + interval '1 month'
      -- Keep the membership lookup hashable even when RLS underestimates the receipt count.
      AND ((v.transaction_id, p.id) IN (
          SELECT m.transaction_id, hp.id FROM contribution_matches m
          JOIN household_people hp ON hp.id=m.person_id OR hp.user_id=m.user_id
      )) IS TRUE
      AND (@household::boolean OR (p.user_id = @user_id AND cashflut_iban(v.counterparty_iban) NOT IN (SELECT iban FROM disabled_personal_ibans)))
)
SELECT person_id::uuid AS person_id, account_id, currency, day::text AS booking_date,
       to_char(day,'YYYY-MM')::text AS month, sum(adjusted)::text AS received,
       COALESCE(booking, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS transaction_id, source_iban::text AS source_iban
FROM credits
WHERE sqlc.narg(after_date)::text IS NULL OR
      (day, person_id, account_id, currency, booking) >
      (CAST(sqlc.narg(after_date)::text AS date), @after_person::uuid, @after_account::uuid, @after_currency::text, @after_id::uuid)
GROUP BY day, person_id, account_id, currency, booking, source_iban
ORDER BY day, person_id, account_id, currency, booking LIMIT @max_rows;

-- name: DeleteContributionSchedules :exec
DELETE FROM recurring_incomes WHERE account_id = @account_id AND person_id IS NOT NULL;

-- name: SetIncomeBounds :exec
UPDATE recurring_incomes SET starts_on = NULLIF(@starts_on::text,'')::date,
    ends_on = NULLIF(@ends_on::text,'')::date WHERE id = @id;

-- name: IncomeBounds :one
SELECT account_id, currency, billing_interval, interval_count, interval_unit, due_on::text AS due_on,
       counterparty_name, counterparty_iban, amount::text AS amount, COALESCE(starts_on::text,'')::text AS starts_on, COALESCE(ends_on::text,'')::text AS ends_on
FROM recurring_incomes WHERE id = @id FOR UPDATE;

-- name: IncomePeriods :many
SELECT id, until_on::text AS until_on, amount::text AS amount FROM recurring_pattern_history
WHERE recurring_income_id = @id ORDER BY until_on LIMIT 2001;

-- name: UpdateIncomePeriod :execrows
UPDATE recurring_pattern_history
SET amount = CAST(@amount::text AS numeric), currency = @currency,
    billing_interval = @billing_interval, interval_count = sqlc.narg(interval_count),
    interval_unit = sqlc.narg(interval_unit), due_on = CAST(@due_on::text AS date),
    counterparty_name = @counterparty_name, counterparty_iban = @counterparty_iban, updated_at = now()
WHERE id = @id AND account_id = @account_id AND space_id = @space_id;

-- name: SetPeriodAmount :exec
UPDATE recurring_pattern_history SET amount = CAST(@amount::text AS numeric), updated_at = now() WHERE id = @id;

-- name: SetLastAmount :exec
UPDATE recurring_incomes SET amount = CAST(@amount::text AS numeric), updated_at = now() WHERE id = @id;

-- name: SplitIncomePeriod :exec
INSERT INTO recurring_pattern_history(space_id, recurring_income_id, until_on, account_id, amount, currency,
    counterparty_name, counterparty_iban, due_on, billing_interval, interval_count, interval_unit)
SELECT space_id, @target::uuid, CAST(@boundary::text AS date), account_id, amount, currency,
    counterparty_name, counterparty_iban, due_on, billing_interval, interval_count, interval_unit
FROM recurring_pattern_history WHERE recurring_pattern_history.id = @id;

-- name: GetHouseholdMode :one
SELECT COALESCE((SELECT household_mode FROM overview_settings WHERE user_id = cashflut_current_user()), 'share')::text AS mode;

-- name: SetHouseholdMode :exec
INSERT INTO overview_settings (id, user_id, household_mode)
VALUES (uuidv7(), cashflut_current_user(), @household_mode)
ON CONFLICT (user_id) DO UPDATE SET household_mode = excluded.household_mode, updated_at = now()
WHERE overview_settings.household_mode <> excluded.household_mode;
