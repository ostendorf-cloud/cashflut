-- SPDX-License-Identifier: Elastic-2.0

-- name: UpsertPushSubscription :one
INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale)
VALUES (@id, @user_id, @endpoint, @p256dh, @auth, @locale)
ON CONFLICT (user_id, endpoint) DO UPDATE
SET p256dh = excluded.p256dh, auth = excluded.auth, locale = excluded.locale, updated_at = now()
RETURNING id;

-- name: DeleteOldPushSubscriptions :exec
-- Keeps the newest devices of a person.
DELETE FROM push_subscriptions p
WHERE p.user_id = @user_id AND p.id NOT IN (
    SELECT s.id FROM push_subscriptions s WHERE s.user_id = @user_id
    ORDER BY s.updated_at DESC, s.id DESC LIMIT @kept
);

-- name: ListPushSubscriptions :many
SELECT id, endpoint, p256dh, auth, locale FROM push_subscriptions WHERE user_id = @user_id ORDER BY id LIMIT 100;

-- name: DeletePushSubscription :execrows
DELETE FROM push_subscriptions WHERE user_id = @user_id AND id = @id;

-- name: DeletePushSubscriptionsOfUser :exec
DELETE FROM push_subscriptions WHERE user_id = @user_id;

-- name: ListPeopleWithDevices :many
-- Without a person: who has a device that takes notifications.
SELECT id::uuid AS id FROM cashflut_people_with_devices() AS id;

-- name: ClaimConsentNotices :many
UPDATE bank_connections SET consent_notified_for = consent_expires_at, updated_at = now()
WHERE user_id = @user_id AND deleted_at IS NULL AND state = 'active'
  AND consent_expires_at > @now AND consent_expires_at <= @warn_until
  AND consent_notified_for IS DISTINCT FROM consent_expires_at
RETURNING id;

-- name: ReleaseConsentNotices :exec
UPDATE bank_connections SET consent_notified_for = NULL, updated_at = now()
WHERE user_id = @user_id AND id = ANY(@ids::uuid[]);

-- name: ClaimFailureNotices :many
-- A run that a renewal replaced says nothing about the bank.
UPDATE bank_connections c SET failure_notified_at = sqlc.arg(now), updated_at = now()
WHERE c.user_id = sqlc.arg(user_id) AND c.deleted_at IS NULL AND c.state = 'active' AND c.failure_notified_at IS NULL
  AND COALESCE(c.last_synced_at, c.created_at) <= sqlc.arg(no_success_since)::timestamptz
  AND 3 = (
    SELECT count(*) FROM (
        SELECT r.state FROM sync_runs r
        WHERE r.user_id = c.user_id AND r.bank_connection_id = c.id AND r.state IN ('succeeded', 'failed')
          AND r.error_code IS DISTINCT FROM 'consent_renewed'
        ORDER BY r.created_at DESC, r.id DESC
        LIMIT 3
    ) latest
    WHERE latest.state = 'failed'
  )
RETURNING c.id;

-- name: ReleaseFailureNotices :exec
UPDATE bank_connections SET failure_notified_at = NULL, updated_at = now()
WHERE user_id = @user_id AND id = ANY(@ids::uuid[]);

-- name: EnsureNotificationSettings :exec
INSERT INTO notification_settings (id, user_id) VALUES (@id, @user_id)
ON CONFLICT (user_id) DO NOTHING;

-- name: GetNotificationSettings :one
SELECT consent_ending, sync_failing, unusual_charge, double_charge, low_leftover, notice_date,
       deposit_ending, offer_ending,
       trim_scale(low_leftover_below)::text AS low_leftover_below, unusual_charge_since, double_charge_since
FROM notification_settings WHERE user_id = @user_id;

-- name: UpdateNotificationSettings :exec
-- A missing value stays. A charge kind that is switched on again starts over.
UPDATE notification_settings SET
    consent_ending = COALESCE(sqlc.narg('consent_ending'), consent_ending),
    sync_failing = COALESCE(sqlc.narg('sync_failing'), sync_failing),
    unusual_charge = COALESCE(sqlc.narg('unusual_charge'), unusual_charge),
    unusual_charge_since = CASE WHEN NOT unusual_charge AND sqlc.narg('unusual_charge')::boolean THEN now() ELSE unusual_charge_since END,
    double_charge = COALESCE(sqlc.narg('double_charge'), double_charge),
    double_charge_since = CASE WHEN NOT double_charge AND sqlc.narg('double_charge')::boolean THEN now() ELSE double_charge_since END,
    low_leftover = COALESCE(sqlc.narg('low_leftover'), low_leftover),
    notice_date = COALESCE(sqlc.narg('notice_date'), notice_date),
    deposit_ending = COALESCE(sqlc.narg('deposit_ending'), deposit_ending),
    offer_ending = COALESCE(sqlc.narg('offer_ending'), offer_ending),
    low_leftover_below = COALESCE(CAST(CAST(sqlc.narg('low_leftover_below') AS text) AS numeric), low_leftover_below),
    updated_at = now()
WHERE user_id = sqlc.arg(user_id);

-- name: GetOldestDeviceTime :one
SELECT created_at FROM push_subscriptions WHERE user_id = @user_id ORDER BY created_at, id LIMIT 1;

-- name: ClaimAlertCheck :execrows
-- One check of the kinds that read the transactions per hour.
UPDATE notification_settings SET checked_at = sqlc.arg(at)::timestamptz, updated_at = now()
WHERE user_id = sqlc.arg(user_id)
  AND (checked_at IS NULL OR checked_at <= sqlc.arg(at)::timestamptz - interval '1 hour');

-- name: ClaimNotices :many
INSERT INTO notification_marks (id, user_id, kind, subject)
SELECT n.id, @user_id, @kind, n.subject
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@subjects::text[]) AS subject) n
WHERE @kind::text <> 'low_leftover' OR NOT EXISTS (
    SELECT FROM notification_marks m WHERE m.user_id = @user_id AND m.kind = @kind
      AND right(m.subject, 8) = right(n.subject, 8)
)
ON CONFLICT (user_id, kind, subject) DO NOTHING
RETURNING subject;

-- name: ReleaseNotices :exec
DELETE FROM notification_marks WHERE user_id = @user_id AND kind = @kind AND subject = ANY(@subjects::text[]);

-- name: DeleteOldNotices :exec
-- Longer than any mark can matter.
DELETE FROM notification_marks WHERE user_id = @user_id AND created_at < now() - interval '90 days';

-- name: DeleteNotificationSettingsOfUser :exec
DELETE FROM notification_settings WHERE user_id = @user_id;

-- name: DeleteNotificationMarksOfUser :exec
DELETE FROM notification_marks WHERE user_id = @user_id;
