-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- The library commits the credential in its own transaction. Invalidate
-- consent in that same transaction even when the caller disconnects.
-- +goose StatementBegin
CREATE FUNCTION cashflut_model_changed() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    UPDATE public.ai_spaces SET enabled = false, disclosure_revision = NULL, disclosure_identity = NULL,
        leased_until = NULL, updated_at = now()
    WHERE space_id::text = COALESCE(NEW.subject_id, OLD.subject_id);
    RETURN NULL;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_model_changed() FROM PUBLIC;
CREATE TRIGGER model_changed AFTER INSERT OR UPDATE OR DELETE ON ai_models
    FOR EACH ROW EXECUTE FUNCTION cashflut_model_changed();

-- +goose StatementBegin
CREATE FUNCTION cashflut_model_usage(p_space uuid, p_source text) RETURNS bigint
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    SELECT CASE WHEN p_space IS NULL THEN
        COALESCE((SELECT tokens FROM public.ai_operator_totals WHERE day = (now() AT TIME ZONE 'UTC')::date), 0)
    WHEN p_space IN (SELECT public.cashflut_current_spaces()) THEN
        COALESCE((SELECT tokens FROM public.ai_subject_totals WHERE subject_id = p_space::text AND source = p_source
            AND day = (now() AT TIME ZONE 'UTC')::date), 0)
    END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_model_usage(uuid, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_model_usage(uuid, text) TO cashflut_app;

-- +goose Down
DROP FUNCTION cashflut_model_usage(uuid, text);
DROP TRIGGER model_changed ON ai_models;
DROP FUNCTION cashflut_model_changed();
