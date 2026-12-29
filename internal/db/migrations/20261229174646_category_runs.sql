-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY transactions_ai_run_idx ON transactions (space_id, ai_run_id)
    WHERE ai_run_id IS NOT NULL;
CREATE INDEX CONCURRENTLY transactions_ai_applied_idx ON transactions (space_id, ai_applied_at DESC, id DESC)
    WHERE ai_applied_at IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY transactions_ai_applied_idx;
DROP INDEX CONCURRENTLY transactions_ai_run_idx;
