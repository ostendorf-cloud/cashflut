-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE household_invitations ADD COLUMN person_id uuid,
    ADD CONSTRAINT invitation_person_fk FOREIGN KEY (space_id, person_id)
    REFERENCES household_people (space_id, id) ON DELETE SET NULL (person_id) NOT VALID;
CREATE INDEX household_invitations_person_idx ON household_invitations (space_id, person_id) WHERE person_id IS NOT NULL;
ALTER TABLE household_invitations VALIDATE CONSTRAINT invitation_person_fk;

-- +goose StatementBegin
CREATE FUNCTION cashflut_withdraw_claims() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog, public
AS $$
BEGIN
    UPDATE public.household_invitations SET state = 'withdrawn', updated_at = now()
    WHERE space_id = OLD.space_id AND person_id = OLD.id AND state = 'open';
    RETURN OLD;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_withdraw_claims() FROM PUBLIC;
CREATE TRIGGER withdraw_claims BEFORE DELETE ON household_people FOR EACH ROW EXECUTE FUNCTION cashflut_withdraw_claims();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_accept_invitation(p_invitation_id uuid, p_member_id uuid) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
    joined uuid;
    target uuid;
    recipient uuid := public.cashflut_current_user();
BEGIN
    SELECT s.id INTO joined FROM public.spaces s
    JOIN public.household_invitations i ON i.space_id = s.id
    WHERE i.id = p_invitation_id AND i.email = public.cashflut_current_email()
      AND s.kind = 'household' FOR UPDATE OF s;
    SELECT person_id INTO target FROM public.household_invitations
    WHERE id = p_invitation_id AND space_id = joined AND state = 'open'
      AND email = public.cashflut_current_email() AND expires_at > clock_timestamp() FOR UPDATE;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF target IS NOT NULL THEN
        PERFORM 1 FROM public.household_people
        WHERE space_id = joined AND id = target AND user_id IS NULL FOR UPDATE;
        IF NOT FOUND THEN
            RETURN NULL;
        END IF;
        PERFORM 1 FROM public.accounts WHERE space_id = joined ORDER BY id FOR UPDATE;
    END IF;
    INSERT INTO public.space_members (id, space_id, kind, user_id)
    VALUES (p_member_id, joined, 'household', recipient);
    UPDATE public.household_invitations SET state = 'accepted', updated_at = now() WHERE id = p_invitation_id;
    IF target IS NOT NULL THEN
        UPDATE public.household_people SET user_id = recipient, updated_at = now() WHERE id = target;
        INSERT INTO public.account_shares (id, space_id, account_id, user_id, percent)
        SELECT uuidv7(), joined, account_id, recipient, percent FROM public.household_person_shares
        WHERE space_id = joined AND person_id = target;
        DELETE FROM public.household_person_shares WHERE space_id = joined AND person_id = target;
        UPDATE public.household_invitations SET state = 'withdrawn', updated_at = now()
        WHERE space_id = joined AND person_id = target AND state = 'open';
    END IF;
    RETURN joined;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM household_invitations WHERE person_id IS NOT NULL) THEN
        RAISE EXCEPTION 'downgrade would remove invitation targets';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TRIGGER withdraw_claims ON household_people;
DROP FUNCTION cashflut_withdraw_claims();
ALTER TABLE household_invitations DROP COLUMN person_id;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_accept_invitation(p_invitation_id uuid, p_member_id uuid) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
DECLARE
    joined uuid;
BEGIN
    -- The space is locked before the invitation, so the last member cannot leave in between.
    PERFORM 1 FROM public.spaces s
    JOIN public.household_invitations i ON i.space_id = s.id
    WHERE i.id = p_invitation_id
    FOR UPDATE OF s;
    UPDATE public.household_invitations SET state = 'accepted', updated_at = now()
    WHERE id = p_invitation_id AND state = 'open' AND expires_at > now()
      AND email = public.cashflut_current_email()
    RETURNING space_id INTO joined;
    IF joined IS NOT NULL THEN
        INSERT INTO public.space_members (id, space_id, kind, user_id)
        VALUES (p_member_id, joined, 'household', public.cashflut_current_user());
    END IF;
    RETURN joined;
END
$$;
-- +goose StatementEnd
