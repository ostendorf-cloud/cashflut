-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
DROP TRIGGER repayment_share ON account_shares;

-- Share replacement deletes rows even when the member keeps access.
-- +goose StatementBegin
CREATE FUNCTION cashflut_release_private_links() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    UPDATE public.repayment_allocations r
    SET ended_at = now(), end_reason = 'invalid', updated_at = now()
    FROM public.space_members own
    WHERE own.user_id = OLD.user_id AND own.kind = 'personal' AND own.space_id = r.space_id
      AND r.mixed AND r.ended_at IS NULL AND EXISTS (
          SELECT FROM public.transactions t WHERE t.space_id = OLD.space_id AND t.id IN (r.payment_id,r.purchase_id));
    RETURN NULL;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_release_private_links() FROM PUBLIC;
CREATE TRIGGER repayment_departure AFTER DELETE ON space_members
FOR EACH ROW WHEN (OLD.kind = 'household') EXECUTE FUNCTION cashflut_release_private_links();

-- Keep the full reservation for writes. Apply the same capped offset at both ends for reads.
CREATE OR REPLACE VIEW recipient_balances WITH (security_invoker = true) AS
WITH visible AS MATERIALIZED (
    SELECT id, space_id, account_id, currency, booking_date, amount, category_id, counterparty_name, counterparty_iban
    FROM enabled_transactions
), links AS (
    SELECT r.payment_id, r.purchase_id, r.space_id, r.mixed, r.amount, r.id, r.created_at,
           CASE WHEN payment.space_id = r.space_id THEN purchase.id ELSE payment.id END AS shared_id
    FROM repayment_allocations r
    JOIN visible payment ON payment.id = r.payment_id
    JOIN visible purchase ON purchase.id = r.purchase_id
    WHERE r.ended_at IS NULL
), shared AS (
    SELECT transaction_id, sum(amount) AS allocated
    FROM (SELECT payment_id AS transaction_id, amount FROM links WHERE NOT mixed
          UNION ALL SELECT purchase_id, amount FROM links WHERE NOT mixed) ends
    GROUP BY transaction_id
), ranked AS (
    SELECT l.*, cashflut_purchase_share(-(abs(t.amount) - COALESCE(s.allocated,0)), sh.percent) AS capacity,
           sum(l.amount) OVER (PARTITION BY l.space_id,l.shared_id ORDER BY l.created_at,l.id
                               ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING) AS reserved
    FROM links l
    JOIN visible t ON t.id = l.shared_id
    JOIN space_members own ON own.space_id = l.space_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = own.user_id
    LEFT JOIN shared s ON s.transaction_id = t.id
    WHERE l.mixed
), offsets AS (
    SELECT payment_id, purchase_id, space_id, mixed, amount FROM links WHERE NOT mixed
    UNION ALL
    SELECT payment_id, purchase_id, space_id, mixed,
           least(amount, greatest(0, capacity - COALESCE(reserved,0)))
    FROM ranked
), totals AS (
    SELECT e.transaction_id, e.space_id, e.mixed, sum(e.amount) AS allocated FROM (
        SELECT payment_id AS transaction_id, space_id, mixed, amount FROM offsets
        UNION ALL
        SELECT purchase_id, space_id, mixed, amount FROM offsets
    ) e GROUP BY e.transaction_id, e.space_id, e.mixed
)
SELECT t.id, t.space_id, t.account_id, t.currency, t.booking_date, t.amount, t.category_id, t.counterparty_name,
       m.user_id, m.kind, m.person_id,
       abs(t.amount) - COALESCE(r.allocated,0) - CASE WHEN m.kind = 'personal' THEN COALESCE(x.allocated,0) ELSE 0 END AS available,
       cashflut_purchase_share(-abs(t.amount), m.percent) AS personal,
       COALESCE(cashflut_purchase_share(-(abs(t.amount) - COALESCE(r.allocated,0)), m.percent),0)
         - COALESCE(x.allocated,0) AS personal_available,
       COALESCE(x.allocated,0) AS private_amount, t.counterparty_iban
FROM visible t
JOIN LATERAL (
    SELECT member.user_id, member.kind, own.space_id AS person_id,
           CASE WHEN member.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent,0) END AS percent
    FROM space_members member
    LEFT JOIN space_members own ON own.user_id = member.user_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = member.user_id
    WHERE member.space_id = t.space_id
) m ON true
LEFT JOIN totals r ON r.transaction_id = t.id AND r.space_id = t.space_id AND NOT r.mixed
LEFT JOIN totals x ON x.transaction_id = t.id AND x.space_id = m.person_id AND x.mixed;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_save_purchase_shares(household uuid, moving_account uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    UPDATE public.tax_marks m
    SET personal = b.personal, repaid = b.personal - greatest(b.personal_available,0.0000), updated_at = now()
    FROM public.accounts a
    JOIN public.transactions t ON t.account_id = a.id
    JOIN public.space_members member ON member.space_id = a.space_id AND member.kind = 'household'
    JOIN public.repayment_balances b ON b.id = t.id AND b.user_id = member.user_id
    WHERE a.space_id = household AND household IN (SELECT public.cashflut_current_spaces())
      AND m.transaction_id = t.id AND m.user_id = member.user_id
      AND t.amount < 0 AND (t.amount, t.currency, t.booking_date) = (m.amount, m.currency, m.booking_date)
      AND ((moving_account IS NULL AND member.user_id = public.cashflut_current_user())
        OR (a.id = moving_account AND a.managed_by = public.cashflut_current_user()
            AND member.user_id <> a.managed_by))
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_save_purchase_shares(household uuid, moving_account uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    UPDATE public.tax_marks m
    SET personal = b.personal, repaid = b.personal - b.personal_available, updated_at = now()
    FROM public.accounts a
    JOIN public.transactions t ON t.account_id = a.id
    JOIN public.space_members member ON member.space_id = a.space_id AND member.kind = 'household'
    JOIN public.repayment_balances b ON b.id = t.id AND b.user_id = member.user_id
    WHERE a.space_id = household AND household IN (SELECT public.cashflut_current_spaces())
      AND m.transaction_id = t.id AND m.user_id = member.user_id
      AND t.amount < 0 AND (t.amount, t.currency, t.booking_date) = (m.amount, m.currency, m.booking_date)
      AND ((moving_account IS NULL AND member.user_id = public.cashflut_current_user())
        OR (a.id = moving_account AND a.managed_by = public.cashflut_current_user()
            AND member.user_id <> a.managed_by))
$$;
-- +goose StatementEnd

DROP TRIGGER repayment_departure ON space_members;
DROP FUNCTION cashflut_release_private_links();
CREATE CONSTRAINT TRIGGER repayment_share AFTER DELETE OR UPDATE ON account_shares
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION cashflut_check_changed_share();

CREATE OR REPLACE VIEW recipient_balances WITH (security_invoker = true) AS
WITH visible AS MATERIALIZED (
    SELECT id, space_id, account_id, currency, booking_date, amount, category_id, counterparty_name, counterparty_iban
    FROM enabled_transactions
), offsets AS (
    SELECT r.payment_id, r.purchase_id, r.space_id, r.mixed, r.amount
    FROM repayment_allocations r
    JOIN visible payment ON payment.id = r.payment_id
    JOIN visible purchase ON purchase.id = r.purchase_id
    WHERE r.ended_at IS NULL
), totals AS (
    SELECT e.transaction_id, e.space_id, e.mixed, sum(e.amount) AS allocated FROM (
        SELECT payment_id AS transaction_id, space_id, mixed, amount FROM offsets
        UNION ALL
        SELECT purchase_id, space_id, mixed, amount FROM offsets
    ) e GROUP BY e.transaction_id, e.space_id, e.mixed
)
SELECT t.id, t.space_id, t.account_id, t.currency, t.booking_date, t.amount, t.category_id, t.counterparty_name,
       m.user_id, m.kind, m.person_id,
       abs(t.amount) - COALESCE(r.allocated,0) - CASE WHEN m.kind = 'personal' THEN COALESCE(x.allocated,0) ELSE 0 END AS available,
       cashflut_purchase_share(-abs(t.amount), m.percent) AS personal,
       COALESCE(cashflut_purchase_share(-(abs(t.amount) - COALESCE(r.allocated,0)), m.percent),0)
         - COALESCE(x.allocated,0) AS personal_available,
       COALESCE(x.allocated,0) AS private_amount, t.counterparty_iban
FROM visible t
JOIN LATERAL (
    SELECT member.user_id, member.kind, own.space_id AS person_id,
           CASE WHEN member.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent,0) END AS percent
    FROM space_members member
    LEFT JOIN space_members own ON own.user_id = member.user_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = member.user_id
    WHERE member.space_id = t.space_id
) m ON true
LEFT JOIN totals r ON r.transaction_id = t.id AND r.space_id = t.space_id AND NOT r.mixed
LEFT JOIN totals x ON x.transaction_id = t.id AND x.space_id = m.person_id AND x.mixed;
