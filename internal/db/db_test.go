// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/google/go-cmp/cmp"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
)

// rows fills the tables of the base migration.
const rows = `
INSERT INTO users (id, issuer, subject, email) VALUES ('01999999-0000-7000-8000-000000000001', 'i', 's', 'a@example.com')
ON CONFLICT DO NOTHING;
INSERT INTO spaces (id, kind, name) VALUES ('01999999-0000-7000-8000-000000000002', 'personal', 'A') ON CONFLICT DO NOTHING;
INSERT INTO space_members (id, space_id, kind, user_id) VALUES ('01999999-0000-7000-8000-000000000003',
  '01999999-0000-7000-8000-000000000002', 'personal', '01999999-0000-7000-8000-000000000001') ON CONFLICT DO NOTHING;
INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES ('01999999-0000-7000-8000-000000000004',
  '01999999-0000-7000-8000-000000000002', '01999999-0000-7000-8000-000000000001', 'a', 'current', 'EUR') ON CONFLICT DO NOTHING;
INSERT INTO bank_connections (id, user_id, bank_name, bank_country) VALUES ('01999999-0000-7000-8000-000000000005',
  '01999999-0000-7000-8000-000000000001', 'Bank', 'DE') ON CONFLICT DO NOTHING;
INSERT INTO sync_runs (id, user_id, bank_connection_id) VALUES ('01999999-0000-7000-8000-000000000006',
  '01999999-0000-7000-8000-000000000001', '01999999-0000-7000-8000-000000000005') ON CONFLICT DO NOTHING;
INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id)
VALUES ('01999999-0000-7000-8000-000000000005', '01999999-0000-7000-8000-000000000002', '01999999-0000-7000-8000-000000000004',
  'k', '2026-01-15', 1, 'EUR', 'r', 'k') ON CONFLICT DO NOTHING;`

func roles(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile(filepath.Join("..", "..", "build", "postgres", "roles.sql"))
	if err != nil {
		t.Fatal(err)
	}
	return string(script)
}

// schema lists what the migrations create: columns, indexes and constraints.
func schema(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	rows, err := conn.QueryContext(t.Context(), `
		SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable || ' ' || coalesce(column_default, '')
		  FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		UNION ALL SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
		UNION ALL SELECT 'constraint ' || conrelid::regclass::text || ' ' || pg_get_constraintdef(oid)
		  FROM pg_constraint WHERE connamespace = 'public'::regnamespace AND conrelid::regclass::text <> 'goose_db_version'
		ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// checkLogos looks at what the migration of the logos fills in and refuses, and leaves a row in each
// new table for the way down.
func checkLogos(t *testing.T, conn *sql.DB) {
	t.Helper()
	const account = "01999999-0000-7000-8000-000000000004"
	var kept bool
	if err := conn.QueryRowContext(t.Context(), `SELECT institution_name = 'Bank' AND institution_country = 'DE' FROM accounts WHERE id = $1`, account).Scan(&kept); err != nil || !kept {
		t.Fatalf("the bank of a connected account: %v", err)
	}
	const logo = `INSERT INTO bank_logos (id, bank_country, bank_name, listed_at, content, content_type, fetched_at) VALUES (gen_random_uuid(), `
	for _, statement := range []string{
		"UPDATE accounts SET institution_name = NULL", "UPDATE accounts SET institution_country = NULL",
		"UPDATE accounts SET institution_name = ''", "UPDATE accounts SET institution_name = repeat('a', 201)",
		"UPDATE accounts SET institution_country = 'de'",
		logo + `'de', 'x', now(), NULL, NULL, NULL)`,
		logo + `'DE', 'x', now(), 'x', 'image/png', NULL)`,
		logo + `'DE', 'x', now(), 'x', 'image/svg+xml', now())`,
		logo + `'DE', 'x', now(), convert_to(repeat('x', 262145), 'UTF8'), 'image/png', now())`,
		`INSERT INTO account_pictures (id, space_id, account_id, object_key, key_id, content_type, size_bytes)
			SELECT gen_random_uuid(), space_id, id, 'files/pdf', 'k', 'application/pdf', 1 FROM accounts`,
		`INSERT INTO account_pictures (id, space_id, account_id, object_key, key_id, content_type, size_bytes)
			SELECT gen_random_uuid(), space_id, id, 'files/large', 'k', 'image/png', 1048577 FROM accounts`,
	} {
		if _, err := conn.ExecContext(t.Context(), statement); err == nil {
			t.Errorf("accepted: %s", statement)
		}
	}
	for _, statement := range []string{
		"UPDATE accounts SET institution_name = NULL, institution_country = NULL",
		logo + `'DE', 'x', now(), convert_to(repeat('x', 262144), 'UTF8'), 'image/png', now())`,
		`INSERT INTO account_pictures (id, space_id, account_id, object_key, key_id, content_type, size_bytes)
			SELECT gen_random_uuid(), space_id, id, 'files/' || id, 'k', 'image/png', 1048576 FROM accounts`,
	} {
		if _, err := conn.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

// Every migration goes up, down and up again, with rows in the tables of the ones before it.
func TestMigrationsUpDownUp(t *testing.T) {
	t.Parallel()
	url := dbtest.New(t)
	conn, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.ExecContext(t.Context(), roles(t)); err != nil {
		t.Fatal(err)
	}
	if err := ai.Migrate(t.Context(), connect(t, url)); err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range provider.ListSources() {
		review := strings.HasSuffix(source.Path, "_category_review.sql")
		if review {
			prepareReview(t, conn)
		}
		defaults := strings.HasSuffix(source.Path, "_account_defaults.sql")
		if defaults {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO account_links (id,user_id,bank_connection_id,account_id,provider_uid,created_at)
                SELECT a.id,a.managed_by,c.id,a.id,'stub',a.created_at FROM accounts a JOIN bank_connections c ON c.user_id=a.managed_by`); err != nil {
				t.Fatal(err)
			}
		}
		unreadable := strings.HasSuffix(source.Path, "_unreadable_entries.sql")
		if unreadable {
			if _, err := conn.ExecContext(t.Context(), "UPDATE account_links SET synced_until='2026-12-01'"); err != nil {
				t.Fatal(err)
			}
		}
		storage := strings.HasSuffix(source.Path, "_model_storage.sql")
		if storage {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO ai_spaces(id,space_id,enabled,used_on,used_tokens) SELECT uuidv7(),id,true,(now() AT TIME ZONE 'UTC')::date,123 FROM spaces`); err != nil {
				t.Fatal(err)
			}
		}
		schedules := strings.HasSuffix(source.Path, "_contract_schedules.sql")
		if schedules {
			if _, err := conn.ExecContext(t.Context(), `
 INSERT INTO contracts(id,space_id,account_id,name,amount,currency,billing_interval,due_on)
 SELECT uuidv7(),space_id,id,'legacy',10,'EUR','monthly',current_date FROM accounts LIMIT 1;
 INSERT INTO contract_rejections(id,space_id,account_id,counterparty_name,amount,currency,billing_interval,last_charge_on)
 SELECT uuidv7(),space_id,id,'legacy',10,'EUR','yearly',current_date FROM accounts LIMIT 1;`); err != nil {
				t.Fatal(err)
			}
		}
		pending := strings.HasSuffix(source.Path, "_pending_bank_sessions.sql")
		if pending {
			if _, err := conn.ExecContext(t.Context(), `WITH app AS (INSERT INTO bank_applications(id,user_id,provider,application_id,private_key,key_id)
 SELECT uuidv7(),user_id,'enablebanking','stub','k','k' FROM bank_connections LIMIT 1 RETURNING id,user_id)
 UPDATE bank_connections c SET bank_application_id=a.id, session_id='sealed',key_id='k' FROM app a WHERE c.user_id=a.user_id`); err != nil {
				t.Fatal(err)
			}
		}
		// A validation scan must allow AccessShare and RowExclusive locks on bookings.
		validation := strings.HasSuffix(source.Path, "_category_scores.sql") || strings.HasSuffix(source.Path, "_sorting_review.sql") ||
			strings.HasSuffix(source.Path, "_household_claims.sql") || strings.HasSuffix(source.Path, "_contribution_targets.sql") ||
			strings.HasSuffix(source.Path, "_rule_direction.sql")
		if validation {
			if _, err := conn.ExecContext(t.Context(), `CREATE FUNCTION check_scan_lock() RETURNS event_trigger LANGUAGE plpgsql AS $$
        BEGIN
          IF (current_query() LIKE '%VALIDATE CONSTRAINT %' OR tg_tag='CREATE INDEX') AND EXISTS (
            SELECT FROM pg_locks WHERE pid=pg_backend_pid() AND relation IN ('transactions'::regclass,'household_invitations'::regclass,'category_rules'::regclass,'recurring_incomes'::regclass)
              AND mode IN ('AccessExclusiveLock','ExclusiveLock','ShareRowExclusiveLock','ShareLock')
          ) THEN RAISE EXCEPTION 'blocking scan lock'; END IF;
        END $$;
        CREATE EVENT TRIGGER check_scan ON ddl_command_end WHEN TAG IN ('ALTER TABLE','CREATE INDEX') EXECUTE FUNCTION check_scan_lock()`); err != nil {
				t.Fatal(err)
			}
		}
		contributions := strings.HasSuffix(source.Path, "_contribution_members.sql")
		if contributions {
			seedContributionUpgrade(t, conn)
		}
		bounds := strings.HasSuffix(source.Path, "_income_bounds.sql")
		if bounds {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO recurring_incomes(id,space_id,account_id,name,amount,currency,billing_interval,due_on)
 SELECT uuidv7(),space_id,id,'legacy income',10,'EUR','monthly',current_date FROM accounts LIMIT 1`); err != nil {
				t.Fatal(err)
			}
		}
		before := schema(t, conn)
		purchaseShares := strings.HasSuffix(source.Path, "_tax_purchase_shares.sql")
		if purchaseShares {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO tax_marks
				(id, user_id, transaction_id, kind_key, booking_date, amount, currency, counterparty_name)
				SELECT uuidv7(), a.managed_by, t.id, 'work', t.booking_date, -30, t.currency, ''
				FROM transactions t JOIN accounts a ON a.id=t.account_id LIMIT 1`); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_deletion_confirmations.sql") {
			if _, err := conn.ExecContext(t.Context(), `
 CREATE SCHEMA accounts_go;
 CREATE TABLE accounts_go.account_deletions(account_id uuid PRIMARY KEY, requested_at timestamptz NOT NULL,completed_at timestamptz);
 INSERT INTO accounts_go.account_deletions SELECT DISTINCT managed_by,now(),NULL::timestamptz FROM accounts;
 WITH parent AS (
 INSERT INTO contracts(id,space_id,account_id,name,amount,currency,billing_interval,due_on)
 SELECT uuidv7(),space_id,id,'Previous',1,'EUR','monthly',current_date FROM accounts LIMIT 1 RETURNING id,space_id)
 INSERT INTO contract_documents(id,space_id,contract_id,object_key,key_id,name,content_type,size_bytes)
 SELECT uuidv7(),space_id,id,'legacy','legacy','previous','application/pdf',1 FROM parent;`); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, true); err == nil || !strings.Contains(err.Error(), "Finish pending profile deletions") {
				t.Fatalf("upgrade with pending files: %v", err)
			}
			if _, err := conn.ExecContext(t.Context(), `DROP TABLE accounts_go.account_deletions; DROP SCHEMA accounts_go;`); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := provider.ApplyVersion(t.Context(), source.Version, true); err != nil {
			t.Fatalf("up %d: %v", source.Version, err)
		}
		up := schema(t, conn)
		if strings.HasSuffix(source.Path, "_booking_attributions.sql") {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO booking_attributions(transaction_id,space_id,booking_date,account_kind,percent,flow,verified)
				SELECT id,space_id,booking_date,'personal',100,'ordinary',false FROM transactions LIMIT 1`); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "booking history") {
				t.Fatal("expected protection for booking history", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM booking_attributions"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_household_counting.sql") {
			if _, err := conn.ExecContext(t.Context(), "INSERT INTO overview_settings(id,user_id,household_mode) SELECT uuidv7(),id,'contributions' FROM users LIMIT 1"); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE overview_settings SET household_mode='both'"); err == nil {
				t.Fatal("accepted unknown mode")
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "household counting choices") {
				t.Fatal("expected protection for household counting choices", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM overview_settings WHERE household_mode='contributions'"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_overview_open.sql") {
			var open bool
			if err := conn.QueryRowContext(t.Context(), "INSERT INTO overview_settings(id,user_id) SELECT uuidv7(),id FROM users LIMIT 1 RETURNING include_open").Scan(&open); err != nil || !open {
				t.Fatal("open payments must count by default", err)
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE overview_settings SET include_open=false"); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "choice about open payments") {
				t.Fatal("expected protection for the choice about open payments", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM overview_settings"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_account_arrangements.sql") {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO account_arrangement_settings(user_id,revision,settings) SELECT id,1,'{"arrangements":[]}' FROM users LIMIT 1`); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "populated account arrangements") {
				t.Fatal("expected protection for arrangements", err)
			}
			var revision int
			if err := conn.QueryRowContext(t.Context(), "DELETE FROM account_arrangement_settings RETURNING revision").Scan(&revision); err != nil || revision != 1 {
				t.Fatal("lost arrangement", err)
			}
		}
		if bounds {
			if _, err := conn.ExecContext(t.Context(), "UPDATE recurring_incomes SET starts_on='2027-01-02',ends_on='2027-01-01'"); err == nil {
				t.Fatal("accepted reversed bounds")
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE recurring_incomes SET starts_on=current_date WHERE starts_on IS NULL AND ends_on IS NULL"); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "populated income dates") {
				t.Fatal("expected protection for income dates", err)
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE recurring_incomes SET starts_on=NULL"); err != nil {
				t.Fatal(err)
			}
		}
		if contributions {
			checkContributionUpgrade(t, conn)
		}
		if validation {
			if _, err := conn.ExecContext(t.Context(), "DROP EVENT TRIGGER check_scan; DROP FUNCTION check_scan_lock()"); err != nil {
				t.Fatal(err)
			}
		}
		scores := strings.HasSuffix(source.Path, "_category_scores.sql")
		if scores {
			for _, change := range []string{
				"UPDATE transactions SET ai_raw_score=101,ai_score=90", "UPDATE transactions SET ai_raw_score=90,ai_score=91",
				"UPDATE transactions SET ai_score=-1,ai_raw_score=0", "UPDATE transactions SET ai_score=90", "UPDATE transactions SET ai_run_id=uuidv7()",
				"UPDATE transactions SET category_source='ai'", "UPDATE transactions SET ai_corrected=true",
			} {
				if _, err := conn.ExecContext(t.Context(), change); err == nil || !strings.Contains(err.Error(), "check constraint") {
					t.Fatalf("unprotected assignment %s: %v", change, err)
				}
			}
			if _, err := conn.ExecContext(t.Context(), `UPDATE transactions SET category_source='ai',
                ai_raw_score=100, ai_score=95, ai_run_id=uuidv7(), ai_applied_at=now() WHERE category_id IS NOT NULL`); err != nil {
				t.Fatal(err)
			}
		}
		if pending {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO pending_bank_sessions(user_id,bank_application_id,bank_connection_id,session_id,key_id)
 SELECT user_id,bank_application_id,id,session_id,key_id FROM bank_connections WHERE bank_application_id IS NOT NULL`); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "cleanup is outstanding") {
				t.Fatalf("unprotected rollback: %v", err)
			}
			if r, err := conn.ExecContext(t.Context(), "DELETE FROM pending_bank_sessions WHERE session_id='sealed'"); err != nil {
				t.Fatal(err)
			} else if n, err := r.RowsAffected(); err != nil || n == 0 {
				t.Fatal("lost pending consent", err)
			}
		}
		disclosure := strings.HasSuffix(source.Path, "_disclosures.sql")
		if disclosure {
			if _, err := conn.ExecContext(t.Context(), `UPDATE ai_spaces SET disclosure_revision=uuidv7(),disclosure_identity='example';
 UPDATE space_members m SET confirmed_revision=a.disclosure_revision FROM ai_spaces a WHERE m.space_id=a.space_id;
 INSERT INTO conversations(id,user_id) SELECT uuidv7(),id FROM users;
 UPDATE conversations c SET space_id=m.space_id,disclosure_revision=m.confirmed_revision FROM space_members m WHERE m.user_id=c.user_id`); err != nil {
				t.Fatal(err)
			}
		}
		if storage {
			checkModelUsage(t, conn, 123)
			if _, err := conn.ExecContext(t.Context(), `UPDATE ai_operator_totals SET tokens=456; UPDATE ai_subject_totals SET tokens=456`); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_attended_sync.sql") {
			var ok bool
			if err := conn.QueryRowContext(t.Context(), "INSERT INTO sync_runs(id,user_id,bank_connection_id,state) SELECT '01999999-0000-7000-8000-000000000009',user_id,bank_connection_id,'failed' FROM sync_runs RETURNING NOT attended AND request_data IS NULL AND request_key_id IS NULL AND retry_at IS NULL").Scan(&ok); err != nil || !ok {
				t.Fatalf("old insert: %v", err)
			}
			if err := conn.QueryRowContext(t.Context(), "SELECT NOT attended AND request_data IS NULL AND request_key_id IS NULL AND retry_at IS NULL FROM sync_runs WHERE state='queued'").Scan(&ok); err != nil || !ok {
				t.Fatalf("old run: %v", err)
			}
			for _, stmt := range []string{"UPDATE sync_runs SET attended=true,scheduled=true", "UPDATE sync_runs SET attended=true,request_data='x'", "UPDATE sync_runs SET attended=true,request_key_id='x'", "UPDATE sync_runs SET request_data='x',request_key_id='x'"} {
				if _, err := conn.ExecContext(t.Context(), stmt); err == nil {
					t.Error("invalid request accepted")
				}
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE sync_runs SET attended=true,request_data='x',request_key_id='x' WHERE state='queued'"); err != nil {
				t.Fatal(err)
			}
			checkLegacyWorker(t, conn)
		}
		if unreadable {
			checkLink(t, conn, 0)
			if _, err := conn.ExecContext(t.Context(), "UPDATE account_links SET unreadable_entries=-1"); err == nil {
				t.Fatal("negative count accepted")
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE account_links SET unreadable_entries=2"); err != nil {
				t.Fatal(err)
			}
			checkLink(t, conn, 2)
			// An older server inserts links without naming the new column.
			var initial int
			err := conn.QueryRowContext(t.Context(), `
                WITH added AS (
                    INSERT INTO accounts (id,space_id,managed_by,name,kind,currency)
                    SELECT '01999999-0000-7000-8000-000000000008',space_id,managed_by,'second',kind,currency FROM accounts
                    RETURNING id,managed_by
                )
                INSERT INTO account_links (id,user_id,bank_connection_id,account_id,provider_uid)
                SELECT a.id,a.managed_by,c.id,a.id,'second' FROM added a JOIN bank_connections c ON c.user_id=a.managed_by
                RETURNING unreadable_entries`).Scan(&initial)
			if err != nil || initial != 0 {
				t.Fatalf("old link insert: count %d, error %v", initial, err)
			}
		}
		if _, err := conn.ExecContext(t.Context(), rows); err != nil {
			t.Fatalf("insert rows after %d: %v", source.Version, err)
		}
		sql, err := os.ReadFile(filepath.Join("migrations", source.Path))
		if err != nil {
			t.Fatal(err)
		}
		usage := strings.HasSuffix(source.Path, "_remove_space_usage.sql")
		if usage {
			checkSpaceUsageDeletion(t, conn, true)
		}
		if !strings.Contains(string(sql), "-- +goose Down") {
			continue
		}
		if defaults {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), `SELECT name='a' AND kind='current' AND name_overridden AND NOT kind_overridden AND bank_name IS NULL AND bank_kind IS NULL FROM accounts`).Scan(&kept); err != nil || !kept {
				t.Fatalf("bank account before defaults: %v", err)
			}
			for _, statement := range []string{
				"UPDATE accounts SET bank_name=' '", "UPDATE accounts SET bank_name=repeat('a',101)",
				"UPDATE accounts SET bank_kind='unknown'", "UPDATE accounts SET kind='unknown'",
			} {
				if _, err := conn.ExecContext(t.Context(), statement); err == nil {
					t.Error("bad default accepted")
				}
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE accounts SET name='Edited', kind='fixed_term', bank_kind='fixed_term', bank_name='Reserve'"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_category_marks.sql") {
			for _, statement := range []string{"UPDATE categories SET icon='invalid'", "UPDATE categories SET color='invalid'", "UPDATE categories SET icon='cart' WHERE parent_id IS NOT NULL"} {
				if _, err := conn.ExecContext(t.Context(), statement); err == nil {
					t.Fatal("invalid mark accepted")
				}
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE categories SET icon='sun' WHERE parent_id IS NULL"); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "Saved category marks") {
				t.Fatal("unsafe rollback", err)
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE categories SET icon=NULL"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_logos.sql") {
			checkLogos(t, conn)
		}
		if strings.HasSuffix(source.Path, "_additional_bank_balances.sql") {
			const add = "INSERT INTO additional_bank_balances (id,space_id,account_id,as_of,amount,currency) SELECT gen_random_uuid(),space_id,id,current_date,40,'USD' FROM accounts"
			if _, err := conn.ExecContext(t.Context(), add); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.ExecContext(t.Context(), add); err == nil {
				t.Fatal("duplicate balance accepted")
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil {
				t.Fatal("lossy downgrade")
			}
			var kept bool
			if err := conn.QueryRowContext(t.Context(), "SELECT EXISTS (SELECT 1 FROM balance_history WHERE currency='USD' AND amount=40)").Scan(&kept); err != nil || !kept {
				t.Fatal("lost history", err)
			}
			// An older server can replace the original row with an already stored currency.
			const legacy = `INSERT INTO balances(id,space_id,account_id,as_of,currency,amount)
 SELECT gen_random_uuid(),space_id,id,current_date,$1,$2 FROM accounts
 ON CONFLICT(account_id,as_of) DO UPDATE SET currency=excluded.currency,amount=excluded.amount,updated_at=now()`
			for _, unit := range []string{"EUR", "USD"} {
				if _, err := conn.ExecContext(t.Context(), legacy, unit, "42"); err != nil {
					t.Fatal(err)
				}
			}
			if err := conn.QueryRowContext(t.Context(), `SELECT count(*)=1 AND min(amount)=42 FROM balance_history WHERE currency='USD' AND account_id='01999999-0000-7000-8000-000000000004'`).Scan(&kept); err != nil || !kept {
				t.Fatal("legacy update was not resolved", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM additional_bank_balances"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_sparse_bank_data.sql") {
			checkSparseBankData(t, conn, func() error {
				_, err := provider.ApplyVersion(t.Context(), source.Version, false)
				return err
			})
		}
		if strings.HasSuffix(source.Path, "_bank_accesses.sql") {
			for _, test := range []struct{ change, check, restore, reason string }{
				{
					"INSERT INTO bank_applications(id,user_id,provider,application_id,private_key,key_id) SELECT uuidv7(),user_id,provider,'second','k','k' FROM bank_applications WHERE application_id='stub'",
					"SELECT count(*)=2 FROM bank_applications WHERE application_id IN ('stub','second')", "DELETE FROM bank_applications WHERE application_id='second'", "bank_applications_user_id_provider_key",
				},
				{"UPDATE bank_applications SET name='Custom' WHERE application_id='stub'", "SELECT EXISTS(SELECT FROM bank_applications WHERE name='Custom')", "UPDATE bank_applications SET name=DEFAULT WHERE name='Custom'", "custom access names"},
				{
					"UPDATE accounts SET external_id='repeated' WHERE id IN (SELECT id FROM accounts WHERE managed_by=(SELECT managed_by FROM accounts GROUP BY managed_by HAVING count(*)>=2 LIMIT 1) AND external_id IS NULL LIMIT 2)",
					"SELECT count(*)=2 FROM accounts WHERE external_id='repeated'", "UPDATE accounts SET external_id=NULL WHERE external_id='repeated'", "accounts_managed_by_external_id_key",
				},
			} {
				if _, err := conn.ExecContext(t.Context(), test.change); err != nil {
					t.Fatal(err)
				}
				if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), test.reason) {
					t.Fatalf("expected %s, got %v", test.reason, err)
				}
				var kept bool
				if err := conn.QueryRowContext(t.Context(), test.check).Scan(&kept); err != nil || !kept {
					t.Fatal("downgrade lost data", err)
				}
				if _, err := conn.ExecContext(t.Context(), test.restore); err != nil {
					t.Fatal(err)
				}
			}
		}
		if strings.HasSuffix(source.Path, "_enabled_accounts.sql") {
			var id string
			if err := conn.QueryRowContext(t.Context(), "UPDATE accounts SET enabled=false WHERE id=(SELECT min(id::text)::uuid FROM accounts) RETURNING id").Scan(&id); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil {
				t.Fatal("downgrade discarded disabled state")
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE accounts SET enabled=true WHERE id=$1", id); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_parqet_depots.sql") {
			checkDepots(t, conn, func() error {
				_, err := provider.ApplyVersion(t.Context(), source.Version, false)
				return err
			})
		}
		if review {
			checkReview(t, conn)
			if _, err := conn.ExecContext(t.Context(), "INSERT INTO category_rules(id,space_id,category_id,priority,purpose) SELECT uuidv7(),space_id,id,1,'test' FROM categories WHERE key='donations'"); err != nil {
				t.Fatal(err)
			}
		}
		if schedules {
			for _, stmt := range []string{
				"UPDATE contracts SET interval_count=1",
				"UPDATE contracts SET billing_interval='custom',interval_unit='week'",
				"UPDATE contract_rejections SET billing_interval='custom',interval_unit='month',interval_count=0",
				"UPDATE contract_rejections SET billing_interval='custom',interval_unit='day',interval_count=1",
			} {
				if _, err := conn.ExecContext(t.Context(), stmt); err == nil || !strings.Contains(err.Error(), "billing_interval_check") {
					t.Fatal("expected schedule constraint", err)
				}
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE contracts SET billing_interval='custom',interval_unit='week',interval_count=2"); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "billing_interval_check") {
				t.Fatal("expected rollback refusal", err)
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE contracts SET billing_interval='monthly',interval_unit=NULL,interval_count=NULL"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_recurring_income.sql") {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO recurring_incomes(id,space_id,account_id,name,amount,currency,billing_interval,due_on)
 SELECT uuidv7(),space_id,id,'income',10,'EUR','monthly',current_date FROM accounts LIMIT 1`); err != nil {
				t.Fatal(err)
			}
			for _, stmt := range []string{"UPDATE recurring_incomes SET interval_count=1", "UPDATE recurring_incomes SET billing_interval='custom',interval_unit='week',interval_count=0", "UPDATE recurring_incomes SET billing_interval='custom',interval_unit='month',interval_count=1201"} {
				if _, err := conn.ExecContext(t.Context(), stmt); err == nil || !strings.Contains(err.Error(), "check constraint") {
					t.Fatal("expected income schedule constraint", err)
				}
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "while in use") {
				t.Fatal("expected refusal to discard income", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM recurring_incomes"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_interest_tax_settings.sql") {
			checkInterestTaxMigration(t, conn, provider, source.Version)
		}
		if strings.HasSuffix(source.Path, "_exchange_rates.sql") {
			checkExchangeRates(t, conn, provider, source.Version)
		}
		direction := strings.HasSuffix(source.Path, "_rule_direction.sql")
		if direction {
			checkRuleDirection(t, conn, provider, source.Version)
		}
		if strings.HasSuffix(source.Path, "_interest_terms.sql") {
			checkInterestTermsMigration(t, conn, provider, source.Version)
		}
		if strings.HasSuffix(source.Path, "_repayments.sql") {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO repayment_rules(space_id,recipient,payer)
			SELECT id,'shop','Work' FROM spaces WHERE kind='personal' LIMIT 1`); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "Cannot remove repayment records") {
				t.Fatalf("populated repayment rollback: %v", err)
			}
			var kept bool
			if err := conn.QueryRowContext(t.Context(), "DELETE FROM repayment_rules RETURNING recipient='shop' AND payer='Work'").Scan(&kept); err != nil || !kept {
				t.Fatalf("lost repayment rule: %v", err)
			}
		}
		if strings.HasSuffix(source.Path, "_household_people.sql") {
			var space string
			if err := conn.QueryRowContext(t.Context(), `INSERT INTO spaces(id,kind,name)
				VALUES(uuidv7(),'household','test') RETURNING id`).Scan(&space); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.ExecContext(t.Context(), `WITH person AS (
				INSERT INTO household_people(space_id,name) VALUES($1,'test') RETURNING id,space_id)
				INSERT INTO household_person_pictures(space_id,person_id,object_key,key_id,content_type,size_bytes)
				SELECT space_id,id,'files/' || space_id,'test','image/png',1 FROM person`, space); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "downgrade would remove household entries") {
				t.Fatalf("populated household rollback: %v", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM spaces WHERE id=$1", space); err != nil {
				t.Fatal(err)
			}
			var queued bool
			if err := conn.QueryRowContext(t.Context(), "DELETE FROM file_deletions WHERE object_key=$1 RETURNING true", "files/"+space).Scan(&queued); err != nil || !queued {
				t.Fatalf("missing picture cleanup: %v", err)
			}
		}
		if purchaseShares {
			for _, values := range [][2]any{{nil, 1}, {1, nil}, {1, 2}, {1, -1}, {"NaN", 0}} {
				if _, err := conn.ExecContext(t.Context(), "UPDATE tax_marks SET personal=$1, repaid=$2", values[0], values[1]); err == nil {
					t.Fatal("invalid purchase shares accepted")
				}
			}
			if _, err := conn.ExecContext(t.Context(), "UPDATE tax_marks SET personal=15, repaid=5"); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "saved purchase shares") {
				t.Fatalf("populated rollback: %v", err)
			}
			var kept bool
			if err := conn.QueryRowContext(t.Context(), "UPDATE tax_marks SET personal=NULL, repaid=NULL WHERE personal=15 AND repaid=5 RETURNING amount=-30").Scan(&kept); err != nil || !kept {
				t.Fatalf("lost purchase shares: %v", err)
			}
		}
		if strings.HasSuffix(source.Path, "_recipients.sql") {
			if _, err := conn.ExecContext(t.Context(), "INSERT INTO recipient_groups(user_id,name) SELECT id,'example' FROM users LIMIT 1"); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "Cannot discard recipient groups") {
				t.Fatalf("unsafe rollback: %v", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM recipient_groups"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_recurring_choices.sql") {
			if _, err := conn.ExecContext(t.Context(), "INSERT INTO payment_assignments(space_id,transaction_id) SELECT space_id,id FROM transactions LIMIT 1"); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "Cannot discard recurring choices") {
				t.Fatalf("unsafe rollback: %v", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM payment_assignments"); err != nil {
				t.Fatal(err)
			}
		}
		if strings.HasSuffix(source.Path, "_deletion_confirmations.sql") {
			if _, err := conn.ExecContext(t.Context(), `INSERT INTO deletion_confirmations(user_id,document_set) SELECT id,repeat('a',64) FROM users LIMIT 1`); err != nil {
				t.Fatal(err)
			}
			if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err == nil || !strings.Contains(err.Error(), "saved deletion confirmations") {
				t.Fatalf("unsafe rollback: %v", err)
			}
			if _, err := conn.ExecContext(t.Context(), "DELETE FROM deletion_confirmations"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err != nil {
			t.Fatalf("down %d: %v", source.Version, err)
		}
		if scores {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), `SELECT EXISTS(SELECT FROM transactions WHERE category_source IS NULL AND category_id IS NULL AND suggested_category_id IS NOT NULL AND suggestion_source='ai')`).Scan(&kept); err != nil || !kept {
				t.Fatal("lost assignment during rollback", err)
			}
		}
		if usage {
			checkSpaceUsageDeletion(t, conn, false)
		}
		if review {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), "SELECT EXISTS(SELECT FROM category_rules r JOIN categories c ON c.id=r.category_id WHERE c.key='donations')").Scan(&kept); err != nil || !kept {
				t.Fatal("lost new reference", err)
			}
		}
		if diff := cmp.Diff(before, schema(t, conn)); diff != "" {
			t.Errorf("down %d does not restore the schema:\n%s", source.Version, diff)
		}
		if _, err := provider.ApplyVersion(t.Context(), source.Version, true); err != nil {
			t.Fatalf("up again %d: %v", source.Version, err)
		}
		if review {
			checkReview(t, conn)
		}
		if direction {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), "SELECT count(*)>0 AND bool_and(direction='both') AND bool_or(purpose='test') FROM category_rules").Scan(&kept); err != nil || !kept {
				t.Fatal("lost or narrowed a rule", err)
			}
		}
		if schedules {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), `SELECT EXISTS(SELECT FROM contracts WHERE name='legacy' AND billing_interval='monthly') AND EXISTS(SELECT FROM contract_rejections WHERE counterparty_name='legacy' AND billing_interval='yearly')`).Scan(&kept); err != nil || !kept {
				t.Fatal("lost legacy schedules", err)
			}
		}
		if storage {
			checkModelUsage(t, conn, 456)
		}
		if disclosure {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), `SELECT EXISTS (SELECT FROM conversations c JOIN space_members m USING(space_id,user_id) JOIN ai_spaces a USING(space_id)
 WHERE c.disclosure_revision=m.confirmed_revision AND m.confirmed_revision=a.disclosure_revision AND a.disclosure_identity='example' AND NOT a.enabled)`).Scan(&kept); err != nil || !kept {
				t.Fatal("lost disclosure state", err)
			}
		}
		if defaults {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), `SELECT name='Edited' AND kind='other' AND bank_name IS NULL AND bank_kind IS NULL FROM accounts`).Scan(&kept); err != nil || !kept {
				t.Fatalf("downgrade: %v", err)
			}
		}
		if strings.HasSuffix(source.Path, "_logos.sql") {
			// The way down lists the objects of the pictures, and the way up fills the bank in again.
			var due, filled int
			if err := conn.QueryRowContext(t.Context(), `SELECT (SELECT count(*) FROM file_deletions d JOIN accounts a ON d.object_key = 'files/' || a.id),
				(SELECT count(*) FROM accounts WHERE institution_name = 'Bank')`).Scan(&due, &filled); err != nil || due == 0 || filled == 0 {
				t.Fatalf("%d objects due, %d banks: %v", due, filled, err)
			}
		}
		if unreadable {
			checkLink(t, conn, 0)
		}
		if strings.HasSuffix(source.Path, "_attended_sync.sql") {
			var n int
			if err := conn.QueryRowContext(t.Context(), "SELECT count(*) FROM sync_runs WHERE NOT attended AND request_data IS NULL").Scan(&n); err != nil || n != 2 {
				t.Fatalf("lost run: %v", err)
			}
		}
		if usage {
			checkSpaceUsageDeletion(t, conn, true)
		}
		if pending {
			var kept bool
			if err := conn.QueryRowContext(t.Context(), `SELECT EXISTS(SELECT FROM bank_connections c JOIN bank_applications a ON c.bank_application_id=a.id WHERE c.session_id='sealed' AND c.key_id='k' AND a.application_id='stub')`).Scan(&kept); err != nil || !kept {
				t.Fatal("lost bank data", err)
			}
		}
		if diff := cmp.Diff(up, schema(t, conn)); diff != "" {
			t.Errorf("up again %d differs:\n%s", source.Version, diff)
		}
	}
	// A space that existed before the categories has the starting set.
	var categories int
	if err := conn.QueryRowContext(t.Context(), "SELECT count(*) FROM categories").Scan(&categories); err != nil || categories == 0 {
		t.Errorf("categories of an existing space: %d, %v", categories, err)
	}
	// Migrate on a database that is up to date changes nothing.
	if err := db.Migrate(t.Context(), url, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
}

// checkSparseBankData expects the rows that a server before the migration writes, and that down keeps
// a balance whose origin only the new columns tell.
func checkSparseBankData(t *testing.T, conn *sql.DB, down func() error) {
	t.Helper()
	exec := func(stmt string) error {
		_, err := conn.ExecContext(t.Context(), stmt)
		return err
	}
	var old bool
	err := conn.QueryRowContext(t.Context(), `SELECT (SELECT bool_and(title_kind IS NULL AND title_fallback IS NULL) FROM transactions)
 AND (SELECT NOT bool_or(kind_confirmation_needed) FROM accounts) AND (SELECT bool_and(locale IS NULL) FROM bank_connections)
 AND (SELECT count(*) > 0 AND bool_and(fetch_state='waiting' AND balance_currencies='{}') FROM account_links)`).Scan(&old)
	if err != nil || !old {
		t.Fatalf("old rows: %v", err)
	}
	const balance = `INSERT INTO balances (id,space_id,account_id,as_of,amount,currency) SELECT gen_random_uuid(),space_id,id,'2026-01-20',5,'EUR' FROM accounts`
	if err := exec(balance); err != nil {
		t.Fatalf("balance of an older server: %v", err)
	}
	for _, stmt := range []string{
		"UPDATE transactions SET title_kind='gift'", "UPDATE bank_connections SET locale='fr-FR'",
		"UPDATE account_links SET fetch_state='done'", "UPDATE account_links SET balance_currencies=NULL", "UPDATE balances SET source='guess'",
	} {
		if exec(stmt) == nil {
			t.Errorf("accepted %s", stmt)
		}
	}
	for _, source := range []string{"transaction", "manual"} {
		if err := exec("UPDATE balances SET source='" + source + "'"); err != nil {
			t.Fatal(err)
		}
		if err := down(); err == nil {
			t.Fatalf("down lost a balance of the source %s", source)
		}
		var kept bool
		if err := conn.QueryRowContext(t.Context(), "SELECT bool_and(source=$1) FROM balance_history", source).Scan(&kept); err != nil || !kept {
			t.Fatalf("the refused down changed a balance: %v", err)
		}
	}
	if err := exec("UPDATE balances SET source='bank'"); err != nil {
		t.Fatal(err)
	}
}

// A migration that merges late has a lower version than one the database already has.
func TestMigrateAppliesALowerVersionLate(t *testing.T) {
	t.Parallel()
	conn, err := sql.Open("pgx", dbtest.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	logger := slog.New(slog.DiscardHandler)

	files := fstest.MapFS{
		"20260102000000_later.sql": {Data: []byte("-- +goose Up\nCREATE TABLE later (id uuid PRIMARY KEY);\n")},
	}
	if err := db.ApplyMigrations(t.Context(), conn, files, logger); err != nil {
		t.Fatal(err)
	}
	files["20260101000000_earlier.sql"] = &fstest.MapFile{
		Data: []byte("-- +goose Up\nCREATE TABLE earlier (id uuid PRIMARY KEY);\n"),
	}
	if err := db.ApplyMigrations(t.Context(), conn, files, logger); err != nil {
		t.Fatalf("apply the lower version: %v", err)
	}
	var exists bool
	if err := conn.QueryRowContext(t.Context(), "SELECT to_regclass('earlier') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Error("the lower version is not applied")
	}
}

func checkLink(t *testing.T, conn *sql.DB, want int) {
	t.Helper()
	var count int
	err := conn.QueryRowContext(t.Context(), "SELECT unreadable_entries FROM account_links WHERE provider_uid='stub' AND synced_until='2026-12-01'").Scan(&count)
	if err != nil || count != want {
		t.Fatalf("link after migration: count %d, want %d, error %v", count, want, err)
	}
}

// An older instance can still poll the queue and revoke consent during rollout.
func checkLegacyWorker(t *testing.T, conn *sql.DB) {
	t.Helper()
	ctx := t.Context()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	const claim = "SELECT id::uuid, user_id::uuid FROM cashflut_claim_sync_run($1::integer)"
	var id, user string
	if err := tx.QueryRowContext(ctx, claim, 60).Scan(&id, &user); err != sql.ErrNoRows {
		t.Fatalf("legacy worker could claim a manual run or query failed: %v", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT id,user_id FROM cashflut_claim_sync_run(60,true)").Scan(&id, &user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE sync_runs SET lease_expires_at=now()-interval '1 minute' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, claim, 60).Scan(&id, &user); err != sql.ErrNoRows {
		t.Fatalf("legacy worker could reclaim a manual run or query failed: %v", err)
	}
	const cancel = `UPDATE sync_runs
SET state = 'failed', error_code = $1, lease_expires_at = NULL, finished_at = now(), updated_at = now()
WHERE user_id = $2 AND bank_connection_id = $3 AND state = 'running'`
	if _, err := tx.ExecContext(ctx, cancel, "revoked", user, "01999999-0000-7000-8000-000000000005"); err != nil {
		t.Fatal(err)
	}
	var clean bool
	if err := tx.QueryRowContext(ctx, "SELECT attended AND state='failed' AND request_data IS NULL AND request_key_id IS NULL FROM sync_runs WHERE id=$1", id).Scan(&clean); err != nil || !clean {
		t.Fatalf("legacy cancellation did not clear the manual request: %v", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE sync_runs SET attended=false,state='queued' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, claim, 60).Scan(&id, &user); err != nil {
		t.Fatalf("legacy worker cannot claim unattended work: %v", err)
	}
}

func checkModelUsage(t *testing.T, conn *sql.DB, want int) {
	t.Helper()
	var ok bool
	err := conn.QueryRowContext(t.Context(), `SELECT count(*)=1 AND bool_and(s.tokens=$1 AND o.tokens=$1 AND s.source='operator')
 FROM ai_operator_totals o JOIN ai_subject_totals s USING(day) JOIN ai_spaces a ON a.space_id::text=s.subject_id AND a.used_on=o.day`, want).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("wrong model usage after migration", err)
	}
}

// checkDepots fills the tables of the depots, tries what they refuse and leaves them empty.
func checkDepots(t *testing.T, conn *sql.DB, down func() error) {
	t.Helper()
	const account, link = "01999999-0000-7000-8000-000000000004", "01999999-0000-7000-8000-000000000021"
	run := func(statement string) error {
		_, err := conn.ExecContext(t.Context(), statement)
		return err
	}
	amount := func(day string) string {
		t.Helper()
		var out string
		if err := conn.QueryRowContext(t.Context(), `SELECT COALESCE((SELECT amount::text FROM cashflut_account_value($1, 'EUR', $2::date)), '')`, account, day).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSuffix(out, ".0000")
	}
	for _, statement := range []string{
		`DELETE FROM balances`,
		// What an older server writes still counts.
		`INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) SELECT gen_random_uuid(), space_id, id, '2026-01-05', 7, 'EUR' FROM accounts WHERE id = '` + account + `'`,
		`INSERT INTO depot_connections (id, user_id, provider, client_id) SELECT '01999999-0000-7000-8000-000000000020', id, 'parqet', 'c' FROM users`,
		`INSERT INTO depot_links (id, space_id, account_id, kind, currency, started_at) SELECT '` + link + `', space_id, id, 'clearing', 'EUR', '2026-01-10T12:00:00Z' FROM accounts WHERE id = '` + account + `'`,
		`INSERT INTO depot_valuations (id, space_id, account_id, link_id, as_of, currency, availability, amount, fetched_at)
			SELECT gen_random_uuid(), space_id, id, '` + link + `', d.day::date, 'EUR', d.state, d.amount, now() FROM accounts,
			(VALUES ('2026-01-10', 'complete', 10), ('2026-01-12', 'complete', 12), ('2026-01-13', 'incomplete', NULL)) d (day, state, amount) WHERE id = '` + account + `'`,
	} {
		if err := run(statement); err != nil {
			t.Fatal(err)
		}
	}
	for day, want := range map[string]string{"2026-01-04": "", "2026-01-09": "7", "2026-01-10": "10", "2026-01-11": "10", "2026-01-12": "12", "2026-02-01": "12"} {
		if got := amount(day); got != want {
			t.Errorf("value of %s: %s, want %s", day, got, want)
		}
	}
	for name, statement := range map[string]string{ //nolint:gosec // The words name columns, not secrets.
		"a second active link":      `INSERT INTO depot_links (id, space_id, account_id, kind, currency, started_at) SELECT gen_random_uuid(), space_id, account_id, kind, currency, started_at FROM depot_links`,
		"an end before the start":   `UPDATE depot_links SET ended_at = started_at - interval '1 day'`,
		"a second snapshot":         `INSERT INTO depot_valuations (id, space_id, account_id, link_id, as_of, currency, availability, fetched_at) SELECT gen_random_uuid(), space_id, account_id, link_id, as_of, currency, 'incomplete', now() FROM depot_valuations`,
		"a sum of a part":           `UPDATE depot_valuations SET amount = 1`,
		"a snapshot without a sum":  `UPDATE depot_valuations SET amount = NULL`,
		"an unknown state":          `UPDATE depot_connections SET state = 'x'`,
		"active without tokens":     `UPDATE depot_connections SET state = 'active'`,
		"tokens without a key":      `UPDATE depot_connections SET tokens = 't'`,
		"half a consent":            `UPDATE depot_connections SET auth_state_hash = 'h'`,
		"half a lease":              `UPDATE depot_connections SET lease_expires_at = now()`,
		"removed with its tokens":   `UPDATE depot_connections SET state = 'disconnected', deleted_at = now(), tokens = 't', tokens_key_id = 'k'`,
		"a mapping without a link":  `INSERT INTO depot_mappings (id, user_id, connection_id, link_id, provider, portfolio_id, part_id) SELECT gen_random_uuid(), user_id, id, gen_random_uuid(), 'parqet', 'p', 'p' FROM depot_connections`,
		"no currency for the value": `UPDATE depot_valuations SET currency = 'XXX'`,
	} {
		if run(statement) == nil {
			t.Errorf("%s is accepted", name)
		}
	}
	if down() == nil {
		t.Fatal("the downgrade drops depots")
	}
	if got := amount("2026-01-12"); got != "12" {
		t.Errorf("after the refused downgrade: %s", got)
	}
	// After the end of the link the last value stands until a later balance.
	if err := run(`UPDATE depot_links SET ended_at = '2026-01-14T12:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	if got := amount("2026-01-20"); got != "12" {
		t.Errorf("after the end: %s", got)
	}
	if err := run(`UPDATE balances SET as_of = '2026-01-15'`); err != nil {
		t.Fatal(err)
	}
	if got := amount("2026-01-20"); got != "7" {
		t.Errorf("after a later balance: %s", got)
	}
	for _, statement := range []string{`DELETE FROM balances`, `DELETE FROM depot_links`, `DELETE FROM depot_connections`} {
		if err := run(statement); err != nil {
			t.Fatal(err)
		}
	}
	var left int
	if err := conn.QueryRowContext(t.Context(), "SELECT count(*) FROM depot_valuations").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d snapshots left, %v", left, err)
	}
}

func checkInterestTermsMigration(t *testing.T, conn *sql.DB, provider *goose.Provider, version int64) {
	t.Helper()
	// Valid savings and fixed_term rows.
	for _, stmt := range []string{
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout)
		 SELECT gen_random_uuid(), space_id, id, 'savings', '2027-01-01', 2.0, 'monthly' FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on, amount_limit, base_rate)
		 SELECT gen_random_uuid(), space_id, id, 'savings', '2027-06-01', 3.5, 'quarterly', '2027-06-01', 50000, 1.0 FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on)
		 SELECT gen_random_uuid(), space_id, id, 'fixed_term', '2027-01-01', 3.0, 'at_end', '2028-01-01' FROM accounts LIMIT 1`,
	} {
		if _, err := conn.ExecContext(t.Context(), stmt); err != nil {
			t.Fatalf("valid interest term rejected (%s): %v", stmt, err)
		}
	}
	// Invalid rows per kind.
	for _, stmt := range []string{
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout)
		 SELECT gen_random_uuid(), space_id, id, 'savings', '2028-01-01', 2.0, 'at_end' FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on)
		 SELECT gen_random_uuid(), space_id, id, 'savings', '2028-02-01', 2.0, 'monthly', '2028-01-31' FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, base_rate)
		 SELECT gen_random_uuid(), space_id, id, 'savings', '2028-03-01', 2.0, 'monthly', 1.0 FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, amount_limit)
		 SELECT gen_random_uuid(), space_id, id, 'savings', '2028-04-01', 2.0, 'monthly', 0 FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout)
		 SELECT gen_random_uuid(), space_id, id, 'fixed_term', '2028-01-01', 3.0, 'yearly' FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on)
		 SELECT gen_random_uuid(), space_id, id, 'fixed_term', '2028-01-01', 3.0, 'yearly', '2028-01-01' FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on)
		 SELECT gen_random_uuid(), space_id, id, 'fixed_term', '2028-01-01', 3.0, 'monthly', '2029-01-01' FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on, amount_limit)
		 SELECT gen_random_uuid(), space_id, id, 'fixed_term', '2028-01-01', 3.0, 'at_end', '2029-01-01', 1000 FROM accounts LIMIT 1`,
		`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on, base_rate)
		 SELECT gen_random_uuid(), space_id, id, 'fixed_term', '2028-01-01', 3.0, 'at_end', '2029-01-01', 1.0 FROM accounts LIMIT 1`,
	} {
		if _, err := conn.ExecContext(t.Context(), stmt); err == nil {
			t.Errorf("invalid interest term accepted: %s", stmt)
		}
	}
	// New notification marks are accepted, and down is refused while interest_terms has rows.
	for _, kind := range []string{"deposit_ending", "offer_ending"} {
		if _, err := conn.ExecContext(t.Context(), `INSERT INTO notification_marks (id, user_id, kind, subject)
			SELECT gen_random_uuid(), id, $1, 'sub' FROM users LIMIT 1`, kind); err != nil {
			t.Fatalf("notification mark %s rejected: %v", kind, err)
		}
	}
	if _, err := provider.ApplyVersion(t.Context(), version, false); err == nil {
		t.Fatal("down migration succeeded while interest_terms had rows")
	}
	if _, err := conn.ExecContext(t.Context(), "DELETE FROM interest_terms"); err != nil {
		t.Fatal(err)
	}
}

func checkSpaceUsageDeletion(t *testing.T, conn *sql.DB, removed bool) {
	t.Helper()
	ctx := t.Context()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
 INSERT INTO spaces(id,name,kind) VALUES ('01999999-0000-7000-8000-000000000099','test','household');
 INSERT INTO ai_subject_totals(subject_id,source,day,tokens) VALUES
 ('01999999-0000-7000-8000-000000000099','own',current_date,5),('survivor','own',current_date,6);
 INSERT INTO ai_reservations(subject_id,source,day,estimate) VALUES
 ('01999999-0000-7000-8000-000000000099','own',current_date,5),('survivor','own',current_date,6);
 DELETE FROM spaces WHERE id='01999999-0000-7000-8000-000000000099'`)
	if err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = tx.QueryRowContext(ctx, `SELECT
 (NOT EXISTS(SELECT FROM ai_subject_totals WHERE subject_id='01999999-0000-7000-8000-000000000099'))=$1 AND
 (NOT EXISTS(SELECT FROM ai_reservations WHERE subject_id='01999999-0000-7000-8000-000000000099'))=$1 AND
 EXISTS(SELECT FROM ai_subject_totals WHERE subject_id='survivor' AND tokens=6) AND
 EXISTS(SELECT FROM ai_reservations WHERE subject_id='survivor' AND estimate=6) AND
 NOT has_function_privilege('cashflut_app','cashflut_remove_model()','EXECUTE')`, removed).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("space usage cleanup or privileges, expected removal %t: %v", removed, err)
	}
}

func prepareReview(t *testing.T, conn *sql.DB) {
	t.Helper()
	_, err := conn.ExecContext(t.Context(), `
UPDATE categories SET name='Daily' WHERE key='living';
INSERT INTO categories(id,space_id,parent_id,kind,name)
 SELECT uuidv7(),space_id,id,'spending',E'\tpArKeN ' FROM categories WHERE key='mobility';
INSERT INTO categories(id,space_id,kind,name)
 SELECT uuidv7(),id,'spending','Digitales' FROM spaces;
INSERT INTO categories(id,space_id,parent_id,kind,name)
 SELECT uuidv7(),space_id,id,'spending','AI SERVICES' FROM categories WHERE name='Digitales';
INSERT INTO categories(id,space_id,kind,name)
 SELECT uuidv7(),id,'income','Donations' FROM spaces;
INSERT INTO categories(id,space_id,kind,name)
 SELECT uuidv7(),id,'spending','Food delivery' FROM spaces;
INSERT INTO categories(id,space_id,kind,name)
 SELECT uuidv7(),s.id,'spending','extra' FROM spaces s, generate_series(1,200);
UPDATE transactions t SET category_id=c.id,category_source='manual' FROM categories c WHERE c.space_id=t.space_id AND c.key='gifts';
INSERT INTO budgets(id,space_id,category_id,period,currency)
 SELECT uuidv7(),space_id,id,'monthly','EUR' FROM categories WHERE key='gifts';
INSERT INTO category_rules(id,space_id,category_id,priority,purpose)
 SELECT uuidv7(),space_id,id,2,'gift' FROM categories WHERE key='gifts';
CREATE TEMP TABLE previous_categories AS SELECT c.* FROM categories c;
INSERT INTO spaces(id,kind,name) VALUES(uuidv7(),'household','old');
INSERT INTO categories(id,space_id,kind,name,position)
 SELECT uuidv7(),id,'spending','MOBILITÄT',44 FROM spaces WHERE kind='household';
`)
	if err != nil {
		t.Fatal(err)
	}
}

func checkReview(t *testing.T, conn *sql.DB) {
	t.Helper()
	var ok bool
	err := conn.QueryRowContext(t.Context(), `
SELECT NOT EXISTS (TABLE previous_categories EXCEPT TABLE categories)
 AND EXISTS (SELECT FROM transactions t JOIN previous_categories c ON c.id=t.category_id
 JOIN budgets b ON b.category_id=c.id JOIN category_rules r ON r.category_id=c.id
 JOIN spaces s ON s.id=t.space_id WHERE t.category_source='manual' AND c.key='gifts' AND s.category_review_before IS NOT NULL)
 AND EXISTS (SELECT FROM categories c JOIN categories p ON c.parent_id=p.id WHERE p.name='Digitales' AND c.key='digital.apps_and_software')
 AND EXISTS (SELECT FROM categories c JOIN categories p ON c.parent_id=p.id WHERE p.name='Daily' AND c.key='living.food_delivery')
 AND (SELECT count(*) FROM categories c JOIN spaces s ON s.id=c.space_id WHERE s.kind='household')=9
 AND EXISTS (SELECT FROM categories c JOIN categories p ON c.parent_id=p.id WHERE p.name='MOBILITÄT' AND c.key='mobility.parking' AND c.position<>44)
 AND NOT EXISTS (SELECT FROM categories c JOIN spaces s ON s.id=c.space_id WHERE s.kind='household' AND c.key LIKE 'living%')
 AND (SELECT count(*) FROM categories c JOIN spaces s ON s.id=c.space_id WHERE s.kind='personal')=(SELECT count(*)+6 FROM previous_categories)
 AND NOT EXISTS (SELECT FROM categories c JOIN spaces s ON s.id=c.space_id WHERE s.kind='personal' AND c.key='mobility.parking')`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("category upgrade", err)
	}
}

func checkInterestTaxMigration(t *testing.T, conn *sql.DB, provider *goose.Provider, version int64) {
	t.Helper()
	const insert = `INSERT INTO interest_tax_settings(id,space_id,rate,annual_allowance,remaining_allowance,remaining_year) SELECT gen_random_uuid(),id,$1,$2,$3,$4 FROM spaces ORDER BY id LIMIT 1`
	for _, values := range [][]any{{-1, 1, 1, 2026}, {101, 1, 1, 2026}, {1, "NaN", 1, 2026}, {1, 1, 2, 2026}, {1, 1, -1, 2026}, {1, 1, 0, 0}, {1, 1, 0, 10000}} {
		if _, err := conn.ExecContext(t.Context(), insert, values...); err == nil {
			t.Fatal("invalid settings accepted")
		}
	}
	if _, err := conn.ExecContext(t.Context(), insert, 100, 0, 0, 2026); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), insert, 0, 0, 0, 2026); err == nil {
		t.Fatal("duplicate settings accepted")
	}
	if _, err := provider.ApplyVersion(t.Context(), version, false); err == nil || !strings.Contains(err.Error(), "Cannot remove interest tax settings") {
		t.Fatal("expected populated rollback refusal", err)
	}
	if _, err := conn.ExecContext(t.Context(), "DELETE FROM interest_tax_settings"); err != nil {
		t.Fatal(err)
	}
}

func seedContributionUpgrade(t *testing.T, conn *sql.DB) {
	t.Helper()
	_, err := conn.ExecContext(t.Context(), `
 INSERT INTO users(id,issuer,subject,email) VALUES(uuidv7(),'i','other','other@example.com');
 INSERT INTO spaces(id,kind,name) VALUES(uuidv7(),'household','upgrade'),(uuidv7(),'personal','other');
 SELECT cashflut_add_default_categories(id,kind) FROM spaces WHERE name='upgrade';
 INSERT INTO space_members(id,space_id,kind,user_id)
 SELECT uuidv7(),s.id,s.kind,u.id FROM spaces s CROSS JOIN users u
 WHERE (s.name='upgrade' AND u.subject IN ('s','other')) OR (s.name='other' AND u.subject='other');
 INSERT INTO accounts(id,space_id,managed_by,name,kind,currency,iban)
 SELECT uuidv7(),m.space_id,m.user_id,'legacy','current','EUR',v.iban
 FROM space_members m JOIN users u ON u.id=m.user_id
 CROSS JOIN (VALUES('shared'),('unique')) v(iban)
 WHERE m.kind='personal' AND (u.subject='s' OR (u.subject='other' AND v.iban='shared'));
 INSERT INTO accounts(id,space_id,managed_by,name,kind,currency)
 SELECT uuidv7(),s.id,u.id,'joint','current','EUR' FROM spaces s CROSS JOIN users u WHERE s.name='upgrade' AND u.subject='s';
 INSERT INTO account_shares(id,space_id,account_id,user_id,percent)
 SELECT uuidv7(),space_id,id,managed_by,100 FROM accounts WHERE name='joint';
 INSERT INTO transactions(id,space_id,account_id,source_key,booking_date,amount,currency,raw_payload,key_id,counterparty_iban,category_source,category_id)
 SELECT uuidv7(),a.space_id,a.id,v.k,current_date,100,'EUR','r','k',v.iban,v.src,c.id
 FROM accounts a JOIN categories c ON a.space_id=c.space_id AND c.key='contributions'
 CROSS JOIN (VALUES('ambiguous','shared','transfer'),('single','unique','transfer'),('explicit','shared','manual'),('chosen','shared','rule')) v(k,iban,src)
 WHERE a.name='joint';`)
	if err != nil {
		t.Fatal(err)
	}
}

func checkContributionUpgrade(t *testing.T, conn *sql.DB) {
	t.Helper()
	var ok bool
	err := conn.QueryRowContext(t.Context(), `SELECT count(*)=4 AND count(v.transaction_id)=1 AND bool_and(
 CASE t.source_key WHEN 'ambiguous' THEN t.category_id IS NULL AND t.category_source IS NULL AND v.adjusted=100
 ELSE c.key='contributions' AND t.category_source=CASE t.source_key WHEN 'single' THEN 'transfer' WHEN 'explicit' THEN 'manual' ELSE 'rule' END AND v.transaction_id IS NULL END IS TRUE)
 FROM transactions t JOIN accounts a ON a.id=t.account_id
 LEFT JOIN categories c ON c.id=t.category_id
 LEFT JOIN counted_transactions v ON v.transaction_id=t.id AND v.view='person'
 WHERE a.name='joint'`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("wrong contribution categories or personal figures after upgrade: %v", err)
	}
}

func checkExchangeRates(t *testing.T, conn *sql.DB, provider *goose.Provider, version int64) {
	t.Helper()
	ctx := t.Context()
	const insert = "INSERT INTO exchange_rates(currency,rate_date,units_per_eur) VALUES ($1,$2,$3)"
	for _, row := range [][]any{{"EUR", "2026-03-01", "1"}, {"usd", "2026-03-01", "1"}, {"USD", "infinity", "1"}, {"USD", "2026-03-01", "0"}, {"USD", "2026-03-01", "NaN"}, {"USD", "2026-03-01", "Infinity"}} {
		if _, err := conn.ExecContext(ctx, insert, row...); err == nil || !strings.Contains(err.Error(), "check constraint") {
			t.Fatal("expected invalid rate refusal", err)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, insert, "USD", "2026-03-01", "1.25"); err != nil {
		t.Fatal(err)
	}
	rollback := make(chan error, 1)
	go func() {
		_, err := provider.ApplyVersion(ctx, version, false)
		rollback <- err
	}()
	for {
		var waiting bool
		if err := tx.QueryRowContext(ctx, `
 SELECT EXISTS (SELECT FROM pg_locks WHERE relation='exchange_rates'::regclass
 AND mode='AccessExclusiveLock' AND NOT granted)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-rollback:
			t.Fatal("rollback finished before the first import committed", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-rollback; err == nil || !strings.Contains(err.Error(), "Cannot remove exchange rate history") {
		t.Fatal("expected rollback refusal", err)
	}
	var ok bool
	if err := conn.QueryRowContext(ctx, `
 SELECT cashflut_eur(-0.005,'EUR',current_date)=-0.01
 AND cashflut_eur(-45,'USD','2026-03-01')+cashflut_eur(5,'USD','2026-03-03')=-32
 AND cashflut_eur(125,'USD','2026-03-01')=100
 AND cashflut_eur(0,'USD','2026-02-28') IS NULL
 AND cashflut_eur(1,'XXX',current_date) IS NULL
 AND NOT has_table_privilege('cashflut_app','exchange_rates','DELETE')
 AND NOT has_column_privilege('cashflut_app','exchange_rates','units_per_eur','UPDATE')
 AND NOT has_table_privilege('cashflut_accounts','exchange_rates','SELECT')`).Scan(&ok); err != nil || !ok {
		t.Fatal("invalid valuation or grants", err)
	}
	if _, err := conn.ExecContext(ctx, "DELETE FROM exchange_rates"); err != nil {
		t.Fatal(err)
	}
}

// checkRuleDirection expects that the rules from before the migration take both directions, and that
// each view which looks up the person of a rule respects the direction.
func checkRuleDirection(t *testing.T, conn *sql.DB, provider *goose.Provider, version int64) {
	t.Helper()
	ctx := t.Context()
	var legacy bool
	if err := conn.QueryRowContext(ctx, "SELECT count(*)>0 AND bool_and(direction='both') FROM category_rules WHERE purpose='test'").Scan(&legacy); err != nil || !legacy {
		t.Fatal("wrong direction of an earlier rule", err)
	}
	// An older server names no direction.
	if _, err := conn.ExecContext(ctx, `
 WITH s AS (SELECT id FROM spaces WHERE name='upgrade'), p AS (
  INSERT INTO household_people(space_id,name) SELECT id,'direction' FROM s RETURNING id,space_id)
 INSERT INTO category_rules(id,space_id,category_id,person_id,priority,purpose)
 SELECT uuidv7(),p.space_id,c.id,p.id,1,'direction' FROM p JOIN categories c ON c.space_id=p.space_id AND c.key='contributions';
 INSERT INTO transactions(id,space_id,account_id,source_key,booking_date,amount,currency,raw_payload,key_id,purpose,category_id,category_source)
 SELECT uuidv7(),a.space_id,a.id,'direction'||v.amount,current_date,v.amount,'EUR','r','k','direction',c.id,'manual'
 FROM accounts a JOIN categories c ON c.space_id=a.space_id AND c.key='contributions' CROSS JOIN (VALUES(-5),(0),(5)) v(amount) WHERE a.name='joint';`); err != nil {
		t.Fatal(err)
	}
	matched := func(want string) {
		t.Helper()
		var got string
		if err := conn.QueryRowContext(ctx, `SELECT coalesce(string_agg(t.amount::int::text, ',' ORDER BY t.amount),'')
 FROM contribution_matches m JOIN transactions t ON t.id=m.transaction_id JOIN household_people p ON p.id=m.person_id WHERE p.name='direction'`).Scan(&got); err != nil || got != want {
			t.Fatalf("matched %q, want %q: %v", got, want, err)
		}
	}
	matched("-5,0,5")
	for _, value := range []any{"", "spending", nil} {
		if _, err := conn.ExecContext(ctx, "UPDATE category_rules SET direction=$1", value); err == nil || !strings.Contains(err.Error(), "constraint") {
			t.Fatalf("direction %v: %v", value, err)
		}
	}
	for _, step := range []struct{ direction, matched string }{{"cost", "-5"}, {"income", "5"}} {
		if _, err := conn.ExecContext(ctx, "UPDATE category_rules SET direction=$1 WHERE purpose='direction'", step.direction); err != nil {
			t.Fatal(err)
		}
		matched(step.matched)
		if _, err := provider.ApplyVersion(ctx, version, false); err == nil || !strings.Contains(err.Error(), "downgrade would widen rules") {
			t.Fatal("expected protection for a restricted rule", err)
		}
		matched(step.matched)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE category_rules SET direction='both'`); err != nil {
		t.Fatal(err)
	}
	matched("-5,0,5")
}
