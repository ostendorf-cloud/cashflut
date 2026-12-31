-- SPDX-License-Identifier: Elastic-2.0

DECLARE contribution_receipts NO SCROLL CURSOR FOR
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
GROUP BY day, person_id, account_id, currency, booking, source_iban
ORDER BY day, person_id, account_id, currency, booking, source_iban;
