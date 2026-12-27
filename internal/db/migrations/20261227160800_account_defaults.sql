-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE accounts
    DROP CONSTRAINT accounts_kind_check,
    ADD COLUMN bank_name text,
    ADD COLUMN bank_kind text,
    ADD COLUMN name_overridden boolean NOT NULL DEFAULT true,
    ADD COLUMN kind_overridden boolean NOT NULL DEFAULT true;

ALTER TABLE accounts
    ADD CONSTRAINT accounts_kind_check CHECK (kind IN ('current', 'savings', 'fixed_term', 'card', 'loan', 'cash', 'depot', 'other')) NOT VALID,
    ADD CONSTRAINT accounts_bank_kind_check CHECK (bank_kind IN ('current', 'savings', 'fixed_term', 'card', 'loan', 'cash', 'depot', 'other')) NOT VALID,
    ADD CONSTRAINT accounts_bank_name_check CHECK (char_length(bank_name) BETWEEN 1 AND 100 AND bank_name !~ '^[[:space:]]|[[:space:]]$') NOT VALID;
ALTER TABLE accounts VALIDATE CONSTRAINT accounts_kind_check;
ALTER TABLE accounts VALIDATE CONSTRAINT accounts_bank_kind_check;
ALTER TABLE accounts VALIDATE CONSTRAINT accounts_bank_name_check;

-- The first link and a bank-created account share the transaction time.
-- A later link may have attached to a manually created account.
UPDATE accounts a SET kind_overridden = false
FROM account_links l WHERE l.account_id = a.id AND l.created_at = a.created_at;

-- +goose Down
-- Back up before downgrading. Defaults and override flags are lost.
UPDATE accounts SET kind = 'other' WHERE kind = 'fixed_term';
ALTER TABLE accounts
    DROP COLUMN bank_name,
    DROP COLUMN bank_kind,
    DROP COLUMN name_overridden,
    DROP COLUMN kind_overridden,
    DROP CONSTRAINT accounts_kind_check;
ALTER TABLE accounts ADD CONSTRAINT accounts_kind_check
    CHECK (kind IN ('current', 'savings', 'card', 'loan', 'cash', 'depot', 'other')) NOT VALID;
ALTER TABLE accounts VALIDATE CONSTRAINT accounts_kind_check;
