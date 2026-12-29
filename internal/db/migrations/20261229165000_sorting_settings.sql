-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE ai_spaces
    ADD COLUMN auto_apply boolean NOT NULL DEFAULT true,
    ADD COLUMN auto_apply_threshold smallint NOT NULL DEFAULT 95,
    ADD CONSTRAINT ai_spaces_threshold_check CHECK (auto_apply_threshold BETWEEN 0 AND 100) NOT VALID;
ALTER TABLE ai_spaces VALIDATE CONSTRAINT ai_spaces_threshold_check;

-- +goose Down
ALTER TABLE ai_spaces DROP COLUMN auto_apply, DROP COLUMN auto_apply_threshold;
