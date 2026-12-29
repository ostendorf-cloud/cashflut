-- SPDX-License-Identifier: Elastic-2.0

-- +goose NO TRANSACTION
-- +goose Up
-- +goose StatementBegin
CREATE TABLE sorting_visits (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL,
    user_id uuid NOT NULL,
    seen_through timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, user_id),
    FOREIGN KEY (space_id, user_id) REFERENCES space_members(space_id, user_id) ON DELETE CASCADE
);
CREATE INDEX sorting_visits_user_idx ON sorting_visits(user_id);
ALTER TABLE sorting_visits ENABLE ROW LEVEL SECURITY;
ALTER TABLE sorting_visits FORCE ROW LEVEL SECURITY;
CREATE POLICY own_visits ON sorting_visits
    USING (user_id = cashflut_current_user() AND space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (user_id = cashflut_current_user() AND space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE ON sorting_visits TO cashflut_app;

CREATE TABLE category_proposals (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    space_id uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('rule','category')),
    state text NOT NULL CHECK (state IN ('pending','accepted','rejected','closed')),
    fingerprint bytea NOT NULL,
    draft jsonb NOT NULL CHECK (jsonb_typeof(draft) = 'object'),
    target_category_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, id),
    UNIQUE (space_id, kind, fingerprint),
    FOREIGN KEY (space_id, target_category_id) REFERENCES categories(space_id, id) ON DELETE SET NULL (target_category_id)
);
CREATE INDEX category_proposals_target_idx ON category_proposals(space_id,target_category_id);
CREATE INDEX category_proposals_state_idx ON category_proposals(space_id,state,created_at,id);
ALTER TABLE category_proposals ENABLE ROW LEVEL SECURITY;
ALTER TABLE category_proposals FORCE ROW LEVEL SECURITY;
CREATE POLICY shared_proposals ON category_proposals
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));
GRANT SELECT, INSERT, UPDATE ON category_proposals TO cashflut_app;

CREATE FUNCTION cashflut_close_proposal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.target_category_id IS NOT NULL AND NEW.target_category_id IS NULL AND NEW.state = 'pending' THEN
        NEW.state := 'closed';
        NEW.draft := '{}';
        NEW.updated_at := now();
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER close_proposal BEFORE UPDATE OF target_category_id ON category_proposals
    FOR EACH ROW EXECUTE FUNCTION cashflut_close_proposal();

ALTER TABLE transactions ADD COLUMN proposal_id uuid,
    ADD CONSTRAINT transactions_proposal_fk FOREIGN KEY(space_id, proposal_id)
    REFERENCES category_proposals(space_id,id) DEFERRABLE INITIALLY DEFERRED NOT VALID;

CREATE FUNCTION cashflut_clear_pending_sorting() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE transactions SET proposal_id=NULL, updated_at=now()
    WHERE space_id=NEW.space_id AND proposal_id IS NOT NULL;
    UPDATE category_proposals SET state='closed', draft='{}', target_category_id=NULL, updated_at=now()
    WHERE space_id=NEW.space_id AND state='pending';
    UPDATE transactions SET suggested_category_id=NULL, suggestion_source=NULL,
        ai_score=NULL, ai_raw_score=NULL, updated_at=now()
    WHERE space_id=NEW.space_id AND suggested_category_id IS NOT NULL AND ai_run_id IS NULL;
    RETURN NULL;
END $$;
CREATE TRIGGER clear_pending_sorting AFTER UPDATE OF enabled, disclosure_revision ON ai_spaces
    FOR EACH ROW WHEN (NOT NEW.enabled AND (OLD.enabled OR OLD.disclosure_revision IS DISTINCT FROM NEW.disclosure_revision))
    EXECUTE FUNCTION cashflut_clear_pending_sorting();

-- +goose StatementEnd
ALTER TABLE transactions VALIDATE CONSTRAINT transactions_proposal_fk;

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER clear_pending_sorting ON ai_spaces;
DROP FUNCTION cashflut_clear_pending_sorting();
ALTER TABLE transactions DROP COLUMN proposal_id;
DROP TABLE category_proposals;
DROP FUNCTION cashflut_close_proposal();
DROP TABLE sorting_visits;
-- +goose StatementEnd
