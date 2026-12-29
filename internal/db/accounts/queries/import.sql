-- SPDX-License-Identifier: Elastic-2.0
--
-- The import of the people from before accounts-go. The owner of the tables runs it.

-- name: LockUsers :exec
-- The previous version cannot add a person between the check and the end of the import.
LOCK TABLE public.users IN SHARE ROW EXCLUSIVE MODE;

-- name: UsersToImport :many
-- A person with an account is imported already, or joined since. A deleted one stays deleted.
SELECT u.id, u.issuer, u.subject, u.email, u.name, u.created_at, u.updated_at
FROM public.users u
WHERE NOT EXISTS (SELECT 1 FROM accounts_go.accounts a WHERE a.id = u.id)
  AND NOT EXISTS (SELECT 1 FROM accounts_go.account_deletions d WHERE d.account_id = u.id)
ORDER BY u.id;

-- name: TakenAddresses :many
SELECT email_key FROM accounts_go.accounts WHERE email_key = ANY(@keys::text[]);

-- name: CountTakenIdentities :one
SELECT count(*) FROM accounts_go.oidc_identities i
WHERE (i.issuer, i.subject) IN (SELECT unnest(@issuers::text[]), unnest(@subjects::text[]));

-- name: CountForeignAccounts :one
-- An account with the id of a person that came from neither the import nor a first sign-in. Both
-- keep the time of creation.
SELECT count(*) FROM accounts_go.accounts a JOIN public.users u ON u.id = a.id WHERE a.created_at <> u.created_at;

-- name: ImportAccount :exec
INSERT INTO accounts_go.accounts (id, email, email_key, password_hash, email_verified_at, created_at, updated_at)
VALUES (@id, @email, @email_key, NULL, NULL, @created_at, @updated_at);

-- name: ImportIdentity :exec
INSERT INTO accounts_go.oidc_identities (issuer, subject, account_id, created_at)
VALUES (@issuer, @subject, @account_id, @created_at);

-- name: ImportProfile :exec
INSERT INTO accounts_go.account_profiles (id, account_id, display_name, created_at, updated_at)
VALUES (@id, @account_id, @display_name::text, @created_at, @updated_at);
