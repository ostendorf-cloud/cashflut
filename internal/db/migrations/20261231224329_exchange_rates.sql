-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
CREATE TABLE exchange_rates (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    currency text NOT NULL CHECK (currency COLLATE "C" ~ '^[A-Z]{3}$' AND currency <> 'EUR'),
    rate_date date NOT NULL CHECK (isfinite(rate_date)),
    units_per_eur numeric NOT NULL CHECK (units_per_eur > 0 AND units_per_eur < 'Infinity'::numeric),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (currency, rate_date)
);

REVOKE ALL ON exchange_rates FROM cashflut_app;
GRANT SELECT, INSERT (currency, rate_date, units_per_eur), UPDATE (updated_at) ON exchange_rates TO cashflut_app;

-- +goose StatementBegin
CREATE FUNCTION cashflut_eur(value numeric, unit text, as_of date) RETURNS numeric
LANGUAGE sql STABLE STRICT SECURITY INVOKER AS $$
    SELECT CASE WHEN unit = 'EUR' THEN round(value, 2)
        ELSE round(value / (
            SELECT units_per_eur FROM public.exchange_rates
            WHERE currency = unit AND rate_date <= as_of
            ORDER BY rate_date DESC LIMIT 1
        ), 2) END
$$;
-- +goose StatementEnd
REVOKE EXECUTE ON FUNCTION cashflut_eur(numeric,text,date) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cashflut_eur(numeric,text,date) TO cashflut_app;

-- +goose Down
LOCK TABLE exchange_rates IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM exchange_rates) THEN
        RAISE EXCEPTION 'Cannot remove exchange rate history';
    END IF;
END $$;
-- +goose StatementEnd
DROP FUNCTION cashflut_eur(numeric,text,date);
DROP TABLE exchange_rates;
