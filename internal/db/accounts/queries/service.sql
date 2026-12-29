-- SPDX-License-Identifier: Elastic-2.0
--
-- What the sign-in of Cashflut needs besides the store of accounts-go, as cashflut_accounts.

-- name: CountUnknown :one
-- The people without an account and without a deletion: the import has not run for them.
SELECT count(*) FROM unnest(@ids::uuid[]) AS w(id)
WHERE NOT EXISTS (SELECT 1 FROM accounts_go.accounts a WHERE a.id = w.id)
  AND NOT EXISTS (SELECT 1 FROM accounts_go.account_deletions d WHERE d.account_id = w.id);

-- name: LockAccount :one
-- A deletion waits until the person of the account is written, and cleans up after it.
SELECT email, created_at FROM accounts_go.accounts WHERE id = @id AND deleted_at IS NULL FOR UPDATE;

-- name: ChangeAddress :execrows
-- A sign-in with another admitted address moves the account to it.
UPDATE accounts_go.accounts SET email = @email, email_key = @email_key, email_verified_at = NULL, updated_at = @now
WHERE id = @id AND deleted_at IS NULL;

-- The library keeps expired rows until something replaces them. The five queries below remove them
-- in this order. Failed attempts carry over to the next setup, also after the secret expired.

-- name: PruneAuthorizations :exec
WITH retained AS (
    UPDATE accounts_go.credential_authorizations
    SET stage = 'throttle', key_version = NULL, secret_ciphertext = NULL, credential_digest = NULL, verified = NULL, updated_at = @now
    WHERE expires_at <= @now AND key_version IS NOT NULL AND failed_attempts > 0 AND (locked_until IS NULL OR locked_until > @now)
)
DELETE FROM accounts_go.credential_authorizations AS expired
WHERE expired.expires_at <= @now AND (failed_attempts = 0 OR locked_until <= @now);

-- name: PruneThrottles :exec
DELETE FROM accounts_go.credential_authorizations AS a USING accounts_go.sessions AS s
WHERE a.session_id = s.id AND s.expires_at <= @now AND a.stage = 'throttle' AND (a.locked_until IS NULL OR a.locked_until <= @now);

-- name: PruneChallenges :exec
WITH attempts AS (
    DELETE FROM accounts_go.oidc_attempts AS o WHERE o.expires_at <= @now
), returns AS (
    DELETE FROM accounts_go.oidc_returns AS r WHERE r.expires_at <= @now
), ceremonies AS (
    DELETE FROM accounts_go.passkey_ceremonies AS p WHERE p.expires_at <= @now
)
DELETE FROM accounts_go.deletion_challenges AS d WHERE d.expires_at <= @now;

-- name: PruneEnrollments :exec
WITH detached AS (
    UPDATE accounts_go.totp_enrollments AS factor SET session_id = NULL, updated_at = @now
    FROM accounts_go.sessions AS s
    WHERE factor.session_id = s.id AND s.expires_at <= @now AND (factor.confirmed_at IS NOT NULL OR factor.retired_at IS NOT NULL)
)
DELETE FROM accounts_go.totp_enrollments AS pending
WHERE pending.confirmed_at IS NULL AND pending.retired_at IS NULL
  AND pending.pending_expires_at <= @now AND (failed_attempts = 0 OR locked_until <= @now);

-- name: DeleteExpiredSessions :exec
DELETE FROM accounts_go.sessions AS s
WHERE s.expires_at <= @now
  AND NOT EXISTS (SELECT 1 FROM accounts_go.credential_authorizations c WHERE c.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM accounts_go.totp_enrollments t WHERE t.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM accounts_go.deletion_challenges d WHERE d.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM accounts_go.oidc_attempts o WHERE o.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM accounts_go.oidc_returns r WHERE r.session_id = s.id)
  AND NOT EXISTS (SELECT 1 FROM accounts_go.passkey_ceremonies p WHERE p.session_id = s.id);

-- name: VerifiedForDeletion :one
SELECT count(*) FROM accounts_go.accounts
WHERE id = @id AND deleted_at IS NULL AND email_verified_at IS NOT NULL;
