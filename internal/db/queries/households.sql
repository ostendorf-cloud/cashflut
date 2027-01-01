-- SPDX-License-Identifier: Elastic-2.0

-- name: CreateSpace :exec
SELECT cashflut_create_space(@space_id::uuid, @member_id::uuid, @kind::text, @name::text);

-- name: LeaveSpace :exec
SELECT cashflut_leave_space(@space_id::uuid);

-- name: GetSpaceOfUser :one
SELECT s.id, s.name, s.kind FROM spaces s
JOIN space_members m ON m.space_id = s.id
WHERE m.user_id = @user_id AND m.kind = @kind;

-- name: LockSpace :one
SELECT id, name, kind FROM spaces WHERE id = @id FOR UPDATE;

-- name: GetHousehold :one
SELECT s.id, s.name FROM spaces s
JOIN space_members m ON m.space_id = s.id
WHERE s.id = @id AND s.kind = 'household' AND m.user_id = @user_id;

-- name: RenameSpace :exec
UPDATE spaces SET name = @name, updated_at = now() WHERE id = @id;

-- name: ListMembers :many
SELECT u.id AS user_id, u.name, u.email FROM space_members m
JOIN users u ON u.id = m.user_id
WHERE m.space_id = @space_id
ORDER BY m.created_at, m.id
LIMIT 100;

-- name: WithdrawReplacedClaim :exec
UPDATE household_invitations SET state = 'withdrawn', updated_at = now()
WHERE space_id = @space_id AND email = @email AND state = 'open'
    AND person_id IS DISTINCT FROM sqlc.narg('person_id')::uuid;

-- name: InsertInvitation :exec
-- Renew only the same claim. A new target needs a new invitation id.
INSERT INTO household_invitations (id, space_id, email, invited_by, expires_at, person_id)
VALUES (@id, @space_id, @email, @invited_by, @expires_at, sqlc.narg('person_id'))
ON CONFLICT (space_id, email) WHERE state = 'open'
DO UPDATE SET expires_at = excluded.expires_at, invited_by = excluded.invited_by, updated_at = now();

-- name: GetOpenInvitationByEmail :one
SELECT id, email, state, expires_at, created_at FROM household_invitations
WHERE space_id = @space_id AND email = @email AND state = 'open';

-- name: ListInvitations :many
SELECT i.id, i.email, i.state, i.expires_at, i.created_at, u.name AS invited_by_name
FROM household_invitations i
JOIN users u ON u.id = i.invited_by
WHERE i.space_id = @space_id
ORDER BY i.created_at DESC, i.id
LIMIT 100;

-- name: CountOpenInvitations :one
SELECT count(*) FROM household_invitations WHERE space_id = @space_id AND state = 'open' AND expires_at > now();

-- name: WithdrawInvitation :execrows
UPDATE household_invitations SET state = 'withdrawn', updated_at = now()
WHERE id = @id AND space_id = @space_id AND state = 'open';

-- name: ListReceivedInvitations :many
SELECT id::uuid AS id, space_id::uuid AS space_id, space_name::text AS space_name,
       invited_by_name::text AS invited_by_name, invited_by_email::text AS invited_by_email,
       expires_at::timestamptz AS expires_at
FROM cashflut_open_invitations();

-- name: AcceptInvitation :one
SELECT cashflut_accept_invitation(@invitation_id::uuid, @member_id::uuid) AS space_id;

-- name: DeclineInvitation :one
SELECT cashflut_decline_invitation(@invitation_id::uuid) AS declined;

-- name: ForgetInvitations :exec
SELECT cashflut_forget_invitations();

-- name: LockManagedForDeletion :exec
SELECT id FROM accounts WHERE managed_by = @user_id ORDER BY id FOR UPDATE;

-- name: DeletionWouldAffectOthers :one
-- Compare both mark counts in one snapshot. The function includes marks of former members.
SELECT EXISTS (
    SELECT 1 FROM accounts a JOIN space_members m ON m.space_id = a.space_id
    WHERE a.managed_by = @user_id AND m.user_id <> @user_id
) OR (SELECT marks FROM cashflut_count_tax_marks(NULL, NULL, NULL))
    <> (SELECT count(*) FROM tax_marks WHERE user_id = @user_id) AS affected;

-- name: LockActivePerson :one
SELECT id FROM users WHERE id = @user_id AND email <> '' FOR SHARE;

-- name: ListHouseholdPeople :many
SELECT p.id, p.name, p.color, p.updated_at, pic.id AS picture_id, ARRAY(SELECT i.iban FROM household_person_ibans i WHERE i.person_id=p.id ORDER BY i.iban)::text[] AS ibans FROM household_people p LEFT JOIN household_person_pictures pic ON pic.person_id=p.id
WHERE p.space_id = @space_id AND p.user_id IS NULL ORDER BY p.created_at, p.id LIMIT 100;

-- name: AddHouseholdPerson :exec
INSERT INTO household_people (space_id, name) VALUES (@space_id, @name);

-- name: EditHouseholdPerson :execrows
UPDATE household_people SET name = @name, color = sqlc.narg('color'), updated_at = clock_timestamp()
WHERE space_id = @space_id AND id = @id AND user_id IS NULL AND updated_at = @updated_at;

-- name: RemoveHouseholdPerson :execrows
DELETE FROM household_people WHERE space_id = @space_id AND id = @id AND user_id IS NULL AND updated_at = @updated_at;

-- name: ClearHouseholdIBANs :exec
DELETE FROM household_person_ibans WHERE space_id = @space_id AND person_id = @person_id;

-- name: RegisterHouseholdIBANs :exec
INSERT INTO household_person_ibans(space_id,person_id,iban)
SELECT @space_id, @person_id, unnest(@numbers::text[]);

-- name: VisibleCounterparty :one
SELECT counterparty_iban FROM transactions WHERE space_id = @space_id AND id = @id FOR SHARE;

-- name: LockPersonAllocations :many
SELECT a.id, s.percent::text AS percent FROM household_person_shares s
JOIN accounts a ON a.id=s.account_id
WHERE s.space_id = @space_id AND s.person_id = @person_id AND s.percent>0
ORDER BY a.id LIMIT 501 FOR UPDATE OF a;

-- name: GiveMemberAllocation :exec
INSERT INTO account_shares(id,space_id,account_id,user_id,percent)
VALUES(uuidv7(), @space_id,@account_id,@user_id,CAST(@percent::text AS numeric))
ON CONFLICT (account_id,user_id) DO UPDATE SET percent=account_shares.percent+excluded.percent, updated_at=now();

-- name: GivePersonAllocation :exec
INSERT INTO household_person_shares(space_id,account_id,person_id,percent)
VALUES(@space_id,@account_id,@person_id,CAST(@percent::text AS numeric))
ON CONFLICT (space_id,account_id,person_id) DO UPDATE SET percent=household_person_shares.percent+excluded.percent, updated_at=now();

-- name: DeleteDepartingRules :execrows
DELETE FROM category_rules r USING household_people p
WHERE p.space_id = @space_id AND p.user_id = @user_id AND r.person_id=p.id;

-- name: ClearDepartingContributions :exec
UPDATE transactions t SET category_id=NULL, category_source=NULL, updated_at=now()
FROM contribution_matches m, categories c
WHERE t.space_id = @space_id AND m.transaction_id=t.id AND m.user_id = @user_id
    AND c.id=t.category_id AND c.key='contributions' AND t.category_source='transfer';

-- name: CompareHousehold :many
WITH people AS (
    SELECT m.user_id AS target, true AS signed_in FROM space_members m WHERE m.space_id = @space_id::uuid
    UNION ALL SELECT p.id, false FROM household_people p WHERE p.space_id = @space_id::uuid AND p.user_id IS NULL
), shares AS (
    SELECT a.account_id, a.user_id AS target, a.percent FROM account_shares a WHERE a.space_id = @space_id::uuid
    UNION ALL SELECT s.account_id, s.person_id, s.percent FROM household_person_shares s WHERE s.space_id = @space_id::uuid
), bookings AS (
    SELECT v.transaction_id, CASE WHEN @report_eur::boolean THEN 'EUR' ELSE v.currency END::text AS currency,
        v.currency AS unit, v.booking_date, v.adjusted AS native, v.account_id, v.main_key, v.side,
        CASE WHEN @report_eur::boolean THEN cashflut_eur(v.adjusted,v.currency,v.booking_date) ELSE v.adjusted END AS adjusted,
        date_trunc('month',v.booking_date)::date = CAST(@month::text AS date) AS chosen
    FROM counted_transactions v
    WHERE v.space_id = @space_id::uuid AND v.user_id = @user_id::uuid AND v.view='household'
), units AS (
    SELECT CASE WHEN @report_eur::boolean THEN 'EUR' ELSE u.currency END AS currency FROM account_currencies u JOIN accounts a ON a.id=u.account_id WHERE a.space_id = @space_id::uuid AND a.enabled
    UNION SELECT b.currency FROM bookings b
), items AS (
    SELECT b.currency, b.chosen, COALESCE(m.user_id,m.person_id) AS target, b.adjusted AS paid, 0::numeric AS cost
    FROM bookings b JOIN contribution_matches m ON m.transaction_id=b.transaction_id WHERE b.main_key='contributions'
    UNION ALL
    SELECT b.currency, b.chosen, s.target, 0::numeric, CASE WHEN @report_eur::boolean THEN cashflut_eur(-round(b.native*s.percent/100,2),b.unit,b.booking_date)
        ELSE -round(b.adjusted*s.percent/100,2) END
    FROM bookings b JOIN shares s ON s.account_id=b.account_id WHERE b.side='spending'
), totals AS (
    SELECT b.currency,
        -sum(b.adjusted) FILTER (WHERE b.side='spending' AND b.chosen) AS shared,
        -sum(b.adjusted) FILTER (WHERE b.side='spending') AS lifetime,
        sum(b.adjusted) FILTER (WHERE b.main_key='contributions' AND b.chosen) AS contributions,
        sum(b.adjusted) FILTER (WHERE b.main_key='contributions') AS all_contributions
    FROM bookings b GROUP BY b.currency
)
SELECT (SELECT count(DISTINCT b.transaction_id) FROM bookings b
        WHERE b.adjusted IS NULL AND (b.side='spending' OR b.main_key='contributions'))::bigint AS excluded_bookings,
    p.target::uuid AS target, p.signed_in::boolean AS signed_in, u.currency::text AS currency,
    COALESCE(sum(i.paid-i.cost) FILTER (WHERE i.chosen),0)::text AS difference,
    COALESCE(sum(i.paid-i.cost),0)::text AS total_difference,
    COALESCE(t.shared,0)::text AS shared_cost, COALESCE(t.lifetime,0)::text AS total_shared_cost,
    (COALESCE(t.contributions,0)-COALESCE(t.shared,0))::text AS balance,
    (COALESCE(t.all_contributions,0)-COALESCE(t.lifetime,0))::text AS total_balance,
    COALESCE(sum(i.paid) FILTER (WHERE i.chosen),0)::text AS paid,
    COALESCE(sum(i.cost) FILTER (WHERE i.chosen),0)::text AS cost,
    COALESCE(sum(i.paid),0)::text AS total_paid, COALESCE(sum(i.cost),0)::text AS total_cost
FROM people p CROSS JOIN units u LEFT JOIN items i ON i.target=p.target AND i.currency=u.currency
LEFT JOIN totals t ON t.currency=u.currency
GROUP BY p.target,p.signed_in,u.currency,t.shared,t.lifetime,t.contributions,t.all_contributions ORDER BY u.currency,p.target LIMIT 100000;

-- name: EnsureMemberEntry :one
INSERT INTO household_people(space_id,user_id,name)
SELECT m.space_id,m.user_id,'Member' FROM space_members m
WHERE m.space_id = @space_id AND m.user_id = @user_id AND m.kind='household'
ON CONFLICT (space_id,user_id) DO UPDATE SET updated_at=household_people.updated_at
RETURNING id;

-- name: UnclaimedEntry :one
SELECT id FROM household_people WHERE space_id = @space_id AND id = @id AND user_id IS NULL;

-- name: ListMemberRegistrations :many
SELECT m.user_id,i.iban FROM household_person_ibans i
JOIN household_people p ON p.id=i.person_id
JOIN space_members m ON m.space_id=p.space_id AND m.user_id=p.user_id
WHERE i.space_id = @space_id ORDER BY m.user_id,i.iban LIMIT 2000;
