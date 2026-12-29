-- SPDX-License-Identifier: Elastic-2.0

-- name: UndoSorting :execrows
UPDATE transactions SET category_id = NULL, category_source = NULL,
    suggested_category_id = NULL, suggestion_source = 'ai', ai_corrected = true, updated_at = now()
WHERE space_id = @space_id AND ai_run_id = @run_id::uuid AND category_source = 'ai'
    AND (sqlc.narg('transaction_id')::uuid IS NULL OR id = sqlc.narg('transaction_id'));

-- name: RecipientPage :many
-- Only the newest representative leaves the server. An empty identity matches just itself.
SELECT t.id, t.updated_at,
    (lower(btrim(t.counterparty_name)) = lower(btrim(r.counterparty_name))
      AND sign(t.amount) = sign(r.amount) AND t.currency = r.currency
      AND t.merchant_category_code = r.merchant_category_code
      AND lower(btrim(t.purpose)) = lower(btrim(r.purpose)))::boolean AS compatible
FROM transactions r JOIN transactions t ON t.space_id = r.space_id
WHERE r.space_id = @space_id AND r.id = @representative
  AND r.updated_at = @read_at::timestamptz AND r.category_source IS NULL AND r.suggestion_source IS NULL
  AND t.category_source IS NULL AND t.suggestion_source IS NULL AND t.id > @after_id::uuid
  AND NOT (t.id = ANY(@skipped::uuid[]))
  AND (t.id = r.id OR CASE WHEN cashflut_iban(r.counterparty_iban) <> ''
       THEN cashflut_iban(t.counterparty_iban) = cashflut_iban(r.counterparty_iban)
       ELSE cashflut_iban(t.counterparty_iban) = '' AND btrim(r.counterparty_name) <> ''
         AND lower(btrim(t.counterparty_name)) = lower(btrim(r.counterparty_name)) END)
ORDER BY t.id LIMIT 500;

-- name: SortingEvidence :one
WITH recipients AS (
    SELECT t.category_id, t.ai_run_id, t.ai_corrected,
        (t.category_source = 'manual' AND CASE WHEN cashflut_iban(r.counterparty_iban) <> ''
       THEN cashflut_iban(t.counterparty_iban) = cashflut_iban(r.counterparty_iban)
       ELSE cashflut_iban(t.counterparty_iban) = '' AND btrim(r.counterparty_name) <> ''
         AND lower(btrim(t.counterparty_name)) = lower(btrim(r.counterparty_name)) END) AS is_manual
    FROM transactions r JOIN transactions t ON t.space_id = r.space_id
    WHERE r.id = @representative AND r.space_id = @space_id
        AND (t.ai_run_id IS NOT NULL OR t.category_source = 'manual')
)
SELECT count(*) FILTER (WHERE is_manual) AS manual,
       count(*) FILTER (WHERE is_manual AND category_id = @candidate::uuid) AS matching,
       count(*) FILTER (WHERE ai_run_id <> @run_id::uuid) AS automatic,
       count(*) FILTER (WHERE ai_run_id <> @run_id::uuid AND ai_corrected) AS corrected
FROM recipients;

-- name: ApplyAnswer :execrows
UPDATE transactions t SET suggestion_source = 'ai',
    suggested_category_id = CASE WHEN NOT @automatic::boolean THEN sqlc.narg('candidate')::uuid END,
    category_id = CASE WHEN @automatic::boolean THEN sqlc.narg('candidate')::uuid END,
    category_source = CASE WHEN @automatic::boolean THEN 'ai' END,
    ai_score = sqlc.narg('score')::smallint, ai_raw_score = sqlc.narg('raw')::smallint,
    ai_run_id = CASE WHEN @automatic::boolean THEN @run_id::uuid END,
    ai_applied_at = CASE WHEN @automatic::boolean THEN clock_timestamp() END, updated_at = now()
WHERE t.space_id = @space_id AND t.id=ANY(@ids::uuid[]) AND t.category_source IS NULL AND t.suggestion_source IS NULL
  AND (sqlc.narg('candidate')::uuid IS NULL OR EXISTS (SELECT FROM categories c
    WHERE c.space_id=t.space_id AND c.id=sqlc.narg('candidate') AND c.kind NOT IN ('transfer','contribution')));
