-- SPDX-License-Identifier: Elastic-2.0

-- The suggestions of the model.

-- name: ListAIMembers :many
-- The members of the spaces that are switched on, those of one space together, oldest first.
SELECT m.space_id::uuid AS space_id, m.user_id::uuid AS user_id FROM cashflut_ai_members() AS m
LIMIT 10000;

-- name: ListAISpaces :many
-- The spaces of a person with their switch.
SELECT m.space_id, COALESCE(a.enabled AND a.disclosure_revision IS NOT NULL AND NOT EXISTS (
    SELECT FROM space_members other WHERE other.space_id = a.space_id
    AND other.confirmed_revision IS DISTINCT FROM a.disclosure_revision
), false)::boolean AS enabled
FROM space_members m
LEFT JOIN ai_spaces a ON a.space_id = m.space_id
WHERE m.user_id = @user_id
ORDER BY m.kind DESC, m.space_id
LIMIT 2;

-- name: SetAISpace :exec
INSERT INTO ai_spaces (id, space_id, enabled) VALUES (@id, @space_id, @enabled)
ON CONFLICT (space_id) DO UPDATE SET enabled = excluded.enabled, updated_at = now();

-- name: LeaseAISpace :execrows
-- No row means that the space is off or that another process works on it.
UPDATE ai_spaces SET leased_until = sqlc.arg(leased_until)::timestamptz, updated_at = now()
WHERE space_id = @space_id AND enabled AND (leased_until IS NULL OR leased_until <= sqlc.arg(now)::timestamptz);

-- name: NextUnaskedTransaction :one
-- The newest transaction of a space that nothing sorted and the model was not asked about.
SELECT id, counterparty_name, counterparty_iban, purpose, title_fallback, title_kind, amount::text AS amount, currency, merchant_category_code, updated_at, withhold_text
FROM enabled_transactions transactions
WHERE transactions.space_id = @space_id AND category_source IS NULL AND suggestion_source IS NULL
  AND (counterparty_name <> '' OR purpose <> '' OR merchant_category_code <> ''
       -- The direction alone says no more than the sign of the amount.
       OR title_fallback IS NOT NULL OR title_kind NOT IN ('income', 'expense'))
  AND NOT EXISTS (
    SELECT FROM enabled_transactions failed WHERE failed.id = ANY(@skipped::uuid[])
    AND failed.space_id=transactions.space_id AND (failed.id=transactions.id OR
      CASE WHEN cashflut_iban(failed.counterparty_iban) <> ''
        THEN cashflut_iban(transactions.counterparty_iban)=cashflut_iban(failed.counterparty_iban)
        ELSE cashflut_iban(transactions.counterparty_iban)='' AND btrim(failed.counterparty_name)<>''
          AND lower(btrim(transactions.counterparty_name))=lower(btrim(failed.counterparty_name)) END))
ORDER BY booking_date DESC, id DESC
LIMIT 1;

-- name: DismissSuggestion :execrows
-- The source stays, so the model is not asked again.
UPDATE transactions SET suggested_category_id = NULL, updated_at = now()
WHERE id = @id AND space_id = @space_id AND category_source IS NULL AND suggested_category_id IS NOT NULL;

-- name: ClearSuggestionsOfSpace :exec
UPDATE transactions SET proposal_id=NULL, suggested_category_id = NULL, suggestion_source = NULL, ai_score=NULL, ai_raw_score=NULL, updated_at = now()
WHERE space_id = @space_id AND suggested_category_id IS NOT NULL AND ai_run_id IS NULL;

-- name: ClearSuggestionsOfAccount :exec
UPDATE transactions SET proposal_id = NULL, ai_raw_score = NULL, ai_score = NULL, ai_run_id = NULL, ai_applied_at = NULL, ai_corrected = false,
    category_id = CASE WHEN category_source IS DISTINCT FROM 'ai' THEN category_id END,
    category_source = CASE WHEN category_source IS DISTINCT FROM 'ai' THEN category_source END,
    suggested_category_id = NULL, suggestion_source = NULL, updated_at = now()
WHERE account_id = @account_id AND (suggestion_source IS NOT NULL OR ai_score IS NOT NULL);

-- name: ClearSuggestionsOfCategories :exec
UPDATE transactions SET proposal_id=NULL, suggested_category_id = NULL, suggestion_source = NULL, ai_score=NULL, ai_raw_score=NULL, updated_at = now()
WHERE space_id = @space_id AND suggested_category_id = ANY(@ids::uuid[]);

-- name: ListPeopleNames :many
-- Every person of the installation, for what the model must not get. Without a LIMIT: a name that
-- is missing here would reach the model.
SELECT name, email FROM users UNION ALL SELECT name, ''::text AS email FROM household_people ORDER BY name, email;

-- name: ConfirmModel :one
SELECT cashflut_confirm_model(@space_id::uuid, @revision::uuid)::boolean AS confirmed;

-- name: AcknowledgeAutomation :one
SELECT cashflut_acknowledge_automation(@space_id::uuid, @revision::uuid)::boolean AS acknowledged;

-- name: ReadDisclosure :one
SELECT a.disclosure_revision, a.disclosure_identity, a.enabled, a.auto_apply, a.auto_apply_threshold,
       (m.automation_revision IS NOT DISTINCT FROM a.disclosure_revision AND a.disclosure_revision IS NOT NULL)::boolean AS automation_confirmed,
       (a.disclosure_revision IS NULL OR EXISTS (SELECT FROM space_members other
        WHERE other.space_id = a.space_id AND other.automation_revision IS DISTINCT FROM a.disclosure_revision))::boolean AS automation_pending,
       (m.confirmed_revision IS NOT DISTINCT FROM a.disclosure_revision AND a.disclosure_revision IS NOT NULL)::boolean AS confirmed,
       (a.disclosure_revision IS NULL OR EXISTS (SELECT FROM space_members other
        WHERE other.space_id = a.space_id AND other.confirmed_revision IS DISTINCT FROM a.disclosure_revision))::boolean AS pending
FROM ai_spaces a JOIN space_members m ON a.space_id = m.space_id
WHERE a.space_id = @space_id AND m.user_id = cashflut_current_user();

-- name: ReplaceDisclosure :exec
INSERT INTO ai_spaces(id, space_id, enabled, disclosure_revision, disclosure_identity)
VALUES (@id, @space_id, false, @revision, @identity)
ON CONFLICT (space_id) DO UPDATE SET enabled = false, disclosure_revision = excluded.disclosure_revision,
    disclosure_identity = excluded.disclosure_identity, leased_until = NULL, updated_at = now();

-- name: ModelUsage :one
SELECT cashflut_model_usage(sqlc.narg('space_id')::uuid, @source::text)::bigint AS tokens;

-- name: CurrentSuggestionInput :one
SELECT EXISTS (SELECT FROM enabled_transactions WHERE id = @id AND space_id = @space_id
    AND updated_at = sqlc.arg(read_at)::timestamptz AND category_source IS NULL AND suggestion_source IS NULL);

-- name: EndModelLease :exec
UPDATE ai_spaces SET leased_until = NULL WHERE space_id = @space_id AND disclosure_revision = @revision::uuid;

-- name: SetAutomation :exec
UPDATE ai_spaces SET auto_apply = COALESCE(sqlc.narg('active')::boolean, auto_apply),
    auto_apply_threshold = COALESCE(sqlc.narg('threshold')::smallint, auto_apply_threshold),
    updated_at = now()
WHERE space_id = @space_id;
