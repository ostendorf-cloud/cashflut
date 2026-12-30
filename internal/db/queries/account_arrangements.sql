-- SPDX-License-Identifier: Elastic-2.0

-- name: ReadAccountArrangements :one
SELECT settings FROM account_arrangement_settings WHERE user_id = @user_id;

-- name: CreateAccountArrangements :execrows
INSERT INTO account_arrangement_settings (user_id, revision, settings)
VALUES (@user_id, 1, @settings) ON CONFLICT (user_id) DO NOTHING;

-- name: UpdateAccountArrangements :execrows
UPDATE account_arrangement_settings SET settings = @settings, revision = revision + 1, updated_at = now()
WHERE user_id = @user_id AND revision = @revision;

-- name: VisiblePlacements :many
SELECT id FROM accounts WHERE enabled AND id = ANY(@ids::uuid[]) AND space_id IN
    (SELECT space_id FROM space_members WHERE user_id = @user_id)
ORDER BY id LIMIT cardinality(@ids::uuid[]);
