-- SPDX-License-Identifier: Elastic-2.0

-- name: ListRecurringIncomes :many
-- The recurring_incomes of the spaces of a person, each with the own share of its account. A personal
-- account counts in full. The order is the one the recurring_incomes are followed in.
SELECT c.id, c.space_id, c.account_id, s.kind AS space_kind, c.name, c.amount::text AS amount, c.currency,
       c.billing_interval, c.interval_count, c.interval_unit, c.due_on::text AS due_on,
       c.counterparty_name, c.counterparty_iban,
       (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END)::numeric(5, 2)::text AS my_share_percent
FROM recurring_incomes c
JOIN spaces s ON s.id = c.space_id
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
INSERT INTO recurring_incomes (id, space_id, account_id, name, amount, currency, billing_interval, interval_count, interval_unit, due_on,
    counterparty_name, counterparty_iban)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), sqlc.arg(name),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency), sqlc.arg(billing_interval), sqlc.narg(interval_count), sqlc.narg(interval_unit),
    CAST(CAST(sqlc.arg(due_on) AS text) AS date),
    sqlc.arg(counterparty_name), sqlc.arg(counterparty_iban));

-- name: UpdateRecurringIncome :execrows
UPDATE recurring_incomes
SET space_id = sqlc.arg(space_id), account_id = sqlc.arg(account_id), name = sqlc.arg(name),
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
