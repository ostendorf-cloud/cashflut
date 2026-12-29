-- SPDX-License-Identifier: Elastic-2.0
--
-- The rights on the schema accounts_go. The migration runs this file after every migration of
-- accounts-go, as the owner of the tables. It gives the same result each time it runs.
--
-- cashflut_accounts serves the sign-in, which finds people by address, session or identity, so its
-- policy covers every row. No other role has a policy or a grant. cashflut_app reads the finances
-- and gets nothing here, and cashflut_accounts gets nothing in the schema public.

REVOKE ALL ON SCHEMA accounts_go FROM PUBLIC, cashflut_app;
REVOKE ALL ON ALL TABLES IN SCHEMA accounts_go FROM PUBLIC, cashflut_app, cashflut_accounts;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM cashflut_accounts;

-- docs/serve.sql of accounts-go. A new release that adds a table needs its grant here.
GRANT USAGE ON SCHEMA accounts_go TO cashflut_accounts;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    accounts_go.invitations, accounts_go.invitation_flows, accounts_go.invitation_acceptances,
    accounts_go.email_sign_ins, accounts_go.accounts, accounts_go.sessions, accounts_go.totp_enrollments,
    accounts_go.totp_recovery_codes, accounts_go.totp_challenges,
    accounts_go.passkey_credentials, accounts_go.account_mail_tokens,
    accounts_go.api_keys, accounts_go.deletion_challenges,
    accounts_go.credential_authorizations, accounts_go.oidc_returns, accounts_go.apple_refresh_tokens
    TO cashflut_accounts;
GRANT SELECT, INSERT, DELETE ON accounts_go.passkey_ceremonies,
    accounts_go.oidc_identities, accounts_go.oidc_attempts TO cashflut_accounts;
GRANT SELECT, INSERT, UPDATE ON accounts_go.account_deletions,
    accounts_go.account_profiles TO cashflut_accounts;
GRANT SELECT, INSERT ON accounts_go.oidc_identity_emails TO cashflut_accounts;
GRANT SELECT, UPDATE, DELETE ON accounts_go.microsoft_identity_imports TO cashflut_accounts;

DO $$
DECLARE
    t record;
BEGIN
    FOR t IN
        SELECT c.oid, c.relname, c.relrowsecurity AND c.relforcerowsecurity AS forced
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'accounts_go' AND c.relkind IN ('r', 'p') AND c.relname <> 'accounts_go_version'
    LOOP
        IF NOT t.forced THEN
            EXECUTE format('ALTER TABLE accounts_go.%I ENABLE ROW LEVEL SECURITY', t.relname);
            EXECUTE format('ALTER TABLE accounts_go.%I FORCE ROW LEVEL SECURITY', t.relname);
        END IF;
        IF NOT EXISTS (SELECT 1 FROM pg_policy WHERE polrelid = t.oid AND polname = 'account_service') THEN
            EXECUTE format('CREATE POLICY account_service ON accounts_go.%I TO cashflut_accounts USING (true) WITH CHECK (true)', t.relname);
        END IF;
    END LOOP;
END
$$;
