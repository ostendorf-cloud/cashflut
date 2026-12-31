-- SPDX-License-Identifier: Elastic-2.0

-- name: ListAccounts :many
-- The accounts of the spaces of a person, each with its balance, the own share and the own part of
-- the balance. The balance is the latest stored one plus the imported and hand entered rows after
-- its day that no bank entry stands for: a bank balance already holds the rows of the bank.
-- A link to a depot takes the place of both: cashflut_account_value holds that rule.
-- A personal account counts in full. numeric rounds half away from zero.
-- Keep the balance and depot rules in sync with ListBalanceCourse and ListDailyBalances.
WITH page AS (
    SELECT a.id FROM accounts a JOIN spaces s ON s.id = a.space_id
    WHERE (a.enabled OR sqlc.arg(include_disabled)::boolean) AND a.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
      AND (sqlc.narg('id')::uuid IS NULL OR a.id = sqlc.narg('id'))
    AND (NOT @connected_only::boolean OR (a.managed_by = @user_id AND (NOT a.enabled OR
        EXISTS (SELECT 1 FROM account_links l WHERE l.account_id = a.id AND l.user_id = @user_id) OR
        EXISTS (SELECT 1 FROM depot_links l JOIN depot_mappings m ON m.link_id = l.id
                WHERE l.account_id = a.id AND l.ended_at IS NULL AND m.user_id = @user_id))))
    AND (sqlc.narg(after_id)::uuid IS NULL OR (s.kind = 'household',a.name,a.id) > (
        SELECT sp.kind = 'household',prev.name,prev.id FROM accounts prev JOIN spaces sp ON sp.id = prev.space_id
        WHERE prev.id = sqlc.narg(after_id)))
    ORDER BY s.kind DESC, a.name, a.id
    LIMIT @max_rows::int

)
SELECT a.id, a.enabled, bl.bank_connection_id, dm.connection_id AS depot_connection_id, a.name, a.kind, units.currency::text AS currency, a.iban, a.managed_by, u.name AS manager_name, u.email AS manager_email,
       (a.currency IN ('', 'XXX') AND b.amount IS NULL AND NOT EXISTS (
           SELECT 1 FROM transactions t WHERE t.account_id = a.id AND t.currency = units.currency
       ))::boolean AS currency_defaulted,
       own.bank_name, own.bank_kind, own.name_overridden, own.kind_overridden,
       COALESCE(own.kind_confirmation_needed, false)::boolean AS kind_confirmation_needed,
       COALESCE(b.source, '')::text AS balance_source,
       a.institution_name, a.institution_country, logo.id AS logo_id, picture.id AS picture_id,
       s.id AS space_id, s.kind AS space_kind, s.name AS space_name,
       COALESCE((b.amount + m.total)::text, '')::text AS balance, COALESCE(GREATEST(b.as_of, m.last)::text, '')::text AS balance_as_of,
       (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END)::numeric(5, 2)::text AS my_share_percent,
       COALESCE(round((b.amount + m.total) * (CASE WHEN s.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent, 0) END) / 100, 2)::text, '')::text AS my_balance,
       COALESCE(b.from_depot, false)::boolean AS from_depot, COALESCE(b.covered, false)::boolean AS depot_linked,
       COALESCE(b.failed OR b.failed_now, false)::boolean AS depot_failed, COALESCE(b.as_of::text, '')::text AS valued_on,
       val.id AS valuation_id, val.fetched_at, val.broker_at, val.quoted_at
FROM page JOIN accounts a ON a.id = page.id
LEFT JOIN account_links bl ON bl.account_id = a.id AND bl.user_id = @user_id
LEFT JOIN depot_links dl ON dl.account_id = a.id AND dl.ended_at IS NULL
LEFT JOIN depot_mappings dm ON dm.link_id = dl.id AND dm.user_id = @user_id
JOIN account_currencies units ON units.account_id = a.id
LEFT JOIN accounts own ON own.id = a.id AND own.managed_by = sqlc.arg(user_id)
JOIN spaces s ON s.id = a.space_id
JOIN users u ON u.id = a.managed_by
LEFT JOIN account_shares sh ON sh.account_id = a.id AND sh.user_id = sqlc.arg(user_id)
LEFT JOIN LATERAL cashflut_account_value(a.id, units.currency, 'infinity') AS b
    (from_depot, covered, amount, as_of, booked_until, valuation_id, fetched_at, broker_at, quoted_at, failed, failed_now, source) ON true
LEFT JOIN depot_valuations val ON val.id = b.valuation_id
LEFT JOIN bank_logos logo ON logo.bank_country = a.institution_country AND logo.bank_name = a.institution_name AND logo.source_url IS NOT NULL
LEFT JOIN account_pictures picture ON picture.space_id = a.space_id AND picture.account_id = a.id
LEFT JOIN LATERAL (
    SELECT COALESCE(sum(t.amount), 0) AS total, max(t.booking_date) AS last FROM transactions t
    WHERE t.account_id = a.id AND NOT b.covered AND t.booking_date > b.booked_until AND t.currency = units.currency
      AND t.source <> 'bank' AND t.matched_key IS NULL
) m ON true
ORDER BY s.kind DESC, a.name, a.id, units.currency;

-- name: ListSharesOfSpaces :many
SELECT sh.account_id, sh.user_id, u.name, u.email, sh.percent::text AS percent
FROM account_shares sh
JOIN users u ON u.id = sh.user_id
WHERE sh.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
  AND (sqlc.narg(ids)::uuid[] IS NULL OR sh.account_id = ANY(sqlc.narg(ids)::uuid[]))
ORDER BY sh.account_id, u.name, sh.user_id
LIMIT sqlc.arg(batch_size)::int OFFSET sqlc.arg(row_offset)::bigint;

-- name: LockAccount :one
SELECT a.id, a.space_id, a.managed_by, a.external_id, a.name, a.kind, a.bank_name, a.bank_kind, a.name_overridden, a.kind_overridden, a.kind_confirmation_needed, a.iban, a.currency,
       a.institution_name, a.institution_country, s.kind AS space_kind
FROM accounts a
JOIN spaces s ON s.id = a.space_id
WHERE a.id = @id AND a.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
FOR UPDATE OF a;

-- name: EditAccount :exec
UPDATE accounts SET name = @name, kind = @kind, name_overridden = @name_overridden,
    kind_overridden = @kind_overridden, kind_confirmation_needed = @kind_confirmation_needed,
    institution_name = @institution_name,
    institution_country = @institution_country, updated_at = now()
WHERE id = @id AND managed_by = @managed_by;

-- name: MoveAccount :exec
-- The shares, balances and transactions follow through ON UPDATE CASCADE.
UPDATE accounts SET space_id = @space_id, updated_at = now() WHERE id = @id;

-- name: FindSameAccount :one
-- The same bank account in a space, connected by another person.
SELECT other.id FROM accounts other
JOIN accounts mine ON mine.id = sqlc.arg(id)
WHERE other.space_id = sqlc.arg(space_id) AND other.id <> mine.id
  AND (other.external_id = mine.external_id OR (other.iban = mine.iban AND other.currency = mine.currency))
LIMIT 1;

-- name: DeleteShares :exec
DELETE FROM account_shares WHERE account_id = @account_id;

-- name: DeleteSharesOfUser :exec
DELETE FROM account_shares WHERE space_id = @space_id AND user_id = @user_id;

-- name: InsertShare :exec
INSERT INTO account_shares (id, space_id, account_id, user_id, percent)
VALUES (@id, @space_id, @account_id, @user_id, CAST(CAST(@percent AS text) AS numeric));

-- name: ListManagedAccounts :many
SELECT id, space_id FROM accounts WHERE managed_by = @managed_by AND space_id = @space_id ORDER BY id;

-- name: IsAccountConnected :one
SELECT EXISTS (SELECT 1 FROM account_links WHERE account_id = @account_id AND user_id = @user_id);

-- name: DeleteAccount :exec
DELETE FROM accounts WHERE id = @id AND managed_by = @managed_by;

-- name: DeleteManagedAccounts :exec
DELETE FROM accounts WHERE managed_by = @managed_by;

-- name: ListAccountStates :many
-- Whether the own accounts are connected, and how the connection does.
SELECT l.account_id, c.id AS connection_id, c.state, c.last_synced_at, l.unreadable_entries,
       l.fetch_state, l.balance_currencies
FROM account_links l
JOIN bank_connections c ON c.id = l.bank_connection_id
WHERE l.user_id = @user_id AND l.account_id = ANY(@ids::uuid[])
ORDER BY l.account_id
LIMIT 201;

-- name: LimitBookingRead :exec
SET LOCAL statement_timeout = '5s';

-- name: ListTransactions :many
-- Inline the filters so the cursor and the selected dates can use the booking index.
WITH filtered AS NOT MATERIALIZED (
    SELECT t.id, t.booking_date, t.currency, t.amount
    FROM transactions t
    JOIN accounts enabled_account ON enabled_account.id = t.account_id AND enabled_account.enabled
    WHERE t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
      AND (sqlc.narg('id')::uuid IS NULL OR t.id = sqlc.narg('id'))
      AND (sqlc.narg('account_id')::uuid IS NULL OR t.account_id = sqlc.narg('account_id'))
      AND (sqlc.narg('space_id')::uuid IS NULL OR t.space_id = sqlc.narg('space_id'))
      AND (sqlc.narg('from_date')::text IS NULL OR t.booking_date >= CAST(CAST(sqlc.narg('from_date') AS text) AS date))
      AND (sqlc.narg('to_date')::text IS NULL OR t.booking_date <= CAST(CAST(sqlc.narg('to_date') AS text) AS date))
      AND (sqlc.narg('search')::text IS NULL
           OR t.counterparty_name ILIKE sqlc.narg('search') OR t.purpose ILIKE sqlc.narg('search')
           OR cashflut_title(t.counterparty_name, t.purpose, t.title_fallback, t.title_kind, t.amount) ILIKE sqlc.narg('search'))
      AND (sqlc.narg('ids')::uuid[] IS NULL OR t.id = ANY(sqlc.narg('ids')::uuid[]))
      AND (sqlc.narg('category_id')::uuid IS NULL OR t.category_id IN (
           SELECT c.id FROM categories c WHERE c.id = sqlc.narg('category_id') OR c.parent_id = sqlc.narg('category_id')))
      AND (NOT sqlc.arg(unsorted)::boolean OR t.category_id IS NULL)
), page_rows AS (
    SELECT t.id, t.booking_date
    FROM filtered t
    WHERE (sqlc.narg('after_date')::text IS NULL
           OR (t.booking_date, t.id) < (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
    ORDER BY t.booking_date DESC, t.id DESC
    LIMIT sqlc.arg(max_rows)
), sums AS (
    SELECT f.booking_date, f.currency, sum(f.amount)::text AS day_total,
           sum(CASE WHEN @report_eur::boolean THEN cashflut_eur(f.amount, f.currency, f.booking_date) END) AS eur
    FROM filtered f
    WHERE sqlc.arg(with_totals)::boolean
      AND f.booking_date IN (
        SELECT p.booking_date FROM page_rows p
        ORDER BY p.booking_date DESC, p.id DESC
        LIMIT greatest(sqlc.arg(max_rows)::int - 1, 0)
      )
    GROUP BY f.booking_date, f.currency
), daily AS (
    SELECT booking_date, jsonb_object_agg(currency, day_total) AS totals, sum(eur) AS eur
    FROM sums GROUP BY booking_date
), tally AS MATERIALIZED (
    SELECT pg_current_snapshot()::text AS count_snapshot,
           CASE WHEN @report_eur::boolean THEN (
               SELECT count(*) FROM filtered f WHERE f.currency <> 'EUR' AND NOT EXISTS (
                   SELECT FROM exchange_rates e WHERE e.currency = f.currency AND e.rate_date <= f.booking_date
               )
           ) ELSE 0 END::bigint AS excluded_bookings,
           CASE WHEN NOT sqlc.arg(with_totals)::boolean OR NOT EXISTS (SELECT 1 FROM page_rows) THEN 0
                WHEN sqlc.arg(previous_snapshot)::text = pg_current_snapshot()::text THEN sqlc.arg(previous_count)::bigint
                WHEN sqlc.narg('after_date')::text IS NULL AND (SELECT count(*) FROM page_rows) < sqlc.arg(max_rows)::int
                    THEN (SELECT count(*) FROM page_rows)
                ELSE (SELECT count(*) FROM filtered)
           END::bigint AS filtered_count
)
SELECT coalesce(daily.totals::text, '{}')::text AS day_totals,
       coalesce(daily.totals ->> t.currency, '')::text AS day_total,
       CASE WHEN @report_eur::boolean AND (t.source = 'bank' OR t.matched_key IS NOT NULL)
            THEN t.raw_payload ELSE ''::bytea END::bytea AS original_payload,
       CASE WHEN @report_eur::boolean THEN t.key_id ELSE '' END::text AS original_key,
       tally.excluded_bookings, COALESCE(daily.eur::text, '')::text AS day_eur,
       COALESCE(CASE WHEN @report_eur::boolean THEN cashflut_eur(t.amount,t.currency,t.booking_date)::text END, '')::text AS amount_eur,
       tally.filtered_count, tally.count_snapshot, t.id, t.account_id, COALESCE(a.iban, '')::text AS own_iban, a.name AS account_name, t.space_id, t.booking_date::text AS booking_date,
       (cashflut_iban(t.counterparty_iban) <> ''
        AND cashflut_iban(t.counterparty_iban) <> cashflut_iban(COALESCE(a.iban, ''))
        AND EXISTS (
            SELECT 1 FROM accounts own
            WHERE own.iban <> '' AND cashflut_iban(own.iban) = cashflut_iban(t.counterparty_iban)
              AND (own.space_id = t.space_id OR EXISTS (
                  SELECT 1 FROM spaces s WHERE s.id = t.space_id AND s.kind = 'personal'))
        ))::boolean AS own_transfer,
       COALESCE(t.value_date::text, '')::text AS value_date, t.amount::text AS amount, t.currency,
       t.counterparty_name, t.counterparty_iban, t.purpose, t.title_fallback, t.title_kind, t.bank_code, t.merchant_category_code, t.source,
       t.category_id, COALESCE(t.category_source, '')::text AS category_source,
       t.ai_score, t.ai_raw_score, t.ai_run_id, t.ai_applied_at,
       t.suggested_category_id, COALESCE(t.suggestion_source, '')::text AS suggestion_source,
       -- The projects of the own spaces that hold it, the personal one first. One of the household
       -- holds it only while its account is in the household.
       ARRAY(
           SELECT x.project_id FROM project_transactions x
           JOIN space_members pm ON pm.space_id = x.space_id AND pm.user_id = sqlc.arg(user_id)
           WHERE x.transaction_id = t.id AND (pm.kind = 'personal' OR x.space_id = t.space_id)
           ORDER BY pm.kind DESC
       )::uuid[] AS project_ids,
       -- The own mark for the tax return.
       tm.id AS tax_mark_id, t.withhold_text, matched.user_id AS matched_user_id, matched.person_id AS matched_person_id,
       (((matched.user_id IS NOT NULL OR matched.person_id IS NOT NULL) AND t.category_source IN ('manual','rule')
        AND c.key IS DISTINCT FROM 'contributions') IS TRUE)::boolean AS contribution_conflict
FROM page_rows f JOIN transactions t ON t.id=f.id
CROSS JOIN tally
LEFT JOIN daily ON daily.booking_date = f.booking_date
JOIN accounts a ON a.id = t.account_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN contribution_matches matched ON matched.transaction_id = t.id
LEFT JOIN tax_marks tm ON tm.transaction_id = t.id AND tm.user_id = sqlc.arg(user_id)
ORDER BY t.booking_date DESC, t.id DESC;

-- name: ListPendingTransactions :many
SELECT p.id, p.account_id, COALESCE(a.iban, '')::text AS own_iban, a.name AS account_name, p.space_id, p.entry_date::text AS entry_date,
       (cashflut_iban(p.counterparty_iban) <> ''
        AND cashflut_iban(p.counterparty_iban) <> cashflut_iban(COALESCE(a.iban, ''))
        AND EXISTS (
            SELECT 1 FROM accounts own
            WHERE own.iban <> '' AND cashflut_iban(own.iban) = cashflut_iban(p.counterparty_iban)
              AND (own.space_id = p.space_id OR EXISTS (
                  SELECT 1 FROM spaces s WHERE s.id = p.space_id AND s.kind = 'personal'))
        ))::boolean AS own_transfer,
       p.amount::text AS amount, p.currency, p.counterparty_name, p.counterparty_iban, p.purpose,
       p.title_fallback, p.title_kind
FROM pending_transactions p
JOIN accounts a ON a.id = p.account_id AND a.enabled
WHERE p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('id')::uuid IS NULL OR p.id = sqlc.narg('id'))
  AND (sqlc.narg('account_id')::uuid IS NULL OR p.account_id = sqlc.narg('account_id'))
  AND (sqlc.narg('space_id')::uuid IS NULL OR p.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('from_date')::text IS NULL OR p.entry_date >= CAST(CAST(sqlc.narg('from_date') AS text) AS date))
  AND (sqlc.narg('to_date')::text IS NULL OR p.entry_date <= CAST(CAST(sqlc.narg('to_date') AS text) AS date))
  AND (sqlc.narg('search')::text IS NULL
       OR p.counterparty_name ILIKE sqlc.narg('search') OR p.purpose ILIKE sqlc.narg('search')
       OR cashflut_title(p.counterparty_name, p.purpose, p.title_fallback, p.title_kind, p.amount) ILIKE sqlc.narg('search'))
ORDER BY p.entry_date DESC, p.id DESC
LIMIT 500;

-- name: SetManualBalance :execrows
-- The balance a person counted is stored for the day before theirs, or for the day of the latest
-- stored balance or depot snapshot when that is later, without the rows after that day, so they
-- still change it.
WITH day AS (
    SELECT GREATEST(CAST(CAST(sqlc.arg(date) AS text) AS date) - 1,
        (SELECT max(b.as_of) FROM balance_history b WHERE b.account_id = sqlc.arg(account_id) AND b.currency = sqlc.arg(currency)::text),
        (SELECT max(v.as_of) FROM depot_valuations v WHERE v.account_id = sqlc.arg(account_id) AND v.currency = sqlc.arg(currency)::text
             AND v.availability = 'complete')) AS as_of
)
INSERT INTO balances (id, space_id, account_id, as_of, amount, currency, source, updated_at)
SELECT sqlc.arg(id)::uuid, sqlc.arg(space_id)::uuid, sqlc.arg(account_id)::uuid, day.as_of,
    CAST(CAST(sqlc.arg(amount) AS text) AS numeric) - COALESCE((
        SELECT sum(t.amount) FROM transactions t
        WHERE t.account_id = sqlc.arg(account_id) AND t.booking_date > day.as_of
          AND t.currency = sqlc.arg(currency)::text AND t.source <> 'bank' AND t.matched_key IS NULL), 0),
    sqlc.arg(currency)::text, 'manual',
    -- Never before the end of a link, so that it replaces a snapshot of the same day.
    GREATEST(now(), (SELECT max(l.ended_at) FROM depot_links l WHERE l.account_id = sqlc.arg(account_id)))
FROM day
ON CONFLICT (account_id, as_of) DO UPDATE
SET amount = excluded.amount, currency = excluded.currency, source = excluded.source, import_id = NULL, updated_at = excluded.updated_at WHERE balances.currency = excluded.currency;

-- name: SetMissingBalance :execrows
-- The balance a person enters for a connected account whose bank gives none. It is stored for their
-- day, because no booking of a bank changes it. Another currency of the day keeps its row. No row
-- means that the last read did not end or did bring a balance in this currency.
WITH eligible AS (
    SELECT GREATEST(CAST(CAST(sqlc.arg(date) AS text) AS date),
        (SELECT max(b.as_of) FROM balance_history b WHERE b.account_id = l.account_id AND b.currency = sqlc.arg(currency)::text),
        (SELECT max(v.as_of) FROM depot_valuations v WHERE v.account_id = l.account_id AND v.currency = sqlc.arg(currency)::text
             AND v.availability = 'complete')) AS as_of,
        -- Never before the end of a link, so that it replaces a snapshot of the same day.
        GREATEST(now(), (SELECT max(k.ended_at) FROM depot_links k WHERE k.account_id = l.account_id)) AS written_at
    FROM account_links l
    WHERE l.account_id = sqlc.arg(account_id) AND l.user_id = sqlc.arg(user_id)
      AND l.fetch_state = 'complete' AND NOT (sqlc.arg(currency)::text = ANY(l.balance_currencies))
), snapshot AS (
    SELECT eligible.as_of, eligible.written_at, CAST(CAST(sqlc.arg(amount) AS text) AS numeric) - COALESCE((
        SELECT sum(t.amount) FROM transactions t
        WHERE t.account_id = sqlc.arg(account_id) AND t.booking_date > eligible.as_of
          AND t.currency = sqlc.arg(currency)::text AND t.source <> 'bank' AND t.matched_key IS NULL), 0) AS amount
    FROM eligible
), daily AS (
    INSERT INTO balances (id, space_id, account_id, as_of, amount, currency, source, updated_at)
    SELECT sqlc.arg(id)::uuid, sqlc.arg(space_id)::uuid, sqlc.arg(account_id)::uuid, as_of, amount, sqlc.arg(currency)::text, 'manual', written_at
    FROM snapshot
    ON CONFLICT (account_id, as_of) DO UPDATE
    SET amount = excluded.amount, source = excluded.source, import_id = NULL, updated_at = excluded.updated_at
    WHERE balances.currency = excluded.currency
    RETURNING id
), additional AS (
    INSERT INTO additional_bank_balances (id, space_id, account_id, as_of, amount, currency, source, updated_at)
    SELECT sqlc.arg(id)::uuid, sqlc.arg(space_id)::uuid, sqlc.arg(account_id)::uuid, as_of, amount, sqlc.arg(currency)::text, 'manual', written_at
    FROM snapshot WHERE NOT EXISTS (SELECT 1 FROM daily)
    ON CONFLICT (account_id, as_of, currency) DO UPDATE
    SET amount = excluded.amount, source = excluded.source, updated_at = excluded.updated_at
    RETURNING id
)
SELECT id FROM daily UNION ALL SELECT id FROM additional;

-- name: InsertManualTransaction :exec
INSERT INTO transactions (id, space_id, account_id, source, source_key, booking_date, amount, currency,
    counterparty_name, purpose, raw_payload, key_id)
VALUES (sqlc.arg(id), sqlc.arg(space_id), sqlc.arg(account_id), 'manual', sqlc.arg(source_key),
    CAST(CAST(sqlc.arg(booking_date) AS text) AS date), CAST(CAST(sqlc.arg(amount) AS text) AS numeric), sqlc.arg(currency),
    sqlc.arg(counterparty_name), sqlc.arg(purpose), sqlc.arg(raw_payload), sqlc.arg(key_id));

-- name: GetTransactionOrigin :one
SELECT source FROM transactions WHERE account_id = @account_id AND id = @id;

-- name: UpdateManualTransaction :exec
UPDATE transactions
SET booking_date = CAST(CAST(sqlc.arg(booking_date) AS text) AS date), amount = CAST(CAST(sqlc.arg(amount) AS text) AS numeric),
    counterparty_name = sqlc.arg(counterparty_name), purpose = sqlc.arg(purpose),
    -- The text changed, so a suggestion no longer fits and the model may be asked again.
    proposal_id = NULL, ai_raw_score = NULL, ai_score = NULL, ai_run_id = NULL, ai_applied_at = NULL, ai_corrected = false,
    category_id = CASE WHEN category_source IS DISTINCT FROM 'ai' THEN category_id END,
    category_source = CASE WHEN category_source IS DISTINCT FROM 'ai' THEN category_source END,
    suggested_category_id = NULL, suggestion_source = NULL, updated_at = now()
WHERE account_id = sqlc.arg(account_id) AND id = sqlc.arg(id) AND source = 'manual';

-- name: DeleteManualTransaction :exec
DELETE FROM transactions WHERE account_id = @account_id AND id = @id AND source = 'manual';

-- name: ListMonetaryCurrencies :many
-- A display default alone cannot establish the unit of an amount.
SELECT u.currency::text AS currency FROM account_currencies u
WHERE u.account_id = @account_id AND (
    EXISTS (SELECT 1 FROM balance_history h WHERE h.account_id = u.account_id AND h.currency = u.currency)
    OR EXISTS (SELECT 1 FROM transactions t WHERE t.account_id = u.account_id AND t.currency = u.currency)
)
ORDER BY u.currency;

-- name: ListOverviewAccounts :many
SELECT a.id, u.currency, cashflut_account_availability(a.id, u.currency)::text AS availability,
       EXISTS (SELECT FROM goals g WHERE g.account_id = a.id) AS earmarked
FROM accounts a JOIN account_currencies u ON u.account_id = a.id AND a.enabled
WHERE a.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
ORDER BY a.id, u.currency
LIMIT 5000;

-- name: ListPersonShares :many
SELECT a.id AS account_id, p.id AS person_id, COALESCE(s.percent, 0.00)::text AS percent
FROM accounts a JOIN household_people p ON p.space_id = a.space_id AND p.user_id IS NULL
LEFT JOIN household_person_shares s ON s.account_id = a.id AND s.person_id = p.id
WHERE a.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
  AND (sqlc.narg(ids)::uuid[] IS NULL OR a.id = ANY(sqlc.narg(ids)::uuid[]))
ORDER BY a.id, p.created_at, p.id
LIMIT sqlc.arg(batch_size)::int OFFSET sqlc.arg(row_offset)::bigint;

-- name: DeletePersonShares :exec
DELETE FROM household_person_shares WHERE account_id = @account_id;

-- name: InsertPersonShare :exec
INSERT INTO household_person_shares (space_id, account_id, person_id, percent)
VALUES (@space_id, @account_id, @person_id, CAST(@percent::text AS numeric));

-- name: AssignedPercent :one
SELECT (COALESCE((SELECT sum(percent) FROM account_shares s WHERE s.account_id = @account_id), 0)
    + COALESCE((SELECT sum(percent) FROM household_person_shares s WHERE s.account_id = @account_id), 0))::text AS percent;

-- name: BookingPayload :one
SELECT t.raw_payload, t.key_id
FROM transactions t
WHERE t.id = @id AND (t.source = 'bank' OR t.matched_key IS NOT NULL)
  AND t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
FOR SHARE;

-- name: SetAccountEnabled :execrows
UPDATE accounts a SET enabled = @enabled, updated_at = CASE WHEN enabled = @enabled THEN updated_at ELSE now() END
WHERE a.id = @id AND a.managed_by = @user_id AND (
    EXISTS (SELECT FROM account_links b WHERE b.user_id = @user_id AND b.account_id = a.id AND b.bank_connection_id = sqlc.narg(parent_id))
    OR EXISTS (SELECT FROM depot_links d JOIN depot_mappings m ON m.link_id = d.id
               WHERE d.account_id = a.id AND d.ended_at IS NULL AND m.user_id = @user_id AND m.connection_id = sqlc.narg(parent_id))
    OR (sqlc.narg(parent_id)::uuid IS NULL AND @enabled AND NOT a.enabled
        AND NOT EXISTS (SELECT FROM account_links b WHERE b.account_id = a.id)
        AND NOT EXISTS (SELECT FROM depot_links d WHERE d.account_id = a.id AND d.ended_at IS NULL))
);

-- name: AccountEnabled :one
SELECT enabled FROM accounts WHERE id = @id;

-- name: ListCounterparts :many
-- Only the requested accounts need a counterpart. Find the first matching owner link
-- across all pages, using the same single-currency balance as ListAccounts.
WITH connected AS NOT MATERIALIZED (
    SELECT a.id, a.name, a.kind, a.institution_country, lower(btrim(a.institution_name)) AS institution,
           cashflut_iban(a.iban) AS iban, COALESCE(bl.bank_connection_id,dm.connection_id) AS parent,
           units.currency, b.amount + m.total AS balance
    FROM accounts a
    LEFT JOIN account_links bl ON bl.account_id = a.id AND bl.user_id = @user_id
    LEFT JOIN depot_links dl ON dl.account_id = a.id AND dl.ended_at IS NULL
    LEFT JOIN depot_mappings dm ON dm.link_id = dl.id AND dm.user_id = @user_id
    JOIN account_currencies units ON units.account_id = a.id
    LEFT JOIN LATERAL cashflut_account_value(a.id, units.currency, 'infinity') AS b
        (from_depot, covered, amount, as_of, booked_until, valuation_id, fetched_at, broker_at, quoted_at, failed, failed_now, source) ON true
    LEFT JOIN LATERAL (
        SELECT COALESCE(sum(t.amount), 0) AS total, max(t.booking_date) AS last FROM transactions t
        WHERE t.account_id = a.id AND NOT b.covered AND t.booking_date > b.booked_until AND t.currency = units.currency
          AND t.source <> 'bank' AND t.matched_key IS NULL
    ) m ON true
    WHERE a.enabled AND a.managed_by = @user_id AND btrim(a.institution_name) <> ''
      AND (bl.bank_connection_id IS NOT NULL OR dm.connection_id IS NOT NULL)
      AND units.currency NOT IN ('','XXX')
      AND NOT EXISTS (SELECT 1 FROM account_currencies other WHERE other.account_id = a.id AND other.currency <> units.currency)
)
SELECT own.id, match.id AS counterpart_id
FROM connected own
JOIN LATERAL (
    SELECT candidate.id FROM connected candidate
    WHERE candidate.parent <> own.parent AND candidate.kind = own.kind
      AND candidate.currency = own.currency AND candidate.institution = own.institution
      AND (candidate.institution_country IS NULL OR own.institution_country IS NULL OR candidate.institution_country = own.institution_country)
      AND ((own.iban <> '' AND own.iban = candidate.iban) OR own.balance = candidate.balance)
    ORDER BY candidate.name, candidate.id LIMIT 1
) match ON true
WHERE own.id = ANY(@ids::uuid[])
ORDER BY own.id
LIMIT 201;
