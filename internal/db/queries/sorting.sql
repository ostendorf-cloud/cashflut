-- SPDX-License-Identifier: Elastic-2.0

-- name: UndoSorting :execrows
UPDATE transactions SET category_id = NULL, category_source = NULL,
    suggested_category_id = NULL, suggestion_source = 'ai', ai_corrected = true, updated_at = now()
WHERE space_id = @space_id AND ai_run_id = @run_id::uuid AND category_source = 'ai'
    AND (sqlc.narg('transaction_id')::uuid IS NULL OR id = sqlc.narg('transaction_id'));
