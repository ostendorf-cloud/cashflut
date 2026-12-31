// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"mime"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/euro"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// attachment tells the browser to save the answer under this name.
func attachment(name string) *string {
	v := mime.FormatMediaType("attachment", map[string]string{"filename": name})
	return &v
}

func (a *api) ExportAccounts(ctx context.Context, r gen.ExportAccountsRequestObject) (gen.ExportAccountsResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.export, id); err != nil {
		return nil, err
	}
	// The file is built before the first byte, so a failure is an error and not a cut file.
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	data, err := a.Exports.Reporting(r.Params.Reporting != nil).Accounts(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.ExportAccounts200TextcsvResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: gen.ExportAccounts200ResponseHeaders{ContentDisposition: attachment("accounts.csv")},
	}, nil
}

func (a *api) ExportTransactions(ctx context.Context, r gen.ExportTransactionsRequestObject) (gen.ExportTransactionsResponseObject, error) {
	id := userFrom(ctx).ID
	if err := a.limited(a.limits.export, id); err != nil {
		return nil, err
	}
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	data, err := a.Exports.Reporting(r.Params.Reporting != nil).Transactions(ctx, id)
	if err != nil {
		return nil, err
	}
	return gen.ExportTransactions200TextcsvResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
		Headers: gen.ExportTransactions200ResponseHeaders{ContentDisposition: attachment("transactions.csv")},
	}, nil
}

func (a *api) ExportData(ctx context.Context, r gen.ExportDataRequestObject) (gen.ExportDataResponseObject, error) {
	u := userFrom(ctx)
	if err := a.limited(a.limits.export, u.ID); err != nil {
		return nil, err
	}
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	data, err := a.Exports.Reporting(r.Params.Reporting != nil).Data(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := toDataExport(data)
	if r.Params.Reporting != nil {
		var batch euro.Batch
		for i := range out.Accounts {
			acc := &out.Accounts[i]
			for j := range acc.Transactions {
				t := &acc.Transactions[j]
				missing := t.AmountEur == nil
				t.MissingRate = &missing
			}
			for j := range acc.Balances {
				b := &acc.Balances[j]
				day, err := time.Parse(time.DateOnly, b.AsOf)
				if err != nil {
					return nil, err
				}
				batch.Add(b.Amount, b.Currency, day, func(v string) { b.AmountEur = optional(v) })
			}
		}
		if err := batch.Value(ctx, sqlcgen.New(a.Pool)); err != nil {
			return nil, err
		}
	}
	for _, c := range data.Conversations {
		conversation, err := convert[gen.ConversationDetail](c)
		if err != nil {
			return nil, err
		}
		out.Conversations = append(out.Conversations, conversation)
	}
	profile, err := a.Auth.ExportProfile(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	name, err := sqlcgen.New(a.Pool).GetUserName(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("find the name: %w", err)
	}
	out.Person = gen.ExportPerson{Email: u.Email, Name: name, DisplayName: profile.DisplayName}
	if profile.Picture != nil {
		picture := base64.StdEncoding.EncodeToString(profile.Picture)
		out.Person.Picture = &picture
	}
	return gen.ExportData200JSONResponse{
		Body: out, Headers: gen.ExportData200ResponseHeaders{ContentDisposition: attachment("data.json")},
	}, nil
}

func exportNumber(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

func toDataExport(data export.Data) gen.DataExport {
	preferences := toPreferences(data.Preferences)
	out := gen.DataExport{
		InterestTaxSettings: []gen.ExportInterestTaxSettings{},
		OverviewSettings:    &preferences,
		BankApplications:    []gen.BankApplication{}, BankConnections: []gen.ExportConnection{},
		Accounts: []gen.ExportAccount{}, Shares: []gen.ExportShare{}, Budgets: []gen.ExportBudget{}, Goals: []gen.ExportGoal{},
		Projects:             []gen.ExportProject{},
		Conversations:        []gen.ConversationDetail{},
		TaxKinds:             []gen.TaxKind{},
		TaxMarks:             []gen.ExportTaxMark{},
		NotificationSettings: toPushSettings(data.Notifications),
	}
	groups := toRecipientGroups(data.RecipientGroups)
	assignments := []gen.ExportAssignment{}
	for _, x := range data.Assignments {
		assignments = append(assignments, gen.ExportAssignment{TransactionId: x.TransactionID, ContractId: x.ContractID, RecurringIncomeId: x.RecurringIncomeID, DueOn: optional(x.DueOn)})
	}
	periods := map[uuid.UUID][]gen.IncomeChange{}
	patterns := []gen.ExportPattern{}
	for _, x := range data.Patterns {
		if x.RecurringIncomeID != nil {
			periods[*x.RecurringIncomeID] = append(periods[*x.RecurringIncomeID], gen.IncomeChange{EffectiveOn: x.UntilOn, Amount: x.Amount})
		}
		patterns = append(patterns, gen.ExportPattern{ContractId: x.ContractID, RecurringIncomeId: x.RecurringIncomeID, UntilOn: x.UntilOn, AccountId: x.AccountID, Amount: x.Amount, Currency: x.Currency, CounterpartyName: x.CounterpartyName, CounterpartyIban: x.CounterpartyIban, DueOn: x.DueOn, Interval: gen.ContractInterval(x.BillingInterval), IntervalCount: x.IntervalCount, IntervalUnit: x.IntervalUnit})
	}
	out.RecipientGroups, out.PaymentAssignments, out.RecurringPatternHistory = &groups, &assignments, &patterns
	for _, v := range data.TaxSettings {
		out.InterestTaxSettings = append(out.InterestTaxSettings, gen.ExportInterestTaxSettings{SpaceId: v.SpaceID.String(), Settings: gen.InterestTaxSettings{Enabled: &v.Enabled, Rate: v.Rate, AnnualAllowance: v.AnnualAllowance, RemainingAllowance: v.RemainingAllowance, RemainingYear: int(v.RemainingYear)}})
	}
	if data.Household != "" {
		people := []gen.HouseholdPerson{}
		for _, p := range data.People {
			people = append(people, gen.HouseholdPerson{PictureId: p.PictureID, Id: p.ID, Name: p.Name, Color: (*gen.HouseholdPersonColor)(p.Color), Ibans: p.Ibans, UpdatedAt: p.UpdatedAt})
		}
		shares := []gen.AllocationChoice{}
		for _, p := range data.PersonShares {
			shares = append(shares, gen.AllocationChoice{PersonId: &p.PersonID, AccountId: p.AccountID, Percent: p.Percent})
		}
		rules := []gen.CategoryRule{}
		for _, r := range data.Rules {
			rules = append(rules, toRule(r))
		}
		registrations := []gen.MemberRegistration{}
		for _, r := range data.Registrations {
			registrations = append(registrations, gen.MemberRegistration{UserId: r.UserID, Iban: r.Iban})
		}
		incomes, _ := exportIncome(export.Account{Incomes: data.Contributions})
		out.Household = &gen.ExportHousehold{Name: data.Household, People: &people, PersonShares: &shares, Registrations: &registrations, Rules: &rules, Contributions: &incomes}
	}
	for _, x := range data.Applications {
		out.BankApplications = append(out.BankApplications, toApplication(x.ID, x.Provider, x.ApplicationID, x.CreatedAt, x.Name, int(x.ConnectionCount)))
	}
	for _, c := range data.Connections {
		out.BankConnections = append(out.BankConnections, gen.ExportConnection{
			Id: c.ID, BankName: c.BankName, BankCountry: c.BankCountry, State: gen.ConnectionState(c.State),
			ConsentExpiresAt: c.ConsentExpiresAt, LastSyncedAt: c.LastSyncedAt,
		})
	}
	depots := []gen.ExportDepotConnection{}
	for _, d := range data.Depots {
		depots = append(depots, gen.ExportDepotConnection{
			Id: d.ID, Provider: gen.DepotProvider(d.Provider), ClientId: d.ClientID, State: gen.DepotConnectionState(d.State),
			LastSuccessAt: d.LastSuccessAt, Links: toDepotLinks(d.Links),
		})
	}
	out.DepotConnections = &depots
	for _, s := range data.Shares {
		out.Shares = append(out.Shares, gen.ExportShare{AccountId: s.AccountID, Percent: s.Percent})
	}
	for _, k := range data.TaxKinds {
		out.TaxKinds = append(out.TaxKinds, toTaxKind(k.ID, k.Name, k.CreatedAt))
	}
	out.Repayments = []gen.ExportRepayment{}
	out.RepaymentExpectations = []gen.ExportExpectation{}
	out.RepaymentSettings = []gen.RepaymentSetting{}
	for _, r := range data.Repayments {
		out.Repayments = append(out.Repayments, gen.ExportRepayment{Id: r.ID, SpaceId: r.SpaceID, PaymentId: r.PaymentID, PurchaseId: r.PurchaseID, Source: r.Source, Amount: r.Amount, EndReason: r.EndReason})
	}
	for _, e := range data.Expectations {
		out.RepaymentExpectations = append(out.RepaymentExpectations, gen.ExportExpectation{SpaceId: e.SpaceID, PurchaseId: e.PurchaseID, Payer: e.Payer, Source: e.Source})
	}
	for _, r := range data.RepaymentSettings {
		out.RepaymentSettings = append(out.RepaymentSettings, toRepaymentSetting(r))
	}
	for _, m := range data.TaxMarks {
		mark := gen.ExportTaxMark{
			Id: m.ID, TransactionId: m.TransactionID, BookingDate: m.BookingDate, Amount: m.Amount, Currency: m.Currency,
			CounterpartyName: m.CounterpartyName, KindKey: (*gen.TaxKindKey)(m.KindKey), KindName: m.KindName, Note: m.Note,
			TaxYear: exportNumber(m.TaxYear), Year: int(m.Year), Receipts: []gen.ExportTaxReceipt{},
		}
		if m.Personal != "" {
			mark.Personal, mark.Repaid, mark.Remaining = &m.Personal, &m.Repaid, &m.Remaining
		}
		for _, r := range m.Receipts {
			mark.Receipts = append(mark.Receipts, gen.ExportTaxReceipt{
				Name: r.Name, ContentType: r.ContentType, SizeBytes: int(r.SizeBytes), CreatedAt: r.CreatedAt,
			})
		}
		out.TaxMarks = append(out.TaxMarks, mark)
	}
	for _, b := range data.Budgets {
		budget := gen.ExportBudget{
			Id: b.ID, Space: gen.SpaceRef{Id: b.SpaceID, Kind: gen.SpaceKind(b.SpaceKind), Name: b.SpaceName},
			CategoryKey: optional(b.CategoryKey), CategoryName: optional(b.CategoryName),
			Period: gen.BudgetPeriod(b.Period), Currency: b.Currency, CarryOverSince: optional(b.CarryOverSince),
			Limits: []gen.ExportBudgetLimit{},
		}
		for _, l := range b.Limits {
			budget.Limits = append(budget.Limits, gen.ExportBudgetLimit{ValidFrom: l.ValidFrom, Amount: l.Amount})
		}
		out.Budgets = append(out.Budgets, budget)
	}
	for _, g := range data.Goals {
		out.Goals = append(out.Goals, gen.ExportGoal{
			Id: g.ID, Space: gen.SpaceRef{Id: g.SpaceID, Kind: gen.SpaceKind(g.SpaceKind), Name: g.SpaceName},
			Name: g.Name, Amount: g.Amount, Currency: g.Currency, DueOn: optional(g.DueOn),
			AccountName: optional(g.AccountName), Saved: optional(g.SavedAmount),
		})
	}
	for _, p := range data.Projects {
		out.Projects = append(out.Projects, gen.ExportProject{
			Id: p.ID, Space: gen.SpaceRef{Id: p.SpaceID, Kind: gen.SpaceKind(p.SpaceKind), Name: p.SpaceName},
			Name: p.Name, StartsOn: optional(p.StartsOn), EndsOn: optional(p.EndsOn),
			Budget: toProjectBudget(p.BudgetAmount, p.BudgetCurrency), ClosedAt: p.ClosedAt,
			TransactionIds: nonNil(p.TransactionIDs),
		})
	}
	for _, x := range data.Accounts {
		incomes, rejected := exportIncome(x)
		for i, r := range incomes {
			changes := periods[r.Id]
			if len(changes) == 0 {
				continue
			}
			slices.SortFunc(changes, func(a, b gen.IncomeChange) int { return strings.Compare(a.EffectiveOn, b.EffectiveOn) })
			for j := range changes {
				changes[j].Amount = r.Amount
				if j+1 < len(changes) {
					changes[j].Amount = changes[j+1].Amount
				}
			}
			incomes[i].AmountChanges = &changes
		}
		acc := gen.ExportAccount{
			RecurringIncomes: &incomes, IncomeRejections: &rejected,
			Id: x.ID, Name: x.Name, Kind: gen.AccountKind(x.Kind), Currency: x.Currency, Iban: x.Iban,
			Space:    gen.SpaceRef{Id: x.SpaceID, Kind: gen.SpaceKind(x.SpaceKind), Name: x.SpaceName},
			Balances: []gen.ExportBalance{}, Transactions: []gen.ExportTransaction{}, Imports: []gen.ExportImport{},
			DepotValuations: toExportValuations(x.Valuations),
			Institution:     toInstitution(x.InstitutionName, x.InstitutionCountry),
			CsvMapping:      toMapping(x.Mapping),
			Contracts:       []gen.ExportContract{}, ContractRejections: []gen.ExportContractRejection{},
			InterestTerms: []gen.ExportInterestTerm{},
		}
		for _, t := range x.InterestTerms {
			acc.InterestTerms = append(acc.InterestTerms, gen.ExportInterestTerm{
				Id: t.ID, Kind: gen.InterestKind(t.Kind), ValidFrom: t.ValidFrom, Rate: t.Rate,
				Payout: gen.InterestPayout(t.Payout), EndsOn: optional(t.EndsOn),
				AmountLimit: optional(t.AmountLimit), BaseRate: optional(t.BaseRate),
			})
		}
		for _, c := range x.Contracts {
			documents := []gen.ExportContractDocument{}
			for _, d := range c.Documents {
				documents = append(documents, gen.ExportContractDocument{
					Name: d.Name, ContentType: d.ContentType, SizeBytes: int(d.SizeBytes), CreatedAt: d.CreatedAt,
				})
			}
			acc.Contracts = append(acc.Contracts, gen.ExportContract{
				CategoryId: c.CategoryID, Id: c.ID, Name: c.Name, Amount: c.Amount, Currency: c.Currency, Interval: gen.ContractInterval(c.BillingInterval), IntervalCount: c.IntervalCount, IntervalUnit: (*gen.ExportContractIntervalUnit)(c.IntervalUnit),
				DueOn: c.DueOn, NoticeCount: exportNumber(c.NoticeCount), NoticeUnit: (*gen.NoticeUnit)(c.NoticeUnit),
				EndsOn: optional(c.EndsOn), RenewalMonths: exportNumber(c.RenewalMonths), PriceNote: c.PriceNote,
				Saving: c.IsSaving, CounterpartyName: c.CounterpartyName, CounterpartyIban: c.CounterpartyIban,
				Documents: documents,
			})
		}
		for _, r := range x.Rejections {
			acc.ContractRejections = append(acc.ContractRejections, gen.ExportContractRejection{
				Id: r.ID, CounterpartyName: r.CounterpartyName, CounterpartyIban: r.CounterpartyIban, Amount: r.Amount,
				Currency: r.Currency, Interval: gen.ContractInterval(r.BillingInterval), IntervalCount: r.IntervalCount, IntervalUnit: (*gen.ExportContractRejectionIntervalUnit)(r.IntervalUnit), LastChargeOn: r.LastChargeOn,
			})
		}
		for _, b := range x.Balances {
			acc.Balances = append(acc.Balances, gen.ExportBalance{Currency: b.Currency, Amount: b.Amount, AsOf: b.AsOf})
		}
		for _, t := range x.Transactions {
			acc.Transactions = append(acc.Transactions, gen.ExportTransaction{
				Id: t.ID, BookingDate: t.BookingDate, ValueDate: optional(t.ValueDate), Amount: t.Amount, Currency: t.Currency, AmountEur: optional(t.AmountEur),
				CounterpartyName: t.CounterpartyName, CounterpartyIban: t.CounterpartyIban, Purpose: t.Purpose,
				BankCode: t.BankCode, MerchantCategoryCode: t.MerchantCategoryCode, Source: gen.TransactionSource(t.Source),
				CategoryKey: optional(t.CategoryKey), CategoryName: optional(t.CategoryName),
				CategorySource:       (*gen.CategorySource)(optional(t.CategorySource)),
				SuggestedCategoryKey: optional(t.SuggestedCategoryKey), SuggestedCategoryName: optional(t.SuggestedCategoryName),
				SuggestionSource: (*gen.SuggestionSource)(optional(t.SuggestionSource)),
			})
		}
		for _, i := range x.Imports {
			acc.Imports = append(acc.Imports, gen.ExportImport{
				Id: i.ID, CreatedAt: i.CreatedAt, Format: gen.ImportFormat(i.Format), Inserted: int(i.Inserted),
				FirstDate: optional(i.FirstDate), LastDate: optional(i.LastDate), UndoneAt: i.UndoneAt,
			})
		}
		out.Accounts = append(out.Accounts, acc)
	}
	return out
}

func toExportValuations(rows []export.Valuation) *[]gen.ExportDepotValuation {
	out := make([]gen.ExportDepotValuation, 0, len(rows))
	for _, v := range rows {
		valuation := gen.ExportDepotValuation{
			AsOf: v.AsOf, Currency: v.Currency, Amount: v.Amount, FetchedAt: v.FetchedAt, BrokerReadAt: v.BrokerAt,
			QuotedAt: v.QuotedAt, Positions: []gen.DepotPosition{},
		}
		for _, p := range v.Positions {
			valuation.Positions = append(valuation.Positions, gen.DepotPosition{
				Id: p.ID, Name: p.Name, Isin: p.Isin, Currency: p.Currency, QuoteCurrency: p.QuoteCurrency, Shares: optional(p.Shares),
				PurchasePrice: optional(p.PurchasePrice), CurrentPrice: optional(p.CurrentPrice), Value: p.Value, Gain: optional(p.Gain),
				QuotedAt: p.QuotedAt,
			})
		}
		out = append(out, valuation)
	}
	return &out
}
