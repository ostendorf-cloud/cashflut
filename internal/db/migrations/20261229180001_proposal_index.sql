-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY transactions_proposal_idx ON transactions(space_id,proposal_id) WHERE proposal_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY transactions_proposal_idx;
