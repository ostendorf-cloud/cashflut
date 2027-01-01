// SPDX-License-Identifier: Elastic-2.0

package db_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/dbtest"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Run(m)) }

// globalTables have no policy: they hold what is read before the person is known.
var globalTables = []string{"ai_go_version", "ai_operator_totals", "bank_logos", "exchange_rates", "goose_db_version", "login_attempts", "users", "web_sessions"}

func connect(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := db.Connect(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func policyTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `
		SELECT c.relname, c.relrowsecurity AND c.relforcerowsecurity
		       AND EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	var name string
	var protected bool
	_, err = pgx.ForEachRow(rows, []any{&name, &protected}, func() error {
		switch {
		case slices.Contains(globalTables, name):
		case !protected:
			t.Errorf("table %s is not on the list of global tables and has no forced row-level security with a policy", name)
		default:
			out = append(out, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEveryTableHasRowLevelSecurity(t *testing.T) {
	t.Parallel()
	if len(policyTables(t, connect(t, dbtest.NewMigrated(t)))) == 0 {
		t.Fatal("no table with a policy")
	}
}

type person struct {
	id, personal, application, connection, account, shared, invitation, category, budget, goal, conversation uuid.UUID
	project, transaction, sharedTransaction                                                                  uuid.UUID
	taxKind, taxMark                                                                                         uuid.UUID
	contract, document                                                                                       uuid.UUID
	depot, depotLink, sharedLink, valuation                                                                  uuid.UUID
}

func newPerson() person {
	return person{
		id: uuid.New(), personal: uuid.New(), application: uuid.New(), connection: uuid.New(),
		account: uuid.New(), shared: uuid.New(), invitation: uuid.New(), category: uuid.New(), budget: uuid.New(), goal: uuid.New(),
		conversation: uuid.New(), project: uuid.New(), transaction: uuid.New(), sharedTransaction: uuid.New(),
		taxKind: uuid.New(), taxMark: uuid.New(), contract: uuid.New(), document: uuid.New(),
		depot: uuid.New(), depotLink: uuid.New(), sharedLink: uuid.New(), valuation: uuid.New(),
	}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// seed writes one row into every policy table for a person, as the owner: a private account, and
// with a household also one in the household.
func seed(t *testing.T, owner *pgxpool.Pool, p person, household uuid.UUID) {
	t.Helper()
	exec(t, owner, `INSERT INTO users (id, issuer, subject, email) VALUES ($1, 'i', $2, $2 || '@example.com')`, p.id, p.id.String())
	exec(t, owner, `INSERT INTO spaces (id, kind, name) VALUES ($1, 'personal', 'p')`, p.personal)
	exec(t, owner, `INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), $1, 'personal', $2)`, p.personal, p.id)
	exec(t, owner, `INSERT INTO bank_applications (id, user_id, provider, application_id, private_key, key_id)
		VALUES ($1, $2, 'enablebanking', 'app', 'k', 'k')`, p.application, p.id)
	exec(t, owner, `INSERT INTO bank_connections (id, user_id, bank_application_id, bank_name, bank_country)
		VALUES ($1, $2, $3, 'Bank', 'DE')`, p.connection, p.id, p.application)
	exec(t, owner, `INSERT INTO pending_bank_sessions(user_id,bank_application_id,bank_connection_id) VALUES ($1,$2,$3)`, p.id, p.application, p.connection)
	exec(t, owner, `INSERT INTO sync_runs (id, user_id, bank_connection_id) VALUES (gen_random_uuid(), $1, $2)`, p.id, p.connection)
	exec(t, owner, `INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale)
		VALUES (gen_random_uuid(), $1, 'https://push.example.com/a', 'k', 'a', 'en-US')`, p.id)
	exec(t, owner, `INSERT INTO notification_settings (id, user_id) VALUES (gen_random_uuid(), $1)`, p.id)
	exec(t, owner, `INSERT INTO notification_marks (id, user_id, kind, subject) VALUES (gen_random_uuid(), $1, 'notice_date', 's')`, p.id)
	exec(t, owner, `INSERT INTO conversations (id, user_id) VALUES ($1, $2)`, p.conversation, p.id)
	exec(t, owner, `INSERT INTO conversation_questions (id, user_id, conversation_id, question, state)
		VALUES (gen_random_uuid(), $1, $2, 'q', 'answered')`, p.id, p.conversation)
	exec(t, owner, `INSERT INTO depot_connections (id, user_id, provider, client_id) VALUES ($1, $2, 'parqet', 'c')`, p.depot, p.id)
	spaces := map[uuid.UUID]uuid.UUID{p.account: p.personal}
	if household != uuid.Nil {
		exec(t, owner, `INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), $1, 'household', $2)`, household, p.id)
		spaces[p.shared] = household
		exec(t, owner, `INSERT INTO household_invitations (id, space_id, email, invited_by, expires_at)
			VALUES ($1, $2, $3, $4, now() + interval '1 day')`, p.invitation, household, p.id.String()+"@invited.example.com", p.id)
	}
	for account, space := range spaces {
		exec(t, owner, `INSERT INTO sorting_visits(space_id,user_id,seen_through) VALUES($1,$2,now())`, space, p.id)
		exec(t, owner, `INSERT INTO category_proposals(space_id,kind,state,fingerprint,draft) VALUES($1,'category','pending',uuid_send($2),'{}')`, space, p.id)
		exec(t, owner, `INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES ($1, $2, $3, 'a', 'current', 'EUR')`, account, space, p.id)
		exec(t, owner, `INSERT INTO account_pictures (id, space_id, account_id, object_key, key_id, content_type, size_bytes)
			VALUES (gen_random_uuid(), $1, $2, 'files/' || gen_random_uuid(), 'k', 'image/png', 1)`, space, account)
		exec(t, owner, `INSERT INTO account_shares (id, space_id, account_id, user_id, percent) VALUES (gen_random_uuid(), $1, $2, $3, 50)`, space, account, p.id)
		exec(t, owner, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, current_date, 1, 'EUR')`, space, account)
		exec(t, owner, `INSERT INTO additional_bank_balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, current_date, 1, 'USD')`, space, account)
		exec(t, owner, `INSERT INTO interest_tax_settings(id,space_id,rate,annual_allowance,remaining_allowance,remaining_year) VALUES(gen_random_uuid(),$1,25,1000,20,2026) ON CONFLICT DO NOTHING`, space)
		exec(t, owner, `INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout) VALUES (gen_random_uuid(), $1, $2, 'savings', '2026-01-01', 2.0, 'monthly')`, space, account)
		transaction := p.sharedTransaction
		if space == p.personal {
			transaction = p.transaction
		}
		exec(t, owner, `INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id)
			VALUES ($3, $1, $2, 'k', current_date, 1, 'EUR', 'r', 'k')`, space, account, transaction)
		purchase := uuid.New()
		exec(t, owner, `INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id)
			VALUES ($3, $1, $2, 'purchase', current_date, -1, 'EUR', 'r', 'k')`, space, account, purchase)
		exec(t, owner, `INSERT INTO repayment_allocations(space_id,payment_id,purchase_id,amount,source) VALUES ($1,$2,$3,1,'manual')`, space, transaction, purchase)
		exec(t, owner, `INSERT INTO repayment_expectations(space_id,purchase_id,payer,source) VALUES ($1,$2,'Shop','manual')`, space, purchase)
		exec(t, owner, `INSERT INTO repayment_rules(space_id,recipient,payer) VALUES ($1,'shop','Shop') ON CONFLICT DO NOTHING`, space)
		exec(t, owner, `INSERT INTO repayment_payers(space_id,payer) VALUES ($1,'shop') ON CONFLICT DO NOTHING`, space)
		link, valuation := p.sharedLink, uuid.New()
		if space == p.personal {
			link, valuation = p.depotLink, p.valuation
		}
		exec(t, owner, `INSERT INTO depot_links (id, space_id, account_id, kind, currency, started_at) VALUES ($1, $2, $3, 'clearing', 'EUR', now())`, link, space, account)
		exec(t, owner, `INSERT INTO depot_mappings (id, user_id, connection_id, link_id, provider, portfolio_id, part_id)
			VALUES (gen_random_uuid(), $1, $2, $3, 'parqet', 'p', $4)`, p.id, p.depot, link, link.String())
		exec(t, owner, `INSERT INTO depot_valuations (id, space_id, account_id, link_id, as_of, currency, availability, amount, fetched_at)
			VALUES ($1, $2, $3, $4, current_date, 'EUR', 'complete', 1, now())`, valuation, space, account, link)
		exec(t, owner, `INSERT INTO depot_positions (id, space_id, valuation_id, holding_id, currency, value) VALUES (gen_random_uuid(), $1, $2, 'h', 'EUR', 1)`, space, valuation)
		project := uuid.New()
		if space == p.personal {
			project = p.project
		}
		exec(t, owner, `INSERT INTO projects (id, space_id, name) VALUES ($1, $2, 'p')`, project, space)
		exec(t, owner, `INSERT INTO project_transactions (id, space_id, project_id, transaction_id)
			VALUES (gen_random_uuid(), $1, $2, $3)`, space, project, transaction)
		exec(t, owner, `INSERT INTO pending_transactions (id, space_id, account_id, entry_date, amount, currency)
			VALUES (gen_random_uuid(), $1, $2, current_date, 1, 'EUR')`, space, account)
		exec(t, owner, `INSERT INTO imports (id, space_id, account_id, format, inserted) VALUES (gen_random_uuid(), $1, $2, 'csv', 0)`, space, account)
		exec(t, owner, `INSERT INTO csv_mappings (id, space_id, account_id, mapping) VALUES (gen_random_uuid(), $1, $2, '{}')`, space, account)
		category := uuid.New()
		if space == p.personal {
			category = p.category
		}
		exec(t, owner, `INSERT INTO categories (id, space_id, name, kind) VALUES ($1, $2, 'c', 'spending')`, category, space)
		exec(t, owner, `INSERT INTO category_rules (id, space_id, category_id, priority, purpose)
			VALUES (gen_random_uuid(), $1, $2, 1, 'x')`, space, category)
		budget := uuid.New()
		if space == p.personal {
			budget = p.budget
		}
		exec(t, owner, `INSERT INTO budgets (id, space_id, category_id, period, currency) VALUES ($1, $2, $3, 'monthly', 'EUR')`, budget, space, category)
		goal := uuid.New()
		if space == p.personal {
			goal = p.goal
		}
		exec(t, owner, `INSERT INTO budget_limits (id, space_id, budget_id, valid_from, amount)
			VALUES (gen_random_uuid(), $1, $2, '2026-01-01', 1)`, space, budget)
		contract, document := uuid.New(), uuid.New()
		if space == p.personal {
			contract, document = p.contract, p.document
		}
		exec(t, owner, `INSERT INTO contracts (id, space_id, account_id, name, amount, currency, billing_interval, due_on)
			VALUES ($3, $1, $2, 'c', 1, 'EUR', 'monthly', current_date)`, space, account, contract)
		exec(t, owner, `INSERT INTO payment_assignments(space_id,transaction_id,contract_id,due_on) VALUES($1,$2,$3,current_date)`, space, purchase, contract)
		exec(t, owner, `INSERT INTO recurring_pattern_history(space_id,account_id,contract_id,until_on,amount,currency,counterparty_name,counterparty_iban,due_on,billing_interval) VALUES($1,$2,$3,current_date,1,'EUR','','',current_date,'monthly')`, space, account, contract)
		exec(t, owner, `INSERT INTO contract_documents (id, space_id, contract_id, object_key, key_id, name, content_type, size_bytes)
			VALUES ($1, $2, $3, 'files/' || gen_random_uuid(), 'k', 'c.pdf', 'application/pdf', 1)`, document, space, contract)
		exec(t, owner, `INSERT INTO goals (id, space_id, name, amount, currency, account_id)
			VALUES ($1, $2, 'g', 1, 'EUR', $3)`, goal, space, account)
		exec(t, owner, `INSERT INTO contract_rejections (id, space_id, account_id, counterparty_name, amount, currency, billing_interval, last_charge_on)
			VALUES (gen_random_uuid(), $1, $2, 'x', 1, 'EUR', 'monthly', current_date)`, space, account)
		exec(t, owner, `INSERT INTO recurring_incomes (id,space_id,account_id,name,amount,currency,billing_interval,due_on) VALUES (gen_random_uuid(),$1,$2,'x',1,'EUR','monthly',current_date)`, space, account)
		exec(t, owner, `INSERT INTO income_rejections (id,space_id,account_id,counterparty_name,amount,currency,billing_interval,last_received_on) VALUES (gen_random_uuid(),$1,$2,'x',1,'EUR','monthly',current_date)`, space, account)
		// The household has one switch, whoever is seeded first.
		exec(t, owner, `INSERT INTO ai_spaces (id, space_id, enabled) VALUES (gen_random_uuid(), $1, true) ON CONFLICT (space_id) DO NOTHING`, space)
	}
	exec(t, owner, `WITH g AS (INSERT INTO recipient_groups(user_id,name) VALUES($1,'example') RETURNING id)
 INSERT INTO recipient_aliases(user_id,group_id,kind,value) SELECT $1,id,'name','example' FROM g`, p.id)
	exec(t, owner, `INSERT INTO deletion_confirmations(user_id,document_set) VALUES($1,repeat('a',64))`, p.id)
	exec(t, owner, `INSERT INTO account_arrangement_settings (user_id,revision,settings) VALUES ($1,1,'{"arrangements":[]}')`, p.id)
	exec(t, owner, `INSERT INTO overview_settings (id,user_id) VALUES (gen_random_uuid(),$1)`, p.id)
	exec(t, owner, `INSERT INTO overview_account_choices (id,user_id,account_id,included) VALUES (gen_random_uuid(),$1,$2,true)`, p.id, p.account)
	exec(t, owner, `INSERT INTO account_links (id, user_id, bank_connection_id, account_id, provider_uid)
		VALUES (gen_random_uuid(), $1, $2, $3, 'uid')`, p.id, p.connection, p.account)
	exec(t, owner, `INSERT INTO tax_kinds (id, user_id, name) VALUES ($1, $2, 'k')`, p.taxKind, p.id)
	exec(t, owner, `INSERT INTO tax_marks (id, user_id, transaction_id, kind_id, booking_date, amount, currency, counterparty_name)
		VALUES ($1, $2, $3, $4, current_date, 1, 'EUR', 'x')`, p.taxMark, p.id, p.transaction, p.taxKind)
	receipt(t, owner, p.id, p.taxMark)
	// An object that waits to be deleted, which names nobody.
	exec(t, owner, `INSERT INTO file_deletions (id, object_key, state, due_at) VALUES (gen_random_uuid(), 'files/' || gen_random_uuid(), 'reserved', now())`)
}

// receipt attaches a receipt to a mark, as the owner, and returns the key of its object.
func receipt(t *testing.T, owner *pgxpool.Pool, user, mark uuid.UUID) string {
	t.Helper()
	key := "files/" + uuid.NewString()
	exec(t, owner, `INSERT INTO tax_receipts (id, user_id, tax_mark_id, object_key, key_id, name, content_type, size_bytes)
		VALUES (gen_random_uuid(), $1, $2, $3, 'k', 'r.pdf', 'application/pdf', 1)`, user, mark, key)
	return key
}

// as runs one statement as the person, or without one for uuid.Nil, and rolls it back.
func as(t *testing.T, app *pgxpool.Pool, user uuid.UUID, sql string, args ...any) (affected int64, err error) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if user != uuid.Nil {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", user.String()); err != nil {
			t.Fatal(err)
		}
	}
	tag, err := tx.Exec(ctx, sql, args...)
	return tag.RowsAffected(), err
}

func denied(err error) bool {
	var pgErr *pgconn.PgError
	// insufficient_privilege covers a missing grant and a row that breaks a policy.
	return errors.As(err, &pgErr) && pgErr.Code == "42501"
}

// inTx runs fn as the person, or without one for uuid.Nil, and rolls it back.
func inTx(t *testing.T, app *pgxpool.Pool, user uuid.UUID, fn func(pgx.Tx)) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	tx, err := app.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if user != uuid.Nil {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", user.String()); err != nil {
			t.Fatal(err)
		}
	}
	fn(tx)
}

// A deletion by the manager of an account takes the marks of other members with it, and the database
// lists their objects to be deleted.
func TestADeletionListsTheFilesOfEverybody(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	household := uuid.New()
	exec(t, owner, `INSERT INTO spaces (id, kind, name) VALUES ($1, 'household', 'h')`, household)
	anna, ben := newPerson(), newPerson()
	seed(t, owner, anna, household)
	seed(t, owner, ben, household)
	mark := uuid.New()
	exec(t, owner, `INSERT INTO tax_marks (id, user_id, transaction_id, kind_key, booking_date, amount, currency, counterparty_name)
		VALUES ($1, $2, $3, 'work', current_date, 1, 'EUR', 'x')`, mark, ben.id, anna.sharedTransaction)
	key := receipt(t, owner, ben.id, mark)
	var picture string
	if err := owner.QueryRow(t.Context(), `SELECT object_key FROM account_pictures WHERE account_id = $1`, anna.shared).Scan(&picture); err != nil {
		t.Fatal(err)
	}

	if err := db.InUserTx(t.Context(), app, anna.id, func(q *sqlcgen.Queries) error {
		return q.DeleteAccount(t.Context(), sqlcgen.DeleteAccountParams{ID: anna.shared, ManagedBy: anna.id})
	}); err != nil {
		t.Fatal(err)
	}
	var marks, due int
	if err := owner.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM tax_marks WHERE id = $1),
		(SELECT count(*) FROM file_deletions WHERE object_key IN ($2, $3) AND state = 'due')`, mark, key, picture).Scan(&marks, &due); err != nil {
		t.Fatal(err)
	}
	if marks != 0 || due != 2 {
		t.Errorf("%d marks left, %d objects due", marks, due)
	}
}

// TestPolicies fills two people with one shared household and a stranger, and asks every policy
// table with queries that have no filter.
func TestPolicies(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	if err := db.CheckRole(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	if err := db.CheckRole(t.Context(), owner); err == nil {
		t.Fatal("the owner passes the check of the role")
	}

	household := uuid.New()
	exec(t, owner, `INSERT INTO spaces (id, kind, name) VALUES ($1, 'household', 'h')`, household)
	anna, ben, stranger := newPerson(), newPerson(), newPerson()
	seed(t, owner, anna, household)
	seed(t, owner, ben, household)
	seed(t, owner, stranger, uuid.Nil)
	// A move can leave a fact in a visible reporting space after its source becomes private.
	exec(t, owner, `INSERT INTO booking_attributions(transaction_id,space_id,booking_date,account_kind,percent,flow,verified)
		VALUES ($1,$2,current_date,'household',100,'receipt',true), ($1,$3,current_date,'household',50,'ordinary',true)`,
		anna.transaction, household, ben.personal)
	inTx(t, app, stranger.id, func(tx pgx.Tx) {
		result, err := tx.Exec(t.Context(), "UPDATE categories SET color='green' WHERE id=$1", anna.category)
		if err != nil || result.RowsAffected() != 0 {
			t.Fatal("cross-space mark update", err)
		}
	})
	entry := uuid.New()
	exec(t, owner, `INSERT INTO household_people(id,space_id,name) VALUES($1,$2,'test')`, entry, household)
	exec(t, owner, `INSERT INTO household_person_shares(space_id,person_id,account_id,percent) VALUES($1,$2,$3,20)`, household, entry, anna.shared)
	exec(t, owner, `INSERT INTO household_person_ibans(space_id,person_id,iban) VALUES($1,$2,'TEST')`, household, entry)
	exec(t, owner, `INSERT INTO household_person_pictures(space_id,person_id,object_key,key_id,content_type,size_bytes) VALUES($1,$2,'files/test','k','image/png',1)`, household, entry)
	inTx(t, app, anna.id, func(tx pgx.Tx) {
		if _, err := tx.Exec(t.Context(), "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(t.Context(), `UPDATE transactions SET proposal_id=(SELECT id FROM category_proposals WHERE space_id=$1 LIMIT 1) WHERE id=$2`, household, anna.transaction); err == nil || !strings.Contains(err.Error(), "transactions_proposal_fk") {
			t.Fatal("cross-space link", err)
		}
	})
	exec(t, owner, "UPDATE spaces SET category_review_before=now() WHERE kind='personal'")
	if n, err := as(t, app, anna.id, "UPDATE spaces SET category_review_before=NULL WHERE category_review_before IS NOT NULL"); err != nil || n != 1 {
		t.Fatal("review isolation", err)
	}
	if _, err := as(t, app, anna.id, "UPDATE spaces SET category_review_before=now() WHERE kind='household'"); err == nil {
		t.Fatal("household review accepted")
	}
	if _, err := as(t, app, anna.id, "SELECT cashflut_add_spending_categories(NULL)"); !denied(err) {
		t.Fatal("app may seed categories", err)
	}

	for _, statement := range []string{"SELECT 1 FROM ai_go_version", "DELETE FROM ai_operator_totals", "DELETE FROM bank_logos", "DELETE FROM ai_subject_totals", "DELETE FROM ai_reservations"} {
		if _, err := as(t, app, anna.id, statement); !denied(err) {
			t.Errorf("unexpected grant for %s: %v", statement, err)
		}
	}
	store := ai.Postgres{Pool: app}
	for _, person := range []uuid.UUID{anna.personal, ben.personal} {
		exec(t, owner, `INSERT INTO ai_models(subject_id,provider,endpoint,model,sealed_key,supplier_id) VALUES ($1,'openai','https://example.com','test','x',$2)`, person.String(), anna.id.String())
		if n, err := as(t, app, anna.id, "SELECT 1 FROM ai_spaces WHERE space_id=$1 AND enabled", anna.personal); err != nil || n != 0 {
			t.Fatal("model change kept sending enabled", err)
		}
		if _, err := store.Reserve(t.Context(), person.String(), ai.Own, 12, ai.Limits{}); err != nil {
			t.Fatal(err)
		}
	}
	if row, err := store.Read(t.Context(), anna.personal.String()); err != nil || row == nil {
		t.Fatal("missing subject model", err)
	}
	if row, err := store.Read(t.Context(), stranger.personal.String()); err != nil || row != nil {
		t.Fatal("wrong subject model", err)
	}

	// The rows each person may see, per table.
	want := map[string]map[uuid.UUID]int64{
		"spaces":                    {anna.id: 2, ben.id: 2, stranger.id: 1},
		"space_members":             {anna.id: 3, ben.id: 3, stranger.id: 1},
		"household_invitations":     {anna.id: 2, ben.id: 2},
		"household_people":          {anna.id: 1, ben.id: 1},
		"household_person_pictures": {anna.id: 1, ben.id: 1},
		"household_person_shares":   {anna.id: 1, ben.id: 1},
		"household_person_ibans":    {anna.id: 1, ben.id: 1},
		"bank_applications":         {anna.id: 1, ben.id: 1, stranger.id: 1},
		"pending_bank_sessions":     {anna.id: 1, ben.id: 1, stranger.id: 1},
		"bank_connections":          {anna.id: 1, ben.id: 1, stranger.id: 1},
		"sync_runs":                 {anna.id: 1, ben.id: 1, stranger.id: 1},
		"account_links":             {anna.id: 1, ben.id: 1, stranger.id: 1},
		"push_subscriptions":        {anna.id: 1, ben.id: 1, stranger.id: 1},
		"notification_settings":     {anna.id: 1, ben.id: 1, stranger.id: 1},
		"notification_marks":        {anna.id: 1, ben.id: 1, stranger.id: 1},
		"conversations":             {anna.id: 1, ben.id: 1, stranger.id: 1},
		"conversation_questions":    {anna.id: 1, ben.id: 1, stranger.id: 1},
		// The own private account and the two of the household.
		"accounts":                 {anna.id: 3, ben.id: 3, stranger.id: 1},
		"account_shares":           {anna.id: 3, ben.id: 3, stranger.id: 1},
		"account_pictures":         {anna.id: 3, ben.id: 3, stranger.id: 1},
		"balances":                 {anna.id: 3, ben.id: 3, stranger.id: 1},
		"additional_bank_balances": {anna.id: 3, ben.id: 3, stranger.id: 1},
		"interest_tax_settings":    {anna.id: 2, ben.id: 2, stranger.id: 1},
		"interest_terms":           {anna.id: 3, ben.id: 3, stranger.id: 1},
		"transactions":             {anna.id: 6, ben.id: 6, stranger.id: 2},
		"repayment_allocations":    {anna.id: 3, ben.id: 3, stranger.id: 1},
		"repayment_expectations":   {anna.id: 3, ben.id: 3, stranger.id: 1},
		"repayment_payers":         {anna.id: 2, ben.id: 2, stranger.id: 1},
		"repayment_rules":          {anna.id: 2, ben.id: 2, stranger.id: 1},
		"pending_transactions":     {anna.id: 3, ben.id: 3, stranger.id: 1},
		"depot_links":              {anna.id: 3, ben.id: 3, stranger.id: 1},
		"depot_valuations":         {anna.id: 3, ben.id: 3, stranger.id: 1},
		"depot_positions":          {anna.id: 3, ben.id: 3, stranger.id: 1},
		// Which part of which portfolio an account stands for is private, also in a household.
		"depot_connections": {anna.id: 1, ben.id: 1, stranger.id: 1},
		"depot_mappings":    {anna.id: 2, ben.id: 2, stranger.id: 1},
		"imports":           {anna.id: 3, ben.id: 3, stranger.id: 1},
		"csv_mappings":      {anna.id: 3, ben.id: 3, stranger.id: 1},
		// One per account of the seed.
		"categories":         {anna.id: 3, ben.id: 3, stranger.id: 1},
		"category_proposals": {anna.id: 3, ben.id: 3, stranger.id: 1},
		"sorting_visits":     {anna.id: 2, ben.id: 2, stranger.id: 1},
		"category_rules":     {anna.id: 3, ben.id: 3, stranger.id: 1},

		"budgets":                      {anna.id: 3, ben.id: 3, stranger.id: 1},
		"goals":                        {anna.id: 3, ben.id: 3, stranger.id: 1},
		"budget_limits":                {anna.id: 3, ben.id: 3, stranger.id: 1},
		"projects":                     {anna.id: 3, ben.id: 3, stranger.id: 1},
		"project_transactions":         {anna.id: 3, ben.id: 3, stranger.id: 1},
		"recipient_groups":             {anna.id: 1, ben.id: 1, stranger.id: 1},
		"recipient_aliases":            {anna.id: 1, ben.id: 1, stranger.id: 1},
		"deletion_confirmations":       {anna.id: 1, ben.id: 1, stranger.id: 1},
		"account_arrangement_settings": {anna.id: 1, ben.id: 1, stranger.id: 1},
		"overview_settings":            {anna.id: 1, ben.id: 1, stranger.id: 1},
		"booking_attributions":         {anna.id: 10, ben.id: 8, stranger.id: 2},
		"overview_account_choices":     {anna.id: 1, ben.id: 1, stranger.id: 1},
		"recurring_incomes":            {anna.id: 3, ben.id: 3, stranger.id: 1},
		"income_rejections":            {anna.id: 3, ben.id: 3, stranger.id: 1},
		"contracts":                    {anna.id: 3, ben.id: 3, stranger.id: 1},
		"contract_rejections":          {anna.id: 3, ben.id: 3, stranger.id: 1},
		"payment_assignments":          {anna.id: 3, ben.id: 3, stranger.id: 1},
		"recurring_pattern_history":    {anna.id: 3, ben.id: 3, stranger.id: 1},
		"contract_documents":           {anna.id: 3, ben.id: 3, stranger.id: 1},
		"tax_kinds":                    {anna.id: 1, ben.id: 1, stranger.id: 1},
		"tax_marks":                    {anna.id: 1, ben.id: 1, stranger.id: 1},
		"tax_receipts":                 {anna.id: 1, ben.id: 1, stranger.id: 1},
		// Nobody reads it: the server reaches it through four functions.
		"file_deletions": {},
		// One per space.
		"ai_models": {}, "ai_subject_totals": {}, "ai_reservations": {},
		"ai_spaces": {anna.id: 2, ben.id: 2, stranger.id: 1},
	}
	for _, table := range policyTables(t, owner) {
		if want[table] == nil {
			t.Errorf("no expectation for the table %s", table)
			continue
		}
		var total int64
		if err := owner.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&total); err != nil {
			t.Fatal(err)
		}
		for _, user := range []uuid.UUID{anna.id, ben.id, stranger.id, uuid.Nil} {
			visible := want[table][user]
			noFilter := map[string]string{
				"read":   "SELECT 1 FROM " + table,
				"update": "UPDATE " + table + " SET updated_at = now()",
				"delete": "DELETE FROM " + table,
			}
			for what, sql := range noFilter {
				n, err := as(t, app, user, sql)
				// A table without the grant refuses the statement, and a delete of rows that others
				// refer to fails on the foreign key after the policy chose them.
				var pgErr *pgconn.PgError
				switch {
				case denied(err):
				case what == "delete" && errors.As(err, &pgErr) && pgErr.Code == "23503":
					if visible == 0 {
						t.Errorf("%s: a person without rows reached some: %v", table, err)
					}
				case err != nil:
					t.Errorf("%s %s: %v", what, table, err)
				case what != "delete" && n != visible:
					t.Errorf("%s %s: %d rows of %d, want %d", what, table, n, total, visible)
				case what == "delete" && n > visible:
					t.Errorf("%s %s: %d rows, at most %d", what, table, n, visible)
				}
			}
		}
	}

	t.Run("insert for another person", func(t *testing.T) {
		statements := map[string][]any{
			`INSERT INTO spaces (id, kind, name) VALUES (gen_random_uuid(), 'personal', 'x')`:                                                                                                                              nil,
			`INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), $1, 'household', $2)`:                                                                                                      {household, stranger.id},
			`INSERT INTO household_invitations (id, space_id, email, invited_by, expires_at) VALUES (gen_random_uuid(), $1, 'x@example.com', $2, now())`:                                                                   {household, stranger.id},
			`INSERT INTO bank_applications (id, user_id, provider, application_id, private_key, key_id) VALUES (gen_random_uuid(), $1, 'enablebanking', 'x', 'k', 'k')`:                                                    {anna.id},
			`INSERT INTO bank_connections (id, user_id, bank_name, bank_country) VALUES (gen_random_uuid(), $1, 'x', 'DE')`:                                                                                                {anna.id},
			`INSERT INTO sync_runs (id, user_id, bank_connection_id, state) VALUES (gen_random_uuid(), $1, $2, 'failed')`:                                                                                                  {anna.id, anna.connection},
			`INSERT INTO account_links (id, user_id, bank_connection_id, account_id, provider_uid) VALUES (gen_random_uuid(), $1, $2, $3, 'x')`:                                                                            {anna.id, anna.connection, anna.shared},
			`INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES (gen_random_uuid(), $1, $2, 'x', 'current', 'EUR')`:                                                                              {anna.personal, anna.id},
			`INSERT INTO account_shares (id, space_id, account_id, user_id, percent) VALUES (gen_random_uuid(), $1, $2, $3, 1)`:                                                                                            {anna.personal, anna.account, stranger.id},
			`INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, '2000-01-01', 1, 'EUR')`:                                                                          {anna.personal, anna.account},
			`INSERT INTO additional_bank_balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, '2000-01-01', 1, 'USD')`:                                                          {anna.personal, anna.account},
			`INSERT INTO interest_tax_settings(id,space_id,rate,annual_allowance,remaining_allowance,remaining_year) VALUES(gen_random_uuid(),$1,25,1000,20,2026)`:                                                         {anna.personal},
			`INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout) VALUES (gen_random_uuid(), $1, $2, 'savings', '2020-01-01', 2.0, 'monthly')`:                                            {anna.personal, anna.account},
			`INSERT INTO pending_transactions (id, space_id, account_id, entry_date, amount, currency) VALUES (gen_random_uuid(), $1, $2, current_date, 1, 'EUR')`:                                                         {anna.personal, anna.account},
			`INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id) VALUES (gen_random_uuid(), $1, $2, 'x', current_date, 1, 'EUR', 'r', 'k')`:               {anna.personal, anna.account},
			`INSERT INTO imports (id, space_id, account_id, format, inserted) VALUES (gen_random_uuid(), $1, $2, 'csv', 0)`:                                                                                                {anna.personal, anna.account},
			`INSERT INTO csv_mappings (id, space_id, account_id, mapping) VALUES (gen_random_uuid(), $1, $2, '{}')`:                                                                                                        {anna.personal, anna.account},
			`INSERT INTO push_subscriptions (id, user_id, endpoint, p256dh, auth, locale) VALUES (gen_random_uuid(), $1, 'https://push.example.com/x', 'k', 'a', 'en-US')`:                                                 {anna.id},
			`INSERT INTO categories (id, space_id, name, kind) VALUES (gen_random_uuid(), $1, 'x', 'spending')`:                                                                                                            {anna.personal},
			`INSERT INTO sorting_visits(space_id,user_id,seen_through) VALUES($1,$2,now())`:                                                                                                                                {anna.personal, anna.id},
			`INSERT INTO category_proposals(space_id,kind,state,fingerprint,draft) VALUES($1,'category','pending','x','{}')`:                                                                                               {anna.personal},
			`INSERT INTO category_rules (id, space_id, category_id, priority, purpose) VALUES (gen_random_uuid(), $1, $2, 1, 'x')`:                                                                                         {anna.personal, anna.category},
			`INSERT INTO recipient_groups(user_id,name) VALUES($1,'group')`:                                                                                                                                                {anna.id},
			`INSERT INTO recipient_aliases(user_id,group_id,kind,value) VALUES($1,gen_random_uuid(),'name','alias')`:                                                                                                       {anna.id},
			`INSERT INTO deletion_confirmations(user_id,document_set) VALUES($1,repeat('a',64))`:                                                                                                                           {anna.id},
			`INSERT INTO account_arrangement_settings (user_id,revision,settings) VALUES ($1,1,'{"arrangements":[]}')`:                                                                                                     {anna.id},
			`INSERT INTO overview_settings (id,user_id) VALUES (gen_random_uuid(),$1)`:                                                                                                                                     {anna.id},
			`INSERT INTO overview_account_choices (id,user_id,account_id,included) VALUES (gen_random_uuid(),$1,$2,true)`:                                                                                                  {anna.id, anna.account},
			`INSERT INTO recurring_incomes (id,space_id,account_id,name,amount,currency,billing_interval,due_on) VALUES (gen_random_uuid(),$1,$2,'x',1,'EUR','monthly',current_date)`:                                      {anna.personal, anna.account},
			`INSERT INTO income_rejections (id,space_id,account_id,counterparty_name,amount,currency,billing_interval,last_received_on) VALUES (gen_random_uuid(),$1,$2,'x',1,'EUR','monthly',current_date)`:               {anna.personal, anna.account},
			`INSERT INTO contracts (id, space_id, account_id, name, amount, currency, billing_interval, due_on) VALUES (gen_random_uuid(), $1, $2, 'x', 1, 'EUR', 'monthly', current_date)`:                                {anna.personal, anna.account},
			`INSERT INTO contract_rejections (id, space_id, account_id, counterparty_name, amount, currency, billing_interval, last_charge_on) VALUES (gen_random_uuid(), $1, $2, 'x', 1, 'EUR', 'monthly', current_date)`: {anna.personal, anna.account},
			`INSERT INTO ai_spaces (id, space_id, enabled) VALUES (gen_random_uuid(), $1, true)`:                                                                                                                           {anna.personal},
		}
		statements[`INSERT INTO ai_models(subject_id,provider,endpoint,model,sealed_key) VALUES ('foreign','openai','https://example.com','test','x')`] = nil
		statements[`INSERT INTO ai_subject_totals(subject_id,source,day) VALUES ('foreign','own',current_date)`] = nil
		statements[`INSERT INTO ai_reservations(subject_id,source,day,estimate) VALUES ('foreign','own',current_date,1)`] = nil
		statements[`INSERT INTO payment_assignments(space_id,transaction_id) VALUES($1,$2)`] = []any{anna.personal, anna.transaction}
		statements[`INSERT INTO booking_attributions(transaction_id,space_id,booking_date,account_kind,percent,flow,verified)
			VALUES ($1,$2,current_date,'personal',100,'ordinary',true)`] = []any{anna.transaction, stranger.personal}
		statements[`INSERT INTO recurring_pattern_history(space_id,account_id,contract_id,until_on,amount,currency,counterparty_name,counterparty_iban,due_on,billing_interval) VALUES($1,$2,$3,current_date+1,1,'EUR','','',current_date,'monthly')`] = []any{anna.personal, anna.account, anna.contract}
		statements[`INSERT INTO contract_documents (id, space_id, contract_id, object_key, key_id, name, content_type, size_bytes)
			VALUES (gen_random_uuid(), $1, $2, 'files/c', 'k', 'x', 'image/png', 1)`] = []any{anna.personal, anna.contract}
		statements[`INSERT INTO account_pictures (id, space_id, account_id, object_key, key_id, content_type, size_bytes)
			VALUES (gen_random_uuid(), $1, $2, 'files/p', 'k', 'image/png', 1)`] = []any{anna.personal, anna.account}
		statements[`INSERT INTO conversations (id, user_id) VALUES (gen_random_uuid(), $1)`] = []any{anna.id}
		statements[`INSERT INTO conversation_questions (id, user_id, conversation_id, question, state) VALUES (gen_random_uuid(), $1, $2, 'x', 'answered')`] = []any{anna.id, anna.conversation}
		statements[`INSERT INTO budgets (id, space_id, category_id, period, currency) VALUES (gen_random_uuid(), $1, $2, 'yearly', 'EUR')`] = []any{anna.personal, anna.category}
		statements[`INSERT INTO budget_limits (id, space_id, budget_id, valid_from, amount) VALUES (gen_random_uuid(), $1, $2, '2000-01-01', 1)`] = []any{anna.personal, anna.budget}
		statements[`INSERT INTO goals (id, space_id, name, amount, currency, saved_amount) VALUES (gen_random_uuid(), $1, 'g', 1, 'EUR', 0)`] = []any{anna.personal}
		statements[`INSERT INTO projects (id, space_id, name) VALUES (gen_random_uuid(), $1, 'p')`] = []any{anna.personal}
		statements[`INSERT INTO project_transactions (id, space_id, project_id, transaction_id) VALUES (gen_random_uuid(), $1, $2, $3)`] = []any{anna.personal, anna.project, anna.sharedTransaction}
		statements[`INSERT INTO notification_settings (id, user_id) VALUES (gen_random_uuid(), $1)`] = []any{anna.id}
		statements[`INSERT INTO notification_marks (id, user_id, kind, subject) VALUES (gen_random_uuid(), $1, 'notice_date', 'x')`] = []any{anna.id}
		statements[`INSERT INTO tax_kinds (id, user_id, name) VALUES (gen_random_uuid(), $1, 'x')`] = []any{anna.id}
		statements[`INSERT INTO tax_marks (id, user_id, transaction_id, kind_key, booking_date, amount, currency, counterparty_name)
			VALUES (gen_random_uuid(), $1, $2, 'work', current_date, 1, 'EUR', 'x')`] = []any{anna.id, anna.sharedTransaction}
		statements[`INSERT INTO tax_receipts (id, user_id, tax_mark_id, object_key, key_id, name, content_type, size_bytes)
			VALUES (gen_random_uuid(), $1, $2, 'files/x', 'k', 'x', 'image/png', 1)`] = []any{anna.id, anna.taxMark}
		statements[`INSERT INTO file_deletions (id, object_key, state, due_at) VALUES (gen_random_uuid(), 'files/y', 'due', now())`] = nil
		statements[`INSERT INTO depot_connections (id, user_id, provider, client_id) VALUES (gen_random_uuid(), $1, 'parqet', 'x')`] = []any{anna.id}
		statements[`INSERT INTO depot_links (id, space_id, account_id, kind, currency, started_at, ended_at) VALUES (gen_random_uuid(), $1, $2, 'savings', 'EUR', now(), now())`] = []any{anna.personal, anna.account}
		statements[`INSERT INTO depot_mappings (id, user_id, connection_id, link_id, provider, portfolio_id, part_id)
			VALUES (gen_random_uuid(), $1, $2, $3, 'parqet', 'x', 'x')`] = []any{anna.id, anna.depot, anna.depotLink}
		statements[`INSERT INTO depot_valuations (id, space_id, account_id, link_id, as_of, currency, availability, amount, fetched_at)
			VALUES (gen_random_uuid(), $1, $2, $3, '2000-01-01', 'EUR', 'complete', 1, now())`] = []any{anna.personal, anna.account, anna.depotLink}
		statements[`INSERT INTO depot_positions (id, space_id, valuation_id, holding_id, currency, value) VALUES (gen_random_uuid(), $1, $2, 'x', 'EUR', 1)`] = []any{anna.personal, anna.valuation}
		pending := `INSERT INTO pending_bank_sessions(user_id,bank_application_id,bank_connection_id) VALUES ($1,$2,$3)`
		statements[`INSERT INTO repayment_rules(space_id,recipient,payer) VALUES ($1,'other','Shop')`] = []any{anna.personal}
		statements[`INSERT INTO repayment_payers(space_id,payer) VALUES ($1,'other')`] = []any{anna.personal}
		statements[`INSERT INTO repayment_expectations(space_id,purchase_id,source,payer) VALUES ($1,$2,'manual','Shop')`] = []any{stranger.personal, anna.transaction}
		statements[`INSERT INTO repayment_allocations(space_id,payment_id,purchase_id,amount,source) VALUES ($1,$2,$3,1,'manual')`] = []any{stranger.personal, anna.transaction, stranger.transaction}
		statements[pending] = []any{anna.id, anna.application, anna.connection}
		for _, user := range []uuid.UUID{ben.id, uuid.Nil} {
			if _, err := as(t, app, user, pending, statements[pending]...); !denied(err) {
				t.Errorf("foreign reservation: %v", err)
			}
		}
		statements[`INSERT INTO household_people(space_id,name) VALUES($1,'test')`] = []any{household}
		statements[`INSERT INTO household_person_ibans(space_id,person_id,iban) VALUES($1,$2,'OTHER')`] = []any{household, entry}
		statements[`INSERT INTO household_person_shares(space_id,person_id,account_id,percent) VALUES($1,$2,$3,20)`] = []any{household, entry, ben.shared}
		statements[`INSERT INTO household_person_pictures(space_id,person_id,object_key,key_id,content_type,size_bytes) VALUES($1,$2,'files/other','k','image/png',1)`] = []any{household, entry}
		for sql, args := range statements {
			if _, err := as(t, app, stranger.id, sql, args...); !denied(err) {
				t.Errorf("%s: got %v, want a refusal", sql, err)
			}
		}
		if len(statements) != len(want) {
			t.Errorf("%d inserts for %d tables", len(statements), len(want))
		}
	})

	t.Run("both ends of a repayment must belong to the chosen area", func(t *testing.T) {
		var purchase uuid.UUID
		if err := owner.QueryRow(t.Context(), "SELECT purchase_id FROM repayment_allocations WHERE space_id=$1", anna.personal).Scan(&purchase); err != nil {
			t.Fatal(err)
		}
		for _, user := range []uuid.UUID{ben.id, stranger.id, uuid.Nil} {
			if _, err := as(t, app, user, `INSERT INTO repayment_allocations(space_id,payment_id,purchase_id,amount,source,mixed)
			VALUES ($1,$2,$3,1,'manual',true)`, ben.personal, ben.sharedTransaction, purchase); !denied(err) {
				t.Fatalf("foreign purchase: %v", err)
			}
		}
		if _, err := as(t, app, anna.id, `UPDATE repayment_allocations SET payment_id=$1 WHERE space_id=$2`, ben.transaction, anna.personal); !denied(err) {
			t.Fatalf("foreign payment: %v", err)
		}
		if _, err := as(t, app, anna.id, `INSERT INTO repayment_allocations(space_id,payment_id,purchase_id,amount,source,mixed)
			VALUES ($1,$2,$3,1,'manual',true)`, household, ben.sharedTransaction, purchase); !denied(err) {
			t.Fatalf("mixed link in household: %v", err)
		}
	})

	t.Run("a household member reaches no private row", func(t *testing.T) {
		if n, err := as(t, app, ben.id, "UPDATE interest_tax_settings SET rate=0 WHERE space_id=$1", anna.personal); err != nil || n != 0 {
			t.Fatal("private settings update", n, err)
		}
		for _, sql := range []string{
			`SELECT 1 FROM accounts WHERE id = $1`, `SELECT 1 FROM transactions WHERE account_id = $1`,
			`UPDATE transactions SET purpose = 'x' WHERE account_id = $1`, `DELETE FROM balances WHERE account_id = $1`,
			`DELETE FROM additional_bank_balances WHERE account_id = $1`,
			`SELECT 1 FROM account_pictures WHERE account_id = $1`, `DELETE FROM account_pictures WHERE account_id = $1`,
			`SELECT 1 FROM interest_terms WHERE account_id = $1`, `UPDATE interest_terms SET rate = 1 WHERE account_id = $1`,
			`DELETE FROM interest_terms WHERE account_id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.account); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
		if n, err := as(t, app, ben.id, `SELECT 1 FROM ai_spaces WHERE space_id = $1`, anna.personal); err != nil || n != 0 {
			t.Errorf("the switch of a personal space: %d rows, %v", n, err)
		}
		// Taking over an account of the household fails on the key of its manager.
		if _, err := as(t, app, ben.id, `UPDATE accounts SET space_id = $1 WHERE id = $2`, ben.personal, anna.shared); err == nil {
			t.Error("a member moved the account of another into the own space")
		}
	})

	t.Run("depots", func(t *testing.T) {
		// A member sees the value of a shared account and not where it comes from.
		value := `SELECT 1 FROM cashflut_account_value($1, 'EUR', current_date) WHERE amount IS NOT NULL`
		for user, want := range map[uuid.UUID]int64{anna.id: 1, ben.id: 1, stranger.id: 0, uuid.Nil: 0} {
			if n, err := as(t, app, user, value, anna.shared); err != nil || n != want {
				t.Errorf("value of a shared account: %d, want %d, %v", n, want, err)
			}
		}
		if n, err := as(t, app, ben.id, value, anna.account); err != nil || n != 0 {
			t.Errorf("value of a private account: %d, %v", n, err)
		}
		if n, err := as(t, app, ben.id, `SELECT 1 FROM depot_mappings WHERE link_id = $1`, anna.sharedLink); err != nil || n != 0 {
			t.Errorf("the source of a shared account: %d, %v", n, err)
		}
		for _, sql := range []string{`DELETE FROM depot_links`, `DELETE FROM depot_valuations`} {
			if _, err := as(t, app, anna.id, sql); !denied(err) {
				t.Errorf("%s: got %v, want a refusal", sql, err)
			}
		}
		// The worker learns who has work without being anybody, and nothing else.
		exec(t, owner, `UPDATE depot_connections SET state = 'active', tokens = 't', tokens_key_id = 'k', next_due_at = now() WHERE id = $1`, anna.depot)
		claim := `SELECT * FROM cashflut_claim_depot_connection(now(), 60, gen_random_uuid())`
		if n, err := as(t, app, uuid.Nil, claim); err != nil || n != 1 {
			t.Errorf("%d due connections, %v", n, err)
		}
		exec(t, owner, `UPDATE depot_connections SET retry_at = now() + interval '1 hour' WHERE id = $1`, anna.depot)
		if n, err := as(t, app, uuid.Nil, claim); err != nil || n != 0 {
			t.Errorf("%d connections before their time, %v", n, err)
		}
	})

	t.Run("a household member reaches no private contract document", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM contract_documents WHERE id = $1`, `UPDATE contract_documents SET name = 'x' WHERE id = $1`,
			`DELETE FROM contract_documents WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.document); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
		// Neither under the space of the contract nor under the own one.
		for _, space := range []uuid.UUID{anna.personal, ben.personal, household} {
			if _, err := as(t, app, ben.id, `INSERT INTO contract_documents (id, space_id, contract_id, object_key, key_id, name, content_type, size_bytes)
				VALUES (gen_random_uuid(), $1, $2, 'files/d', 'k', 'x', 'image/png', 1)`, space, anna.contract); err == nil {
				t.Error("a member attached a document to the contract of another")
			}
		}
	})

	t.Run("a household member reaches no tax mark of another", func(t *testing.T) {
		// Both may mark one transaction of the household, and neither sees the mark of the other.
		exec(t, owner, `INSERT INTO tax_marks (id, user_id, transaction_id, kind_key, booking_date, amount, currency, counterparty_name)
			VALUES (gen_random_uuid(), $1, $2, 'work', current_date, 1, 'EUR', 'x')`, anna.id, anna.sharedTransaction)
		defer exec(t, owner, `DELETE FROM tax_marks WHERE user_id = $1 AND transaction_id = $2`, anna.id, anna.sharedTransaction)
		for sql, id := range map[string]uuid.UUID{
			`SELECT 1 FROM tax_marks WHERE transaction_id = $1`:                    anna.sharedTransaction,
			`UPDATE tax_marks SET note = 'x' WHERE id = $1`:                        anna.taxMark,
			`DELETE FROM tax_marks WHERE id = $1`:                                  anna.taxMark,
			`SELECT 1 FROM tax_receipts WHERE tax_mark_id = $1`:                    anna.taxMark,
			`DELETE FROM tax_receipts WHERE tax_mark_id = $1`:                      anna.taxMark,
			`SELECT 1 FROM tax_kinds WHERE id = $1`:                                anna.taxKind,
			`UPDATE tax_kinds SET name = 'x' WHERE id = $1`:                        anna.taxKind,
			`SELECT 1 FROM tax_marks WHERE kind_id = $1 OR transaction_id IS NULL`: anna.taxKind,
		} {
			if n, err := as(t, app, ben.id, sql, id); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
		// Under the own ID a receipt at the mark of another has no mark to belong to.
		if _, err := as(t, app, ben.id, `INSERT INTO tax_receipts (id, user_id, tax_mark_id, object_key, key_id, name, content_type, size_bytes)
			VALUES (gen_random_uuid(), $1, $2, 'files/z', 'k', 'x', 'image/png', 1)`, ben.id, anna.taxMark); err == nil {
			t.Error("a member attached a receipt to the mark of another")
		}
		if _, err := as(t, app, ben.id, `INSERT INTO tax_marks (id, user_id, transaction_id, kind_id, booking_date, amount, currency, counterparty_name)
			VALUES (gen_random_uuid(), $1, $2, $3, current_date, 1, 'EUR', 'x')`, ben.id, ben.sharedTransaction, anna.taxKind); err == nil {
			t.Error("a member used the kind of another")
		}
	})

	t.Run("the counts of the tax marks", func(t *testing.T) {
		for _, c := range []struct {
			name            string
			user            uuid.UUID
			account         any
			marks, receipts int64
		}{
			{"the manager", anna.id, anna.account, 1, 1},
			{"a member", ben.id, anna.account, 0, 0},
			{"a stranger", stranger.id, anna.account, 0, 0},
			{"nobody", uuid.Nil, anna.account, 0, 0},
			{"the own account", anna.id, nil, 1, 1},
		} {
			var marks, receipts int64
			inTx(t, app, c.user, func(tx pgx.Tx) {
				if err := tx.QueryRow(t.Context(), `SELECT marks, receipts FROM cashflut_count_tax_marks($1, NULL, NULL)`, c.account).Scan(&marks, &receipts); err != nil {
					t.Fatal(err)
				}
			})
			if marks != c.marks || receipts != c.receipts {
				t.Errorf("%s counts %d marks and %d receipts, want %d and %d", c.name, marks, receipts, c.marks, c.receipts)
			}
		}
	})

	t.Run("a household member reaches no private project", func(t *testing.T) {
		// Ben sees the transaction of the household, and not that the project of Anna holds it.
		exec(t, owner, `INSERT INTO project_transactions (id, space_id, project_id, transaction_id)
			VALUES (gen_random_uuid(), $1, $2, $3)`, anna.personal, anna.project, anna.sharedTransaction)
		for _, sql := range []string{
			`SELECT 1 FROM projects WHERE id = $1`, `SELECT 1 FROM project_transactions WHERE project_id = $1`,
			`UPDATE projects SET name = 'x' WHERE id = $1`, `UPDATE project_transactions SET updated_at = now() WHERE project_id = $1`,
			`DELETE FROM project_transactions WHERE project_id = $1`, `DELETE FROM projects WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.project); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
	})

	t.Run("a household member reaches no private goal", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM goals WHERE id = $1`, `UPDATE goals SET amount = 2 WHERE id = $1`, `DELETE FROM goals WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.goal); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
	})

	t.Run("a household member reaches no private budget", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM budgets WHERE id = $1`, `SELECT 1 FROM budget_limits WHERE budget_id = $1`,
			`UPDATE budget_limits SET amount = 2 WHERE budget_id = $1`, `DELETE FROM budgets WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.budget); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
	})

	t.Run("a household member reaches no conversation of another", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM conversations WHERE id = $1`, `SELECT 1 FROM conversation_questions WHERE conversation_id = $1`,
			`UPDATE conversation_questions SET question = 'x' WHERE conversation_id = $1`, `DELETE FROM conversations WHERE id = $1`,
		} {
			if n, err := as(t, app, ben.id, sql, anna.conversation); err != nil || n != 0 {
				t.Errorf("%s: %d rows, %v", sql, n, err)
			}
		}
		// Under the own ID the question of another conversation has no conversation to belong to.
		if _, err := as(t, app, ben.id, `INSERT INTO conversation_questions (id, user_id, conversation_id, question, state)
			VALUES (gen_random_uuid(), $1, $2, 'x', 'answered')`, ben.id, anna.conversation); err == nil {
			t.Error("a member put a question into the conversation of another")
		}
	})

	t.Run("nobody joins or leaves a space by hand", func(t *testing.T) {
		for _, sql := range []string{
			`INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), '` + household.String() + `', 'household', '` + stranger.id.String() + `')`,
			`DELETE FROM space_members`, `UPDATE space_members SET kind = kind`, `DELETE FROM spaces`,
			`UPDATE spaces SET kind = 'personal'`,
		} {
			if _, err := as(t, app, stranger.id, sql); !denied(err) {
				t.Errorf("%s: got %v, want a refusal", sql, err)
			}
		}
	})

	t.Run("the functions of the categories", func(t *testing.T) {
		if _, err := as(t, app, anna.id, `SELECT cashflut_add_default_categories($1, 'personal')`, anna.personal); !denied(err) {
			t.Errorf("the server may add the starting set: %v", err)
		}
		exec(t, owner, `UPDATE accounts SET iban = 'DE89 3704 0044 0532 0130 00' WHERE id = $1`, anna.account)
		exec(t, owner, `UPDATE transactions SET counterparty_iban = 'de89370400440532013000' WHERE account_id = $1 AND amount > 0`, anna.shared)
		for user, want := range map[uuid.UUID]int64{anna.id: 1, ben.id: 1, stranger.id: 0, uuid.Nil: 0} {
			n, err := as(t, app, user, `SELECT cashflut_household_contributions($1)`, household)
			if err != nil || n != want {
				t.Errorf("contributions seen: %d, want %d, %v", n, want, err)
			}
			n, err = as(t, app, user, `SELECT 1 FROM cashflut_contribution_members($1) WHERE transaction_id=$2 AND user_id=$3`,
				household, anna.sharedTransaction, anna.id)
			if err != nil || n != want {
				t.Errorf("member matches: %d, want %d, %v", n, want, err)
			}
		}
		exec(t, owner, `WITH p AS (INSERT INTO household_people(space_id,name,user_id) VALUES($1,'owner',$2) RETURNING id,space_id)
			INSERT INTO household_person_ibans(space_id,person_id,iban) SELECT space_id,id,'DE89370400440532013000' FROM p`, household, anna.id)
		for _, account := range []uuid.UUID{ben.account, ben.shared} {
			exec(t, owner, `UPDATE accounts SET iban='DE89370400440532013000' WHERE id=$1`, account)
			if n, err := as(t, app, anna.id, `SELECT 1 FROM cashflut_contribution_members($1) WHERE user_id IS NOT NULL`, household); err != nil || n != 0 {
				t.Errorf("ambiguous or internal match: %d, %v", n, err)
			}
			if n, err := as(t, app, anna.id, `SELECT 1 FROM contribution_matches WHERE transaction_id=$1`, anna.sharedTransaction); err != nil || n != 0 {
				t.Errorf("registration overrode ambiguous or internal match: %d, %v", n, err)
			}
			exec(t, owner, `UPDATE accounts SET iban=NULL WHERE id=$1`, account)
		}
	})

	t.Run("the functions of the suggestions", func(t *testing.T) {
		exec(t, owner, `UPDATE ai_spaces SET enabled=true`)
		reserve := `SELECT 1 WHERE cashflut_reserve_ai_tokens($1, current_date, $2, 100)`
		for _, c := range []struct {
			name          string
			user, space   uuid.UUID
			tokens, wantN int64
		}{
			{"a member", anna.id, household, 10, 1},
			{"the own space", anna.id, anna.personal, 10, 1},
			{"the space of another", ben.id, anna.personal, 10, 0},
			{"a stranger", stranger.id, household, 10, 0},
			{"nobody", uuid.Nil, household, 10, 0},
			{"more than the budget", anna.id, household, 101, 0},
			{"no tokens", anna.id, household, 0, 0},
		} {
			if n, err := as(t, app, c.user, reserve, c.space, c.tokens); err != nil || n != c.wantN {
				t.Errorf("%s: %d, want %d, %v", c.name, n, c.wantN, err)
			}
		}
		// The sum covers the spaces the caller does not see, and the budget with it.
		exec(t, owner, `UPDATE ai_spaces SET used_on = current_date, used_tokens = 30`)
		var used int64
		if err := app.QueryRow(t.Context(), `SELECT cashflut_ai_tokens_used(current_date)`).Scan(&used); err != nil || used != 120 {
			t.Errorf("%d tokens of four spaces, %v", used, err)
		}
		if n, err := as(t, app, stranger.id, reserve, stranger.personal, int64(1)); err != nil || n != 0 {
			t.Errorf("over the budget of the installation: %d, %v", n, err)
		}
	})

	t.Run("only booking changes write attribution", func(t *testing.T) {
		signIn := connect(t, dbtest.AccountsURL(t, url))
		if _, err := as(t, signIn, anna.id, "SELECT 1 FROM booking_attributions"); !denied(err) {
			t.Fatal("sign-in role can read attribution", err)
		}
		for _, sql := range []string{
			"UPDATE booking_attributions SET percent=0 WHERE transaction_id=$1",
			"DELETE FROM booking_attributions WHERE transaction_id=$1",
		} {
			if _, err := as(t, app, anna.id, sql, anna.transaction); !denied(err) {
				t.Fatal("direct change of attribution allowed", err)
			}
		}
	})

	t.Run("enabled transactions respect both roles", func(t *testing.T) {
		signIn := connect(t, dbtest.AccountsURL(t, url))
		if _, err := as(t, signIn, anna.id, "SELECT 1 FROM enabled_transactions"); !denied(err) {
			t.Fatal("sign-in role can read bookings", err)
		}
		for user, want := range map[uuid.UUID]int64{anna.id: 2, ben.id: 0, stranger.id: 0, uuid.Nil: 0} {
			if n, err := as(t, app, user, "SELECT 1 FROM enabled_transactions WHERE account_id=$1", anna.account); err != nil || n != want {
				t.Fatal("unexpected visibility", n, err)
			}
		}
		exec(t, owner, "UPDATE accounts SET enabled=false WHERE id=$1", anna.account)
		if n, err := as(t, app, anna.id, "SELECT 1 FROM enabled_transactions WHERE account_id=$1", anna.account); err != nil || n != 0 {
			t.Fatal("disabled bookings visible", n, err)
		}
		exec(t, owner, "UPDATE accounts SET enabled=true WHERE id=$1", anna.account)
	})
	t.Run("the view of the statistics", func(t *testing.T) {
		// Every account has two transactions, and its manager a share of 50 % of it. A private one is
		// only in the view person of its owner.
		own := `SELECT 1 FROM counted_transactions v JOIN transactions t ON t.id = v.transaction_id WHERE t.account_id = $1`
		for user, want := range map[uuid.UUID]int64{anna.id: 2, ben.id: 0, stranger.id: 0, uuid.Nil: 0} {
			if n, err := as(t, app, user, own, anna.account); err != nil || n != want {
				t.Errorf("rows of a private account: %d, want %d, %v", n, want, err)
			}
		}
		// Two household accounts with two transactions each: a member gets rows of both members, the
		// share of the own account in the view person and both in the view household.
		for user, want := range map[uuid.UUID]int64{anna.id: 12, ben.id: 12, stranger.id: 0, uuid.Nil: 0} {
			sql := `SELECT 1 FROM counted_transactions v JOIN transactions t ON t.id = v.transaction_id WHERE t.space_id = $1`
			if n, err := as(t, app, user, sql, household); err != nil || n != want {
				t.Errorf("rows of the household: %d, want %d, %v", n, want, err)
			}
		}
		for user, want := range map[uuid.UUID]int64{anna.id: 14, ben.id: 14, stranger.id: 2, uuid.Nil: 0} {
			if n, err := as(t, app, user, `SELECT 1 FROM counted_transactions`); err != nil || n != want {
				t.Errorf("rows in all: %d, want %d, %v", n, want, err)
			}
		}
	})

	t.Run("the setting does not stay on the connection", func(t *testing.T) {
		if _, err := as(t, app, anna.id, "SELECT 1"); err != nil {
			t.Fatal(err)
		}
		for i := range 5 {
			var n int
			if err := app.QueryRow(t.Context(), "SELECT count(*) FROM accounts").Scan(&n); err != nil || n != 0 {
				t.Fatal("rows without a person: " + strconv.Itoa(i) + " " + strconv.Itoa(n))
			}
		}
	})
}

// A view runs with the rights of its owner unless it says otherwise, which bypasses row-level
// security.
func TestEveryViewRunsAsItsCaller(t *testing.T) {
	t.Parallel()
	pool := connect(t, dbtest.NewMigrated(t))
	rows, err := pool.Query(t.Context(), `
		SELECT c.relname, c.relkind = 'v' AND COALESCE('security_invoker=true' = ANY(c.reloptions), false)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('v', 'm') ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	var name string
	var invoker bool
	views := 0
	_, err = pgx.ForEachRow(rows, []any{&name, &invoker}, func() error {
		views++
		if !invoker {
			t.Errorf("view %s does not have security_invoker", name)
		}
		return nil
	})
	if err != nil || views == 0 {
		t.Fatalf("%d views, %v", views, err)
	}
}

// A second read of transactions, joined by id, made the statistics slow under row-level security.
func TestCountedTransactionsReadsTransactionsOncePerView(t *testing.T) {
	t.Parallel()
	app := connect(t, dbtest.AppURL(t, dbtest.NewMigrated(t)))
	for _, view := range []string{"person", "household"} {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		var plan string
		err := app.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) SELECT *, cashflut_eur(adjusted, currency, booking_date) FROM counted_transactions WHERE view = '"+view+"'").Scan(&plan)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(plan, `"Relation Name": "transactions"`) - strings.Count(plan, `"Alias": "attribution_source"`); n != 1 {
			t.Errorf("view %s reads transactions %d times, want 1:\n%s", view, n, plan)
		}
	}
}

func TestHouseholdDisclosure(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	first, second, other := newPerson(), newPerson(), newPerson()
	space, revision := uuid.New(), uuid.New()
	exec(t, owner, `INSERT INTO spaces(id,kind,name) VALUES ($1,'household','h')`, space)
	join := func(user uuid.UUID) {
		t.Helper()
		exec(t, owner, `INSERT INTO space_members(id,space_id,user_id,kind) VALUES(uuidv7(),$1,$2,'household')`, space, user)
	}
	for _, p := range []person{first, second, other} {
		seed(t, owner, p, uuid.Nil)
	}
	join(first.id)
	join(second.id)
	exec(t, owner, `INSERT INTO ai_models(subject_id,provider,endpoint,model,sealed_key,supplier_id) VALUES($1,'openai','https://example.com','test','x',$2)`, space.String(), first.id.String())
	exec(t, owner, `INSERT INTO ai_spaces(id,space_id,enabled,disclosure_revision,disclosure_identity) VALUES(uuidv7(),$1,true,$2,'test')`, space, revision)
	if _, err := as(t, app, first.id, `UPDATE space_members SET confirmed_revision=$1`, revision); !denied(err) {
		t.Fatal("direct confirmation", err)
	}
	confirm := func(user, id uuid.UUID, want bool) {
		t.Helper()
		err := db.InUserTx(t.Context(), app, user, func(q *sqlcgen.Queries) error {
			ok, err := q.ConfirmModel(t.Context(), sqlcgen.ConfirmModelParams{SpaceID: space, Revision: id})
			if ok != want {
				t.Error("wrong confirmation result")
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check := func(pending, enabled, stored bool) {
		t.Helper()
		err := db.InUserTx(t.Context(), app, second.id, func(q *sqlcgen.Queries) error {
			d, err := q.ReadDisclosure(t.Context(), space)
			if d.Pending != pending || d.Enabled != enabled {
				t.Error("wrong disclosure state")
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		row, err := (ai.Postgres{Pool: app}).Read(t.Context(), space.String())
		if err != nil || (row != nil) != stored {
			t.Fatal("wrong model after membership change", err)
		}
	}
	acknowledge := func(user, id uuid.UUID, want bool) {
		t.Helper()
		err := db.InUserTx(t.Context(), app, user, func(q *sqlcgen.Queries) error {
			ok, err := q.AcknowledgeAutomation(t.Context(), sqlcgen.AcknowledgeAutomationParams{SpaceID: space, Revision: id})
			if ok != want {
				t.Error("wrong automation acknowledgment result")
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := as(t, app, first.id, `UPDATE space_members SET automation_revision=$1`, revision); !denied(err) {
		t.Fatal("direct automation acknowledgment", err)
	}
	acknowledge(other.id, revision, false)
	acknowledge(first.id, revision, false)
	confirm(other.id, revision, false)
	confirm(second.id, uuid.New(), false)
	confirm(first.id, revision, true)
	acknowledge(first.id, uuid.New(), false)
	acknowledge(first.id, revision, true)
	check(true, true, true)
	confirm(second.id, revision, true)
	check(false, true, true)
	exec(t, owner, `INSERT INTO sorting_visits(space_id,user_id,seen_through) VALUES($1,$2,now())`, space, second.id)
	exec(t, owner, `DELETE FROM space_members WHERE user_id=$1 AND space_id=$2`, second.id, space)
	var visits int
	if err := owner.QueryRow(t.Context(), "SELECT count(*) FROM sorting_visits WHERE user_id=$1 AND space_id=$2", second.id, space).Scan(&visits); err != nil || visits != 0 {
		t.Fatal("visit survived membership", err)
	}
	join(second.id)
	acknowledge(second.id, revision, false)
	check(true, true, true)
	exec(t, owner, `DELETE FROM space_members WHERE user_id=$1 AND space_id=$2`, first.id, space)
	check(true, false, false)
	confirm(second.id, revision, false)
}

func TestHouseholdAvailability(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	h := uuid.New()
	exec(t, owner, "INSERT INTO spaces(id,kind,name) VALUES ($1,'household','h')", h)
	a, b, c := newPerson(), newPerson(), newPerson()
	seed(t, owner, a, h)
	seed(t, owner, b, h)
	seed(t, owner, c, uuid.Nil)
	exec(t, owner, "UPDATE account_links SET account_id=$1,fetch_state='complete',balance_currencies='{EUR}' WHERE user_id=$2", a.shared, a.id)
	exec(t, owner, "UPDATE bank_connections SET state='active',consent_expires_at=now()+interval '1 day' WHERE id=$1", a.connection)
	check := func(user uuid.UUID, want string) {
		t.Helper()
		n, err := as(t, app, user, "SELECT 1 WHERE COALESCE(cashflut_account_availability($1,'EUR'),'')=$2", a.shared, want)
		if n != 1 || err != nil {
			t.Fatalf("expected %q, got %d rows: %v", want, n, err)
		}
	}
	check(b.id, "never_synced")
	check(c.id, "")
	check(uuid.Nil, "")
	exec(t, owner, "UPDATE bank_connections SET last_synced_at=now()-interval '24 hours' WHERE id=$1", a.connection)
	check(b.id, "stale")
	exec(t, owner, "UPDATE bank_connections SET last_synced_at=now() WHERE id=$1", a.connection)
	check(b.id, "current")
	exec(t, owner, "UPDATE account_links SET balance_currencies='{}' WHERE user_id=$1", a.id)
	check(b.id, "missing")
	exec(t, owner, "UPDATE balances SET source='manual' WHERE account_id=$1", a.shared)
	check(b.id, "manual")
	exec(t, owner, "UPDATE bank_connections SET consent_expires_at=now() WHERE id=$1", a.connection)
	check(b.id, "expired")
	exec(t, owner, "DELETE FROM account_links WHERE user_id=$1", a.id)
	check(b.id, "manual")
	exec(t, owner, "UPDATE balances SET source='import' WHERE account_id=$1", a.shared)
	check(b.id, "manual")
	exec(t, owner, "UPDATE balances SET source=NULL WHERE account_id=$1", a.shared)
	check(b.id, "disconnected")
	exec(t, owner, "UPDATE transactions SET source='manual' WHERE account_id=$1", a.shared)
	check(b.id, "unknown_source")
	exec(t, owner, "UPDATE balances SET source='manual' WHERE account_id=$1", a.shared)
	check(b.id, "manual")
}

func TestBankSessionClaims(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app, accounts := connect(t, url), connect(t, dbtest.AppURL(t, url)), connect(t, dbtest.AccountsURL(t, url))
	for _, sql := range []string{"SELECT id FROM public.pending_bank_sessions", "SELECT id FROM public.cashflut_claim_bank_sessions(1)"} {
		if _, err := accounts.Exec(t.Context(), sql); !denied(err) {
			t.Fatal("accounts access", err)
		}
	}
	seed(t, owner, newPerson(), uuid.Nil)
	seed(t, owner, newPerson(), uuid.Nil)
	exec(t, owner, "UPDATE pending_bank_sessions SET session_id='sealed',key_id='k'")
	claim := func(n int) sqlcgen.ClaimBankSessionsRow {
		t.Helper()
		rows, err := sqlcgen.New(app).ClaimBankSessions(t.Context(), 1)
		if err != nil || len(rows) != n {
			t.Fatalf("claimed %d: %v", len(rows), err)
		}
		if n == 0 {
			return sqlcgen.ClaimBankSessionsRow{}
		}
		return rows[0]
	}
	a, b := claim(1), claim(1)
	if a.ID == b.ID || a.UserID == b.UserID {
		t.Fatal("duplicate claim")
	}
	claim(0)
	exec(t, owner, "UPDATE pending_bank_sessions SET due_at=now() WHERE id=$1", a.ID)
	if c := claim(1); c.ID != a.ID || !c.DueAt.After(a.DueAt) {
		t.Fatal("abandoned lease not renewed")
	}
	if err := db.InUserTx(t.Context(), app, a.UserID, func(q *sqlcgen.Queries) error {
		if _, err := q.ConsumeBankSession(t.Context(), a.ID); !db.IsNoRows(err) {
			return errors.New("activation took claimed consent")
		}
		if _, err := q.ClaimBankSession(t.Context(), a.ID); !db.IsNoRows(err) {
			return errors.New("second claim stole lease")
		}
		n, err := q.FinishBankClaim(t.Context(), sqlcgen.FinishBankClaimParams{ID: a.ID, DueAt: a.DueAt})
		if n != 0 {
			return errors.New("stale claim removed consent")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRecurringForeignKeys(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	h := uuid.New()
	exec(t, owner, `INSERT INTO spaces(id,kind,name) VALUES($1,'household','h')`, h)
	p, other := newPerson(), newPerson()
	seed(t, owner, p, h)
	seed(t, owner, other, uuid.Nil)
	ctx := t.Context()
	var group uuid.UUID
	if err := owner.QueryRow(ctx, `SELECT id FROM recipient_groups WHERE user_id=$1`, other.id).Scan(&group); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, sql string
		args      []any
	}{
		{"booking", `INSERT INTO payment_assignments(space_id,transaction_id) VALUES($1,$2)`, []any{h, p.transaction}},
		{"contract", `INSERT INTO payment_assignments(space_id,transaction_id,contract_id,due_on) VALUES($1,$2,$3,current_date)`, []any{h, p.sharedTransaction, p.contract}},
		{"income", `INSERT INTO payment_assignments(space_id,transaction_id,recurring_income_id,due_on) SELECT $1,$2,id,current_date FROM recurring_incomes WHERE space_id=$3`, []any{h, p.sharedTransaction, p.personal}},
		{"contract category", `UPDATE contracts SET category_id=$1 WHERE space_id=$2`, []any{p.category, h}},
		{"income category", `UPDATE recurring_incomes SET category_id=$1 WHERE space_id=$2`, []any{p.category, h}},
		{"history account", `UPDATE recurring_pattern_history SET account_id=$1 WHERE space_id=$2`, []any{p.account, h}},
		{"history target", `UPDATE recurring_pattern_history SET contract_id=$1, until_on=current_date+1 WHERE space_id=$2`, []any{p.contract, h}},
		{"alias", `INSERT INTO recipient_aliases(user_id,group_id,kind,value) VALUES($1,$2,'name','other')`, []any{p.id, group}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := pgx.BeginFunc(ctx, app, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "SELECT set_config('app.user_id', $1, true)", p.id.String()); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, tc.sql, tc.args...)
				return err
			})
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
				t.Fatalf("expected foreign key violation, got %v", err)
			}
		})
	}
}

func TestReportRateSnapshot(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	ctx := t.Context()
	user := newPerson()
	seed(t, owner, user, uuid.Nil)
	exec(t, owner, "UPDATE additional_bank_balances SET as_of='2025-01-03', amount=-45 WHERE account_id=$1", user.account)
	const insert = "INSERT INTO exchange_rates(currency, rate_date, units_per_eur) VALUES ('USD', $1, $2)"
	exec(t, owner, insert, "2025-01-02", "1.25")
	value := func(q *sqlcgen.Queries, want string) {
		t.Helper()
		got, err := q.ValueAmounts(ctx, sqlcgen.ValueAmountsParams{
			Amounts: []string{"-45"}, Currencies: []string{"USD"}, Days: []string{"2025-01-03"},
		})
		if err != nil || len(got) != 1 || got[0] != want {
			t.Error("unexpected report rate", err)
		}
		balances, err := q.ExportBalances(ctx, sqlcgen.ExportBalancesParams{ManagedBy: user.id, ReportEur: true})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(balances, func(b sqlcgen.ExportBalancesRow) bool {
			return b.Currency == "USD" && b.AmountEur == want
		}) {
			t.Error("exported balance differs from the dated valuation")
		}
	}
	if err := db.InUserReport(ctx, app, user.id, func(q *sqlcgen.Queries) error {
		value(q, "-36.00")
		exec(t, owner, insert, "2025-01-03", "1.50")
		value(q, "-36.00")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.InUserReport(ctx, app, user.id, func(q *sqlcgen.Queries) error {
		value(q, "-30.00")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPopulatedEuroPlans(t *testing.T) {
	t.Parallel()
	url := dbtest.NewMigrated(t)
	owner, app := connect(t, url), connect(t, dbtest.AppURL(t, url))
	user := newPerson()
	seed(t, owner, user, uuid.Nil)
	exec(t, owner, `INSERT INTO exchange_rates(currency,rate_date,units_per_eur)
	SELECT 'USD',date '2000-01-01'+n,1.25 FROM generate_series(1,10000) n`)
	exec(t, owner, `INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, raw_payload, key_id)
	SELECT uuidv7(), $1, $2, n::text, date '2025-01-01'-n%365, -10, 'USD', 'r', 'k'
	FROM generate_series(1,10000) n`, user.personal, user.account)
	exec(t, owner, "ANALYZE exchange_rates")
	exec(t, owner, "ANALYZE transactions")
	inTx(t, app, user.id, func(tx pgx.Tx) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		plan := func(query string, args ...any) string {
			t.Helper()
			var result string
			if err := tx.QueryRow(ctx, "EXPLAIN (ANALYZE, FORMAT JSON) "+query, args...).Scan(&result); err != nil {
				t.Fatal(err)
			}
			return result
		}
		lookup := plan(`SELECT units_per_eur FROM exchange_rates WHERE currency='USD' AND rate_date<=date '2025-01-01' ORDER BY rate_date DESC LIMIT 1`)
		if !strings.Contains(lookup, `"Scan Direction": "Backward"`) || !strings.Contains(lookup, `"Index Cond"`) {
			t.Fatal("quote lookup needs a backward index scan")
		}
		const source = " FROM counted_transactions WHERE view='person' AND user_id=$1 AND currency='USD'"
		for _, query := range []string{"SELECT sum(cashflut_eur(adjusted,currency,booking_date))" + source, "SELECT transaction_id,cashflut_eur(adjusted,currency,booking_date)" + source + " ORDER BY booking_date DESC,transaction_id DESC LIMIT 50"} {
			result := plan(query, user.id)
			if !strings.Contains(result, `"Actual Rows": 10000`) || strings.Count(result, `"Relation Name": "transactions"`)-strings.Count(result, `"Alias": "attribution_source"`) != 1 {
				t.Fatal("unexpected transaction scan in populated report")
			}
		}
	})
}
