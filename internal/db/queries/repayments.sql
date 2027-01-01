-- SPDX-License-Identifier: Elastic-2.0

-- name: LockRepaymentSpaces :many
SELECT s.id FROM spaces s WHERE s.id IN (SELECT cashflut_current_spaces())
ORDER BY s.kind, s.id LIMIT 2 FOR UPDATE;

-- name: LockRepaymentBookings :many
SELECT t.id FROM enabled_transactions t WHERE t.id = ANY(@ids::uuid[])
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
          SELECT 1 FROM repayment_allocations old WHERE old.space_id = p.space_id AND old.payment_id = p.id AND old.purchase_id = b.id)))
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

-- name: UndoRepayment :one
UPDATE repayment_allocations SET ended_at = now(), end_reason = 'undo', updated_at = now()
WHERE id = @id AND ended_at IS NULL RETURNING space_id;

-- name: SetRepaymentExpectation :execrows
INSERT INTO repayment_expectations(space_id,purchase_id,payer,cleared,source)
SELECT t.space_id, t.id, sqlc.narg(payer)::text, sqlc.narg(payer)::text IS NULL, 'manual'
FROM enabled_transactions t WHERE t.id = @purchase AND t.space_id = @area AND t.amount < 0
ON CONFLICT (space_id,purchase_id) DO UPDATE
SET payer = excluded.payer, cleared = excluded.cleared, source = 'manual', updated_at = now();

-- name: RepaymentDetails :one
SELECT abs(b.amount)::text AS booked, (abs(b.amount)-b.available)::text AS allocated,
       b.available::text AS available, b.personal_available::text AS personal_available, e.payer,
       EXISTS (SELECT 1 FROM repayment_allocations old
               WHERE old.space_id = b.person_id AND old.mixed AND old.end_reason = 'invalid'
                 AND b.id IN (old.payment_id,old.purchase_id)
                 AND NOT EXISTS (SELECT 1 FROM repayment_allocations newer
                   WHERE newer.space_id = old.space_id AND b.id IN (newer.payment_id,newer.purchase_id)
                     AND newer.created_at > old.ended_at))::boolean AS needs_review
FROM recipient_balances b
LEFT JOIN repayment_expectations e ON e.purchase_id = b.id AND e.space_id = b.space_id
WHERE b.id = @booking AND b.user_id = @person;

-- name: RepaymentLinks :many
SELECT r.id, r.space_id, r.amount::text AS amount, r.source, t.id AS transaction_id, t.booking_date::text AS booking_date
FROM repayment_allocations r
JOIN enabled_transactions t ON t.id = CASE WHEN r.payment_id = @booking THEN r.purchase_id ELSE r.payment_id END
WHERE @booking IN (r.payment_id,r.purchase_id) AND r.ended_at IS NULL
ORDER BY t.booking_date, r.id LIMIT 1000;

-- name: ListOpenPurchases :many
SELECT CASE WHEN @report_eur::boolean THEN COALESCE(cashflut_eur(o.booked,o.currency,o.booking_date)::text,'') ELSE '' END::text AS booked_eur,
       CASE WHEN @report_eur::boolean THEN COALESCE(cashflut_eur(o.available,o.currency,o.booking_date)::text,'') ELSE '' END::text AS remaining_eur,
       o.id,o.space_id,o.booking_date::text AS booking_date, (current_date-o.booking_date)::integer AS age_days,
       left(o.counterparty_name,200) AS recipient,o.currency,o.booked::text AS booked,o.available::text AS remaining,o.payer::text AS payer
FROM open_purchases o WHERE o.user_id = @person
AND (o.booking_date,o.id) > (CAST(@day::text AS date),@after_id::uuid)
ORDER BY o.booking_date,o.id LIMIT sqlc.arg(max_rows);

-- name: OutstandingTotals :many
WITH valued AS (
    SELECT o.id, CASE WHEN @report_eur::boolean THEN 'EUR' ELSE o.currency END::text AS currency,
           CASE WHEN @report_eur::boolean THEN cashflut_eur(o.available,o.currency,o.booking_date) ELSE o.available END AS amount
    FROM open_purchases o WHERE o.user_id = @person
)
SELECT currency, COALESCE(sum(amount)::text,'')::text AS amount,
       count(DISTINCT id) FILTER (WHERE amount IS NULL) AS excluded
FROM valued GROUP BY currency ORDER BY currency LIMIT 17576;

-- name: RepaymentSettings :many
SELECT id,space_id,payer::text AS payer,enabled::boolean AS enabled,confirmations::integer AS confirmations,
       COALESCE(recipient,'')::text AS recipient
FROM repayment_settings WHERE id > @after_id::uuid ORDER BY id LIMIT sqlc.arg(max_rows);

-- name: ChangeRepaymentPayer :execrows
INSERT INTO repayment_payers(space_id,payer,enabled)
SELECT s.space_id,s.payer,@enabled::boolean FROM repayment_settings s
WHERE s.space_id = @area AND s.payer = @payer::text AND s.recipient IS NULL
  AND (NOT @enabled::boolean OR s.confirmations >= 3)
ON CONFLICT (space_id,payer) DO UPDATE SET enabled = excluded.enabled, updated_at = now();

-- name: PreviewRepaymentRule :one
SELECT count(*) FROM enabled_transactions t WHERE t.space_id = @area AND t.amount < 0
AND lower(btrim(t.counterparty_name)) = lower(btrim(@recipient::text))
AND NOT EXISTS (SELECT 1 FROM repayment_expectations e WHERE e.purchase_id = t.id AND e.source = 'manual');

-- name: PutRepaymentRule :exec
INSERT INTO repayment_rules(space_id,recipient,payer) VALUES (@area,lower(btrim(@recipient::text)),@payer)
ON CONFLICT (space_id,recipient) DO UPDATE SET payer = excluded.payer, updated_at = now();

-- name: DeleteRepaymentRule :exec
DELETE FROM repayment_rules WHERE space_id = @area AND recipient = lower(btrim(@recipient::text));

-- name: RemoveOldExpectations :exec
DELETE FROM repayment_expectations e WHERE e.space_id = @area AND e.source = 'rule'
AND NOT EXISTS (
    SELECT 1 FROM transactions t JOIN repayment_rules r ON r.space_id = t.space_id AND r.recipient = lower(btrim(t.counterparty_name))
    WHERE t.id = e.purchase_id AND t.amount < 0 AND r.payer = e.payer);

-- name: ApplyRepaymentRules :exec
INSERT INTO repayment_expectations(space_id,purchase_id,payer,source)
SELECT t.space_id,t.id,r.payer,'rule' FROM enabled_transactions t
JOIN repayment_rules r ON r.space_id = t.space_id AND r.recipient = lower(btrim(t.counterparty_name))
WHERE t.space_id = @area AND t.amount < 0
ON CONFLICT (space_id,purchase_id) DO NOTHING;

-- name: RepaymentMatches :many
-- One extra candidate per area marks an incomplete search. History is always local.
WITH receipts AS (
    SELECT p.id,p.currency,p.space_id,p.available,p.personal_available,p.person_id,p.user_id,
           p.label,p.identity,p.payer_reference,p.purpose,p.counterparty_name,p.booking_date
    FROM repayment_candidates p
    WHERE p.user_id = cashflut_current_user() AND p.amount > 0
      AND p.id > @after_id::uuid AND (sqlc.narg(payment)::uuid IS NULL OR p.id = sqlc.narg(payment))
      AND (sqlc.narg(area)::uuid IS NULL OR (p.space_id = sqlc.narg(area) AND p.created_at = now()
          AND p.available = p.amount AND EXISTS (
              SELECT 1 FROM repayment_settings s WHERE s.space_id = p.space_id AND s.payer = p.identity
              AND s.recipient IS NULL AND s.enabled AND s.confirmations >= 3)))
    ORDER BY p.id LIMIT sqlc.arg(max_rows)
)
SELECT p.user_id,p.id AS payment_id,p.payer_reference::text AS payer_reference,
       left(p.counterparty_name,200) AS payer,p.booking_date::text AS booking_date,p.currency,
       p.space_id, p.person_id, p.available::text AS available,p.personal_available::text AS personal_available,
       COALESCE(b.id,p.id)::uuid AS purchase_id,
       COALESCE(b.purchase_date::text,'')::text AS purchase_date, COALESCE(b.recipient,'')::text AS recipient,
       COALESCE(b.remaining,0)::text AS remaining,COALESCE(b.mixed,false)::boolean AS mixed
FROM receipts p
LEFT JOIN LATERAL (
    SELECT t.id,t.booking_date AS purchase_date,left(t.counterparty_name,200) AS recipient, (t.space_id <> p.space_id) AS mixed,
           CASE WHEN t.space_id = p.space_id THEN t.available ELSE t.personal_available END AS remaining
    FROM repayment_candidates t
    WHERE t.user_id = p.user_id AND t.amount < 0 AND t.currency = p.currency AND t.booking_date <= p.booking_date
      AND (t.space_id = p.space_id OR sqlc.narg(area)::uuid IS NULL)
      AND (t.expected IN (p.label,p.identity)
        OR (t.expected IS NULL AND t.label <> '' AND t.label = p.label)
        OR (t.expected IS NOT NULL AND char_length(t.label) >= 4 AND strpos(lower(p.purpose),t.label) > 0)
        OR (t.expected IS NOT NULL AND t.space_id = p.space_id AND p.identity <> '' AND EXISTS (
            SELECT 1 FROM repayment_history h WHERE h.space_id = p.space_id AND h.payer = p.identity AND h.recipient = t.label)))
      AND NOT EXISTS (SELECT 1 FROM repayment_allocations r
          WHERE r.payment_id = p.id AND r.purchase_id = t.id
            AND r.space_id = CASE WHEN t.space_id = p.space_id THEN p.space_id ELSE p.person_id END)
    ORDER BY (t.space_id <> p.space_id),t.booking_date,t.id LIMIT 15
) b ON true
ORDER BY p.id,b.mixed,b.id LIMIT 3015;
