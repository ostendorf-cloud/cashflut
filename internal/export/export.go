// SPDX-License-Identifier: Elastic-2.0

// Package export reads what a person takes with them: the accounts they manage, with all their
// transactions, their own shares and settings, the budgets, goals and projects
// they see, their questions and what they want to be notified about. It reads no key and no session.
package export

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/importer"
	"github.com/ostendorf-cloud/cashflut/internal/project"
	"github.com/ostendorf-cloud/cashflut/internal/push"
	"github.com/ostendorf-cloud/cashflut/internal/question"
)

// pageRows is how many transactions one query reads.
const pageRows = 2000

// Service reads exports.
type Service struct {
	pool      *pgxpool.Pool
	reportEUR bool
}

// Reporting keeps the original files unchanged unless the client asks for extra columns.
func (s Service) Reporting(enabled bool) *Service { s.reportEUR = enabled; return &s }

func (s *Service) columns(row []string, extra ...string) []string {
	if s.reportEUR {
		return append(row, extra...)
	}
	return row
}

// New builds a Service.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Data is everything of a person besides who they are.
type Data struct {
	RecipientGroups   []sqlcgen.RecipientGroupsRow
	Assignments       []sqlcgen.ExportAssignmentsRow
	Patterns          []sqlcgen.ExportPatternsRow
	TaxSettings       []sqlcgen.ExportInterestTaxSettingsRow
	Repayments        []sqlcgen.ExportRepaymentsRow
	Expectations      []sqlcgen.ExportExpectationsRow
	RepaymentSettings []sqlcgen.RepaymentSettingsRow
	Preferences       contract.Preferences
	// Household is its name, empty without one.
	Household     string
	People        []sqlcgen.ListHouseholdPeopleRow
	PersonShares  []sqlcgen.ListPersonSharesRow
	Registrations []sqlcgen.ListMemberRegistrationsRow
	Rules         []sqlcgen.ListCategoryRulesRow
	Contributions []sqlcgen.ListRecurringIncomesRow
	Applications  []sqlcgen.ListBankApplicationsRow
	Connections   []sqlcgen.ListConnectionsRow
	Depots        []Depot
	Accounts      []Account
	// Shares are the own shares of household accounts, also of accounts of other members.
	Shares []sqlcgen.ListSharesOfSpacesRow
	// Budgets are the own ones and those of the household, which the person sees and changes.
	Budgets []Budget
	// Goals are the own ones and those of the household.
	Goals []Goal
	// Projects are the own ones and those of the household.
	Projects []Project
	// Conversations are the questions to the own data with their answers.
	Conversations []question.Conversation
	// Notifications is what the person wants to hear about.
	Notifications push.Settings
	// TaxKinds and TaxMarks are the own ones for the tax return.
	TaxKinds []sqlcgen.ListTaxKindsRow
	TaxMarks []TaxMark
}

// Depot is a depot connection without its access, with the accounts that take their value from it.
type Depot struct {
	sqlcgen.ListDepotConnectionsRow
	Links []sqlcgen.ListDepotMappingsRow
}

// Valuation is a complete value of a depot on a day with its positions.
type Valuation struct {
	sqlcgen.ExportDepotValuationsRow
	Positions []sqlcgen.ExportDepotPositionsRow
}

// Budget is a budget with every limit, oldest first.
type Budget struct {
	sqlcgen.ExportBudgetsRow
	Limits []Limit
}

// Project is a project with the transactions it holds of the accounts that the person manages.
type Project struct {
	sqlcgen.ListProjectsRow
	TransactionIDs []uuid.UUID
}

// Goal is a savings goal as it is stored.
type Goal struct {
	sqlcgen.ListGoalsRow
	// AccountName is empty without a linked account that the goal may count.
	AccountName string
}

// Limit is a limit and the day from which it applies.
type Limit struct{ ValidFrom, Amount string }

// Account is a managed account with its rows.
type Account struct {
	Incomes          []sqlcgen.ListRecurringIncomesRow
	IncomeRejections []sqlcgen.ListIncomeRejectionsRow
	sqlcgen.ListAccountsRow
	Balances      []sqlcgen.ExportBalancesRow
	Valuations    []Valuation
	Transactions  []sqlcgen.ExportTransactionsRow
	Imports       []sqlcgen.ExportImportsRow
	Mapping       *importer.Mapping
	Contracts     []Contract
	Rejections    []sqlcgen.ExportContractRejectionsRow
	InterestTerms []sqlcgen.ExportInterestTermsRow
}

// Contract is a contract with the names of its documents.
type Contract struct {
	sqlcgen.ExportContractsRow
	Documents []sqlcgen.ExportContractDocumentsRow
}

func managed(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]sqlcgen.ListAccountsRow, error) {
	rows, err := db.ListAccounts(ctx, q, sqlcgen.ListAccountsParams{UserID: userID, IncludeDisabled: true})
	if err != nil {
		return nil, fmt.Errorf("list the accounts: %w", err)
	}
	out := rows[:0]
	for _, row := range rows {
		if row.ManagedBy == userID {
			out = append(out, row)
		}
	}
	return out, nil
}

// transactions reads every transaction of the managed accounts, oldest first.
func transactions(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, reportEUR bool, each func(sqlcgen.ExportTransactionsRow) error) error {
	params := sqlcgen.ExportTransactionsParams{ReportEur: reportEUR, ManagedBy: userID, MaxRows: pageRows}
	for {
		rows, err := q.ExportTransactions(ctx, params)
		if err != nil {
			return fmt.Errorf("list the transactions: %w", err)
		}
		for _, row := range rows {
			if err := each(row); err != nil {
				return err
			}
		}
		if len(rows) < pageRows {
			return nil
		}
		last := rows[len(rows)-1]
		params.AfterDate, params.AfterID = &last.BookingDate, &last.ID
	}
}

// Cell keeps a spreadsheet from reading a text as a formula.
func Cell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r\n", rune(text[0])) {
		return "'" + text
	}
	return text
}

// NewCSV starts a CSV file with a byte order mark, so that a spreadsheet reads it as UTF-8.
func NewCSV(header ...string) (*bytes.Buffer, *csv.Writer, error) {
	buf := bytes.NewBufferString("\ufeff")
	w := csv.NewWriter(buf)
	return buf, w, w.Write(header)
}

// Bytes is the content of a CSV file of NewCSV.
func Bytes(buf *bytes.Buffer, w *csv.Writer) ([]byte, error) {
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write the file: %w", err)
	}
	return buf.Bytes(), nil
}

// Accounts is the CSV file of the managed accounts.
func (s *Service) Accounts(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	buf, w, err := NewCSV(s.columns([]string{"name", "kind", "currency", "iban", "space", "balance", "balance_date"}, "balance_eur", "missing_rate")...)
	if err != nil {
		return nil, fmt.Errorf("write the file: %w", err)
	}
	err = db.InUserReport(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := managed(ctx, q, userID)
		if err != nil {
			return err
		}
		converted := make([]string, len(rows))
		if s.reportEUR {
			var batch euro.Batch
			for i, a := range rows {
				if a.Balance == "" {
					continue
				}
				day, err := time.Parse(time.DateOnly, a.BalanceAsOf)
				if err != nil {
					return fmt.Errorf("read balance date: %w", err)
				}
				batch.Add(a.Balance, a.Currency, day, func(v string) { converted[i] = v })
			}
			if err := batch.Value(ctx, q); err != nil {
				return err
			}
		}
		for i, a := range rows {
			iban := ""
			if a.Iban != nil {
				iban = *a.Iban
			}
			if err := w.Write(s.columns([]string{Cell(a.Name), a.Kind, a.Currency, Cell(iban), Cell(a.SpaceName), a.Balance, a.BalanceAsOf}, converted[i], strconv.FormatBool(a.Balance != "" && converted[i] == ""))); err != nil {
				return fmt.Errorf("write the file: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return Bytes(buf, w)
}

// Transactions is the CSV file of the transactions of the managed accounts.
func (s *Service) Transactions(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	buf, w, err := NewCSV(s.columns([]string{
		"account", "booking_date", "value_date", "amount", "currency", "counterparty", "iban", "purpose",
		"bank_code", "merchant_category_code", "source",
		"category_key", "category_name", "category_source",
	}, "amount_eur", "missing_rate")...)
	if err != nil {
		return nil, fmt.Errorf("write the file: %w", err)
	}
	err = db.InUserReport(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		return transactions(ctx, q, userID, s.reportEUR, func(t sqlcgen.ExportTransactionsRow) error {
			return w.Write(s.columns([]string{
				Cell(t.AccountName), t.BookingDate, t.ValueDate, t.Amount, t.Currency, Cell(t.CounterpartyName),
				Cell(t.CounterpartyIban), Cell(t.Purpose), Cell(t.BankCode), Cell(t.MerchantCategoryCode), t.Source,
				t.CategoryKey, Cell(t.CategoryName), t.CategorySource,
			}, t.AmountEur, strconv.FormatBool(t.AmountEur == "")))
		})
	})
	if err != nil {
		return nil, err
	}
	return Bytes(buf, w)
}

// Data is everything of a person.
func (s *Service) Data(ctx context.Context, userID uuid.UUID) (out Data, err error) {
	err = db.InUserReport(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		if out.RecipientGroups, err = q.RecipientGroups(ctx, sqlcgen.RecipientGroupsParams{UserID: userID}); err != nil {
			return err
		}
		if out.Assignments, err = q.ExportAssignments(ctx, userID); err != nil {
			return err
		}
		if out.Patterns, err = q.ExportPatterns(ctx, userID); err != nil {
			return err
		}
		out.TaxSettings, err = q.ExportInterestTaxSettings(ctx, userID)
		if err != nil {
			return fmt.Errorf("export interest tax settings: %w", err)
		}
		household, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "household"})
		switch {
		case err == nil:
			out.Household = household.Name
			if out.People, err = q.ListHouseholdPeople(ctx, household.ID); err != nil {
				return fmt.Errorf("export household entries: %w", err)
			}
			if out.PersonShares, err = db.ListPersonShares(ctx, q, userID, nil); err != nil {
				return fmt.Errorf("export household allocations: %w", err)
			}
			if out.Registrations, err = q.ListMemberRegistrations(ctx, household.ID); err != nil {
				return fmt.Errorf("export registrations: %w", err)
			}
			rules, err := q.ListCategoryRules(ctx, sqlcgen.ListCategoryRulesParams{UserID: userID, SpaceID: &household.ID})
			if err != nil {
				return fmt.Errorf("export household rules: %w", err)
			}
			for _, rule := range rules {
				if rule.PersonID != nil {
					out.Rules = append(out.Rules, rule)
				}
			}
			incomes, err := q.ListRecurringIncomes(ctx, sqlcgen.ListRecurringIncomesParams{UserID: userID, IncludeDisabled: true})
			if err != nil {
				return fmt.Errorf("export contribution schedules: %w", err)
			}
			for _, income := range incomes {
				if income.SpaceID == household.ID && income.PersonID != nil {
					out.Contributions = append(out.Contributions, income)
				}
			}
		case !db.IsNoRows(err):
			return fmt.Errorf("find the household: %w", err)
		}
		if out.Preferences, err = contract.ReadPreferences(ctx, q, sqlcgen.GetOverviewSettingsParams{UserID: userID, IncludeDisabled: true}); err != nil {
			return err
		}
		if out.Applications, err = db.ListBankApplications(ctx, q, sqlcgen.ListBankApplicationsParams{UserID: userID}); err != nil {
			return fmt.Errorf("list the applications: %w", err)
		}
		if out.Connections, err = db.ListConnections(ctx, q, sqlcgen.ListConnectionsParams{UserID: userID}); err != nil {
			return fmt.Errorf("list the connections: %w", err)
		}
		if out.Depots, err = depots(ctx, q, userID); err != nil {
			return err
		}
		shares, err := db.ListSharesOfSpaces(ctx, q, userID, nil)
		if err != nil {
			return fmt.Errorf("list the shares: %w", err)
		}
		for _, share := range shares {
			if share.UserID == userID {
				out.Shares = append(out.Shares, share)
			}
		}
		if out.Budgets, err = budgets(ctx, q, userID); err != nil {
			return err
		}
		if out.Goals, err = goals(ctx, q, userID); err != nil {
			return err
		}
		if out.Projects, err = projects(ctx, q, userID); err != nil {
			return err
		}
		if out.Notifications, err = push.ReadSettings(ctx, q, userID); err != nil {
			return err
		}
		if out.Conversations, err = question.All(ctx, q, userID, time.Now()); err != nil {
			return err
		}
		if out.TaxKinds, err = q.ListTaxKinds(ctx, sqlcgen.ListTaxKindsParams{UserID: userID, MaxRows: MaxTaxKinds}); err != nil {
			return fmt.Errorf("list the kinds: %w", err)
		}
		if out.TaxMarks, err = TaxMarks(ctx, q, userID, nil); err != nil {
			return err
		}
		if out.Repayments, err = q.ExportRepayments(ctx, userID); err != nil {
			return fmt.Errorf("export repayments: %w", err)
		}
		if out.Expectations, err = q.ExportExpectations(ctx, userID); err != nil {
			return fmt.Errorf("export expectations: %w", err)
		}
		if out.RepaymentSettings, err = q.RepaymentSettings(ctx, sqlcgen.RepaymentSettingsParams{MaxRows: 1000000}); err != nil {
			return fmt.Errorf("export settings: %w", err)
		}
		out.Accounts, err = accounts(ctx, q, userID, s.reportEUR)
		return err
	})
	return out, err
}

// projects reads the stored projects. What they cost is a computed figure and not part of them.
func projects(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Project, error) {
	rows, err := q.ListProjects(ctx, sqlcgen.ListProjectsParams{UserID: userID, MaxRows: project.MaxRows})
	if err != nil {
		return nil, fmt.Errorf("list the projects: %w", err)
	}
	links, err := q.ExportProjectTransactions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the transactions of the projects: %w", err)
	}
	held := map[uuid.UUID][]uuid.UUID{}
	for _, l := range links {
		held[l.ProjectID] = append(held[l.ProjectID], l.TransactionID)
	}
	out := make([]Project, len(rows))
	for i, row := range rows {
		out[i] = Project{ListProjectsRow: row, TransactionIDs: held[row.ID]}
	}
	return out, nil
}

// goals reads the stored goals. What is saved of them is a computed figure and not part of it.
func goals(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Goal, error) {
	rows, err := q.ListGoals(ctx, sqlcgen.ListGoalsParams{UserID: userID, MaxRows: goal.MaxRows})
	if err != nil {
		return nil, fmt.Errorf("list the goals: %w", err)
	}
	accounts, err := goal.Accounts(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Goal, len(rows))
	for i, row := range rows {
		out[i].ListGoalsRow = row
		if row.AccountID == nil {
			continue
		}
		if a, ok := accounts[goal.AccountKey{ID: *row.AccountID, Currency: row.Currency}]; ok && goal.Counts(row, a) {
			out[i].AccountName = a.Name
		}
	}
	return out, nil
}

// budgets puts the rows of one budget together, which follow each other.
func budgets(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Budget, error) {
	rows, err := q.ExportBudgets(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the budgets: %w", err)
	}
	var out []Budget
	for _, row := range rows {
		if len(out) == 0 || out[len(out)-1].ID != row.ID {
			out = append(out, Budget{ExportBudgetsRow: row})
		}
		last := &out[len(out)-1]
		last.Limits = append(last.Limits, Limit{ValidFrom: row.ValidFrom, Amount: row.Amount})
	}
	return out, nil
}

func depots(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Depot, error) {
	rows, err := db.ListDepotConnections(ctx, q, sqlcgen.ListDepotConnectionsParams{UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list the depot connections: %w", err)
	}
	links, err := db.ListDepotMappings(ctx, q, sqlcgen.ListDepotMappingsParams{UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list the depot links: %w", err)
	}
	out := make([]Depot, len(rows))
	for i, row := range rows {
		out[i].ListDepotConnectionsRow = row
		for _, l := range links {
			if l.ConnectionID == row.ID {
				out[i].Links = append(out[i].Links, l)
			}
		}
	}
	return out, nil
}

// valuations reads the values of every depot of the person with their positions.
func valuations(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Valuation, error) {
	rows, err := q.ExportDepotValuations(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the valuations: %w", err)
	}
	positions, err := q.ExportDepotPositions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the positions: %w", err)
	}
	held := map[uuid.UUID][]sqlcgen.ExportDepotPositionsRow{}
	for _, p := range positions {
		held[p.ValuationID] = append(held[p.ValuationID], p)
	}
	out := make([]Valuation, len(rows))
	for i, row := range rows {
		out[i] = Valuation{ExportDepotValuationsRow: row, Positions: held[row.ID]}
	}
	return out, nil
}

func accounts(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, reportEUR bool) ([]Account, error) {
	rows, err := managed(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Account, 0, len(rows))
	byID := map[uuid.UUID]*Account{}
	for _, row := range rows {
		if a := byID[row.ID]; a != nil {
			a.Currency = "XXX"
			continue
		}
		out = append(out, Account{ListAccountsRow: row})
		byID[row.ID] = &out[len(out)-1]
	}
	incomes, err := q.ListRecurringIncomes(ctx, sqlcgen.ListRecurringIncomesParams{UserID: userID, IncludeDisabled: true})
	if err != nil {
		return nil, err
	}
	incomeAccounts := make(map[uuid.UUID]*Account, len(incomes))
	for _, r := range incomes {
		if a := byID[r.AccountID]; a != nil {
			incomeAccounts[r.ID] = a
			a.Incomes = append(a.Incomes, r)
		}
	}
	rejected, err := q.ListIncomeRejections(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, r := range rejected {
		a := byID[r.AccountID]
		if a == nil {
			continue
		}
		// An accepted suggestion belongs with its income only when both accounts are managed.
		if r.IncomeID != nil {
			a = incomeAccounts[*r.IncomeID]
		}
		if a != nil {
			a.IncomeRejections = append(a.IncomeRejections, r)
		}
	}
	balances, err := q.ExportBalances(ctx, sqlcgen.ExportBalancesParams{ManagedBy: userID, ReportEur: reportEUR})
	if err != nil {
		return nil, fmt.Errorf("list the balances: %w", err)
	}
	for _, b := range balances {
		if a := byID[b.AccountID]; a != nil {
			a.Balances = append(a.Balances, b)
		}
	}
	valuations, err := valuations(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	for _, v := range valuations {
		if a := byID[v.AccountID]; a != nil {
			a.Valuations = append(a.Valuations, v)
		}
	}
	imports, err := q.ExportImports(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the imports: %w", err)
	}
	for _, x := range imports {
		if a := byID[x.AccountID]; a != nil {
			a.Imports = append(a.Imports, x)
		}
	}
	mappings, err := q.ExportCsvMappings(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the mappings: %w", err)
	}
	for _, m := range mappings {
		if a := byID[m.AccountID]; a != nil {
			a.Mapping = &importer.Mapping{}
			if err := json.Unmarshal(m.Mapping, a.Mapping); err != nil {
				return nil, fmt.Errorf("read a mapping: %w", err)
			}
		}
	}
	contracts, err := q.ExportContracts(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the contracts: %w", err)
	}
	documents, err := q.ExportContractDocuments(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the contract documents: %w", err)
	}
	held := map[uuid.UUID][]sqlcgen.ExportContractDocumentsRow{}
	for _, d := range documents {
		held[d.ContractID] = append(held[d.ContractID], d)
	}
	for _, c := range contracts {
		if a := byID[c.AccountID]; a != nil {
			a.Contracts = append(a.Contracts, Contract{ExportContractsRow: c, Documents: held[c.ID]})
		}
	}
	rejections, err := q.ExportContractRejections(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the rejections: %w", err)
	}
	for _, r := range rejections {
		if a := byID[r.AccountID]; a != nil {
			a.Rejections = append(a.Rejections, r)
		}
	}
	terms, err := q.ExportInterestTerms(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the interest terms: %w", err)
	}
	for _, t := range terms {
		if a := byID[t.AccountID]; a != nil {
			a.InterestTerms = append(a.InterestTerms, t)
		}
	}
	err = transactions(ctx, q, userID, reportEUR, func(t sqlcgen.ExportTransactionsRow) error {
		if a := byID[t.AccountID]; a != nil {
			a.Transactions = append(a.Transactions, t)
		}
		return nil
	})
	return out, err
}

// Recurring writes the same groups and order as the screen.
func Recurring(report contract.Report) ([]byte, error) {
	header := []string{"direction", "interval", "interval_count", "interval_unit", "currency", "account", "category", "name", "amount", "next_due_on", "monthly", "estimate", "saving"}
	if report.ReportEUR {
		header = append(header, "amount_eur", "monthly_eur", "missing_rate")
	}
	buf, w, err := NewCSV(header...)
	if err != nil {
		return nil, err
	}
	groups := report.Groups
	if report.Page != nil {
		groups = report.Page
	}
	for _, g := range groups {
		direction := "cost"
		if g.Income {
			direction = "income"
		}
		count := ""
		if g.Count > 0 {
			count = strconv.Itoa(int(g.Count))
		}
		for _, e := range g.Items {
			row := []string{direction, string(g.Interval), count, g.Unit, g.Currency, Cell(e.Account), Cell(e.Category), Cell(e.Name), e.Part.FloatString(2), e.NextDue().Format(time.DateOnly), e.Monthly.FloatString(2), strconv.FormatBool(e.Estimate), strconv.FormatBool(e.Saving)}
			if report.ReportEUR {
				row = append(row, e.AmountEUR, e.MonthlyEUR, strconv.FormatBool(e.AmountEUR == ""))
			}
			if err := w.Write(row); err != nil {
				return nil, err
			}
		}
	}
	return Bytes(buf, w)
}
