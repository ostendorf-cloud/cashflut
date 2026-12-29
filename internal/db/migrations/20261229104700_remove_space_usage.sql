-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_remove_model() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    IF TG_TABLE_NAME = 'spaces' THEN
        DELETE FROM public.ai_models WHERE subject_id = OLD.id::text;
        DELETE FROM public.ai_reservations WHERE subject_id = OLD.id::text;
        DELETE FROM public.ai_subject_totals WHERE subject_id = OLD.id::text;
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

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_remove_model() RETURNS trigger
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
