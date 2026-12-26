-- SPDX-License-Identifier: Elastic-2.0

-- The objects of the file store that are being uploaded or wait to be deleted. The server role
-- reaches them through these functions only.

-- name: ReserveFile :exec
SELECT cashflut_reserve_file(@id, @object_key);

-- name: KeepFile :one
-- False when the reservation is gone: the object is, or is about to be, deleted.
SELECT cashflut_keep_file(@object_key)::boolean AS kept;

-- name: ClaimFileDeletions :many
SELECT c.id::uuid AS id, c.object_key::text AS object_key
FROM cashflut_claim_file_deletions(sqlc.arg(retry_seconds)::integer, sqlc.arg(max_rows)::integer) AS c;

-- name: FinishFileDeletion :exec
SELECT cashflut_finish_file_deletion(@id);
