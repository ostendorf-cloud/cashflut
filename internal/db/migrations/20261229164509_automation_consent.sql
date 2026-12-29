-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE space_members ADD COLUMN automation_revision uuid;

-- +goose StatementBegin
CREATE FUNCTION cashflut_acknowledge_automation(p_space uuid, p_revision uuid) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    PERFORM 1 FROM public.ai_spaces WHERE space_id = p_space AND disclosure_revision = p_revision
        AND disclosure_identity IS NOT NULL AND space_id IN (SELECT public.cashflut_current_spaces()) FOR UPDATE;
    IF NOT FOUND THEN RETURN false; END IF;
    UPDATE public.space_members SET automation_revision = p_revision, updated_at = now()
        WHERE space_id = p_space AND user_id = public.cashflut_current_user()
        AND confirmed_revision = p_revision;
    RETURN FOUND;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_acknowledge_automation(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_acknowledge_automation(uuid, uuid) TO cashflut_app;

-- +goose Down
DROP FUNCTION cashflut_acknowledge_automation(uuid, uuid);
ALTER TABLE space_members DROP COLUMN automation_revision;
