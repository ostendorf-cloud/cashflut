-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- Results already prepared for the next turn can include the moved account.
-- Keep the conversation visible, but never send its context again.
-- +goose StatementBegin
CREATE FUNCTION cashflut_end_moved_context() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    UPDATE public.conversations SET disclosure_revision = NULL, updated_at = now()
        WHERE space_id = OLD.space_id AND disclosure_revision IS NOT NULL;
    RETURN NULL;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_end_moved_context() FROM PUBLIC;
CREATE TRIGGER end_moved_context AFTER UPDATE OF space_id ON accounts
    FOR EACH ROW WHEN (OLD.space_id IS DISTINCT FROM NEW.space_id)
    EXECUTE FUNCTION cashflut_end_moved_context();

-- +goose Down
DROP TRIGGER end_moved_context ON accounts;
DROP FUNCTION cashflut_end_moved_context();
