-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
CREATE UNIQUE INDEX CONCURRENTLY transactions_space_id_key ON transactions(space_id,id);

-- +goose Down
DROP INDEX CONCURRENTLY transactions_space_id_key;
