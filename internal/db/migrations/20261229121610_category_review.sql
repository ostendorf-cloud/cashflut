-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE spaces ADD COLUMN category_review_before timestamptz
    CHECK (category_review_before IS NULL OR kind = 'personal');
GRANT UPDATE (category_review_before) ON spaces TO cashflut_app;

-- NULL selects all spaces for the upgrade. Resolve parents again after inserting the mains.
-- +goose StatementBegin
CREATE FUNCTION cashflut_add_spending_categories(p_space uuid) RETURNS void
LANGUAGE plpgsql SET search_path = pg_catalog, public
AS $$
DECLARE
    level_no integer;
BEGIN
    FOR level_no IN 0..1 LOOP
        WITH additions (pos, key, en, de) AS (VALUES
            (34, 'living.food_delivery', 'Food delivery', 'Essenslieferungen'),
            (44, 'mobility.parking', 'Parking', 'Parken'),
            (45, 'mobility.car_sharing_and_rental', 'Car sharing and rental', 'Carsharing und Mietwagen'),
            (46, 'mobility.repairs_and_maintenance', 'Repairs and maintenance', 'Reparaturen und Wartung'),
            (75, 'digital', 'Digital', 'Digitales'),
            (76, 'digital.apps_and_software', 'Apps and software', 'Apps und Software'),
            (77, 'digital.servers_and_domains', 'Servers and domains', 'Server und Domains'),
            (78, 'digital.ai_services', 'AI services', 'KI-Dienste'),
            (91, 'donations', 'Donations', 'Spenden')
        ), parents (key, de) AS (VALUES ('living', 'Leben'), ('mobility', 'Mobilität'), ('digital', 'Digitales'))
        INSERT INTO public.categories (id, space_id, parent_id, key, kind, position)
        SELECT uuidv7(), s.id, parent.id, a.key, 'spending', (
            -- Separate progressions keep the new positions distinct even when a slot is taken.
            SELECT slot FROM generate_series(a.pos, a.pos + 200 * (SELECT count(*)::integer FROM public.categories used WHERE used.space_id = s.id), 200) slot
            WHERE NOT EXISTS (SELECT 1 FROM public.categories c WHERE c.space_id = s.id AND c.position = slot)
            LIMIT 1
        )
        FROM public.spaces s CROSS JOIN additions a
        LEFT JOIN parents p ON a.key LIKE p.key || '.%'
        LEFT JOIN LATERAL (
            SELECT c.id FROM public.categories c
            WHERE c.space_id = s.id AND c.kind = 'spending' AND c.parent_id IS NULL
              AND (c.key = p.key OR lower(regexp_replace(c.name, '^\s+|\s+$', '', 'g')) IN (p.key, lower(p.de)))
            ORDER BY (c.key = p.key) DESC NULLS LAST, c.created_at, c.id LIMIT 1
        ) parent ON true
        WHERE (p_space IS NULL OR s.id = p_space)
          AND ((level_no = 0 AND p.key IS NULL) OR (level_no = 1 AND parent.id IS NOT NULL))
          AND NOT EXISTS (
              SELECT 1 FROM public.categories c WHERE c.space_id = s.id
              AND (c.key = a.key OR (c.kind = 'spending' AND c.parent_id IS NOT DISTINCT FROM parent.id
                  AND lower(regexp_replace(c.name, '^\s+|\s+$', '', 'g')) IN (lower(a.en), lower(a.de))))
          );
    END LOOP;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION cashflut_add_spending_categories(uuid) FROM PUBLIC;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_add_default_categories(p_space_id uuid, p_kind text) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH defaults (position, key, kind) AS (VALUES
        (10, 'income', 'income'), (11, 'income.salary', 'income'), (12, 'income.refunds', 'income'),
        (13, 'income.interest', 'income'), (14, 'income.other', 'income'),
        (20, 'housing', 'spending'), (21, 'housing.rent', 'spending'), (22, 'housing.energy', 'spending'),
        (23, 'housing.internet', 'spending'), (24, 'housing.furnishing', 'spending'),
        (30, 'living', 'spending'), (31, 'living.groceries', 'spending'), (32, 'living.drugstore', 'spending'),
        (33, 'living.eating_out', 'spending'),
        (40, 'mobility', 'spending'), (41, 'mobility.car', 'spending'), (42, 'mobility.fuel', 'spending'),
        (43, 'mobility.public_transport', 'spending'),
        (50, 'insurance', 'spending'), (60, 'health', 'spending'),
        (70, 'leisure', 'spending'), (71, 'leisure.subscriptions', 'spending'), (72, 'leisure.sport', 'spending'),
        (73, 'leisure.travel', 'spending'), (74, 'leisure.hobbies', 'spending'),
        (80, 'shopping', 'spending'), (81, 'shopping.clothing', 'spending'), (82, 'shopping.electronics', 'spending'),
        (90, 'gifts', 'spending'), (100, 'taxes', 'spending'), (110, 'savings', 'saving'),
        (120, 'transfers', 'transfer'), (130, 'contributions', 'contribution')
    ), ids AS MATERIALIZED (
        SELECT d.*, uuidv7() AS id FROM defaults d WHERE d.key <> 'contributions' OR p_kind = 'household'
    )
    INSERT INTO public.categories (id, space_id, parent_id, key, kind, position)
    SELECT i.id, p_space_id, m.id, i.key, i.kind, i.position
    FROM ids i LEFT JOIN ids m ON m.key = split_part(i.key, '.', 1) AND i.key LIKE '%.%';
    SELECT public.cashflut_add_spending_categories(p_space_id)
$$;
-- +goose StatementEnd

SELECT cashflut_add_spending_categories(NULL);

UPDATE spaces s SET category_review_before = now()
WHERE s.kind = 'personal' AND EXISTS (
    SELECT 1 FROM space_members own
    JOIN space_members m ON m.user_id = own.user_id
    JOIN transactions t ON t.space_id = m.space_id
    JOIN categories c ON c.id = t.category_id
    WHERE own.space_id = s.id AND m.created_at < now() AND t.created_at < now()
      AND c.key IN ('living.eating_out', 'mobility.car', 'mobility.fuel', 'leisure.subscriptions', 'gifts')
);

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION cashflut_add_default_categories(p_space_id uuid, p_kind text) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, public
AS $$
    WITH defaults (position, key, kind) AS (VALUES
        (10, 'income', 'income'), (11, 'income.salary', 'income'), (12, 'income.refunds', 'income'),
        (13, 'income.interest', 'income'), (14, 'income.other', 'income'),
        (20, 'housing', 'spending'), (21, 'housing.rent', 'spending'), (22, 'housing.energy', 'spending'),
        (23, 'housing.internet', 'spending'), (24, 'housing.furnishing', 'spending'),
        (30, 'living', 'spending'), (31, 'living.groceries', 'spending'), (32, 'living.drugstore', 'spending'),
        (33, 'living.eating_out', 'spending'),
        (40, 'mobility', 'spending'), (41, 'mobility.car', 'spending'), (42, 'mobility.fuel', 'spending'),
        (43, 'mobility.public_transport', 'spending'),
        (50, 'insurance', 'spending'), (60, 'health', 'spending'),
        (70, 'leisure', 'spending'), (71, 'leisure.subscriptions', 'spending'), (72, 'leisure.sport', 'spending'),
        (73, 'leisure.travel', 'spending'), (74, 'leisure.hobbies', 'spending'),
        (80, 'shopping', 'spending'), (81, 'shopping.clothing', 'spending'), (82, 'shopping.electronics', 'spending'),
        (90, 'gifts', 'spending'), (100, 'taxes', 'spending'), (110, 'savings', 'saving'),
        (120, 'transfers', 'transfer'), (130, 'contributions', 'contribution')
    ), ids AS MATERIALIZED (
        SELECT d.*, uuidv7() AS id FROM defaults d WHERE d.key <> 'contributions' OR p_kind = 'household'
    )
    INSERT INTO public.categories (id, space_id, parent_id, key, kind, position)
    SELECT i.id, p_space_id, m.id, i.key, i.kind, i.position
    FROM ids i LEFT JOIN ids m ON m.key = split_part(i.key, '.', 1) AND i.key LIKE '%.%'
$$;
-- +goose StatementEnd

DROP FUNCTION cashflut_add_spending_categories(uuid);
REVOKE UPDATE (category_review_before) ON spaces FROM cashflut_app;
ALTER TABLE spaces DROP COLUMN category_review_before;
