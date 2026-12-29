// SPDX-License-Identifier: Elastic-2.0

package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/ostendorf-cloud/accounts-go"
	"github.com/pressly/goose/v3/lock"

	"github.com/ostendorf-cloud/cashflut/internal/db/accountsql"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/dbwait"
)

// AccountStorage selects the schema of accounts-go. Its tables stay apart from the bank accounts in
// public.accounts.
var AccountStorage = accounts.PostgresConfig{Schema: "accounts_go"}

// accountAccess grants the tables of accounts-go to the role of the sign-in and forces row-level
// security on them.
//
//go:embed accounts/access.sql
var accountAccess string

// ErrImportConflict says that the people cannot be imported without a decision of the operator.
var ErrImportConflict = errors.New("the import of the accounts found conflicts and changed nothing")

// withMigrationLock runs fn while no other migration of Cashflut runs.
func withMigrationLock(ctx context.Context, conn *sql.DB, fn func() error) error {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("create migration lock: %w", err)
	}
	session, err := conn.Conn(ctx)
	if err != nil {
		return fmt.Errorf("open migration session: %w", err)
	}
	defer func() { _ = session.Close() }()
	if err := locker.SessionLock(ctx, session); err != nil {
		return fmt.Errorf("lock migrations: %w", err)
	}
	defer func() { _ = locker.SessionUnlock(context.WithoutCancel(ctx), session) }()
	return fn()
}

// checkAccountRole stops before the first change when the role of the sign-in is missing.
func checkAccountRole(ctx context.Context, conn *sql.DB) error {
	var exists bool
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cashflut_accounts')`).Scan(&exists); err != nil {
		return fmt.Errorf("look for the role cashflut_accounts: %w", err)
	}
	if !exists {
		return errors.New("the role cashflut_accounts does not exist: create it first")
	}
	return nil
}

// migrateAccounts applies the migrations of accounts-go in their own schema and history, sets the
// rights, and says whether the people from before can be imported. It imports nobody.
func migrateAccounts(ctx context.Context, conn *sql.DB, cfg *pgxpool.Config, logger *slog.Logger) error {
	return withMigrationLock(ctx, conn, func() error {
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			return fmt.Errorf("open account pool: %w", err)
		}
		defer pool.Close()
		if err := AccountStorage.Migrate(ctx, pool); err != nil {
			return fmt.Errorf("apply accounts-go migrations: %w", err)
		}
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, accountAccess)
			return err
		}); err != nil {
			return fmt.Errorf("set the rights of the account tables: %w", err)
		}
		_, report, err := preflight(ctx, accountsql.New(pool))
		if err != nil {
			return err
		}
		switch {
		case report.Conflicts():
			logger.WarnContext(ctx, "the accounts cannot be imported yet", report.attrs()...)
		case report.Pending > 0:
			logger.InfoContext(ctx, "accounts wait for the import", report.attrs()...)
		}
		return nil
	})
}

// ImportReport counts what the import found. It names nobody.
type ImportReport struct {
	// Pending are the people without an account.
	Pending int
	// Named are those whose name becomes the display name. The others have none that is valid.
	Named int
	// InvalidAddresses, DuplicateAddresses, IdentityConflicts and IDConflicts stop the import.
	InvalidAddresses, DuplicateAddresses, IdentityConflicts, IDConflicts int
}

// Conflicts reports whether something stops the import.
func (r ImportReport) Conflicts() bool {
	return r.InvalidAddresses+r.DuplicateAddresses+r.IdentityConflicts+r.IDConflicts > 0
}

func (r ImportReport) attrs() []any {
	return []any{
		"pending", r.Pending, "named", r.Named, "invalid_addresses", r.InvalidAddresses,
		"duplicate_addresses", r.DuplicateAddresses, "identity_conflicts", r.IdentityConflicts, "id_conflicts", r.IDConflicts,
	}
}

// EmailKey is the form of an address that accounts-go compares.
func EmailKey(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// ValidEmail follows the rule of accounts-go for the address of an account.
func ValidEmail(email string) bool {
	for _, r := range email {
		// Such a letter would become a plain one in the key and name another mailbox.
		if r > unicode.MaxASCII && unicode.ToLower(r) <= unicode.MaxASCII {
			return false
		}
	}
	addr, err := mail.ParseAddress(email)
	at := strings.LastIndex(email, "@")
	return err == nil && len(email) <= 254 && !strings.ContainsRune(email, 0) && addr.Address == email &&
		at > 0 && strings.Contains(email[at:], ".")
}

// preflight reads everybody without an account, also the people who may not sign in at the moment,
// and counts what the import could not keep.
func preflight(ctx context.Context, q *accountsql.Queries) ([]accountsql.User, ImportReport, error) {
	var r ImportReport
	users, err := q.UsersToImport(ctx)
	if err != nil {
		return nil, r, fmt.Errorf("read the people without an account: %w", err)
	}
	r.Pending = len(users)
	owners := map[string]int{}
	var identities accountsql.CountTakenIdentitiesParams
	for _, u := range users {
		if !ValidEmail(u.Email) {
			r.InvalidAddresses++
		}
		if _, err := accounts.ValidateDisplayName(u.Name); err == nil {
			r.Named++
		}
		owners[EmailKey(u.Email)]++
		identities.Issuers = append(identities.Issuers, u.Issuer)
		identities.Subjects = append(identities.Subjects, u.Subject)
	}
	keys := make([]string, 0, len(owners))
	for key, n := range owners {
		keys = append(keys, key)
		if n > 1 {
			r.DuplicateAddresses++
		}
	}
	taken, err := q.TakenAddresses(ctx, keys)
	if err != nil {
		return nil, r, fmt.Errorf("compare the addresses: %w", err)
	}
	r.DuplicateAddresses += len(taken)
	bound, err := q.CountTakenIdentities(ctx, identities)
	if err != nil {
		return nil, r, fmt.Errorf("compare the identities: %w", err)
	}
	foreign, err := q.CountForeignAccounts(ctx)
	if err != nil {
		return nil, r, fmt.Errorf("compare the ids: %w", err)
	}
	r.IdentityConflicts, r.IDConflicts = int(bound), int(foreign)
	return users, r, nil
}

// ImportAccounts gives everybody from before accounts-go an account with the same id, address and
// identity. No other version of the server may run. It is one transaction, so an interrupted import
// leaves nothing behind, and a second one adds only who is missing: it changes no account, brings no
// removed identity back and no deleted person.
func ImportAccounts(ctx context.Context, url string, logger *slog.Logger, opts ...Option) (ImportReport, error) {
	var report ImportReport
	var wait dbwait.Wait
	for _, o := range opts {
		o(&wait)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return report, fmt.Errorf("parse database URL: %w", err)
	}
	conn := sql.OpenDB(stdlib.GetConnector(*cfg.ConnConfig))
	defer func() { _ = conn.Close() }()
	if err := dbwait.For(ctx, conn.PingContext, wait); err != nil {
		return report, fmt.Errorf("ping database: %w", err)
	}
	err = withMigrationLock(ctx, conn, func() error {
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			return fmt.Errorf("open account pool: %w", err)
		}
		defer pool.Close()
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			q := accountsql.New(tx)
			if err := q.LockUsers(ctx); err != nil {
				return fmt.Errorf("lock the people: %w", err)
			}
			users, found, err := preflight(ctx, q)
			report = found
			if err != nil {
				return err
			}
			if report.Conflicts() {
				return ErrImportConflict
			}
			for _, u := range users {
				if err := importUser(ctx, q, u); err != nil {
					return err
				}
			}
			return nil
		})
	})
	if err != nil {
		if errors.Is(err, ErrImportConflict) {
			logger.ErrorContext(ctx, "the accounts were not imported", report.attrs()...)
		}
		return report, err
	}
	logger.InfoContext(ctx, "accounts imported", report.attrs()...)
	return report, nil
}

func importUser(ctx context.Context, q *accountsql.Queries, u accountsql.User) error {
	err := q.ImportAccount(ctx, accountsql.ImportAccountParams{
		ID: u.ID, Email: u.Email, EmailKey: EmailKey(u.Email), CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	})
	if err != nil {
		return withoutDetail("import an account", err)
	}
	err = q.ImportIdentity(ctx, accountsql.ImportIdentityParams{Issuer: u.Issuer, Subject: u.Subject, AccountID: u.ID, CreatedAt: u.CreatedAt})
	if err != nil {
		return withoutDetail("import an identity", err)
	}
	name, err := accounts.ValidateDisplayName(u.Name)
	if err != nil {
		return nil
	}
	err = q.ImportProfile(ctx, accountsql.ImportProfileParams{
		ID: uuid.Must(uuid.NewV7()), AccountID: u.ID, DisplayName: name, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	})
	if err != nil {
		return withoutDetail("import a display name", err)
	}
	return nil
}

// RequireImport stops a server that would shut people out because their import has not run.
func RequireImport(ctx context.Context, pool, accountPool *pgxpool.Pool) error {
	ids, err := sqlcgen.New(pool).ListUserIDs(ctx)
	if err != nil {
		return fmt.Errorf("read the people: %w", err)
	}
	missing, err := accountsql.New(accountPool).CountUnknown(ctx, ids)
	if err != nil {
		return fmt.Errorf("read the accounts: %w", err)
	}
	if missing > 0 {
		return fmt.Errorf("%d people have no account yet: stop every server of the previous version and run import-accounts", missing)
	}
	return nil
}

// CheckAccountRole refuses a role for the sign-in that is not bound by row-level security or that
// reaches the finances, and a role of the server that reaches the accounts.
func CheckAccountRole(ctx context.Context, pool, accountPool *pgxpool.Pool) error {
	const query = `
SELECT r.rolsuper OR r.rolbypassrls
       OR EXISTS (SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
                  WHERE n.nspname IN ('public', 'accounts_go') AND c.relkind IN ('r', 'p') AND pg_has_role(r.oid, c.relowner, 'USAGE')),
       EXISTS (SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
               WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'v')
                 AND has_table_privilege(r.oid, c.oid, 'SELECT, INSERT, UPDATE, DELETE')),
       coalesce(has_schema_privilege(r.oid, to_regnamespace('accounts_go'), 'USAGE'), false)
FROM pg_roles r WHERE r.rolname = current_user`
	var unbound, finances, reachable bool
	if err := accountPool.QueryRow(ctx, query).Scan(&unbound, &finances, &reachable); err != nil {
		return fmt.Errorf("read the role of the sign-in: %w", err)
	}
	if unbound || finances {
		return errors.New("the database role of the sign-in must not be a superuser, have BYPASSRLS, own tables or reach the finances: use the role cashflut_accounts")
	}
	if !reachable {
		return errors.New("the database role of the sign-in cannot use the schema accounts_go: run migrate, and use the role cashflut_accounts")
	}
	if err := pool.QueryRow(ctx, query).Scan(&unbound, &finances, &reachable); err != nil {
		return fmt.Errorf("read the role of the server: %w", err)
	}
	if reachable {
		return errors.New("the database role of the server must not reach the schema accounts_go: use the role cashflut_app")
	}
	return nil
}
