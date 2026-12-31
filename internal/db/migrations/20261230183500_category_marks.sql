-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE public.categories
    ADD COLUMN icon text,
    ADD COLUMN color text,
    ADD CONSTRAINT categories_icon CHECK (icon IN ('cart', 'house', 'bike', 'film', 'heart', 'zap', 'banknote', 'sun', 'umbrella', 'users', 'landmark', 'file', 'tag', 'disc', 'smartphone', 'more')) NOT VALID,
    ADD CONSTRAINT categories_color CHECK (color IN ('orange', 'blue', 'green', 'violet', 'pink', 'teal', 'amber', 'slate')) NOT VALID,
    ADD CONSTRAINT categories_inherit CHECK (parent_id IS NULL OR (icon IS NULL AND color IS NULL)) NOT VALID;
ALTER TABLE public.categories VALIDATE CONSTRAINT categories_icon,
    VALIDATE CONSTRAINT categories_color, VALIDATE CONSTRAINT categories_inherit;

-- +goose Down
LOCK TABLE public.categories IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM public.categories WHERE icon IS NOT NULL OR color IS NOT NULL) THEN
        RAISE EXCEPTION 'Saved category marks prevent rollback';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE public.categories DROP COLUMN icon, DROP COLUMN color;
