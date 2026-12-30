-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE recurring_incomes ADD UNIQUE(space_id,id);
ALTER TABLE contracts ADD COLUMN category_id uuid,
    ADD FOREIGN KEY (space_id, category_id) REFERENCES categories(space_id,id)
        ON DELETE SET NULL (category_id) NOT VALID;
CREATE INDEX contracts_category_idx ON contracts(space_id,category_id);
ALTER TABLE recurring_incomes ADD COLUMN category_id uuid,
    ADD FOREIGN KEY (space_id, category_id) REFERENCES categories(space_id,id)
        ON DELETE SET NULL (category_id) NOT VALID;
CREATE INDEX recurring_incomes_category_idx ON recurring_incomes(space_id,category_id);

CREATE TABLE payment_assignments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL,
    contract_id uuid,
    recurring_income_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(space_id,contract_id) REFERENCES contracts(space_id,id) ON UPDATE CASCADE ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY(space_id,recurring_income_id) REFERENCES recurring_incomes(space_id,id) ON UPDATE CASCADE ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    transaction_id uuid NOT NULL UNIQUE,
    due_on date,
    CHECK (num_nonnulls(contract_id,recurring_income_id) <= 1),
    CHECK ((due_on IS NULL) = (num_nonnulls(contract_id,recurring_income_id) = 0)),
    FOREIGN KEY(space_id,transaction_id) REFERENCES transactions(space_id,id) ON UPDATE CASCADE ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX payment_assignments_booking_idx ON payment_assignments(space_id,transaction_id);
CREATE INDEX payment_assignments_contract_idx ON payment_assignments(space_id,contract_id);
CREATE INDEX payment_assignments_income_idx ON payment_assignments(space_id,recurring_income_id);
ALTER TABLE payment_assignments ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_assignments FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON payment_assignments USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON payment_assignments TO cashflut_app;

CREATE TABLE recurring_pattern_history (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL,
    contract_id uuid,
    recurring_income_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(space_id,contract_id) REFERENCES contracts(space_id,id) ON UPDATE CASCADE ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY(space_id,recurring_income_id) REFERENCES recurring_incomes(space_id,id) ON UPDATE CASCADE ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
    until_on date NOT NULL,
    account_id uuid NOT NULL,
    amount numeric(19,4) NOT NULL CHECK (amount>0),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    counterparty_name text NOT NULL,
    counterparty_iban text NOT NULL CHECK (counterparty_iban ~ '^[A-Z0-9]*$'),
    due_on date NOT NULL,
    billing_interval text NOT NULL,
    interval_count integer,
    interval_unit text,
    CHECK ((billing_interval IN ('monthly','quarterly','yearly') AND interval_count IS NULL AND interval_unit IS NULL)
        OR (billing_interval='custom' AND interval_count IS NOT NULL AND interval_count BETWEEN 1 AND 1200
            AND interval_unit IS NOT NULL AND interval_unit IN ('week','month'))),
    CHECK (num_nonnulls(contract_id,recurring_income_id) = 1),
    FOREIGN KEY(space_id,account_id) REFERENCES accounts(space_id,id) ON DELETE CASCADE,
    UNIQUE (contract_id,until_on),
    UNIQUE (recurring_income_id,until_on)
);
CREATE INDEX pattern_account_idx ON recurring_pattern_history(space_id,account_id);
CREATE INDEX recurring_pattern_history_contract_idx ON recurring_pattern_history(space_id,contract_id);
CREATE INDEX recurring_pattern_history_income_idx ON recurring_pattern_history(space_id,recurring_income_id);
ALTER TABLE recurring_pattern_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE recurring_pattern_history FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON recurring_pattern_history USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON recurring_pattern_history TO cashflut_app;

-- +goose StatementBegin
CREATE FUNCTION cashflut_move_patterns() RETURNS trigger LANGUAGE plpgsql SET search_path = pg_catalog, public AS $$
BEGIN
    DELETE FROM payment_assignments p USING transactions t
    WHERE t.id=p.transaction_id AND (
        (t.account_id=OLD.id) <> (
            EXISTS(SELECT 1 FROM contracts c WHERE c.id=p.contract_id AND c.account_id=OLD.id)
            OR EXISTS(SELECT 1 FROM recurring_incomes r WHERE r.id=p.recurring_income_id AND r.account_id=OLD.id)
        )) AND num_nonnulls(p.contract_id,p.recurring_income_id)>0;
    DELETE FROM income_rejections r USING recurring_incomes i
    WHERE i.id=r.income_id AND (r.account_id=OLD.id) <> (i.account_id=OLD.id);
    DELETE FROM recurring_pattern_history h WHERE h.account_id=OLD.id
        OR h.contract_id IN (SELECT id FROM contracts WHERE account_id=OLD.id)
        OR h.recurring_income_id IN (SELECT id FROM recurring_incomes WHERE account_id=OLD.id);
    UPDATE contracts SET category_id=NULL,updated_at=now() WHERE account_id=OLD.id AND category_id IS NOT NULL;
    UPDATE recurring_incomes SET category_id=NULL,updated_at=now() WHERE account_id=OLD.id AND category_id IS NOT NULL;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER move_patterns BEFORE UPDATE OF space_id ON accounts
    FOR EACH ROW WHEN (OLD.space_id IS DISTINCT FROM NEW.space_id) EXECUTE FUNCTION cashflut_move_patterns();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM payment_assignments) OR EXISTS (SELECT 1 FROM recurring_pattern_history)
        OR EXISTS (SELECT 1 FROM contracts WHERE category_id IS NOT NULL)
        OR EXISTS (SELECT 1 FROM recurring_incomes WHERE category_id IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot discard recurring choices';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TRIGGER move_patterns ON accounts;
DROP FUNCTION cashflut_move_patterns();
DROP TABLE payment_assignments, recurring_pattern_history;
ALTER TABLE contracts DROP COLUMN category_id;
ALTER TABLE recurring_incomes DROP COLUMN category_id, DROP CONSTRAINT recurring_incomes_space_id_id_key;
