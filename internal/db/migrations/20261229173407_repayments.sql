-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE repayment_allocations (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    payment_id uuid NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    purchase_id uuid NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    amount numeric(19,4) NOT NULL CHECK (amount > 0 AND amount < 'Infinity'::numeric),
    source text NOT NULL CHECK (source IN ('manual','automatic')),
    mixed boolean NOT NULL DEFAULT false,
    confirmed boolean NOT NULL DEFAULT false,
    ended_at timestamptz,
    end_reason text CHECK (end_reason IN ('undo','invalid')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (payment_id <> purchase_id),
    CHECK ((ended_at IS NULL) = (end_reason IS NULL)),
    CHECK (source = 'manual' OR NOT (mixed OR confirmed))
);
CREATE UNIQUE INDEX repayment_pair ON repayment_allocations(space_id, payment_id, purchase_id) WHERE ended_at IS NULL;
CREATE INDEX repayment_space ON repayment_allocations(space_id);
CREATE INDEX repayment_payment ON repayment_allocations(payment_id);
CREATE INDEX repayment_purchase ON repayment_allocations(purchase_id);

CREATE TABLE repayment_expectations (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    purchase_id uuid NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    payer text CHECK (payer ~ '\S' AND char_length(payer) <= 200),
    source text NOT NULL CHECK (source IN ('manual','rule')),
    cleared boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id,purchase_id),
    CHECK (cleared = (payer IS NULL) AND (NOT cleared OR source = 'manual'))
);
CREATE INDEX repayment_expected_purchase ON repayment_expectations(purchase_id);

CREATE TABLE repayment_rules (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    recipient text NOT NULL CHECK (recipient ~ '\S' AND char_length(recipient) <= 200 AND recipient = lower(btrim(recipient))),
    payer text NOT NULL CHECK (payer ~ '\S' AND char_length(payer) <= 200),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id,recipient)
);

CREATE TABLE repayment_payers (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    payer text NOT NULL CHECK (payer ~ '\S' AND char_length(payer) <= 200 AND payer = lower(btrim(payer))),
    enabled boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id,payer)
);

ALTER TABLE repayment_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE repayment_rules FORCE ROW LEVEL SECURITY;
ALTER TABLE repayment_payers ENABLE ROW LEVEL SECURITY;
ALTER TABLE repayment_payers FORCE ROW LEVEL SECURITY;
ALTER TABLE repayment_allocations ENABLE ROW LEVEL SECURITY;
ALTER TABLE repayment_allocations FORCE ROW LEVEL SECURITY;
ALTER TABLE repayment_expectations ENABLE ROW LEVEL SECURITY;
ALTER TABLE repayment_expectations FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON repayment_rules USING (space_id IN (SELECT cashflut_current_spaces()));
CREATE POLICY member ON repayment_payers USING (space_id IN (SELECT cashflut_current_spaces()));
CREATE POLICY member ON repayment_expectations USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()) AND EXISTS (
        SELECT 1 FROM transactions t WHERE t.id = purchase_id AND t.space_id = repayment_expectations.space_id AND t.amount < 0));
CREATE POLICY member ON repayment_allocations USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()) AND EXISTS (
        SELECT 1 FROM transactions p, transactions b, spaces s
        WHERE p.id = payment_id AND b.id = purchase_id AND s.id = repayment_allocations.space_id
          AND p.amount > 0 AND b.amount < 0 AND p.currency = b.currency
          AND ((NOT mixed AND p.space_id = s.id AND b.space_id = s.id)
            OR (mixed AND s.kind = 'personal' AND s.id IN (p.space_id,b.space_id) AND p.space_id <> b.space_id))));
GRANT SELECT, INSERT, UPDATE, DELETE ON repayment_rules, repayment_payers, repayment_expectations TO cashflut_app;
GRANT SELECT, INSERT, UPDATE ON repayment_allocations TO cashflut_app;

CREATE VIEW repayment_totals WITH (security_invoker = true) AS
SELECT e.transaction_id, e.space_id, e.mixed, sum(e.amount) AS allocated
FROM (
    SELECT r.payment_id AS transaction_id, r.space_id, r.mixed, r.amount FROM repayment_allocations r WHERE r.ended_at IS NULL
    UNION ALL
    SELECT r.purchase_id, r.space_id, r.mixed, r.amount FROM repayment_allocations r WHERE r.ended_at IS NULL
) e
GROUP BY e.transaction_id, e.space_id, e.mixed;

CREATE VIEW repayment_balances WITH (security_invoker = true) AS
SELECT t.id, t.space_id, t.account_id, t.currency, t.booking_date, t.amount, t.category_id, t.counterparty_name,
       m.user_id, m.kind, m.person_id,
       abs(t.amount) - COALESCE(r.allocated,0) - CASE WHEN m.kind = 'personal' THEN COALESCE(x.allocated,0) ELSE 0 END AS available,
       cashflut_purchase_share(-abs(t.amount), m.percent) AS personal,
       COALESCE(cashflut_purchase_share(-(abs(t.amount) - COALESCE(r.allocated,0)), m.percent),0)
         - COALESCE(x.allocated,0) AS personal_available,
       COALESCE(x.allocated,0) AS private_amount
FROM transactions t
JOIN LATERAL (
    SELECT member.user_id, member.kind, own.space_id AS person_id,
           CASE WHEN member.kind = 'personal' THEN 100 ELSE COALESCE(sh.percent,0) END AS percent
    FROM space_members member
    LEFT JOIN space_members own ON own.user_id = member.user_id AND own.kind = 'personal'
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = member.user_id
    WHERE member.space_id = t.space_id
) m ON true
LEFT JOIN repayment_totals r ON r.transaction_id = t.id AND r.space_id = t.space_id AND NOT r.mixed
LEFT JOIN repayment_totals x ON x.transaction_id = t.id AND x.space_id = m.person_id AND x.mixed;
GRANT SELECT ON repayment_totals, repayment_balances TO cashflut_app;

CREATE OR REPLACE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT b.user_id, 'person'::text AS view, b.id AS transaction_id, b.booking_date, b.currency,
           sign(b.amount) * b.personal AS amount,
           b.amount AS full_amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.personal_available AS adjusted,
           sign(b.amount) * (b.personal_available + b.private_amount) AS scoped
    FROM repayment_balances b
    UNION ALL
    SELECT b.user_id, 'household'::text, b.id, b.booking_date, b.currency, b.amount,
           b.amount, b.category_id, b.counterparty_name, b.space_id, b.account_id,
           sign(b.amount) * b.available, sign(b.amount) * b.available
    FROM repayment_balances b WHERE b.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, p.booking_date, p.currency, p.amount,
       CASE WHEN c.kind IN ('income', 'contribution') THEN 'income'
            WHEN c.kind = 'spending' THEN 'spending'
            WHEN c.kind = 'saving' THEN 'saved'
            WHEN p.full_amount > 0 THEN 'income'
            ELSE 'spending' END AS side,
       COALESCE(parent.id, c.id) AS main_id, COALESCE(parent.key, c.key) AS main_key,
       CASE WHEN parent.id IS NOT NULL THEN c.id END AS sub_id,
       CASE WHEN parent.id IS NOT NULL THEN c.key END AS sub_key,
       btrim(p.counterparty_name) AS counterparty_name, p.space_id, p.account_id, p.adjusted, p.scoped
FROM parts p
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');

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

-- A shared change can invalidate a private split. No rows or counts go back to the caller.
-- +goose StatementBegin
CREATE FUNCTION cashflut_check_private_parts(booking uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    UPDATE public.repayment_allocations r
    SET ended_at = now(), end_reason = 'invalid', updated_at = now()
    WHERE r.mixed AND r.ended_at IS NULL AND booking IN (r.payment_id,r.purchase_id)
      AND NOT EXISTS (
          SELECT 1 FROM public.repayment_balances b
          WHERE b.id = booking AND b.person_id = r.space_id AND b.personal_available >= 0)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION cashflut_check_shared_parts() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    IF NOT NEW.mixed AND NEW.ended_at IS NULL THEN
        PERFORM public.cashflut_check_private_parts(NEW.payment_id);
        PERFORM public.cashflut_check_private_parts(NEW.purchase_id);
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER repayment_shared AFTER INSERT OR UPDATE OF amount ON repayment_allocations
FOR EACH ROW EXECUTE FUNCTION cashflut_check_shared_parts();

-- Share replacement deletes all rows before inserting the new percentages.
-- +goose StatementBegin
CREATE FUNCTION cashflut_check_changed_share() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    PERFORM public.cashflut_check_private_parts(t.id) FROM public.transactions t
    WHERE t.account_id = OLD.account_id AND EXISTS (
        SELECT 1 FROM public.repayment_allocations r WHERE r.mixed AND r.ended_at IS NULL
          AND t.id IN (r.payment_id,r.purchase_id));
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE CONSTRAINT TRIGGER repayment_share AFTER DELETE OR UPDATE ON account_shares
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION cashflut_check_changed_share();

-- +goose StatementBegin
CREATE FUNCTION cashflut_check_changed_booking() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    IF NEW.space_id <> OLD.space_id OR NEW.amount >= 0 THEN
        DELETE FROM public.repayment_expectations WHERE purchase_id = NEW.id;
    END IF;
    IF NEW.space_id <> OLD.space_id OR NEW.currency <> OLD.currency OR sign(NEW.amount) <> sign(OLD.amount)
       OR EXISTS (SELECT 1 FROM public.repayment_totals v WHERE v.transaction_id = NEW.id
                  AND NOT v.mixed AND v.allocated > abs(NEW.amount)) THEN
        UPDATE public.repayment_allocations SET ended_at = now(), end_reason = 'invalid', updated_at = now()
        WHERE ended_at IS NULL AND NEW.id IN (payment_id,purchase_id);
    ELSIF NEW.amount <> OLD.amount THEN
        PERFORM public.cashflut_check_private_parts(NEW.id);
    END IF;
    IF (lower(btrim(NEW.counterparty_name)), public.cashflut_iban(NEW.counterparty_iban))
       IS DISTINCT FROM (lower(btrim(OLD.counterparty_name)), public.cashflut_iban(OLD.counterparty_iban)) THEN
        UPDATE public.repayment_allocations SET confirmed = false, updated_at = now()
        WHERE payment_id = NEW.id AND confirmed AND ended_at IS NULL;
    END IF;
    IF (NEW.counterparty_name,NEW.counterparty_iban,NEW.purpose,NEW.amount)
       IS DISTINCT FROM (OLD.counterparty_name,OLD.counterparty_iban,OLD.purpose,OLD.amount) THEN
        UPDATE public.repayment_allocations SET ended_at = now(), end_reason = 'invalid', updated_at = now()
        WHERE ended_at IS NULL AND source = 'automatic' AND NEW.id IN (payment_id,purchase_id);
    END IF;
    IF NEW.booking_date <> OLD.booking_date THEN
        UPDATE public.repayment_allocations r SET ended_at = now(), end_reason = 'invalid', updated_at = now()
        FROM public.transactions p, public.transactions b
        WHERE r.ended_at IS NULL AND r.source = 'automatic' AND NEW.id IN (r.payment_id,r.purchase_id)
          AND p.id = r.payment_id AND b.id = r.purchase_id AND b.booking_date > p.booking_date;
    END IF;
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER repayment_booking AFTER UPDATE OF booking_date, amount, space_id, currency, counterparty_name, counterparty_iban, purpose
ON transactions FOR EACH ROW EXECUTE FUNCTION cashflut_check_changed_booking();
REVOKE ALL ON FUNCTION cashflut_check_private_parts(uuid), cashflut_check_shared_parts(),
    cashflut_check_changed_share(), cashflut_check_changed_booking() FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    LOCK TABLE repayment_rules, repayment_payers, repayment_expectations, repayment_allocations IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM repayment_rules) OR EXISTS (SELECT 1 FROM repayment_payers)
      OR EXISTS (SELECT 1 FROM repayment_expectations) OR EXISTS (SELECT 1 FROM repayment_allocations) THEN
        RAISE EXCEPTION 'Cannot remove repayment records';
    END IF;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_save_purchase_shares(household uuid, moving_account uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    UPDATE public.tax_marks m
    SET personal = public.cashflut_purchase_share(t.amount, sh.percent), repaid = 0, updated_at = now()
    FROM public.accounts a
    JOIN public.transactions t ON t.account_id = a.id
    JOIN public.space_members member ON member.space_id = a.space_id AND member.kind = 'household'
    LEFT JOIN public.account_shares sh ON sh.account_id = a.id AND sh.user_id = member.user_id
    WHERE a.space_id = household AND household IN (SELECT public.cashflut_current_spaces())
      AND m.transaction_id = t.id AND m.user_id = member.user_id
      AND t.amount < 0 AND (t.amount, t.currency, t.booking_date) = (m.amount, m.currency, m.booking_date)
      AND ((moving_account IS NULL AND member.user_id = public.cashflut_current_user())
        OR (a.id = moving_account AND a.managed_by = public.cashflut_current_user()
            AND member.user_id <> a.managed_by))
$$;
-- +goose StatementEnd
DROP TRIGGER repayment_booking ON transactions;
DROP TRIGGER repayment_share ON account_shares;
DROP TRIGGER repayment_shared ON repayment_allocations;
DROP FUNCTION cashflut_check_private_parts(uuid), cashflut_check_shared_parts(),
    cashflut_check_changed_share(), cashflut_check_changed_booking();
DROP VIEW counted_transactions;
CREATE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT m.user_id, 'person'::text AS view, t.id AS transaction_id, t.booking_date, t.currency,
           CASE WHEN s.kind = 'personal' OR sh.percent = 100 THEN t.amount
                ELSE round(t.amount * COALESCE(sh.percent, 0) / 100, 2) END AS amount,
           t.amount AS full_amount, t.category_id, t.counterparty_name, t.space_id, t.account_id
    FROM transactions t
    JOIN spaces s ON s.id = t.space_id
    JOIN space_members m ON m.space_id = t.space_id
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = m.user_id
    UNION ALL
    SELECT m.user_id, 'household'::text, t.id, t.booking_date, t.currency, t.amount,
           t.amount, t.category_id, t.counterparty_name, t.space_id, t.account_id
    FROM transactions t
    JOIN space_members m ON m.space_id = t.space_id AND m.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, p.booking_date, p.currency, p.amount,
       CASE WHEN c.kind IN ('income', 'contribution') THEN 'income'
            WHEN c.kind = 'spending' THEN 'spending'
            WHEN c.kind = 'saving' THEN 'saved'
            WHEN p.full_amount > 0 THEN 'income'
            ELSE 'spending' END AS side,
       COALESCE(parent.id, c.id) AS main_id, COALESCE(parent.key, c.key) AS main_key,
       CASE WHEN parent.id IS NOT NULL THEN c.id END AS sub_id,
       CASE WHEN parent.id IS NOT NULL THEN c.key END AS sub_key,
       btrim(p.counterparty_name) AS counterparty_name, p.space_id, p.account_id
FROM parts p
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');
GRANT SELECT ON counted_transactions TO cashflut_app;
DROP VIEW repayment_balances, repayment_totals;
DROP TABLE repayment_rules, repayment_payers, repayment_expectations, repayment_allocations;
