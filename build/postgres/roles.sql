-- SPDX-License-Identifier: Elastic-2.0
--
-- For local use only: the roles of the server, with passwords that every checkout knows. Compose
-- runs this file when it creates the volume of PostgreSQL, and the tests run it on the database
-- they use. An operator creates the roles with passwords of their own, see the operations page of
-- the documentation. The owner of the tables is the user that runs the migration.

-- The role of the requests and of the jobs. It owns nothing and row-level security binds it.
DO $$
BEGIN
    CREATE ROLE cashflut_app LOGIN PASSWORD 'cashflut_app' NOSUPERUSER NOBYPASSRLS;
EXCEPTION
    -- Two test binaries may create it at the same time on a server they share.
    WHEN duplicate_object OR unique_violation THEN NULL;
END
$$;

-- The role of the sign-in. It reaches the schema accounts_go and no financial table.
DO $$
BEGIN
    CREATE ROLE cashflut_accounts LOGIN PASSWORD 'cashflut_accounts' NOSUPERUSER NOBYPASSRLS;
EXCEPTION
    WHEN duplicate_object OR unique_violation THEN NULL;
END
$$;
