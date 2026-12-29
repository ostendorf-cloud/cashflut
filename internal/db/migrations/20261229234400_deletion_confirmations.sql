-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('accounts_go.account_deletions') IS NOT NULL THEN
        IF EXISTS (
            SELECT 1 FROM accounts_go.account_deletions r
            JOIN accounts a ON a.managed_by = r.account_id
            JOIN contracts c ON c.account_id = a.id
            JOIN contract_documents d ON d.contract_id = c.id
            WHERE r.completed_at IS NULL
        ) THEN
            RAISE EXCEPTION 'Finish pending profile deletions with documents on the previous version before upgrading';
        END IF;
    END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE deletion_confirmations (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    document_set text NOT NULL CHECK (document_set ~ '^[0-9a-f]{64}$'),
    link_binding bytea CHECK (octet_length(link_binding) = 32),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE deletion_confirmations ENABLE ROW LEVEL SECURITY;
ALTER TABLE deletion_confirmations FORCE ROW LEVEL SECURITY;
CREATE POLICY personal ON deletion_confirmations
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());
GRANT SELECT, INSERT, UPDATE ON deletion_confirmations TO cashflut_app;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM deletion_confirmations) THEN
        RAISE EXCEPTION 'Cannot discard saved deletion confirmations';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE deletion_confirmations;
