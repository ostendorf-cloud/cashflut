-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

ALTER TABLE contracts ADD CONSTRAINT contracts_space_id_id_key UNIQUE (space_id, id);

-- The documents of a contract. They follow it: into another space, and away when it goes.
CREATE TABLE contract_documents (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL,
    contract_id  uuid NOT NULL,
    object_key   text NOT NULL UNIQUE,
    key_id       text NOT NULL,
    name         text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 200),
    content_type text NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    size_bytes   integer NOT NULL CHECK (size_bytes BETWEEN 1 AND 10485760),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (space_id, contract_id) REFERENCES contracts (space_id, id) ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX contract_documents_contract_idx ON contract_documents (space_id, contract_id);

ALTER TABLE contract_documents ENABLE ROW LEVEL SECURITY;
ALTER TABLE contract_documents FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON contract_documents USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));

CREATE TRIGGER forget_file AFTER DELETE ON contract_documents FOR EACH ROW EXECUTE FUNCTION cashflut_forget_file();

-- +goose Down

DROP TABLE contract_documents;
ALTER TABLE contracts DROP CONSTRAINT contracts_space_id_id_key;
