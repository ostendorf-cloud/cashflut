-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

ALTER TABLE contracts
    DROP CONSTRAINT contracts_billing_interval_check,
    ADD COLUMN interval_count integer,
    ADD COLUMN interval_unit text,
    ADD CONSTRAINT contracts_billing_interval_check CHECK (
        (billing_interval IN ('monthly', 'quarterly', 'yearly') AND interval_count IS NULL AND interval_unit IS NULL)
        OR (billing_interval = 'custom' AND interval_count IS NOT NULL AND interval_count BETWEEN 1 AND 1200
            AND interval_unit IS NOT NULL AND interval_unit IN ('week', 'month'))
    ) NOT VALID;
ALTER TABLE contracts VALIDATE CONSTRAINT contracts_billing_interval_check;

ALTER TABLE contract_rejections
    DROP CONSTRAINT contract_rejections_billing_interval_check,
    ADD COLUMN interval_count integer,
    ADD COLUMN interval_unit text,
    ADD CONSTRAINT contract_rejections_billing_interval_check CHECK (
        (billing_interval IN ('monthly', 'quarterly', 'yearly') AND interval_count IS NULL AND interval_unit IS NULL)
        OR (billing_interval = 'custom' AND interval_count IS NOT NULL AND interval_count BETWEEN 1 AND 1200
            AND interval_unit IS NOT NULL AND interval_unit IN ('week', 'month'))
    ) NOT VALID;
ALTER TABLE contract_rejections VALIDATE CONSTRAINT contract_rejections_billing_interval_check;

-- +goose Down

-- Reinstating the check refuses rollback while custom rows exist.

ALTER TABLE contracts
    DROP CONSTRAINT contracts_billing_interval_check,
    ADD CONSTRAINT contracts_billing_interval_check CHECK (billing_interval IN ('monthly', 'quarterly', 'yearly')),
    DROP COLUMN interval_count,
    DROP COLUMN interval_unit;

ALTER TABLE contract_rejections
    DROP CONSTRAINT contract_rejections_billing_interval_check,
    ADD CONSTRAINT contract_rejections_billing_interval_check CHECK (billing_interval IN ('monthly', 'quarterly', 'yearly')),
    DROP COLUMN interval_count,
    DROP COLUMN interval_unit;
