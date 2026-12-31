-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- One booking can affect members whose personal spaces the writer cannot read.
-- +goose StatementBegin
CREATE FUNCTION cashflut_capture_booking() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        UPDATE public.booking_attributions
        SET booking_date = NEW.booking_date, verified = false, updated_at = now()
        WHERE transaction_id = NEW.id AND booking_date <> NEW.booking_date;
        RETURN NULL;
    END IF;
    INSERT INTO public.booking_attributions(transaction_id,space_id,booking_date,account_kind,percent,flow,verified)
    SELECT NEW.id, s.id, NEW.booking_date, s.kind, 100, 'ordinary',
           NEW.booking_date = (now() AT TIME ZONE 'UTC')::date
    FROM public.spaces s WHERE s.id = NEW.space_id
    UNION ALL
    SELECT NEW.id, own.space_id, NEW.booking_date, m.kind, COALESCE(sh.percent,0), 'ordinary',
           NEW.booking_date = (now() AT TIME ZONE 'UTC')::date AND sh.id IS NOT NULL
    FROM public.space_members m
    JOIN public.space_members own ON own.user_id = m.user_id AND own.kind = 'personal'
    LEFT JOIN public.account_shares sh ON sh.account_id = NEW.account_id AND sh.user_id = m.user_id
    WHERE m.space_id = NEW.space_id AND m.kind = 'household';
    RETURN NULL;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_capture_booking() FROM PUBLIC;
CREATE TRIGGER capture_booking AFTER INSERT OR UPDATE OF booking_date ON transactions
FOR EACH ROW EXECUTE FUNCTION cashflut_capture_booking();

-- +goose Down
DROP TRIGGER capture_booking ON transactions;
DROP FUNCTION cashflut_capture_booking();
