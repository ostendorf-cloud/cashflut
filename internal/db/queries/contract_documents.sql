-- SPDX-License-Identifier: Elastic-2.0

-- The documents of the contracts. A document has the space of its contract, and each query filters
-- on the spaces of the person besides the policy.

-- name: HasContract :one
SELECT EXISTS (
    SELECT 1 FROM contracts c
    WHERE c.id = sqlc.arg(id) AND c.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
)::boolean AS found;

-- name: LockContract :one
SELECT c.space_id FROM contracts c
WHERE c.id = sqlc.arg(id) AND c.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
FOR UPDATE;

-- name: ListContractDocuments :many
SELECT d.id, d.name, d.content_type, d.size_bytes, d.created_at
FROM contract_documents d
WHERE d.contract_id = sqlc.arg(contract_id)
  AND d.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
ORDER BY d.id
LIMIT sqlc.arg(max_rows);

-- name: CountContractDocuments :one
SELECT count(*) FROM contract_documents d
WHERE d.contract_id = sqlc.arg(contract_id)
  AND d.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id));

-- name: InsertContractDocument :one
INSERT INTO contract_documents (id, space_id, contract_id, object_key, key_id, name, content_type, size_bytes)
VALUES (@id, @space_id, @contract_id, @object_key, @key_id, @name, @content_type, @size_bytes)
RETURNING id, name, content_type, size_bytes, created_at;

-- name: GetContractDocument :one
SELECT d.name, d.content_type, d.object_key, d.key_id
FROM contract_documents d
WHERE d.id = sqlc.arg(id) AND d.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id));

-- name: DeleteContractDocument :execrows
DELETE FROM contract_documents d
WHERE d.id = sqlc.arg(id) AND d.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id));

-- name: CountContractDocumentsGoing :one
-- How many documents go with a contract, with an account or, with neither, with the accounts that
-- the person manages. The person sees all of them.
SELECT count(*) AS documents,
       encode(sha256(convert_to(COALESCE(string_agg(d.id::text, ',' ORDER BY d.id), ''), 'UTF8')), 'hex')::text AS document_set
FROM contract_documents d
JOIN contracts c ON c.space_id = d.space_id AND c.id = d.contract_id
JOIN accounts a ON a.id = c.account_id
WHERE d.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('contract_id')::uuid IS NULL OR c.id = sqlc.narg('contract_id'))
  AND (sqlc.narg('account_id')::uuid IS NULL OR c.account_id = sqlc.narg('account_id'))
  AND (num_nonnulls(sqlc.narg('contract_id')::uuid, sqlc.narg('account_id')::uuid) > 0 OR a.managed_by = sqlc.arg(user_id));

-- name: LockDocumentParents :exec
SELECT c.id FROM contracts c JOIN accounts a ON c.account_id = a.id
WHERE a.managed_by = @user_id AND (sqlc.narg('account_id')::uuid IS NULL OR a.id = sqlc.narg('account_id'))
ORDER BY c.id FOR UPDATE OF c;

-- name: LockAffectedDocuments :exec
SELECT d.id FROM contract_documents d JOIN contracts c ON c.id=d.contract_id JOIN accounts a ON c.account_id=a.id
WHERE a.managed_by = @user_id AND (sqlc.narg('account_id')::uuid IS NULL OR a.id = sqlc.narg('account_id'))
ORDER BY d.id FOR UPDATE OF d;

-- name: SaveDeletionSet :exec
INSERT INTO deletion_confirmations (user_id, document_set, link_binding)
VALUES (@user_id,@document_set,@link_binding)
ON CONFLICT (user_id) DO UPDATE SET document_set=EXCLUDED.document_set, link_binding=EXCLUDED.link_binding, updated_at=now();

-- name: ReadDeletionSet :one
SELECT document_set, link_binding FROM deletion_confirmations WHERE user_id = @user_id;
