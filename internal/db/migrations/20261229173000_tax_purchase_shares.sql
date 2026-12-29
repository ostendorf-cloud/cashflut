-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE tax_marks
    ADD COLUMN personal numeric(19,4),
    ADD COLUMN repaid numeric(19,4),
    ADD CONSTRAINT tax_purchase_share CHECK (
        (personal IS NULL AND repaid IS NULL) OR
        (personal IS NOT NULL AND repaid IS NOT NULL AND amount < 0
         AND personal >= 0 AND personal < 'Infinity'::numeric AND repaid BETWEEN 0 AND personal)
    ) NOT VALID;
ALTER TABLE tax_marks VALIDATE CONSTRAINT tax_purchase_share;

-- +goose StatementBegin
CREATE FUNCTION cashflut_purchase_share(booked numeric, percent numeric) RETURNS numeric
LANGUAGE sql IMMUTABLE SET search_path = pg_catalog AS $$
    SELECT CASE WHEN booked >= 0 THEN NULL WHEN percent = 100 THEN -booked
                ELSE round(-booked * COALESCE(percent, 0) / 100, 2) END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_purchase_share(numeric, numeric) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_purchase_share(numeric, numeric) TO cashflut_app;

-- A manager taking back an account cannot see the other members' marks.
-- A member leaving can only refresh their own copy on the remaining accounts.
-- +goose StatementBegin
CREATE FUNCTION cashflut_save_purchase_shares(household uuid, moving_account uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public AS $$
    UPDATE public.tax_marks m
    SET personal = public.cashflut_purchase_share(t.amount, sh.percent), repaid = 0, updated_at = now()
    FROM public.accounts a
    JOIN public.transactions t ON t.account_id = a.id
    JOIN public.space_members member ON member.space_id = a.space_id AND member.kind = 'household'
    LEFT JOIN public.account_shares sh ON sh.account_id = a.id AND sh.user_id = member.user_id
    WHERE a.space_id = household AND household IN (SELECT public.cashflut_current_spaces())
      AND m.transaction_id = t.id AND m.user_id = member.user_id
      AND t.amount < 0 AND (t.amount, t.currency, t.booking_date) = (m.amount, m.currency, m.booking_date)
      AND ((moving_account IS NULL AND member.user_id = public.cashflut_current_user())
        OR (a.id = moving_account AND a.managed_by = public.cashflut_current_user()
            AND member.user_id <> a.managed_by))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_save_purchase_shares(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_save_purchase_shares(uuid, uuid) TO cashflut_app;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    LOCK TABLE tax_marks IN ACCESS EXCLUSIVE MODE;
    IF EXISTS (SELECT 1 FROM tax_marks WHERE personal IS NOT NULL) THEN
        RAISE EXCEPTION 'Cannot remove saved purchase shares';
    END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION cashflut_save_purchase_shares(uuid, uuid);
DROP FUNCTION cashflut_purchase_share(numeric, numeric);
ALTER TABLE tax_marks DROP COLUMN personal, DROP COLUMN repaid;
