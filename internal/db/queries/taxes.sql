-- SPDX-License-Identifier: Elastic-2.0

-- The tax marks of a person. Row-level security keeps the rows of other people out, and the joins
-- on transactions filter by the spaces of the person as ListTransactions does.

-- name: ListTaxKinds :many
SELECT id, name, created_at
FROM tax_kinds
WHERE user_id = @user_id
ORDER BY lower(name), id
LIMIT sqlc.arg(max_rows);

-- name: CountTaxKinds :one
SELECT count(*) FROM tax_kinds WHERE user_id = @user_id;

-- name: HasTaxKind :one
SELECT EXISTS (SELECT 1 FROM tax_kinds WHERE user_id = @user_id AND id = @id)::boolean AS found;

-- name: InsertTaxKind :one
INSERT INTO tax_kinds (id, user_id, name) VALUES (@id, @user_id, @name)
RETURNING id, name, created_at;

-- name: RenameTaxKind :one
UPDATE tax_kinds SET name = @name, updated_at = now() WHERE user_id = @user_id AND id = @id
RETURNING id, name, created_at;

-- name: TaxKindInUse :one
SELECT EXISTS (SELECT 1 FROM tax_marks WHERE user_id = @user_id AND kind_id = sqlc.arg(kind_id)::uuid)::boolean AS used;

-- name: DeleteTaxKind :execrows
DELETE FROM tax_kinds WHERE user_id = @user_id AND id = @id;

-- name: DeleteTaxKindsOfUser :exec
DELETE FROM tax_kinds WHERE user_id = @user_id;

-- name: InsertTaxMark :execrows
-- Copies the booking, which serves when the person no longer sees it. No row means that the person
-- does not see the transaction.
INSERT INTO tax_marks (id, user_id, transaction_id, kind_key, kind_id, note, tax_year, booking_date, amount, currency,
                       counterparty_name, personal, repaid)
SELECT sqlc.arg(id)::uuid, sqlc.arg(user_id)::uuid, t.id, sqlc.narg(kind_key)::text, sqlc.narg(kind_id)::uuid,
       sqlc.arg(note)::text, sqlc.narg(tax_year)::integer, t.booking_date, t.amount, t.currency, t.counterparty_name,
       CASE WHEN t.amount < 0 THEN b.personal END,
       CASE WHEN t.amount < 0 THEN b.personal - b.personal_available END
FROM enabled_transactions t JOIN accounts a ON a.id = t.account_id
JOIN recipient_balances b ON b.id = t.id AND b.user_id = sqlc.arg(user_id)
WHERE t.id = sqlc.arg(transaction_id)
  AND t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id)) FOR SHARE OF a;

-- name: CountExcludedTaxMarks :one
SELECT count(DISTINCT m.transaction_id)
FROM tax_marks m
LEFT JOIN transactions t ON t.id = m.transaction_id
     AND t.space_id IN (SELECT s.space_id FROM space_members s WHERE s.user_id = sqlc.arg(user_id))
LEFT JOIN accounts a ON a.id = t.account_id
WHERE m.user_id = sqlc.arg(user_id) AND (t.id IS NULL OR a.enabled)
  AND (sqlc.narg('year')::integer IS NULL
       OR COALESCE(m.tax_year, EXTRACT(YEAR FROM COALESCE(t.booking_date, m.booking_date))::integer) = sqlc.narg('year'))
  AND cashflut_eur(COALESCE(t.amount,m.amount),COALESCE(t.currency,m.currency),COALESCE(t.booking_date,m.booking_date)) IS NULL;

-- name: ListTaxMarks :many
-- A transaction that the person sees gives its current values, else the copy of the mark counts.
SELECT m.id, m.transaction_id, (t.id IS NOT NULL)::boolean AS transaction_visible,
       (t.id IS NOT NULL AND cashflut_iban(t.counterparty_iban) <> ''
        AND cashflut_iban(t.counterparty_iban) <> cashflut_iban(COALESCE(a.iban, ''))
        AND EXISTS (
            SELECT 1 FROM accounts own
            WHERE own.iban <> '' AND cashflut_iban(own.iban) = cashflut_iban(t.counterparty_iban)
              AND (own.space_id = t.space_id OR EXISTS (
                  SELECT 1 FROM spaces s WHERE s.id = t.space_id AND s.kind = 'personal'))
        ))::boolean AS own_transfer,
       COALESCE(t.booking_date, m.booking_date)::text AS booking_date,
       COALESCE(t.amount, m.amount)::text AS amount,
       COALESCE(part.personal::text, '')::text AS personal, CASE WHEN part.personal IS NULL THEN '' ELSE part.repaid::text END::text AS repaid,
       COALESCE((part.personal - part.repaid)::text, '')::text AS remaining,
       COALESCE(t.currency, m.currency)::text AS currency,
       COALESCE(t.counterparty_name, m.counterparty_name)::text AS counterparty_name,
       a.name AS account_name, t.purpose, t.title_fallback, t.title_kind,
       m.kind_key, m.kind_id, k.name AS kind_name, m.note, m.tax_year,
       COALESCE(m.tax_year, EXTRACT(YEAR FROM COALESCE(t.booking_date, m.booking_date))::integer)::integer AS year
FROM tax_marks m
LEFT JOIN transactions t ON t.id = m.transaction_id
     AND t.space_id IN (SELECT s.space_id FROM space_members s WHERE s.user_id = sqlc.arg(user_id))
LEFT JOIN accounts a ON a.id = t.account_id
LEFT JOIN repayment_balances b ON b.id = t.id AND b.user_id = m.user_id AND sqlc.arg(include_disabled)::boolean
LEFT JOIN recipient_balances visible ON visible.id = t.id AND visible.user_id = m.user_id AND NOT sqlc.arg(include_disabled)::boolean
CROSS JOIN LATERAL (
    SELECT CASE WHEN COALESCE(t.amount, m.amount) >= 0 THEN NULL
                WHEN t.id IS NULL THEN COALESCE(m.personal, -m.amount)
                ELSE COALESCE(visible.personal,b.personal)
           END AS personal,
           CASE WHEN t.id IS NULL THEN COALESCE(m.repaid, 0) ELSE COALESCE(visible.personal - visible.personal_available,b.personal - greatest(b.personal_available,0.0000)) END AS repaid
) part
LEFT JOIN tax_kinds k ON k.user_id = m.user_id AND k.id = m.kind_id
WHERE m.user_id = sqlc.arg(user_id)
  AND (sqlc.arg(include_disabled)::boolean OR t.id IS NULL OR a.enabled)
  AND (sqlc.narg('id')::uuid IS NULL OR m.id = sqlc.narg('id'))
  AND (sqlc.narg('year')::integer IS NULL
       OR COALESCE(m.tax_year, EXTRACT(YEAR FROM COALESCE(t.booking_date, m.booking_date))::integer) = sqlc.narg('year'))
  AND (sqlc.narg('after_date')::text IS NULL
       OR (COALESCE(t.booking_date, m.booking_date), m.id)
          < (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
ORDER BY COALESCE(t.booking_date, m.booking_date) DESC, m.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListTaxYears :many
SELECT y.year::integer AS year, count(*) AS marks, COALESCE(sum(y.receipts), 0)::bigint AS receipts
FROM (
    SELECT COALESCE(m.tax_year, EXTRACT(YEAR FROM COALESCE(t.booking_date, m.booking_date))::integer) AS year,
           (SELECT count(*) FROM tax_receipts r WHERE r.user_id = m.user_id AND r.tax_mark_id = m.id) AS receipts
    FROM tax_marks m
    LEFT JOIN transactions t ON t.id = m.transaction_id
         AND t.space_id IN (SELECT s.space_id FROM space_members s WHERE s.user_id = sqlc.arg(user_id))
    WHERE m.user_id = sqlc.arg(user_id)
      AND (t.id IS NULL OR EXISTS (SELECT FROM accounts live WHERE live.id = t.account_id AND live.enabled))
) y
GROUP BY y.year
ORDER BY y.year DESC
LIMIT sqlc.arg(max_rows);

-- name: LockTaxMark :one
SELECT id FROM tax_marks WHERE user_id = @user_id AND id = @id FOR UPDATE;

-- name: UpdateTaxMark :execrows
UPDATE tax_marks SET kind_key = @kind_key, kind_id = @kind_id, note = @note, tax_year = @tax_year, updated_at = now()
WHERE user_id = @user_id AND id = @id;

-- name: DeleteTaxMark :execrows
DELETE FROM tax_marks WHERE user_id = @user_id AND id = @id;

-- name: DeleteTaxMarksOfUser :exec
DELETE FROM tax_marks WHERE user_id = @user_id;

-- name: ListTaxReceipts :many
SELECT id, tax_mark_id, name, content_type, size_bytes, object_key, key_id, created_at
FROM tax_receipts
WHERE user_id = @user_id AND tax_mark_id = ANY(sqlc.arg(mark_ids)::uuid[])
ORDER BY tax_mark_id, created_at, id
LIMIT sqlc.arg(max_rows);

-- name: GetTaxReceipt :one
SELECT id, tax_mark_id, name, content_type, size_bytes, object_key, key_id, created_at
FROM tax_receipts
WHERE user_id = @user_id AND id = @id;

-- name: CountTaxReceipts :one
SELECT count(*) FROM tax_receipts WHERE user_id = @user_id AND tax_mark_id = @tax_mark_id;

-- name: InsertTaxReceipt :one
INSERT INTO tax_receipts (id, user_id, tax_mark_id, object_key, key_id, name, content_type, size_bytes)
VALUES (@id, @user_id, @tax_mark_id, @object_key, @key_id, @name, @content_type, @size_bytes)
RETURNING id, tax_mark_id, name, content_type, size_bytes, object_key, key_id, created_at;

-- name: DeleteTaxReceipt :execrows
DELETE FROM tax_receipts WHERE user_id = @user_id AND id = @id;

-- name: CountTaxMarksGoing :one
-- How many marks and receipts of everybody go with a deletion, at most one of the three set.
SELECT c.marks::bigint AS marks, c.receipts::bigint AS receipts
FROM cashflut_count_tax_marks(sqlc.narg(account_id)::uuid, sqlc.narg(import_id)::uuid, sqlc.narg(transaction_id)::uuid) AS c;

-- name: FindImportAccount :one
-- The account of an import that still holds its rows.
SELECT account_id FROM imports WHERE id = @id AND undone_at IS NULL;

-- name: SavePurchaseShares :exec
SELECT cashflut_save_purchase_shares(@household::uuid, sqlc.narg(moving_account)::uuid);
