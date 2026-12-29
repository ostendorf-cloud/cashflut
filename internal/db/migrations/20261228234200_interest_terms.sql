-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE interest_terms (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL,
    account_id   uuid NOT NULL,
    kind         text NOT NULL CHECK (kind IN ('savings', 'fixed_term')),
    valid_from   date NOT NULL,
    rate         numeric(6, 4) NOT NULL,
    payout       text NOT NULL CHECK (payout IN ('monthly', 'quarterly', 'yearly', 'at_end')),
    ends_on      date,
    amount_limit numeric(19, 4) CHECK (amount_limit > 0),
    base_rate    numeric(6, 4),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, account_id, kind, valid_from),
    FOREIGN KEY (space_id, account_id) REFERENCES accounts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE,
    CHECK (
        (
            kind = 'savings'
            AND payout IN ('monthly', 'quarterly', 'yearly')
            AND (ends_on IS NULL OR ends_on >= valid_from)
            AND (base_rate IS NULL OR ends_on IS NOT NULL OR amount_limit IS NOT NULL)
        )
        OR (
            kind = 'fixed_term'
            AND payout IN ('yearly', 'at_end')
            AND ends_on IS NOT NULL
            AND ends_on > valid_from
            AND amount_limit IS NULL
            AND base_rate IS NULL
        )
    )
);

ALTER TABLE interest_terms ENABLE ROW LEVEL SECURITY;
ALTER TABLE interest_terms FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON interest_terms
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE, DELETE ON interest_terms TO cashflut_app;

ALTER TABLE notification_settings
    ADD COLUMN deposit_ending boolean NOT NULL DEFAULT true,
    ADD COLUMN offer_ending   boolean NOT NULL DEFAULT true;

ALTER TABLE notification_marks
    ADD CONSTRAINT notification_marks_kind_check_v2
        CHECK (kind IN ('unusual_charge', 'double_charge', 'low_leftover', 'notice_date', 'deposit_ending', 'offer_ending'))
        NOT VALID;
ALTER TABLE notification_marks VALIDATE CONSTRAINT notification_marks_kind_check_v2;
ALTER TABLE notification_marks DROP CONSTRAINT notification_marks_kind_check;
ALTER TABLE notification_marks RENAME CONSTRAINT notification_marks_kind_check_v2 TO notification_marks_kind_check;

-- +goose Down
LOCK TABLE interest_terms IN ACCESS EXCLUSIVE MODE;
SET LOCAL row_security = off;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM interest_terms) THEN
        RAISE EXCEPTION 'Cannot remove interest terms';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE interest_terms;

DELETE FROM notification_marks WHERE kind IN ('deposit_ending', 'offer_ending');
ALTER TABLE notification_marks
    ADD CONSTRAINT notification_marks_kind_check_old
        CHECK (kind IN ('unusual_charge', 'double_charge', 'low_leftover', 'notice_date'))
        NOT VALID;
ALTER TABLE notification_marks VALIDATE CONSTRAINT notification_marks_kind_check_old;
ALTER TABLE notification_marks DROP CONSTRAINT notification_marks_kind_check;
ALTER TABLE notification_marks RENAME CONSTRAINT notification_marks_kind_check_old TO notification_marks_kind_check;

ALTER TABLE notification_settings
    DROP COLUMN offer_ending,
    DROP COLUMN deposit_ending;
