-- SPDX-License-Identifier: Elastic-2.0

-- name: ListContracts :many
-- The contracts of the spaces of a person, each with the own share of its account. A personal
-- account counts in full. The order is the one the contracts are followed in.
SELECT c.id, c.category_id, COALESCE(k.name,k.key,'')::text AS category_name, COALESCE(k.kind,'')::text AS category_kind, c.space_id, c.account_id, s.kind AS space_kind, c.withhold_text, c.name, c.amount::text AS amount, c.currency,
       c.billing_interval, c.interval_count, c.interval_unit, c.due_on::text AS due_on, c.notice_count, c.notice_unit,
       COALESCE(c.ends_on::text, '')::text AS ends_on, c.renewal_months, c.price_note, c.is_saving,
       c.counterparty_name, c.counterparty_iban,
       (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END)::numeric(5, 2)::text AS my_share_percent
FROM contracts c
JOIN accounts a ON a.id = c.account_id AND (a.enabled OR sqlc.arg(include_disabled)::boolean)
JOIN spaces s ON s.id = c.space_id
LEFT JOIN categories k ON k.id=c.category_id AND k.space_id=c.space_id
LEFT JOIN account_shares sh ON sh.account_id = c.account_id AND sh.user_id = sqlc.arg(user_id)
WHERE c.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
ORDER BY c.id
LIMIT 2000;

-- name: ListContractRejections :many
SELECT r.id, r.space_id, r.account_id, r.counterparty_name, r.counterparty_iban, r.amount::text AS amount,
       r.currency, r.billing_interval, r.interval_count, r.interval_unit, r.last_charge_on::text AS last_charge_on
FROM contract_rejections r
WHERE r.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
ORDER BY r.id
LIMIT 5000;

-- name: ListCharges :many
-- The booked outgoing payments from a day on that can be part of a contract: restricted rows need an exact match. saving says that the category is one of saving.
WITH page AS MATERIALIZED (
    SELECT k.kind AS category_kind,
       t.id, t.account_id, t.space_id, t.booking_date, t.amount,
       t.currency, t.category_id, COALESCE(k.name, k.key, '')::text AS category_name, t.counterparty_name, t.counterparty_iban, COALESCE(a.iban, '')::text AS account_iban,
       COALESCE(k.kind = 'saving', false)::boolean AS saving, t.created_at,
       (CASE WHEN t.source = 'manual' THEN 'manual'
             WHEN t.source = 'bank' OR t.matched_key IS NOT NULL THEN 'bank'
             ELSE t.import_id::text END)::text AS origin
    FROM enabled_transactions t
    JOIN accounts a ON a.id = t.account_id
    LEFT JOIN categories k ON k.space_id = t.space_id AND k.id = t.category_id
    WHERE t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
      AND t.amount < 0
      AND (t.booking_date >= CAST(CAST(sqlc.arg(from_date) AS text) AS date) OR EXISTS (SELECT 1 FROM payment_assignments p WHERE p.transaction_id=t.id))
      AND (sqlc.narg('after_date')::text IS NULL
           OR (t.booking_date, t.id) > (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
    ORDER BY t.booking_date, t.id
    LIMIT sqlc.arg(max_rows)
), transfer_keys AS (
    SELECT DISTINCT booking_date, currency, -amount AS amount
    FROM page WHERE category_kind = 'transfer'
), candidates AS MATERIALIZED (
    -- Read each day and currency before matching amounts, even when every amount differs.
    SELECT other.booking_date, other.currency, other.amount, other.account_id
    FROM (SELECT DISTINCT booking_date, currency FROM transfer_keys) days
    JOIN enabled_transactions other ON other.booking_date = days.booking_date AND other.currency = days.currency
    JOIN categories kind ON kind.id = other.category_id AND kind.kind = 'transfer'
), eligible AS MATERIALIZED (
    SELECT c.account_id, c.currency
    FROM (SELECT DISTINCT account_id, currency FROM candidates) c
    JOIN accounts counterpart ON counterpart.id = c.account_id
    JOIN spaces sp ON sp.id = counterpart.space_id
    LEFT JOIN account_shares sh ON sh.account_id = counterpart.id AND sh.user_id = @user_id
    JOIN account_currencies units ON units.account_id = counterpart.id AND units.currency = c.currency
    JOIN LATERAL cashflut_account_value(counterpart.id, units.currency, 'infinity') balance ON balance.amount IS NOT NULL
    WHERE (CASE WHEN @household::boolean THEN sp.kind = 'household'
                ELSE sp.kind = 'personal' OR sh.percent > 0 END)
      AND counterpart.kind IN ('current','cash','card','savings')
), pairs AS MATERIALIZED (
    SELECT c.booking_date, c.currency, c.amount, array_agg(DISTINCT c.account_id) AS accounts
    FROM candidates c
    JOIN eligible e ON e.account_id = c.account_id AND e.currency = c.currency
    -- IS TRUE keeps the key lookup hashable when row-level security leads to low row estimates.
    WHERE ((c.booking_date, c.currency, c.amount) IN (SELECT booking_date, currency, amount FROM transfer_keys)) IS TRUE
    GROUP BY c.booking_date, c.currency, c.amount
)
SELECT EXISTS (
           SELECT FROM accounts target JOIN spaces h ON h.id = target.space_id AND h.kind = 'household'
           JOIN overview_settings pref ON pref.user_id = @user_id AND pref.household_mode = 'contributions'
           WHERE target.enabled AND target.space_id <> t.space_id AND cashflut_iban(target.iban) <> ''
             AND cashflut_iban(target.iban) = cashflut_iban(t.counterparty_iban)
       ) AS household_transfer,
       (COALESCE(t.category_kind, '') IN ('transfer', 'contribution'))::boolean AS restricted,
       -- A match fails only when the source owns every counterpart for this key.
       CASE WHEN t.category_kind = 'transfer' THEN
           (t.booking_date, t.currency, -t.amount) IN (SELECT booking_date, currency, amount FROM pairs)
           AND (t.booking_date, t.currency, -t.amount, t.account_id) NOT IN (
               SELECT booking_date, currency, amount, accounts[1] FROM pairs WHERE cardinality(accounts) = 1
           )
       ELSE false END::boolean AS paired,
       t.id, t.account_id, t.space_id, t.booking_date::text AS booking_date, (-t.amount)::text AS amount,
       t.currency, t.category_id, t.category_name, COALESCE(t.category_kind, '')::text AS category_kind, t.counterparty_name, t.counterparty_iban, t.account_iban,
       t.saving, t.created_at, t.origin
FROM page t
ORDER BY t.booking_date, t.id;

-- name: ListIncome :many
-- The incoming payments, with the exclusions, paging and order of ListCharges.
WITH page AS MATERIALIZED (
    SELECT k.kind AS category_kind,
       t.id, t.account_id, t.space_id, t.booking_date, t.amount,
       t.currency, t.category_id, COALESCE(k.name, k.key, '')::text AS category_name, t.counterparty_name, t.counterparty_iban, COALESCE(a.iban, '')::text AS account_iban
    FROM enabled_transactions t
    JOIN accounts a ON a.id = t.account_id
    LEFT JOIN categories k ON k.space_id = t.space_id AND k.id = t.category_id
    WHERE t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
      AND t.amount > 0
      AND (t.booking_date >= CAST(CAST(sqlc.arg(from_date) AS text) AS date) OR EXISTS (SELECT 1 FROM payment_assignments p WHERE p.transaction_id=t.id))
      AND (sqlc.narg('after_date')::text IS NULL
           OR (t.booking_date, t.id) > (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
    ORDER BY t.booking_date, t.id
    LIMIT sqlc.arg(max_rows)
), transfer_keys AS (
    SELECT DISTINCT booking_date, currency, -amount AS amount
    FROM page WHERE category_kind = 'transfer'
), candidates AS MATERIALIZED (
    -- Read each day and currency before matching amounts, even when every amount differs.
    SELECT other.booking_date, other.currency, other.amount, other.account_id
    FROM (SELECT DISTINCT booking_date, currency FROM transfer_keys) days
    JOIN enabled_transactions other ON other.booking_date = days.booking_date AND other.currency = days.currency
    JOIN categories kind ON kind.id = other.category_id AND kind.kind = 'transfer'
), eligible AS MATERIALIZED (
    SELECT c.account_id, c.currency
    FROM (SELECT DISTINCT account_id, currency FROM candidates) c
    JOIN accounts counterpart ON counterpart.id = c.account_id
    JOIN spaces sp ON sp.id = counterpart.space_id
    LEFT JOIN account_shares sh ON sh.account_id = counterpart.id AND sh.user_id = @user_id
    JOIN account_currencies units ON units.account_id = counterpart.id AND units.currency = c.currency
    JOIN LATERAL cashflut_account_value(counterpart.id, units.currency, 'infinity') balance ON balance.amount IS NOT NULL
    WHERE (CASE WHEN @household::boolean THEN sp.kind = 'household'
                ELSE sp.kind = 'personal' OR sh.percent > 0 END)
      AND counterpart.kind IN ('current','cash','card','savings')
), pairs AS MATERIALIZED (
    SELECT c.booking_date, c.currency, c.amount, array_agg(DISTINCT c.account_id) AS accounts
    FROM candidates c
    JOIN eligible e ON e.account_id = c.account_id AND e.currency = c.currency
    -- IS TRUE keeps the key lookup hashable when row-level security leads to low row estimates.
    WHERE ((c.booking_date, c.currency, c.amount) IN (SELECT booking_date, currency, amount FROM transfer_keys)) IS TRUE
    GROUP BY c.booking_date, c.currency, c.amount
)
SELECT (COALESCE(t.category_kind, '') IN ('transfer', 'contribution'))::boolean AS restricted,
       -- A match fails only when the source owns every counterpart for this key.
       CASE WHEN t.category_kind = 'transfer' THEN
           (t.booking_date, t.currency, -t.amount) IN (SELECT booking_date, currency, amount FROM pairs)
           AND (t.booking_date, t.currency, -t.amount, t.account_id) NOT IN (
               SELECT booking_date, currency, amount, accounts[1] FROM pairs WHERE cardinality(accounts) = 1
           )
       ELSE false END::boolean AS paired,
       t.id, t.account_id, t.space_id, t.booking_date::text AS booking_date, t.amount::text AS amount,
       t.currency, t.category_id, t.category_name, COALESCE(t.category_kind, '')::text AS category_kind, t.counterparty_name, t.counterparty_iban, t.account_iban
FROM page t
ORDER BY t.booking_date, t.id;

-- name: CountContracts :one
SELECT count(*) FROM contracts WHERE space_id = @space_id;

-- name: InsertContract :exec
INSERT INTO contracts (category_id,id, space_id, account_id, name, amount, currency, billing_interval, interval_count, interval_unit, due_on,
    notice_count, notice_unit, ends_on, renewal_months, price_note, is_saving, counterparty_name, counterparty_iban)
VALUES (sqlc.narg(category_id),sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), sqlc.arg(name),
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency), sqlc.arg(billing_interval), sqlc.narg(interval_count), sqlc.narg(interval_unit),
    CAST(CAST(sqlc.arg(due_on) AS text) AS date), sqlc.narg(notice_count), sqlc.narg(notice_unit),
    CAST(CAST(sqlc.narg(ends_on) AS text) AS date), sqlc.narg(renewal_months), sqlc.arg(price_note),
    sqlc.arg(is_saving), sqlc.arg(counterparty_name), sqlc.arg(counterparty_iban));

-- name: UpdateContract :exec
UPDATE contracts
SET category_id = CASE WHEN @clear_category::boolean THEN NULL ELSE COALESCE(sqlc.narg(category_id)::uuid,category_id) END, space_id = sqlc.arg(space_id), account_id = sqlc.arg(account_id), name = sqlc.arg(name),
    amount = CAST(CAST(sqlc.arg(amount) AS text) AS numeric), currency = sqlc.arg(currency),
    billing_interval = sqlc.arg(billing_interval), interval_count = sqlc.narg(interval_count), interval_unit = sqlc.narg(interval_unit), due_on = CAST(CAST(sqlc.arg(due_on) AS text) AS date),
    notice_count = sqlc.narg(notice_count), notice_unit = sqlc.narg(notice_unit),
    ends_on = CAST(CAST(sqlc.narg(ends_on) AS text) AS date), renewal_months = sqlc.narg(renewal_months),
    price_note = sqlc.arg(price_note), is_saving = sqlc.arg(is_saving),
    counterparty_name = sqlc.arg(counterparty_name), counterparty_iban = sqlc.arg(counterparty_iban), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: DeleteContract :exec
DELETE FROM contracts WHERE id = @id;

-- name: InsertContractRejection :exec
INSERT INTO contract_rejections (id, space_id, account_id, counterparty_name, counterparty_iban, amount,
    currency, billing_interval, last_charge_on)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), sqlc.arg(counterparty_name),
    sqlc.arg(counterparty_iban), CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency),
    sqlc.arg(billing_interval), CAST(CAST(sqlc.arg(last_charge_on) AS text) AS date));

-- name: DeleteContractRejection :exec
DELETE FROM contract_rejections WHERE id = @id;

-- name: RecurringCategoryExists :one
SELECT EXISTS(SELECT 1 FROM categories WHERE id = @id AND space_id = @space_id);

-- name: ReadChoices :many
SELECT p.transaction_id, p.contract_id,p.recurring_income_id,COALESCE(p.due_on::text,'')::text AS due_on
FROM payment_assignments p
WHERE p.space_id IN (SELECT space_id FROM space_members WHERE user_id = @user_id)
  AND (sqlc.narg('after_id')::uuid IS NULL OR p.transaction_id>sqlc.narg('after_id'))
ORDER BY p.transaction_id LIMIT @max_rows;

-- name: ReadPatterns :many
SELECT h.id,h.contract_id,h.recurring_income_id,h.until_on::text AS until_on,h.account_id,h.amount::text AS amount,h.currency,
 h.counterparty_name,h.counterparty_iban,h.due_on::text AS due_on,h.billing_interval,h.interval_count,h.interval_unit,
 (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END)::text AS my_share_percent
FROM recurring_pattern_history h
JOIN spaces s ON s.id = h.space_id
LEFT JOIN account_shares sh ON sh.account_id = h.account_id AND sh.user_id = @user_id
WHERE h.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
 AND (sqlc.narg('after_id')::uuid IS NULL OR h.id>sqlc.narg('after_id'))
ORDER BY h.id LIMIT @max_rows;

-- name: SaveChoice :exec
INSERT INTO payment_assignments(space_id,transaction_id,contract_id,recurring_income_id,due_on)
VALUES (@space_id,@transaction_id,sqlc.narg(contract_id),sqlc.narg(recurring_income_id),CAST(sqlc.narg(due_on)::text AS date))
ON CONFLICT(transaction_id) DO UPDATE SET contract_id=EXCLUDED.contract_id,recurring_income_id=EXCLUDED.recurring_income_id,
 due_on=EXCLUDED.due_on,updated_at=now();

-- name: ReadPayment :one
SELECT t.space_id,t.account_id,t.booking_date::text AS booking_date,abs(t.amount)::text AS amount,t.currency,t.amount>0 AS income,
 t.counterparty_name,t.counterparty_iban,COALESCE(a.iban,'')::text AS account_iban,
 p.contract_id, p.recurring_income_id, COALESCE(c.name, r.name, '')::text AS target_name,
 (r.person_id IS NOT NULL)::boolean AS contribution,
 (t.amount<>0 AND COALESCE(k.kind,'') NOT IN ('transfer','contribution'))::boolean AS eligible
FROM enabled_transactions t JOIN accounts a ON a.id=t.account_id LEFT JOIN categories k ON k.id=t.category_id
LEFT JOIN payment_assignments p ON p.transaction_id=t.id AND p.space_id=t.space_id
LEFT JOIN contracts c ON c.id=p.contract_id AND c.space_id=p.space_id
LEFT JOIN recurring_incomes r ON r.id=p.recurring_income_id AND r.space_id=p.space_id
WHERE t.id = @id AND t.space_id IN (SELECT space_id FROM space_members WHERE user_id = @user_id);

-- name: LockPayment :one
SELECT t.id FROM enabled_transactions t
WHERE t.id = @id AND t.space_id IN (SELECT space_id FROM space_members WHERE user_id = @user_id)
FOR UPDATE;

-- name: SavePattern :exec
INSERT INTO recurring_pattern_history(space_id,contract_id,recurring_income_id,until_on,account_id,amount,currency,counterparty_name,counterparty_iban,due_on,billing_interval,interval_count,interval_unit)
VALUES (@space_id,sqlc.narg(contract_id),sqlc.narg(recurring_income_id),CAST(sqlc.arg(until_on)::text AS date),@account_id,CAST(sqlc.arg(amount)::text AS numeric),@currency,@counterparty_name,@counterparty_iban,CAST(sqlc.arg(due_on)::text AS date),@billing_interval,sqlc.narg(interval_count),sqlc.narg(interval_unit));

-- name: ChangePattern :exec
UPDATE recurring_pattern_history SET account_id = @account_id, amount = CAST(sqlc.arg(amount)::text AS numeric), currency = @currency,
 counterparty_name = @counterparty_name,counterparty_iban = @counterparty_iban,due_on = CAST(sqlc.arg(due_on)::text AS date),updated_at=now()
WHERE id = @id;

-- name: ChangeCostPattern :exec
UPDATE contracts SET account_id = @account_id,amount = CAST(sqlc.arg(amount)::text AS numeric),currency = @currency,
 counterparty_name = @counterparty_name,counterparty_iban = @counterparty_iban,due_on = CAST(sqlc.arg(due_on)::text AS date),updated_at=now()
WHERE id = @id;

-- name: ChangeIncomePattern :exec
UPDATE recurring_incomes SET account_id = @account_id,amount = CAST(sqlc.arg(amount)::text AS numeric),currency = @currency,
 counterparty_name = @counterparty_name,counterparty_iban = @counterparty_iban,due_on = CAST(sqlc.arg(due_on)::text AS date),updated_at=now()
WHERE id = @id;

-- name: DetachCostChoices :exec
DELETE FROM payment_assignments WHERE contract_id = @id;

-- name: DetachCostPatterns :exec
DELETE FROM recurring_pattern_history WHERE contract_id = @id;

-- name: CountPatternHistory :one
SELECT count(*) FROM recurring_pattern_history WHERE space_id = @space_id;
