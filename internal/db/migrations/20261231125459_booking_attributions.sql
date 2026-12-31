-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE booking_attributions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    transaction_id uuid NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
    space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    booking_date date NOT NULL,
    account_kind text NOT NULL CHECK (account_kind IN ('personal','household')),
    percent numeric(5,2) NOT NULL CHECK (percent BETWEEN 0 AND 100),
    flow text NOT NULL CHECK (flow IN ('ordinary','payment','receipt','return')),
    verified boolean NOT NULL,
    household_person_id uuid,
    FOREIGN KEY (space_id,household_person_id) REFERENCES household_people(space_id,id) ON DELETE SET NULL (household_person_id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (transaction_id,space_id),
    CHECK (household_person_id IS NULL OR (account_kind='household' AND flow IN ('receipt','return')))
);
CREATE INDEX booking_attributions_space_idx ON booking_attributions(space_id,transaction_id);
CREATE INDEX booking_attributions_person_idx ON booking_attributions(space_id,household_person_id) WHERE household_person_id IS NOT NULL;

ALTER TABLE booking_attributions ENABLE ROW LEVEL SECURITY;
ALTER TABLE booking_attributions FORCE ROW LEVEL SECURITY;
-- The reporting space stays put when the account moves. The source must still be visible.
CREATE POLICY attribution_access ON booking_attributions USING (
    space_id IN (SELECT cashflut_current_spaces())
    AND EXISTS (
        SELECT FROM transactions attribution_source JOIN spaces s ON s.id=booking_attributions.space_id
        WHERE attribution_source.id=booking_attributions.transaction_id
          AND (s.kind='personal' OR (attribution_source.space_id=s.id AND account_kind='household' AND percent=100))
    )
) WITH CHECK (
    space_id IN (SELECT cashflut_current_spaces())
    AND EXISTS (
        SELECT FROM transactions attribution_source JOIN spaces s ON s.id=booking_attributions.space_id
        WHERE attribution_source.id=booking_attributions.transaction_id
          AND (s.kind='personal' OR (attribution_source.space_id=s.id AND account_kind='household' AND percent=100))
    )
);
REVOKE INSERT, UPDATE, DELETE ON booking_attributions FROM cashflut_app;
GRANT SELECT ON booking_attributions TO cashflut_app;

-- +goose Down
LOCK TABLE booking_attributions IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM booking_attributions) THEN
        RAISE EXCEPTION 'downgrade would remove booking history';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE booking_attributions;
