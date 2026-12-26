-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- What a person wants to hear about. Without a row every kind is on.
CREATE TABLE notification_settings (
    id                   uuid PRIMARY KEY,
    user_id              uuid NOT NULL UNIQUE REFERENCES users (id),
    consent_ending       boolean NOT NULL DEFAULT true,
    sync_failing         boolean NOT NULL DEFAULT true,
    unusual_charge       boolean NOT NULL DEFAULT true,
    double_charge        boolean NOT NULL DEFAULT true,
    low_leftover         boolean NOT NULL DEFAULT true,
    notice_date          boolean NOT NULL DEFAULT true,
    low_leftover_below   numeric(19, 4) NOT NULL DEFAULT 0 CHECK (low_leftover_below >= 0),
    -- Only charges stored after this are announced.
    unusual_charge_since timestamptz NOT NULL DEFAULT now(),
    double_charge_since  timestamptz NOT NULL DEFAULT now(),
    -- The last check of the kinds that read the transactions.
    checked_at           timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now()
);

-- What was announced. subject names it within its kind and holds only ids, a date or a currency.
CREATE TABLE notification_marks (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users (id),
    kind       text NOT NULL CHECK (kind IN ('unusual_charge', 'double_charge', 'low_leftover', 'notice_date')),
    subject    text NOT NULL CHECK (char_length(subject) BETWEEN 1 AND 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, kind, subject)
);

ALTER TABLE notification_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY owner ON notification_settings
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());

ALTER TABLE notification_marks ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_marks FORCE ROW LEVEL SECURITY;
CREATE POLICY owner ON notification_marks
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());

-- +goose Down

DROP TABLE notification_marks, notification_settings;
