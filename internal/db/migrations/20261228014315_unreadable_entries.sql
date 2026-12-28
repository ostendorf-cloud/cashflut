-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
ALTER TABLE account_links ADD COLUMN unreadable_entries integer NOT NULL DEFAULT 0;
ALTER TABLE account_links ADD CONSTRAINT account_links_unreadable_entries_nonnegative
    CHECK (unreadable_entries >= 0) NOT VALID;
ALTER TABLE account_links VALIDATE CONSTRAINT account_links_unreadable_entries_nonnegative;

-- +goose Down
ALTER TABLE account_links DROP CONSTRAINT account_links_unreadable_entries_nonnegative;
ALTER TABLE account_links DROP COLUMN unreadable_entries;
