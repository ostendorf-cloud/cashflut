// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

var quiet = slog.New(slog.DiscardHandler)

// lines reads one text per row.
func lines(t *testing.T, pool *pgxpool.Pool, sql string) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), sql)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func number(t *testing.T, pool *pgxpool.Pool, sql string) (n int) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// before is a person of the version before accounts-go, whose sign-in wrote such rows.
type before struct {
	id                           uuid.UUID
	issuer, subject, email, name string
	created                      time.Time
}

func (b before) insert(t *testing.T, owner *pgxpool.Pool) before {
	t.Helper()
	if b.id == uuid.Nil {
		b.id = uuid.Must(uuid.NewV7())
	}
	if b.issuer == "" {
		b.issuer = "https://id.example.com"
	}
	if b.subject == "" {
		b.subject = b.id.String()
	}
	b.created = time.Date(2026, 3, 1, 10, 0, 0, 123456000, time.UTC)
	exec(t, owner, `INSERT INTO users (id, issuer, subject, email, name, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		b.id, b.issuer, b.subject, b.email, b.name, b.created, b.created.Add(time.Hour))
	return b
}

const accountState = `SELECT row_to_json(x)::text FROM (
	SELECT a.id, a.email, a.email_key, a.password_hash, a.email_verified_at, a.created_at, a.updated_at,
	       i.issuer, i.subject, i.created_at AS linked_at, p.display_name, p.picture, p.picture_version,
	       p.created_at AS profile_created_at, p.updated_at AS profile_updated_at
	FROM accounts_go.accounts a LEFT JOIN accounts_go.oidc_identities i ON i.account_id = a.id
	LEFT JOIN accounts_go.account_profiles p ON p.account_id = a.id ORDER BY a.id, i.subject) x`

func TestImportKeepsEverybody(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner := connect(t, url)
	app, accountPool := connect(t, dbtest.AppURL(t, url)), connect(t, dbtest.AccountsURL(t, url))
	if err := db.RequireImport(t.Context(), app, accountPool); err != nil {
		t.Fatalf("an empty installation needs no import: %v", err)
	}
	anna := before{email: "Anna@Example.com", name: "  Anna A. "}.insert(t, owner)
	// Nobody may sign in with this address any more, and the name was never checked.
	ben := before{email: "gone@example.org", name: strings.Repeat("n", 101)}.insert(t, owner)
	exec(t, owner, `INSERT INTO web_sessions (id, token_hash, user_id, expires_at) VALUES (gen_random_uuid(), '\x01', $1, now() + interval '1 day')`, anna.id)
	users := lines(t, owner, "SELECT row_to_json(u)::text FROM users u ORDER BY id")
	if err := db.RequireImport(t.Context(), app, accountPool); err == nil || !strings.Contains(err.Error(), "2 people") {
		t.Errorf("the server starts without the import: %v", err)
	}

	report, err := db.ImportAccounts(t.Context(), url, quiet)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(db.ImportReport{Pending: 2, Named: 1}, report); diff != "" {
		t.Error(diff)
	}
	if err := db.RequireImport(t.Context(), app, accountPool); err != nil {
		t.Error(err)
	}
	for _, want := range []struct {
		before
		key  string
		name *string
	}{{anna, "anna@example.com", new("Anna A.")}, {ben, "gone@example.org", nil}} {
		var email, key, issuer, subject string
		var created, updated, linked time.Time
		var bare bool
		var name *string
		err := owner.QueryRow(t.Context(), `SELECT a.email, a.email_key, a.created_at, a.updated_at, a.password_hash IS NULL AND a.email_verified_at IS NULL,
			i.issuer, i.subject, i.created_at, (SELECT display_name FROM accounts_go.account_profiles WHERE account_id = a.id)
			FROM accounts_go.accounts a JOIN accounts_go.oidc_identities i ON i.account_id = a.id WHERE a.id = $1`, want.id).
			Scan(&email, &key, &created, &updated, &bare, &issuer, &subject, &linked, &name)
		if err != nil {
			t.Fatal(err)
		}
		if email != want.email || key != want.key || !bare || issuer != want.issuer || subject != want.subject ||
			!created.Equal(want.created) || !linked.Equal(want.created) || !updated.Equal(want.created.Add(time.Hour)) || !cmp.Equal(name, want.name) {
			t.Errorf("%s became %s %s %s %s %v %v %v %v", want.email, email, key, issuer, subject, created, updated, linked, name)
		}
	}
	if n := number(t, owner, "SELECT count(*) FROM accounts_go.oidc_identity_emails"); n != 0 {
		t.Errorf("%d addresses of identities are invented", n)
	}
	if diff := cmp.Diff(users, lines(t, owner, "SELECT row_to_json(u)::text FROM users u ORDER BY id")); diff != "" {
		t.Error(diff)
	}
	if n := number(t, owner, "SELECT count(*) FROM web_sessions"); n != 1 {
		t.Error("the import touched the old sessions")
	}

	// A second run repeats nothing.
	state := lines(t, owner, accountState)
	if report, err = db.ImportAccounts(t.Context(), url, quiet); err != nil || report.Pending != 0 {
		t.Errorf("the second import: %+v, %v", report, err)
	}
	if diff := cmp.Diff(state, lines(t, owner, accountState)); diff != "" {
		t.Error(diff)
	}
	// Nor does it undo what people changed, or bring somebody back.
	exec(t, owner, "UPDATE accounts_go.account_profiles SET display_name = NULL WHERE account_id = $1", anna.id)
	exec(t, owner, "DELETE FROM accounts_go.oidc_identities WHERE account_id = $1", anna.id)
	exec(t, owner, "DELETE FROM accounts_go.oidc_identities WHERE account_id = $1", ben.id)
	exec(t, owner, "DELETE FROM accounts_go.accounts WHERE id = $1", ben.id)
	exec(t, owner, "INSERT INTO accounts_go.account_deletions (account_id, requested_at) VALUES ($1, now())", ben.id)
	state = lines(t, owner, accountState)
	if report, err = db.ImportAccounts(t.Context(), url, quiet); err != nil || report.Pending != 0 {
		t.Errorf("the import after changes: %+v, %v", report, err)
	}
	if diff := cmp.Diff(state, lines(t, owner, accountState)); diff != "" {
		t.Error(diff)
	}
	if err := db.RequireImport(t.Context(), app, accountPool); err != nil {
		t.Errorf("an open deletion stops the start: %v", err)
	}
}

func TestImportStopsAtAConflict(t *testing.T) {
	t.Parallel()
	account := func(t *testing.T, owner *pgxpool.Pool, id uuid.UUID, email string) {
		exec(t, owner, `INSERT INTO accounts_go.accounts (id, email, email_key, created_at, updated_at) VALUES ($1, $2, $2, now(), now())`, id, email)
	}
	for name, tc := range map[string]struct {
		prepare func(*testing.T, *pgxpool.Pool)
		want    db.ImportReport
	}{
		"two people with one address": {func(t *testing.T, owner *pgxpool.Pool) {
			before{email: "x@example.com"}.insert(t, owner)
			before{email: "X@example.com"}.insert(t, owner)
		}, db.ImportReport{Pending: 3, Named: 1, DuplicateAddresses: 1}},
		"an address that is none": {func(t *testing.T, owner *pgxpool.Pool) {
			before{email: "nobody"}.insert(t, owner)
			before{email: ""}.insert(t, owner)
		}, db.ImportReport{Pending: 3, Named: 1, InvalidAddresses: 2}},
		"an address with an account": {func(t *testing.T, owner *pgxpool.Pool) {
			before{email: "x@example.com"}.insert(t, owner)
			account(t, owner, uuid.New(), "x@example.com")
		}, db.ImportReport{Pending: 2, Named: 1, DuplicateAddresses: 1}},
		"an identity with an account": {func(t *testing.T, owner *pgxpool.Pool) {
			p := before{email: "x@example.com"}.insert(t, owner)
			other := uuid.New()
			account(t, owner, other, "y@example.com")
			exec(t, owner, "INSERT INTO accounts_go.oidc_identities (issuer, subject, account_id, created_at) VALUES ($1, $2, $3, now())", p.issuer, p.subject, other)
		}, db.ImportReport{Pending: 2, Named: 1, IdentityConflicts: 1}},
		"an id with another account": {func(t *testing.T, owner *pgxpool.Pool) {
			p := before{email: "x@example.com"}.insert(t, owner)
			account(t, owner, p.id, "y@example.com")
		}, db.ImportReport{Pending: 1, Named: 1, IDConflicts: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			url := dbtest.NewMigrated(t)
			owner := connect(t, url)
			before{email: "fine@example.com", name: "Fine"}.insert(t, owner)
			tc.prepare(t, owner)
			state := lines(t, owner, accountState)
			var log strings.Builder
			report, err := db.ImportAccounts(t.Context(), url, slog.New(slog.NewTextHandler(&log, nil)))
			if !errors.Is(err, db.ErrImportConflict) {
				t.Errorf("= %v", err)
			}
			if diff := cmp.Diff(tc.want, report); diff != "" {
				t.Error(diff)
			}
			if diff := cmp.Diff(state, lines(t, owner, accountState)); diff != "" {
				t.Error(diff)
			}
			if strings.Contains(log.String(), "example.com") || !strings.Contains(log.String(), "pending=") {
				t.Errorf("log: %s", log.String())
			}
			// The preparation reports the same and does not fail, so the old version goes on.
			if err := db.Migrate(t.Context(), url, quiet); err != nil {
				t.Error(err)
			}
		})
	}
}

// An import that stops half way leaves nothing behind.
func TestInterruptedImport(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner := connect(t, url)
	before{email: "a@example.com", name: "A"}.insert(t, owner)
	before{email: "b@example.com", name: "B"}.insert(t, owner)
	exec(t, owner, `ALTER TABLE accounts_go.account_profiles ADD CONSTRAINT broken CHECK (display_name <> 'B')`)
	if _, err := db.ImportAccounts(t.Context(), url, quiet); err == nil || strings.Contains(err.Error(), "example.com") {
		t.Errorf("= %v", err)
	}
	if got := lines(t, owner, accountState); len(got) != 0 {
		t.Errorf("rows stay: %v", got)
	}
	exec(t, owner, `ALTER TABLE accounts_go.account_profiles DROP CONSTRAINT broken`)
	if report, err := db.ImportAccounts(t.Context(), url, quiet); err != nil || report.Pending != 2 {
		t.Errorf("= %+v, %v", report, err)
	}
}

// After the preparation the version before accounts-go goes on and still adds people.
func TestPreparationKeepsThePreviousVersionRunning(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	before{email: "a@example.com"}.insert(t, owner)
	if err := db.Migrate(t.Context(), url, quiet); err != nil {
		t.Fatal(err)
	}
	if got := lines(t, owner, accountState); len(got) != 0 {
		t.Errorf("the preparation imports people: %v", got)
	}
	// The statements of the previous sign-in.
	id := uuid.Must(uuid.NewV7())
	for _, statement := range []string{
		`INSERT INTO users (id, issuer, subject, email, name) VALUES ('%s', 'https://id.example.com', 's', 'b@example.com', 'B')`,
		`UPDATE users SET email = 'c@example.com', updated_at = now() WHERE id = '%s'`,
		`INSERT INTO web_sessions (id, token_hash, user_id, expires_at) VALUES (gen_random_uuid(), '\x02', '%s', now() + interval '1 day')`,
	} {
		if _, err := app.Exec(t.Context(), fmt.Sprintf(statement, id)); err != nil {
			t.Fatal(err)
		}
	}
	if report, err := db.ImportAccounts(t.Context(), url, quiet); err != nil || report.Pending != 2 {
		t.Errorf("= %+v, %v", report, err)
	}
}

// What a person writes in the finances needs no import again after the first sign-in.
func TestAPersonWhoJoinsNeedsNoImport(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	id, created := uuid.Must(uuid.NewV7()), time.Now().UTC().Truncate(time.Microsecond)
	exec(t, owner, `INSERT INTO accounts_go.accounts (id, email, email_key, created_at, updated_at) VALUES ($1, 'a@example.com', 'a@example.com', $2, $2)`, id, created)
	for range 2 {
		if err := sqlcgen.New(app).ProvisionUser(t.Context(), sqlcgen.ProvisionUserParams{ID: id, Subject: id.String(), Email: "a@example.com", Name: "A", CreatedAt: created}); err != nil {
			t.Fatal(err)
		}
	}
	report, err := db.ImportAccounts(t.Context(), url, quiet)
	if diff := cmp.Diff(db.ImportReport{}, report); err != nil || diff != "" {
		t.Error(err, diff)
	}
	if n := number(t, owner, "SELECT count(*) FROM accounts_go.oidc_identities"); n != 0 {
		t.Error("the import made an identity from the row of the person")
	}
}

func TestAccountTablesAreForTheSignInOnly(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner := connect(t, url)
	app, accountPool := connect(t, dbtest.AppURL(t, url)), connect(t, dbtest.AccountsURL(t, url))
	if err := db.CheckAccountRole(t.Context(), app, accountPool); err != nil {
		t.Fatal(err)
	}
	for name, pools := range map[string][2]*pgxpool.Pool{"the owner": {app, owner}, "the role of the finances": {app, app}, "swapped": {accountPool, app}, "one role for both": {accountPool, accountPool}} {
		if err := db.CheckAccountRole(t.Context(), pools[0], pools[1]); err == nil {
			t.Errorf("%s passes the check of the roles", name)
		}
	}

	seen := lines(t, owner, `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'accounts_go' AND c.relkind IN ('r', 'p') ORDER BY 1`)
	tables := slices.DeleteFunc(slices.Clone(seen), func(name string) bool { return name == "accounts_go_version" })
	if len(tables) < 20 || len(tables) == len(seen) {
		t.Fatalf("tables: %v", seen)
	}
	forced := lines(t, owner, `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'accounts_go' AND c.relrowsecurity AND c.relforcerowsecurity AND
		      (SELECT array_agg(p.polroles) = ARRAY[ARRAY['cashflut_accounts'::regrole::oid]] FROM pg_policy p WHERE p.polrelid = c.oid) ORDER BY 1`)
	if diff := cmp.Diff(tables, forced); diff != "" {
		t.Errorf("tables without the policy of the sign-in alone: %s", diff)
	}
	for _, table := range seen {
		if _, err := app.Exec(t.Context(), "SELECT 1 FROM accounts_go."+table); !denied(err) {
			t.Errorf("the role of the finances reads %s: %v", table, err)
		}
		_, err := accountPool.Exec(t.Context(), "SELECT 1 FROM accounts_go."+table+" LIMIT 1")
		if wanted := table != "accounts_go_version"; wanted != (err == nil) {
			t.Errorf("the role of the sign-in reads %s: %v", table, err)
		}
	}
	for _, table := range lines(t, owner, `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v')`) {
		if _, err := accountPool.Exec(t.Context(), `SELECT 1 FROM public."`+table+`"`); !denied(err) {
			t.Errorf("the role of the sign-in reads the financial table %s: %v", table, err)
		}
	}
	if got := lines(t, owner, `SELECT con.conrelid::regclass::text || ' ' || a.attname FROM pg_constraint con
		JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = con.conkey[1]
		WHERE con.contype = 'f' AND con.connamespace = 'accounts_go'::regnamespace
		  AND NOT EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = con.conrelid AND i.indkey[0] = con.conkey[1])`); len(got) != 0 {
		t.Errorf("foreign keys without an index: %v", got)
	}
}

// The storage of accounts-go goes down and up again beside the finances, with rows in it.
func TestAccountStorageDownAndUp(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner := connect(t, url)
	before{email: "a@example.com", name: "A"}.insert(t, owner)
	if _, err := db.ImportAccounts(t.Context(), url, quiet); err != nil {
		t.Fatal(err)
	}
	const shape = `SELECT x FROM (
		SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable || ' ' || coalesce(column_default, '') AS x
		  FROM information_schema.columns WHERE table_schema = 'accounts_go'
		UNION ALL SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'accounts_go'
		UNION ALL SELECT 'constraint ' || conrelid::regclass::text || ' ' || pg_get_constraintdef(oid) FROM pg_constraint WHERE connamespace = 'accounts_go'::regnamespace
		UNION ALL SELECT 'policy ' || polrelid::regclass::text || ' ' || polname FROM pg_policy
		UNION ALL SELECT 'grant ' || table_schema || '.' || table_name || ' ' || grantee || ' ' || privilege_type FROM information_schema.role_table_grants
		          WHERE grantee IN ('cashflut_accounts', 'cashflut_app')
		UNION ALL SELECT 'version ' || version_id FROM accounts_go.accounts_go_version WHERE is_applied) s GROUP BY x ORDER BY x`
	schema, state := lines(t, owner, shape), lines(t, owner, accountState)
	finances := lines(t, owner, "SELECT row_to_json(u)::text FROM users u")
	for range 3 {
		if err := db.AccountStorage.Rollback(t.Context(), owner); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Migrate(t.Context(), url, quiet); err != nil {
		t.Fatal(err)
	}
	for what, diff := range map[string]string{
		"schema": cmp.Diff(schema, lines(t, owner, shape)), "accounts": cmp.Diff(state, lines(t, owner, accountState)),
		"finances": cmp.Diff(finances, lines(t, owner, "SELECT row_to_json(u)::text FROM users u")),
	} {
		if diff != "" {
			t.Errorf("%s: %s", what, diff)
		}
	}
}
