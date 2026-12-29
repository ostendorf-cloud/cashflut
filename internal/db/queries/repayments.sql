-- SPDX-License-Identifier: Elastic-2.0

-- name: LockRepaymentSpaces :many
SELECT s.id FROM spaces s WHERE s.id IN (SELECT cashflut_current_spaces())
ORDER BY s.kind, s.id LIMIT 2 FOR UPDATE;

-- name: LockRepaymentBookings :many
SELECT t.id FROM transactions t WHERE t.id = ANY(@ids::uuid[])
ORDER BY t.id LIMIT 51 FOR UPDATE;

-- name: AllocateRepayment :execrows
WITH requested AS (
    SELECT unnest(@purchases::uuid[]) AS id, unnest(@amounts::text[])::numeric AS part
), parts AS (
    SELECT v.id, sum(v.part) AS amount FROM requested v GROUP BY v.id
), checked AS (
    SELECT p.id AS payment_id, b.id AS purchase_id, b.space_id <> p.space_id AS mixed, v.amount,
           CASE WHEN p.space_id = @area THEN p.available ELSE p.personal_available END AS capacity
    FROM parts v
    JOIN repayment_balances b ON b.id = v.id AND b.user_id = @person
    JOIN repayment_balances p ON p.id = @payment AND p.user_id = @person
    WHERE b.amount < 0 AND p.amount > 0 AND b.currency = p.currency
      AND ((b.space_id = p.space_id AND b.space_id = @area)
        OR (b.space_id <> p.space_id AND b.person_id = @area))
      AND v.amount <= CASE WHEN b.space_id = @area THEN b.available ELSE b.personal_available END
      AND (NOT @automatic::boolean OR (b.space_id = p.space_id AND NOT EXISTS (
          SELECT 1 FROM repayment_allocations old WHERE old.payment_id = p.id AND old.purchase_id = b.id)))
)
INSERT INTO repayment_allocations(space_id,payment_id,purchase_id,amount,mixed,source,confirmed)
SELECT @area::uuid AS space_id, c.payment_id, c.purchase_id, c.amount, c.mixed,
       CASE WHEN @automatic::boolean THEN 'automatic' ELSE 'manual' END AS source, NOT @automatic::boolean AND NOT c.mixed AS confirmed
FROM checked c
WHERE (SELECT count(*) FROM checked) = (SELECT count(*) FROM parts)
  AND (SELECT sum(z.amount) FROM checked z) <= c.capacity
ON CONFLICT (space_id,payment_id,purchase_id) WHERE ended_at IS NULL
DO UPDATE SET amount = repayment_allocations.amount + excluded.amount, source = excluded.source,
              confirmed = excluded.confirmed, updated_at = now();

-- name: UndoRepayment :execrows
UPDATE repayment_allocations SET ended_at = now(), end_reason = 'undo', updated_at = now()
WHERE id = @id AND ended_at IS NULL;

-- name: SetRepaymentExpectation :execrows
INSERT INTO repayment_expectations(space_id,purchase_id,payer,cleared,source)
SELECT t.space_id, t.id, sqlc.narg(payer)::text, sqlc.narg(payer)::text IS NULL, 'manual'
FROM transactions t WHERE t.id = @purchase AND t.space_id = @area AND t.amount < 0
ON CONFLICT (space_id,purchase_id) DO UPDATE
SET payer = excluded.payer, cleared = excluded.cleared, source = 'manual', updated_at = now();

-- name: RepaymentDetails :one
SELECT abs(b.amount)::text AS booked, (abs(b.amount)-b.available)::text AS allocated,
       b.available::text AS available, b.personal_available::text AS personal_available, e.payer
FROM repayment_balances b
LEFT JOIN repayment_expectations e ON e.purchase_id = b.id AND e.space_id = b.space_id
WHERE b.id = @booking AND b.user_id = @person;

-- name: RepaymentLinks :many
SELECT r.id, r.space_id, r.amount::text AS amount, r.source, t.id AS transaction_id, t.booking_date::text AS booking_date
FROM repayment_allocations r
JOIN transactions t ON t.id = CASE WHEN r.payment_id = @booking THEN r.purchase_id ELSE r.payment_id END
WHERE @booking IN (r.payment_id,r.purchase_id) AND r.ended_at IS NULL
ORDER BY t.booking_date, r.id LIMIT 1000;
