-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE contracts VALIDATE CONSTRAINT contracts_space_id_category_id_fkey;
ALTER TABLE recurring_incomes VALIDATE CONSTRAINT recurring_incomes_space_id_category_id_fkey;

-- +goose Down
ALTER TABLE contracts DROP CONSTRAINT contracts_space_id_category_id_fkey,
    ADD FOREIGN KEY (space_id,category_id) REFERENCES categories(space_id,id) ON DELETE SET NULL (category_id) NOT VALID;
ALTER TABLE recurring_incomes DROP CONSTRAINT recurring_incomes_space_id_category_id_fkey,
    ADD FOREIGN KEY (space_id,category_id) REFERENCES categories(space_id,id) ON DELETE SET NULL (category_id) NOT VALID;
