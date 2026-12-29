-- SPDX-License-Identifier: Elastic-2.0

-- The logos of the banks, which hold no data of a person, and the pictures of the accounts, whose
-- queries filter on the spaces of the person besides the policy.

-- name: RememberBanks :many
-- A list of banks, one row per country and name and in this order, so that two lists never wait for
-- each other. A changed address clears the last attempt, so that the logo is fetched again.
INSERT INTO bank_logos AS b (id, bank_country, bank_name, source_url, listed_at)
SELECT DISTINCT ON (n.bank_country, n.bank_name) n.id, n.bank_country, n.bank_name, NULLIF(n.source_url, ''), sqlc.arg(listed_at)::timestamptz
FROM (
    SELECT unnest(sqlc.arg(ids)::uuid[]) AS id, unnest(sqlc.arg(countries)::text[]) AS bank_country,
           unnest(sqlc.arg(names)::text[]) AS bank_name, unnest(sqlc.arg(source_urls)::text[]) AS source_url
) AS n
-- Of two entries of one name, the one with an address counts.
ORDER BY n.bank_country, n.bank_name, n.source_url DESC
ON CONFLICT (bank_country, bank_name) DO UPDATE
SET source_url = excluded.source_url, listed_at = excluded.listed_at, updated_at = now(),
    checked_at = CASE WHEN b.source_url IS NOT DISTINCT FROM excluded.source_url THEN b.checked_at END
RETURNING b.id, b.bank_country, b.bank_name, (b.source_url IS NOT NULL)::boolean AS has_logo;

-- name: GetBankListedAt :one
SELECT listed_at FROM bank_logos WHERE bank_country = @bank_country AND bank_name = @bank_name;

-- name: GetBankLogo :one
SELECT source_url, content, checked_at, fetched_at FROM bank_logos WHERE id = @id;

-- name: StoreBankLogo :exec
-- Not when the address changed during the fetch.
UPDATE bank_logos
SET content = sqlc.arg(content)::bytea, content_type = 'image/png', checked_at = sqlc.arg(at)::timestamptz, fetched_at = sqlc.arg(at)::timestamptz, updated_at = now()
WHERE id = sqlc.arg(id) AND source_url = sqlc.arg(source_url)::text;

-- name: MissBankLogo :exec
-- A failed attempt keeps the old picture.
UPDATE bank_logos SET checked_at = sqlc.arg(at)::timestamptz, updated_at = now()
WHERE id = sqlc.arg(id) AND source_url = sqlc.arg(source_url)::text;

-- name: InsertAccountPicture :exec
INSERT INTO account_pictures (id, space_id, account_id, object_key, key_id, content_type, size_bytes)
VALUES (@id, @space_id, @account_id, @object_key, @key_id, @content_type, @size_bytes);

-- name: GetAccountPicture :one
SELECT p.object_key, p.key_id, p.content_type
FROM account_pictures p
WHERE p.id = sqlc.arg(id) AND p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id));

-- name: DeleteAccountPicture :execrows
DELETE FROM account_pictures p
WHERE p.account_id = sqlc.arg(account_id) AND p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id));

-- name: InsertPersonPicture :exec
INSERT INTO household_person_pictures (id, space_id, person_id, object_key, key_id, content_type, size_bytes)
VALUES (@id, @space_id, @person_id, @object_key, @key_id, @content_type, @size_bytes);

-- name: GetPersonPicture :one
SELECT p.object_key, p.key_id, p.content_type
FROM household_person_pictures p
WHERE p.id = sqlc.arg(id) AND p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id));

-- name: DeletePersonPicture :execrows
DELETE FROM household_person_pictures p
WHERE p.person_id = sqlc.arg(person_id) AND p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id));

-- name: LockPictureEntry :one
SELECT p.space_id FROM household_people p JOIN spaces s ON s.id=p.space_id
WHERE p.id = @id AND p.user_id IS NULL FOR UPDATE OF s,p;
