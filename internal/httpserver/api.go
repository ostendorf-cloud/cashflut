// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/household"
	"github.com/ostendorf-cloud/cashflut/internal/page"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
	"github.com/ostendorf-cloud/cashflut/internal/title"
)

// api implements the operations of the contract. A refusal is an error, which responseError turns
// into a problem.
type api struct{ *server }

var _ gen.StrictServerInterface = (*api)(nil)

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (a *api) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	u := userFrom(ctx)
	mail := a.Auth.MailEnabled()
	me := gen.Me{Id: u.ID, Email: u.Email, DeletionMail: &mail}
	err := db.InUserTx(ctx, a.Pool, u.ID, func(q *sqlcgen.Queries) error {
		var err error
		if me.Name, err = q.GetUserName(ctx, u.ID); err != nil {
			return fmt.Errorf("find the name: %w", err)
		}
		personal, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: u.ID, Kind: "personal"})
		if err != nil {
			return fmt.Errorf("find the personal space: %w", err)
		}
		me.PersonalSpaceId = personal.ID
		h, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: u.ID, Kind: "household"})
		if db.IsNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the household: %w", err)
		}
		me.Household = &gen.HouseholdRef{Id: h.ID, Name: h.Name}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(me), nil
}

func toHousehold(h household.Household) gen.Household {
	out := gen.Household{Id: h.ID, Name: h.Name, Members: []gen.Person{}}
	people := make([]gen.HouseholdPerson, 0, len(h.People))
	for _, p := range h.People {
		people = append(people, gen.HouseholdPerson{PictureId: p.PictureID, Id: p.ID, Name: p.Name, Color: (*gen.HouseholdPersonColor)(p.Color), Ibans: p.Ibans, UpdatedAt: p.UpdatedAt})
	}
	out.People = &people
	for _, m := range h.Members {
		out.Members = append(out.Members, gen.Person{UserId: m.UserID, Name: m.Name, Email: m.Email})
	}
	return out
}

func (a *api) CreateHousehold(ctx context.Context, r gen.CreateHouseholdRequestObject) (gen.CreateHouseholdResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	h, err := a.Households.Create(ctx, userFrom(ctx).ID, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.CreateHousehold201JSONResponse(toHousehold(h)), nil
}

func (a *api) GetHousehold(ctx context.Context, r gen.GetHouseholdRequestObject) (gen.GetHouseholdResponseObject, error) {
	h, err := a.Households.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetHousehold200JSONResponse(toHousehold(h)), nil
}

func (a *api) UpdateHousehold(ctx context.Context, r gen.UpdateHouseholdRequestObject) (gen.UpdateHouseholdResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	h, err := a.Households.Rename(ctx, userFrom(ctx).ID, r.Id, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.UpdateHousehold200JSONResponse(toHousehold(h)), nil
}

func (a *api) AddHouseholdPerson(ctx context.Context, r gen.AddHouseholdPersonRequestObject) (gen.AddHouseholdPersonResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	h, err := a.Households.AddPerson(ctx, userFrom(ctx).ID, r.Id, r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.AddHouseholdPerson201JSONResponse(toHousehold(h)), nil
}

func (a *api) LeaveHousehold(ctx context.Context, r gen.LeaveHouseholdRequestObject) (gen.LeaveHouseholdResponseObject, error) {
	if err := a.Households.Leave(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.LeaveHousehold204Response{}, nil
}

// invitationState says expired for an open invitation whose end has passed.
func (a *api) invitationState(state string, expires time.Time) gen.InvitationState {
	if state == "open" && !a.Now().Before(expires) {
		return "expired"
	}
	return gen.InvitationState(state)
}

func (a *api) ListInvitations(ctx context.Context, r gen.ListInvitationsRequestObject) (gen.ListInvitationsResponseObject, error) {
	rows, err := a.Households.Invitations(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(i sqlcgen.ListInvitationsRow) uuid.UUID { return i.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListInvitations200JSONResponse{Items: []gen.Invitation{}, NextCursor: next}
	for _, i := range rows {
		out.Items = append(out.Items, gen.Invitation{Id: i.ID, Email: i.Email, State: a.invitationState(i.State, i.ExpiresAt), InvitedByName: i.InvitedByName, ExpiresAt: i.ExpiresAt})
	}
	return out, nil
}

func (a *api) CreateInvitation(ctx context.Context, r gen.CreateInvitationRequestObject) (gen.CreateInvitationResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	u := userFrom(ctx)
	name, err := sqlcgen.New(a.Pool).GetUserName(ctx, u.ID)
	if err != nil {
		return nil, fmt.Errorf("find the name: %w", err)
	}
	i, err := a.Households.Invite(ctx, u.ID, r.Id, r.Body.Email, r.Body.PersonId)
	if err != nil {
		return nil, err
	}
	return gen.CreateInvitation201JSONResponse{Id: i.ID, Email: i.Email, State: gen.InvitationState(i.State), InvitedByName: name, ExpiresAt: i.ExpiresAt}, nil
}

func (a *api) WithdrawInvitation(ctx context.Context, r gen.WithdrawInvitationRequestObject) (gen.WithdrawInvitationResponseObject, error) {
	if err := a.Households.Withdraw(ctx, userFrom(ctx).ID, r.Id, r.InvitationId); err != nil {
		return nil, err
	}
	return gen.WithdrawInvitation204Response{}, nil
}

func (a *api) ListReceivedInvitations(ctx context.Context, r gen.ListReceivedInvitationsRequestObject) (gen.ListReceivedInvitationsResponseObject, error) {
	rows, err := a.Households.Received(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, rows, func(i sqlcgen.ListReceivedInvitationsRow) uuid.UUID { return i.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListReceivedInvitations200JSONResponse{Items: []gen.ReceivedInvitation{}, NextCursor: next}
	for _, i := range rows {
		out.Items = append(out.Items, gen.ReceivedInvitation{
			Id: i.ID, HouseholdId: i.SpaceID, HouseholdName: i.SpaceName,
			InvitedByName: i.InvitedByName, InvitedByEmail: i.InvitedByEmail, ExpiresAt: i.ExpiresAt,
		})
	}
	return out, nil
}

func (a *api) AcceptInvitation(ctx context.Context, r gen.AcceptInvitationRequestObject) (gen.AcceptInvitationResponseObject, error) {
	h, err := a.Households.Accept(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.AcceptInvitation200JSONResponse(toHousehold(h)), nil
}

func (a *api) DeclineInvitation(ctx context.Context, r gen.DeclineInvitationRequestObject) (gen.DeclineInvitationResponseObject, error) {
	if err := a.Households.Decline(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeclineInvitation204Response{}, nil
}

func toApplication(id uuid.UUID, provider, applicationID string, created time.Time, name string, count int) gen.BankApplication {
	return gen.BankApplication{Name: name, ConnectionCount: count, Id: id, Provider: provider, ApplicationId: applicationID, CreatedAt: created}
}

func (a *api) ListBankApplications(ctx context.Context, r gen.ListBankApplicationsRequestObject) (gen.ListBankApplicationsResponseObject, error) {
	after, limit, err := page.Bounds(r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	rows, err := a.Connections.Applications(ctx, userFrom(ctx).ID, after, limit)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, nil, rows, func(x sqlcgen.ListBankApplicationsRow) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListBankApplications200JSONResponse{Items: []gen.BankApplication{}, NextCursor: next, RedirectUrl: a.Connections.RedirectURL()}
	for _, x := range rows {
		out.Items = append(out.Items, toApplication(x.ID, x.Provider, x.ApplicationID, x.CreatedAt, x.Name, int(x.ConnectionCount)))
	}
	return out, nil
}

func (a *api) CreateBankApplication(ctx context.Context, r gen.CreateBankApplicationRequestObject) (gen.CreateBankApplicationResponseObject, error) {
	if r.Body == nil || r.Body.PrivateKey == nil {
		return nil, fault.Invalid
	}
	id := userFrom(ctx).ID
	if ok, retry := a.limits.application.Allow(id.String()); !ok {
		at := a.Now().Add(retry)
		return nil, &fault.Error{Status: 429, Code: "rate_limited", RetryAt: &at}
	}
	x, err := a.Connections.CreateApplication(ctx, id, r.Body.ApplicationId, secret.String(*r.Body.PrivateKey), r.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.CreateBankApplication201JSONResponse(toApplication(x.ID, x.Provider, x.ApplicationID, x.CreatedAt, x.Name, 0)), nil
}

func (a *api) RenameBankApplication(ctx context.Context, r gen.RenameBankApplicationRequestObject) (gen.RenameBankApplicationResponseObject, error) {
	if err := a.Connections.RenameApplication(ctx, userFrom(ctx).ID, r.Id, r.Body.Name); err != nil {
		return nil, err
	}
	return gen.RenameBankApplication204Response{}, nil
}

func (a *api) DeleteBankApplication(ctx context.Context, r gen.DeleteBankApplicationRequestObject) (gen.DeleteBankApplicationResponseObject, error) {
	if err := a.Connections.DeleteApplication(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteBankApplication204Response{}, nil
}

func (a *api) ListBankCountries(ctx context.Context, r gen.ListBankCountriesRequestObject) (gen.ListBankCountriesResponseObject, error) {
	codes, err := a.Connections.Countries(ctx, userFrom(ctx).ID, r.Params.BankApplicationId)
	if err != nil {
		return nil, err
	}
	id := func(code string) uuid.UUID { return uuid.NewSHA1(uuid.NameSpaceOID, []byte(code)) }
	items, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, codes, id)
	if err != nil {
		return nil, err
	}
	return gen.ListBankCountries200JSONResponse{Items: items, NextCursor: next}, nil
}

func (a *api) ListBanks(ctx context.Context, r gen.ListBanksRequestObject) (gen.ListBanksResponseObject, error) {
	country := r.Params.Country
	if len(country) != 2 || strings.ToUpper(country) != country {
		return nil, fault.Invalid
	}
	banks, err := a.Connections.Banks(ctx, userFrom(ctx).ID, country, r.Params.BankApplicationId)
	if err != nil {
		return nil, err
	}
	// A bank has no id, so the cursor is one made of its name.
	id := func(b connection.Bank) uuid.UUID {
		return uuid.NewSHA1(uuid.NameSpaceOID, []byte(b.Country+" "+b.Name))
	}
	banks, next, err := page.Cut(r.Params.Limit, r.Params.Cursor, banks, id)
	if err != nil {
		return nil, err
	}
	out := gen.ListBanks200JSONResponse{Items: []gen.Bank{}, NextCursor: next}
	for _, b := range banks {
		item := gen.Bank{Name: b.Name, Country: b.Country, LogoId: b.LogoID}
		if b.BIC != "" {
			item.Bic = &b.BIC
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func toConnection(c connection.Connection) gen.BankConnection {
	out := gen.BankConnection{
		BankApplicationId: c.BankApplicationID, Id: c.ID, BankName: c.BankName, BankCountry: c.BankCountry, State: gen.ConnectionState(c.State),
		ConsentExpiresAt: c.ConsentExpiresAt, LastSyncedAt: c.LastSyncedAt, NextSyncPossibleAt: c.NextSync,
		NextScheduledSyncAt: c.NextScheduled, LogoId: c.LogoID,
	}
	if r := c.LastRun; r != nil {
		out.LastRun = &gen.SyncRun{State: gen.SyncState(r.State), ErrorCode: r.ErrorCode, Inserted: int(r.Inserted), FinishedAt: r.FinishedAt}
	}
	return out
}

func (a *api) ListBankConnections(ctx context.Context, r gen.ListBankConnectionsRequestObject) (gen.ListBankConnectionsResponseObject, error) {
	after, limit, err := page.Bounds(r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	rows, err := a.Connections.Connections(ctx, userFrom(ctx).ID, after, limit)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, nil, rows, func(c connection.Connection) uuid.UUID { return c.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListBankConnections200JSONResponse{Items: []gen.BankConnection{}, NextCursor: next}
	for _, c := range rows {
		out.Items = append(out.Items, toConnection(c))
	}
	return out, nil
}

func (a *api) CreateBankConnection(ctx context.Context, r gen.CreateBankConnectionRequestObject) (gen.CreateBankConnectionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	c, err := a.Connections.Create(ctx, userFrom(ctx).ID, r.Body.BankName, r.Body.BankCountry, r.Body.BankApplicationId)
	if err != nil {
		return nil, err
	}
	return gen.CreateBankConnection201JSONResponse(toConnection(c)), nil
}

func (a *api) DeleteBankConnection(ctx context.Context, r gen.DeleteBankConnectionRequestObject) (gen.DeleteBankConnectionResponseObject, error) {
	if err := a.Connections.Delete(ctx, userFrom(ctx).ID, r.Id); err != nil {
		return nil, err
	}
	return gen.DeleteBankConnection204Response{}, nil
}

func (a *api) AuthorizeBankConnection(ctx context.Context, r gen.AuthorizeBankConnectionRequestObject) (gen.AuthorizeBankConnectionResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	target, err := a.Connections.Authorize(ctx, userFrom(ctx).ID, r.Id, locale(string(r.Body.Locale)))
	if err != nil {
		return nil, err
	}
	return gen.AuthorizeBankConnection200JSONResponse{AuthorizationUrl: target}, nil
}

func (a *api) SyncBankConnection(ctx context.Context, r gen.SyncBankConnectionRequestObject) (gen.SyncBankConnectionResponseObject, error) {
	data, _ := ctx.Value(syncKey{}).(bank.RequestData)
	if err := a.Connections.Sync(ctx, userFrom(ctx).ID, r.Id, data); err != nil {
		return nil, err
	}
	return gen.SyncBankConnection202Response{}, nil
}

// toInstitution is nil for an account without a bank or broker.
func toInstitution(name, country *string) *gen.Institution {
	if name == nil || country == nil {
		return nil
	}
	return &gen.Institution{Name: *name, Country: *country}
}

func toAccount(x account.Account) gen.Account {
	out := gen.Account{
		Id: x.ID, Name: x.Name, Kind: gen.AccountKind(x.Kind), Currency: x.Currency, Iban: x.Iban,
		Space:     gen.SpaceRef{Id: x.SpaceID, Kind: gen.SpaceKind(x.SpaceKind), Name: x.SpaceName},
		ManagedBy: gen.Person{UserId: x.ManagedBy, Name: x.ManagerName, Email: x.ManagerEmail},
		Shares:    []gen.Share{}, MySharePercent: x.MySharePercent, UnassignedPercent: x.Unassigned, MyBalance: optional(x.MyBalance),
		Institution: toInstitution(x.InstitutionName, x.InstitutionCountry), LogoId: x.LogoID, PictureId: x.PictureID,
	}
	if x.KindConfirmationNeeded {
		out.KindConfirmationNeeded = &x.KindConfirmationNeeded
	}
	if x.CurrencyDefaulted {
		out.CurrencyDefaulted = &x.CurrencyDefaulted
	}
	if x.BankName != nil {
		out.BankName, out.NameOverridden = x.BankName, x.NameOverridden
	}
	if x.BankKind != nil {
		out.BankKind, out.KindOverridden = (*gen.AccountKind)(x.BankKind), x.KindOverridden
	}
	people := make([]gen.PersonShare, 0, len(x.PersonShares))
	for _, p := range x.PersonShares {
		people = append(people, gen.PersonShare{PersonId: p.PersonID, Percent: p.Percent})
	}
	out.PersonShares = &people
	for _, s := range x.Shares {
		out.Shares = append(out.Shares, gen.Share{UserId: s.UserID, Name: s.Name, Email: s.Email, Percent: s.Percent})
	}
	for _, b := range x.Balances {
		entry := gen.AccountBalance{Currency: b.Currency, MyBalance: optional(b.MyBalance)}
		if b.Balance != "" {
			entry.Balance = &gen.Balance{Amount: b.Balance, AsOf: b.BalanceAsOf, Source: (*gen.BalanceSource)(optional(b.BalanceSource))}
		}
		if state := x.BalanceState(b.Currency); state != "" {
			entry.State = (*gen.BalanceState)(&state)
			allowed := state == account.BalanceMissing
			entry.EntryAllowed = &allowed
		}
		out.Balances = append(out.Balances, entry)
	}
	if x.Balance != "" {
		out.Balance = &gen.Balance{Amount: x.Balance, AsOf: x.BalanceAsOf, Source: (*gen.BalanceSource)(optional(x.BalanceSource))}
	}
	if c := x.Connection; c != nil {
		if c.UnreadableEntries > 0 {
			count := int(c.UnreadableEntries)
			out.UnreadableEntries = &count
		}
		state := gen.ConnectionState(c.State)
		out.Connected, out.ConnectionState, out.SyncedAt = true, &state, c.LastSyncedAt
	}
	valuation := toValuation(x.Valuation)
	out.Valuation = &valuation
	return out
}

func (a *api) ListAccounts(ctx context.Context, r gen.ListAccountsRequestObject) (gen.ListAccountsResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	management := r.Params.Connections != nil && *r.Params.Connections
	read := a.Accounts.List
	if management {
		read = a.Accounts.Connected
	}
	after, limit, err := page.Bounds(r.Params.Limit, r.Params.Cursor)
	if err != nil {
		return nil, err
	}
	rows, err := read(ctx, userFrom(ctx).ID, after, limit)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(r.Params.Limit, nil, rows, func(x account.Account) uuid.UUID { return x.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListAccounts200JSONResponse{Items: []gen.Account{}, NextCursor: next}
	for _, x := range rows {
		item := toAccount(x)
		if management {
			item.Enabled = &x.Enabled
			item.ConnectionId = x.Parent()
			item.CounterpartId = x.Counterpart
		}
		out.Items = append(out.Items, item)
	}
	if r.Params.Reporting != nil {
		if err := a.valueAccounts(ctx, out.Items); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (a *api) GetAccount(ctx context.Context, r gen.GetAccountRequestObject) (gen.GetAccountResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	x, err := a.Accounts.Get(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	items := []gen.Account{toAccount(x)}
	if r.Params.Reporting != nil {
		if err := a.valueAccounts(ctx, items); err != nil {
			return nil, err
		}
	}
	return gen.GetAccount200JSONResponse(items[0]), nil
}

func (a *api) UpdateAccount(ctx context.Context, r gen.UpdateAccountRequestObject) (gen.UpdateAccountResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	var institution *account.Institution
	if i := r.Body.Institution; i != nil {
		institution = &account.Institution{Name: i.Name, Country: i.Country}
	}
	x, err := a.Accounts.Update(ctx, userFrom(ctx).ID, r.Id, account.Edit{
		Institution: institution, ClearInstitution: r.Body.ClearInstitution != nil && *r.Body.ClearInstitution,
		Name: r.Body.Name, Kind: (*string)(r.Body.Kind),
		ResetName: r.Body.ResetName != nil && *r.Body.ResetName,
		ResetKind: r.Body.ResetKind != nil && *r.Body.ResetKind,
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateAccount200JSONResponse(toAccount(x)), nil
}

func (a *api) DeleteAccount(ctx context.Context, r gen.DeleteAccountRequestObject) (gen.DeleteAccountResponseObject, error) {
	var expected string
	if r.Params.XDocumentSet != nil {
		expected = *r.Params.XDocumentSet
	}
	if err := a.Accounts.Delete(ctx, userFrom(ctx).ID, r.Id, expected); err != nil {
		return nil, err
	}
	return gen.DeleteAccount204Response{}, nil
}

func (a *api) UpdateHouseholdShares(ctx context.Context, r gen.UpdateHouseholdSharesRequestObject) (gen.UpdateHouseholdSharesResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	splits := make([]account.Split, 0, len(r.Body.Accounts))
	for _, input := range r.Body.Accounts {
		if input.Shares == nil || input.PersonShares == nil || input.Original.Shares == nil || input.Original.PersonShares == nil {
			return nil, fault.SharesInvalid
		}
		split := account.Split{AccountID: input.AccountId, Members: []account.ShareInput{}, People: []account.ShareInput{}}
		for _, m := range input.Shares {
			split.Members = append(split.Members, account.ShareInput{UserID: m.UserId, Percent: m.Percent})
		}
		for _, p := range input.PersonShares {
			split.People = append(split.People, account.ShareInput{UserID: p.PersonId, Percent: p.Percent})
		}
		for _, m := range input.Original.Shares {
			split.OriginalMembers = append(split.OriginalMembers, account.ShareInput{UserID: m.UserId, Percent: m.Percent})
		}
		for _, p := range input.Original.PersonShares {
			split.OriginalPeople = append(split.OriginalPeople, account.ShareInput{UserID: p.PersonId, Percent: p.Percent})
		}
		splits = append(splits, split)
	}
	if err := a.Accounts.UpdateShares(ctx, userFrom(ctx).ID, r.Id, splits); err != nil {
		return nil, err
	}
	return gen.UpdateHouseholdShares204Response{}, nil
}

func (a *api) AssignAccount(ctx context.Context, r gen.AssignAccountRequestObject) (gen.AssignAccountResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	var shares []account.ShareInput
	if r.Body.Shares != nil {
		shares = []account.ShareInput{}
		for _, s := range *r.Body.Shares {
			shares = append(shares, account.ShareInput{UserID: s.UserId, Percent: s.Percent})
		}
	}
	var people []account.ShareInput
	if r.Body.PersonShares != nil {
		people = []account.ShareInput{}
		for _, p := range *r.Body.PersonShares {
			people = append(people, account.ShareInput{UserID: p.PersonId, Percent: p.Percent})
		}
	}
	x, err := a.Accounts.Assign(ctx, userFrom(ctx).ID, r.Id, r.Body.HouseholdId, shares, people)
	if err != nil {
		return nil, err
	}
	return gen.AssignAccount200JSONResponse(toAccount(x)), nil
}

func scoreValue(n *int16) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

// toSuggestion returns the suggestion that a person sees: only while nothing sorted the
// transaction.
func toSuggestion(t sqlcgen.ListTransactionsRow) *gen.CategorySuggestion {
	if t.CategorySource != "" || t.SuggestedCategoryID == nil {
		return nil
	}
	return &gen.CategorySuggestion{AiScore: scoreValue(t.AiScore), AiRawScore: scoreValue(t.AiRawScore), CategoryId: *t.SuggestedCategoryID, Source: gen.SuggestionSource(t.SuggestionSource)}
}

// titleOf returns the title of a booking as its two fields, of which one is nil.
func titleOf(e title.Entry) (text *string, key *gen.TitleKey) {
	t := title.Of(e)
	return optional(t.Text), (*gen.TitleKey)(optional(t.Key))
}

func toTransaction(t sqlcgen.ListTransactionsRow) gen.Transaction {
	if t.Source != string(gen.TransactionSourceManual) {
		t.Purpose = bank.ParsePurpose(t.Purpose).Purpose
	}
	text, key := titleOf(title.Entry{Counterparty: t.CounterpartyName, Purpose: t.Purpose, Fallback: t.TitleFallback, Kind: t.TitleKind, Amount: t.Amount})
	out := gen.Transaction{
		Title: text, TitleKey: key, OwnIban: optional(t.OwnIban), OwnTransfer: &t.OwnTransfer,
		Id: t.ID, AccountId: t.AccountID, AccountName: t.AccountName, SpaceId: t.SpaceID,
		BookingDate: t.BookingDate, ValueDate: optional(t.ValueDate), Amount: t.Amount, Currency: t.Currency,
		CounterpartyName: t.CounterpartyName, CounterpartyIban: t.CounterpartyIban, Purpose: t.Purpose,
		BankCode: t.BankCode, MerchantCategoryCode: t.MerchantCategoryCode, Source: gen.TransactionSource(t.Source),
		CategoryId: t.CategoryID, CategorySource: (*gen.CategorySource)(optional(t.CategorySource)),
		Suggestion: toSuggestion(t), ProjectIds: nonNil(t.ProjectIds), TaxMarkId: t.TaxMarkID,
	}
	if t.MatchedUserID != nil || t.MatchedPersonID != nil {
		out.MatchedPersonId = t.MatchedPersonID
		out.MatchedUserId, out.ContributionConflict = t.MatchedUserID, &t.ContributionConflict
	}
	if t.CategorySource == "ai" {
		out.AiScore, out.AiRawScore = scoreValue(t.AiScore), scoreValue(t.AiRawScore)
		out.AiRunId, out.AiAppliedAt = t.AiRunID, t.AiAppliedAt
	}
	return out
}

func (a *api) ListTransactions(ctx context.Context, r gen.ListTransactionsRequestObject) (gen.ListTransactionsResponseObject, error) {
	p := r.Params
	if p.Reporting != nil && !p.Reporting.Valid() {
		return nil, fault.Invalid
	}
	f := account.Filter{ReportEUR: p.Reporting != nil, AccountID: p.AccountId, SpaceID: p.SpaceId, Search: p.Q, Limit: p.Limit, Cursor: p.Cursor, CategoryID: p.CategoryId}
	f.Unsorted = p.Unsorted != nil && *p.Unsorted
	if p.From != nil {
		from := p.From.Format(time.DateOnly)
		f.From = &from
	}
	if p.To != nil {
		to := p.To.Format(time.DateOnly)
		f.To = &to
	}
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	rows, next, excluded, err := a.Accounts.TransactionPage(ctx, userFrom(ctx).ID, f)
	if err != nil {
		return nil, err
	}
	out := gen.ListTransactions200JSONResponse{Items: []gen.Transaction{}, NextCursor: next}
	if f.ReportEUR {
		out.ExcludedBookings = &excluded
	}
	for _, t := range rows {
		item := toTransaction(t)
		original, unit := a.Accounts.OriginalMoney(t, a.Connections)
		item.OriginalAmount, item.OriginalCurrency = optional(original), optional(unit)
		item.AmountEur = optional(t.AmountEur)
		item.DayTotalEur = optional(t.DayEur)
		count := int(t.FilteredCount)
		item.FilteredCount = &count
		item.DayTotal = &t.DayTotal
		if err := json.Unmarshal([]byte(t.DayTotals), &item.DayTotals); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (a *api) GetTransaction(ctx context.Context, r gen.GetTransactionRequestObject) (gen.GetTransactionResponseObject, error) {
	leave, err := a.compute(ctx, userFrom(ctx).ID)
	if err != nil {
		return nil, err
	}
	defer leave()
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	t, d, err := a.Accounts.Transaction(ctx, userFrom(ctx).ID, r.Id, r.Params.Reporting != nil, a.Connections)
	if err != nil {
		return nil, err
	}
	out := toTransaction(t)
	if r.Params.Reporting != nil {
		out.AmountEur = optional(t.AmountEur)
		out.OriginalAmount, out.OriginalCurrency = optional(d.OriginalAmount), optional(d.OriginalCurrency)
	}
	link, err := a.Contracts.PaymentLink(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	out.RecurringLink = toLink(link)
	if d != (bank.Details{}) {
		out.BankDetails = &gen.BankDetails{
			DebtorName: optional(d.DebtorName), CreditorName: optional(d.CreditorName), TransactionDate: optional(d.TransactionDate),
			EntryReference: optional(d.EntryReference), ReferenceNumber: optional(d.ReferenceNumber), EndToEndId: optional(d.EndToEndID),
			BankDescription: optional(d.BankDescription), BankSubcode: optional(d.BankSubcode), Note: optional(d.Note),
			OriginalAmount: optional(d.OriginalAmount), OriginalCurrency: optional(d.OriginalCurrency),
			ExchangeRate: optional(d.ExchangeRate), RateType: optional(d.RateType), UnitCurrency: optional(d.UnitCurrency),
			BalanceAfter: optional(d.BalanceAfter), BalanceCurrency: optional(d.BalanceCurrency),
		}
	}
	if err := a.repaymentDetails(ctx, &out); err != nil {
		return nil, err
	}
	return gen.GetTransaction200JSONResponse(out), nil
}

func toPending(t sqlcgen.ListPendingTransactionsRow) gen.PendingTransaction {
	t.Purpose = bank.ParsePurpose(t.Purpose).Purpose
	text, key := titleOf(title.Entry{Counterparty: t.CounterpartyName, Purpose: t.Purpose, Fallback: t.TitleFallback, Kind: t.TitleKind, Amount: t.Amount})
	return gen.PendingTransaction{
		Title: text, TitleKey: key, OwnIban: optional(t.OwnIban), OwnTransfer: &t.OwnTransfer,
		Id: t.ID, AccountId: t.AccountID, AccountName: t.AccountName, SpaceId: t.SpaceID,
		Date: t.EntryDate, Amount: t.Amount, Currency: t.Currency,
		CounterpartyName: t.CounterpartyName, CounterpartyIban: t.CounterpartyIban, Purpose: t.Purpose,
	}
}

func (a *api) GetPendingTransaction(ctx context.Context, r gen.GetPendingTransactionRequestObject) (gen.GetPendingTransactionResponseObject, error) {
	row, err := a.Accounts.PendingTransaction(ctx, userFrom(ctx).ID, r.Id)
	if err != nil {
		return nil, err
	}
	return gen.GetPendingTransaction200JSONResponse(toPending(row)), nil
}

func (a *api) ListPendingTransactions(ctx context.Context, r gen.ListPendingTransactionsRequestObject) (gen.ListPendingTransactionsResponseObject, error) {
	p := r.Params
	f := account.Filter{AccountID: p.AccountId, SpaceID: p.SpaceId, Search: p.Q}
	if p.From != nil {
		from := p.From.Format(time.DateOnly)
		f.From = &from
	}
	if p.To != nil {
		to := p.To.Format(time.DateOnly)
		f.To = &to
	}
	rows, err := a.Accounts.Pending(ctx, userFrom(ctx).ID, f)
	if err != nil {
		return nil, err
	}
	rows, next, err := page.Cut(p.Limit, p.Cursor, rows, func(t sqlcgen.ListPendingTransactionsRow) uuid.UUID { return t.ID })
	if err != nil {
		return nil, err
	}
	out := gen.ListPendingTransactions200JSONResponse{Items: []gen.PendingTransaction{}, NextCursor: next}
	for _, t := range rows {
		out.Items = append(out.Items, toPending(t))
	}
	return out, nil
}

func (a *api) UpdateHouseholdPerson(ctx context.Context, r gen.UpdateHouseholdPersonRequestObject) (gen.UpdateHouseholdPersonResponseObject, error) {
	b := r.Body
	if b == nil || b.Ibans == nil {
		return nil, fault.Invalid
	}
	h, err := a.Households.ChangePerson(ctx, userFrom(ctx).ID, r.Id, r.PersonId, household.Change{Name: b.Name, Color: (*string)(b.Color), IBANs: b.Ibans, Transaction: b.TransactionId, UpdatedAt: b.UpdatedAt}, nil)
	if err != nil {
		return nil, err
	}
	return gen.UpdateHouseholdPerson200JSONResponse(toHousehold(h)), nil
}

func (a *api) RemoveHouseholdPerson(ctx context.Context, r gen.RemoveHouseholdPersonRequestObject) (gen.RemoveHouseholdPersonResponseObject, error) {
	b := r.Body
	if b == nil || b.Allocations == nil {
		return nil, fault.Invalid
	}
	choices := make([]household.Choice, 0, len(b.Allocations))
	for _, c := range b.Allocations {
		choices = append(choices, household.Choice{Account: c.AccountId, User: c.UserId, Person: c.PersonId, Percent: c.Percent})
	}
	h, err := a.Households.ChangePerson(ctx, userFrom(ctx).ID, r.Id, r.PersonId, household.Change{UpdatedAt: b.UpdatedAt}, choices)
	if err != nil {
		return nil, err
	}
	return gen.RemoveHouseholdPerson200JSONResponse(toHousehold(h)), nil
}

func (a *api) CompareHousehold(ctx context.Context, r gen.CompareHouseholdRequestObject) (gen.CompareHouseholdResponseObject, error) {
	if r.Params.Reporting != nil && !r.Params.Reporting.Valid() {
		return nil, fault.Invalid
	}
	rows, err := a.Households.Compare(ctx, userFrom(ctx).ID, r.Id, r.Params.Month, r.Params.Reporting != nil)
	if err != nil {
		return nil, err
	}
	out := gen.CompareHousehold200JSONResponse{}
	for _, row := range rows {
		item := gen.HouseholdComparison{
			Difference: &row.Difference, TotalDifference: &row.TotalDifference, SharedCost: &row.SharedCost, TotalSharedCost: &row.TotalSharedCost, Balance: &row.Balance, TotalBalance: &row.TotalBalance,
			Currency: row.Currency, Paid: row.Paid, Cost: row.Cost, TotalPaid: row.TotalPaid, TotalCost: row.TotalCost,
		}
		if r.Params.Reporting != nil {
			count := int(row.ExcludedBookings)
			item.ExcludedBookings = &count
		}
		if row.SignedIn {
			item.UserId = &row.Target
		} else {
			item.PersonId = &row.Target
		}
		out = append(out, item)
	}
	return out, nil
}

func (a *api) SetAccountEnabled(ctx context.Context, r gen.SetAccountEnabledRequestObject) (gen.SetAccountEnabledResponseObject, error) {
	if err := a.Accounts.SetEnabled(ctx, userFrom(ctx).ID, r.Id, r.Body.ConnectionId, r.Body.Enabled); err != nil {
		return nil, err
	}
	return gen.SetAccountEnabled204Response{}, nil
}

func (a *api) GetAccountArrangements(ctx context.Context, _ gen.GetAccountArrangementsRequestObject) (gen.GetAccountArrangementsResponseObject, error) {
	v, err := a.Accounts.Arrangements(ctx, userFrom(ctx).ID)
	return gen.GetAccountArrangements200JSONResponse(v), err
}

func (a *api) SetAccountArrangements(ctx context.Context, r gen.SetAccountArrangementsRequestObject) (gen.SetAccountArrangementsResponseObject, error) {
	if r.Body == nil {
		return nil, fault.Invalid
	}
	v, err := a.Accounts.SaveArrangements(ctx, userFrom(ctx).ID, *r.Body)
	return gen.SetAccountArrangements200JSONResponse(v), err
}
