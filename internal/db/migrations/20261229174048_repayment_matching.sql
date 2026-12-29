-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION cashflut_payer(iban text, label text) RETURNS text
LANGUAGE plpgsql IMMUTABLE SET search_path = pg_catalog, public AS $$
DECLARE
    account text := public.cashflut_iban(iban);
    form constant text := '^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$';
    digits text := '';
    c text;
BEGIN
    -- Reserve the IBAN format for bank identities. An empty identity requires review.
    IF account = '' THEN
        IF public.cashflut_iban(label) COLLATE "C" ~ form THEN
            RETURN '';
        END IF;
        RETURN lower(btrim(label));
    END IF;
    IF account COLLATE "C" !~ form THEN
        RETURN '';
    END IF;
    -- ISO 13616 moves the country and check digits to the end and maps A..Z to 10..35.
    FOREACH c IN ARRAY string_to_array(substr(account,5) || left(account,4), NULL) LOOP
        digits := digits || CASE WHEN ascii(c) >= 65 THEN (ascii(c) - 55)::text ELSE c END;
    END LOOP;
    RETURN CASE WHEN mod(digits::numeric,97) = 1 THEN lower(account) ELSE '' END;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_payer(text,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_payer(text,text) TO cashflut_app;

CREATE VIEW repayment_history WITH (security_invoker = true) AS
SELECT r.space_id, cashflut_payer(p.counterparty_iban,p.counterparty_name) AS payer,
       lower(btrim(b.counterparty_name)) AS recipient, p.id AS payment_id
FROM repayment_allocations r
JOIN transactions p ON p.id = r.payment_id
JOIN transactions b ON b.id = r.purchase_id
WHERE cashflut_payer(p.counterparty_iban,p.counterparty_name) <> ''
  AND r.confirmed AND NOT r.mixed AND r.source = 'manual' AND r.ended_at IS NULL
  AND p.space_id = r.space_id AND b.space_id = r.space_id;

CREATE VIEW repayment_settings WITH (security_invoker = true) AS
WITH history AS (
    SELECT h.space_id, h.payer, count(DISTINCT h.payment_id)::integer AS confirmations,
           min(h.payment_id::text)::uuid AS first_id
    FROM repayment_history h WHERE char_length(h.payer) BETWEEN 1 AND 200 GROUP BY h.space_id,h.payer
)
SELECT COALESCE(p.id,h.first_id) AS id, COALESCE(p.space_id,h.space_id) AS space_id,
       COALESCE(p.payer,h.payer) AS payer, COALESCE(p.enabled,false) AS enabled,
       COALESCE(h.confirmations,0) AS confirmations, NULL::text AS recipient
FROM repayment_payers p FULL JOIN history h ON h.space_id = p.space_id AND h.payer = p.payer
UNION ALL
SELECT r.id,r.space_id,r.payer,false,0,r.recipient FROM repayment_rules r;

CREATE VIEW open_purchases WITH (security_invoker = true) AS
SELECT b.id,b.user_id,b.space_id,b.booking_date,b.counterparty_name,b.currency,-b.amount AS booked,
       b.available,e.payer
FROM repayment_balances b JOIN repayment_expectations e ON e.purchase_id = b.id AND e.space_id = b.space_id
WHERE b.amount < 0 AND b.available > 0 AND NOT e.cleared;

-- Check the bank details even if a rule overrode the category.
CREATE VIEW repayment_candidates WITH (security_invoker = true) AS
SELECT t.id,t.space_id,t.amount,t.currency,t.booking_date,t.counterparty_name,t.purpose,t.created_at,
       encode(sha256(convert_to(jsonb_build_array(t.id,public.cashflut_iban(t.counterparty_iban),
              lower(btrim(t.counterparty_name)))::text,'UTF8')),'hex') AS payer_reference,
       cashflut_payer(t.counterparty_iban,t.counterparty_name) AS identity,
       lower(btrim(t.counterparty_name)) AS label, b.available,b.personal_available,b.person_id,b.user_id,
       lower(btrim(e.payer)) AS expected
FROM transactions t
JOIN repayment_balances b ON b.id = t.id
LEFT JOIN repayment_expectations e ON e.purchase_id = t.id AND e.space_id = t.space_id
LEFT JOIN categories c ON c.id = t.category_id
WHERE (b.available > 0 OR b.personal_available > 0)
  AND (c.kind IS NULL OR c.kind NOT IN ('transfer','contribution'))
  AND NOT COALESCE(e.cleared,false)
  AND (t.counterparty_iban = '' OR (
      NOT EXISTS (SELECT 1 FROM accounts a WHERE a.iban <> '' AND (a.space_id = t.space_id OR t.space_id = b.person_id)
                    AND cashflut_iban(a.iban) = cashflut_iban(t.counterparty_iban))
      AND t.id NOT IN (SELECT x.id FROM cashflut_household_contributions(t.space_id) AS x(id))));
GRANT SELECT ON repayment_settings, repayment_history, open_purchases, repayment_candidates TO cashflut_app;

-- +goose Down
DROP VIEW repayment_candidates, open_purchases, repayment_settings, repayment_history;
DROP FUNCTION cashflut_payer(text,text);
