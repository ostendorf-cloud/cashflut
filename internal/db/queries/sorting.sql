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
      AND lower(btrim(t.purpose)) = lower(btrim(r.purpose))
      AND t.title_fallback IS NOT DISTINCT FROM r.title_fallback
      AND t.title_kind IS NOT DISTINCT FROM r.title_kind)::boolean AS compatible,
    sign(t.amount)::integer AS sign
FROM enabled_transactions r JOIN enabled_transactions t ON t.space_id = r.space_id
WHERE r.space_id = @space_id AND r.id = @representative
  AND r.updated_at = @read_at::timestamptz AND r.category_source IS NULL AND r.suggestion_source IS NULL
  AND t.category_source IS NULL AND t.suggestion_source IS NULL AND t.id > @after_id::uuid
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
    FROM enabled_transactions r JOIN enabled_transactions t ON t.space_id = r.space_id
    WHERE r.id = @representative AND r.space_id = @space_id
        AND (t.ai_run_id IS NOT NULL OR t.category_source = 'manual')
)
SELECT count(*) FILTER (WHERE is_manual) AS manual,
       count(*) FILTER (WHERE is_manual AND category_id = @candidate::uuid) AS matching,
       count(*) FILTER (WHERE ai_run_id <> @run_id::uuid) AS automatic,
       count(*) FILTER (WHERE ai_run_id <> @run_id::uuid AND ai_corrected) AS corrected
FROM recipients;

-- name: ApplyAnswer :execrows
UPDATE transactions t SET proposal_id = sqlc.narg('proposal_id')::uuid, suggestion_source = 'ai',
    suggested_category_id = CASE WHEN NOT @automatic::boolean THEN sqlc.narg('candidate')::uuid END,
    category_id = CASE WHEN @automatic::boolean THEN sqlc.narg('candidate')::uuid END,
    category_source = CASE WHEN @automatic::boolean THEN 'ai' END,
    ai_score = sqlc.narg('score')::smallint, ai_raw_score = sqlc.narg('raw')::smallint,
    ai_run_id = CASE WHEN @automatic::boolean THEN @run_id::uuid END,
    ai_applied_at = CASE WHEN @automatic::boolean THEN clock_timestamp() END, updated_at = now()
WHERE t.space_id = @space_id AND t.id=ANY(@ids::uuid[]) AND t.category_source IS NULL AND t.suggestion_source IS NULL
  AND (sqlc.narg('candidate')::uuid IS NULL OR EXISTS (SELECT FROM categories c
    WHERE c.space_id=t.space_id AND c.id=sqlc.narg('candidate') AND c.kind NOT IN ('transfer','contribution')));

-- name: SortingWindow :one
SELECT COALESCE((SELECT v.seen_through FROM sorting_visits v
    WHERE v.space_id = @space_id AND v.user_id = cashflut_current_user()), 'epoch'::timestamptz)::timestamptz AS since_at,
    clock_timestamp()::timestamptz AS through_at;

-- name: VisitSorting :exec
INSERT INTO sorting_visits(space_id,user_id,seen_through)
VALUES (@space_id,cashflut_current_user(),@cutoff::timestamptz)
ON CONFLICT(space_id,user_id) DO UPDATE SET seen_through = greatest(sorting_visits.seen_through, excluded.seen_through),
    updated_at = now();

-- name: SortingRows :many
SELECT t.id, t.updated_at, t.counterparty_name, cashflut_iban(t.counterparty_iban)::text AS counterparty_iban, t.purpose, t.title_fallback, t.title_kind, t.currency,
    t.merchant_category_code, (t.amount < 0)::boolean AS outgoing, t.ai_run_id, t.ai_applied_at,
    t.category_id, t.suggested_category_id, COALESCE(t.category_source,'')::text AS source,
    p.id AS proposal_id, COALESCE(p.kind,'')::text AS proposal_kind
FROM enabled_transactions t LEFT JOIN category_proposals p
    ON p.id=t.proposal_id AND p.space_id=t.space_id AND p.state='pending'
WHERE t.space_id = @space_id AND t.id > @after_id::uuid
  AND (t.category_source IS NULL OR t.category_source='ai' OR p.id IS NOT NULL)
ORDER BY t.id LIMIT 500;

-- name: ReviewGroup :execrows
UPDATE transactions SET
    category_id = sqlc.narg('target')::uuid,
    category_source = CASE WHEN sqlc.narg('target')::uuid IS NOT NULL THEN 'manual' END,
    suggested_category_id = NULL, suggestion_source = 'ai', updated_at = now()
WHERE transactions.space_id = @space_id AND transactions.id = ANY(@ids::uuid[]) AND category_source IS NULL
  AND (sqlc.narg('target')::uuid IS NULL OR EXISTS (SELECT FROM categories c
    WHERE c.space_id = @space_id AND c.id = sqlc.narg('target')));

-- name: PendingProposals :many
SELECT id, kind, draft, target_category_id, updated_at FROM category_proposals
WHERE space_id = @space_id AND state='pending' AND id > @after_id::uuid
ORDER BY id LIMIT 500;

-- name: ResolveProposal :execrows
UPDATE category_proposals SET state = @decision::text, draft='{}', target_category_id=NULL, updated_at=now()
WHERE space_id = @space_id AND id = @id AND state='pending';

-- name: UnlinkProposal :exec
UPDATE transactions SET proposal_id=NULL, updated_at=now() WHERE space_id = @space_id AND proposal_id = @id::uuid;

-- name: CloseProposals :exec
WITH closed AS (
UPDATE category_proposals p SET state='closed', draft='{}', target_category_id=NULL, updated_at=now()
WHERE p.space_id = @space_id AND p.state='pending' AND (@disabled::boolean
 OR (SELECT count(*) FROM enabled_transactions t WHERE t.space_id=p.space_id AND t.proposal_id=p.id
    AND (p.kind='rule' OR t.category_source IS NULL)) < CASE WHEN p.kind='rule' THEN 2 ELSE 1 END
 OR (p.kind='rule' AND EXISTS (SELECT FROM category_rules r WHERE r.space_id=p.space_id
    AND r.category_id=p.target_category_id AND r.purpose IS NULL AND r.amount_min IS NULL
    AND r.amount_max IS NULL AND r.merchant_category_code IS NULL
    AND lower(btrim(r.counterparty)) IS NOT DISTINCT FROM lower(btrim(p.draft->'Rule'->>'Counterparty'))
    AND r.counterparty_iban IS NOT DISTINCT FROM p.draft->'Rule'->>'CounterpartyIBAN'
    AND r.direction IN ('both', COALESCE(p.draft->'Rule'->>'Direction', 'both')))) )
RETURNING p.id, p.space_id
)
UPDATE transactions t SET proposal_id=NULL, updated_at=now()
FROM closed WHERE t.space_id=closed.space_id AND t.proposal_id=closed.id;

-- name: SortingSummary :one
SELECT count(*) FILTER (WHERE t.category_source IS NULL AND t.suggested_category_id IS NULL AND p.id IS NULL) AS unsorted,
    count(*) FILTER (WHERE t.category_source IS NULL AND (t.suggested_category_id IS NOT NULL OR p.id IS NOT NULL)) AS suggested,
    count(*) FILTER (WHERE t.category_source='ai' AND t.ai_applied_at > @since_at::timestamptz AND t.ai_applied_at <= @through_at::timestamptz) AS recent,
    (SELECT count(*) FROM category_proposals c WHERE c.space_id = @space_id AND c.state='pending')::bigint AS proposals
FROM enabled_transactions t LEFT JOIN category_proposals p ON p.space_id=t.space_id AND p.id=t.proposal_id
    AND p.kind='category' AND p.state='pending'
WHERE t.space_id = @space_id AND (t.category_source IS NULL OR t.category_source='ai');

-- name: SaveProposal :one
INSERT INTO category_proposals(space_id,kind,state,fingerprint,draft,target_category_id)
VALUES (@space_id,@kind,'pending',@fingerprint,@draft,sqlc.narg('target')::uuid)
ON CONFLICT(space_id,kind,fingerprint) DO UPDATE SET state='pending',draft=excluded.draft,
    target_category_id=excluded.target_category_id,updated_at=now()
WHERE category_proposals.state IN ('closed','pending')
RETURNING id;

-- now() follows transaction start order. Include each visible row version
-- so a late commit cannot hide behind a newer timestamp.
-- name: PreviewEvidence :one
SELECT (SELECT sha256(convert_to(COALESCE(string_agg(t.id::text || ':' || t.xmin::text, ',' ORDER BY t.id), ''), 'UTF8'))
        FROM transactions t JOIN accounts a ON a.id=t.account_id AND a.enabled WHERE t.space_id = @space_id)::bytea AS bookings,
       (SELECT sha256(convert_to(COALESCE(string_agg(r.id::text || ':' || r.xmin::text, ',' ORDER BY r.id), ''), 'UTF8'))
        FROM category_rules r WHERE r.space_id = @space_id)::bytea AS rules;
