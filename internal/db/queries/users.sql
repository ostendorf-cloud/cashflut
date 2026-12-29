-- SPDX-License-Identifier: Elastic-2.0

-- name: ProvisionUser :exec
-- The person of an account, on the first sign-in and on every later one through the provider. The
-- account decides who may sign in, so issuer and subject only have to be unique here. The name
-- changes only when the person has set one.
INSERT INTO users (id, issuer, subject, email, name, created_at)
VALUES (@id, 'accounts-go', @subject, @email, @name, @created_at)
ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, updated_at = now() WHERE users.email <> EXCLUDED.email;

-- name: SetUserName :exec
UPDATE users SET name = @name, updated_at = now() WHERE id = @id AND name <> @name;

-- name: ListUserIDs :many
SELECT id FROM users;

-- name: GetUserName :one
SELECT name FROM users WHERE id = @id;

-- name: LockUser :one
SELECT id FROM users WHERE id = @id FOR UPDATE;

-- name: GetUserEmail :one
SELECT email FROM users WHERE id = @id;

-- name: SuspendUser :exec
-- No list of admitted addresses holds an empty one, so every job skips the person from now on.
UPDATE users SET email = '', updated_at = now() WHERE id = @id AND email <> '';

-- name: DeleteUser :exec
DELETE FROM users WHERE id = @id;

-- name: DeleteSessionsOfUser :exec
DELETE FROM web_sessions WHERE user_id = @user_id;

-- name: Notify :exec
SELECT pg_notify(@channel::text, @payload::text);
