// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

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
		before := schema(t, conn)
		if _, err := provider.ApplyVersion(t.Context(), source.Version, true); err != nil {
			t.Fatalf("up %d: %v", source.Version, err)
		}
		up := schema(t, conn)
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
		if _, err := provider.ApplyVersion(t.Context(), source.Version, false); err != nil {
			t.Fatalf("down %d: %v", source.Version, err)
		}
		if diff := cmp.Diff(before, schema(t, conn)); diff != "" {
			t.Errorf("down %d does not restore the schema:\n%s", source.Version, diff)
		}
		if _, err := provider.ApplyVersion(t.Context(), source.Version, true); err != nil {
			t.Fatalf("up again %d: %v", source.Version, err)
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
		if unreadable {
			checkLink(t, conn, 0)
		}
		if strings.HasSuffix(source.Path, "_attended_sync.sql") {
			var n int
			if err := conn.QueryRowContext(t.Context(), "SELECT count(*) FROM sync_runs WHERE NOT attended AND request_data IS NULL").Scan(&n); err != nil || n != 2 {
				t.Fatalf("lost run: %v", err)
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
