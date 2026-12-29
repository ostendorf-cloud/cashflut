-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
-- +goose StatementBegin
ALTER TABLE transactions
    ADD COLUMN ai_raw_score smallint,
    ADD COLUMN ai_score smallint,
    ADD COLUMN ai_run_id uuid,
    ADD COLUMN ai_applied_at timestamptz,
    ADD COLUMN ai_corrected boolean NOT NULL DEFAULT false,
    DROP CONSTRAINT transactions_category_source_check,
    ADD CONSTRAINT transactions_category_source_check
        CHECK (category_source IN ('manual', 'rule', 'transfer', 'ai')) NOT VALID,
    ADD CONSTRAINT transactions_scores_check CHECK (
        (ai_raw_score IS NULL) = (ai_score IS NULL)
        AND ai_raw_score BETWEEN 0 AND 100 AND ai_score BETWEEN 0 AND ai_raw_score
        AND (ai_run_id IS NULL) = (ai_applied_at IS NULL)
        AND (ai_run_id IS NULL OR ai_score IS NOT NULL)
        AND (NOT ai_corrected OR ai_run_id IS NOT NULL)
        AND (category_source IS DISTINCT FROM 'ai' OR (ai_run_id IS NOT NULL AND NOT ai_corrected))
    ) NOT VALID;

-- +goose StatementEnd
ALTER TABLE transactions VALIDATE CONSTRAINT transactions_category_source_check,
    VALIDATE CONSTRAINT transactions_scores_check;

-- +goose Down
-- +goose StatementBegin
UPDATE transactions SET suggested_category_id = category_id, suggestion_source = 'ai',
    category_source = NULL, category_id = NULL, updated_at = now()
WHERE category_source = 'ai';
SET CONSTRAINTS ALL IMMEDIATE;
ALTER TABLE transactions
    DROP CONSTRAINT transactions_category_source_check,
    ADD CONSTRAINT transactions_category_source_check CHECK (category_source IN ('manual', 'rule', 'transfer')),
    DROP COLUMN ai_raw_score, DROP COLUMN ai_score, DROP COLUMN ai_run_id,
    DROP COLUMN ai_applied_at, DROP COLUMN ai_corrected;
-- +goose StatementEnd
