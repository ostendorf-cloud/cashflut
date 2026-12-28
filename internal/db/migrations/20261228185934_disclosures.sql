-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE ai_spaces
    ADD COLUMN disclosure_revision uuid,
    ADD COLUMN disclosure_identity text CHECK (disclosure_identity ~ '[^[:space:]]');
ALTER TABLE space_members ADD COLUMN confirmed_revision uuid;
ALTER TABLE conversations
    ADD COLUMN space_id uuid REFERENCES spaces(id) ON DELETE SET NULL,
    ADD COLUMN disclosure_revision uuid;
CREATE INDEX conversations_space_idx ON conversations(space_id);

-- +goose StatementBegin
DO $$
BEGIN
    IF to_regnamespace('cashflut_disclosure_rollback') IS NULL THEN
        UPDATE public.ai_spaces SET enabled = false, leased_until = NULL WHERE enabled OR leased_until IS NOT NULL;
    ELSE
        IF NOT EXISTS (SELECT FROM pg_namespace WHERE nspname = 'cashflut_disclosure_rollback'
            AND nspowner = current_user::regrole AND obj_description(oid, 'pg_namespace') = 'Cashflut disclosures v1') THEN
            RAISE EXCEPTION 'rollback namespace in use';
        END IF;
        UPDATE public.ai_spaces a SET disclosure_revision = r.disclosure_revision, disclosure_identity = r.disclosure_identity
            FROM cashflut_disclosure_rollback.settings r WHERE r.id = a.id;
        UPDATE public.space_members m SET confirmed_revision = r.confirmed_revision
            FROM cashflut_disclosure_rollback.members r WHERE r.id = m.id;
        UPDATE public.conversations c SET space_id = r.space_id, disclosure_revision = r.disclosure_revision
            FROM cashflut_disclosure_rollback.conversations r WHERE r.id = c.id;
        DROP TABLE cashflut_disclosure_rollback.settings, cashflut_disclosure_rollback.members, cashflut_disclosure_rollback.conversations;
        DROP SCHEMA cashflut_disclosure_rollback;
    END IF;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION cashflut_confirm_model(p_space uuid, p_revision uuid) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    PERFORM 1 FROM public.ai_spaces WHERE space_id = p_space AND disclosure_revision = p_revision
        AND disclosure_identity IS NOT NULL AND space_id IN (SELECT public.cashflut_current_spaces()) FOR UPDATE;
    IF NOT FOUND THEN RETURN false; END IF;
    UPDATE public.space_members SET confirmed_revision = p_revision, updated_at = now()
        WHERE space_id = p_space AND user_id = public.cashflut_current_user();
    RETURN FOUND;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_confirm_model(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_confirm_model(uuid, uuid) TO cashflut_app;

-- +goose StatementBegin
CREATE FUNCTION cashflut_remove_model() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    IF TG_TABLE_NAME = 'spaces' THEN
        DELETE FROM public.ai_models WHERE subject_id = OLD.id::text;
    ELSE
        DELETE FROM public.ai_models WHERE subject_id = OLD.space_id::text AND supplier_id = OLD.user_id::text;
        IF FOUND THEN
            UPDATE public.ai_spaces SET enabled = false, disclosure_revision = NULL, disclosure_identity = NULL,
                leased_until = NULL, updated_at = now() WHERE space_id = OLD.space_id;
        END IF;
    END IF;
    RETURN OLD;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_remove_model() FROM PUBLIC;
CREATE TRIGGER remove_space_model AFTER DELETE ON spaces FOR EACH ROW EXECUTE FUNCTION cashflut_remove_model();
CREATE TRIGGER remove_supplied_model AFTER DELETE ON space_members FOR EACH ROW EXECUTE FUNCTION cashflut_remove_model();

-- +goose Down
DROP TRIGGER remove_space_model ON spaces;
DROP TRIGGER remove_supplied_model ON space_members;
DROP FUNCTION cashflut_remove_model();
DROP FUNCTION cashflut_confirm_model(uuid, uuid);
CREATE SCHEMA cashflut_disclosure_rollback;
REVOKE ALL ON SCHEMA cashflut_disclosure_rollback FROM PUBLIC;
COMMENT ON SCHEMA cashflut_disclosure_rollback IS 'Cashflut disclosures v1';
CREATE TABLE cashflut_disclosure_rollback.settings AS SELECT id, disclosure_revision, disclosure_identity FROM ai_spaces;
CREATE TABLE cashflut_disclosure_rollback.members AS SELECT id, confirmed_revision FROM space_members;
CREATE TABLE cashflut_disclosure_rollback.conversations AS SELECT id, space_id, disclosure_revision FROM conversations;
ALTER TABLE conversations DROP COLUMN space_id, DROP COLUMN disclosure_revision;
ALTER TABLE space_members DROP COLUMN confirmed_revision;
ALTER TABLE ai_spaces DROP COLUMN disclosure_revision, DROP COLUMN disclosure_identity;
