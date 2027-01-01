// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

type share struct {
	User    any    `json:"user_id"`
	Percent string `json:"percent"`
}

func assign(household *uuid.UUID, shares ...share) map[string]any {
	body := map[string]any{"household_id": household}
	if len(shares) > 0 {
		body["shares"] = shares
	}
	return body
}

func TestHouseholdSharesAnAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	current, savings := anna.account(bankstub.CurrentIBAN), anna.account(bankstub.SavingsIBAN)
	path := "/v1/accounts/" + current.Id.String()
	own := len(anna.transactions("&account_id=" + current.Id.String()))
	if len(ben.accounts()) != 0 || len(ben.transactions("")) != 0 {
		t.Fatal("a member sees private accounts")
	}

	var a gen.Account
	anna.do(http.MethodPut, path+"/assignment", assign(&h.Id), http.StatusOK, &a)
	if a.Space.Kind != "household" || a.MySharePercent != "50.00" || a.UnassignedPercent != "0.00" || len(a.Shares) != 2 || a.Shares[0].Email == "" || a.Shares[1].Email == "" {
		t.Fatalf("%+v", a)
	}
	anna.do(http.MethodPatch, path, map[string]any{"name": "Home", "kind": "fixed_term"}, 200, &a)
	seen := ben.account(bankstub.CurrentIBAN)
	if seen.Name != "Home" || seen.Kind != "fixed_term" || seen.BankName != nil || seen.BankKind != nil || seen.NameOverridden != nil || seen.KindOverridden != nil {
		t.Error("a member must see only the effective values")
	}
	ben.refused(http.MethodPatch, "/v1/accounts/"+savings.Id.String(), map[string]any{"kind": "card"}, 404, "not_found")
	ben.refused(http.MethodPatch, path, map[string]any{"reset_kind": true}, 403, "not_manager")
	if seen.Connected || seen.MySharePercent != "50.00" || len(ben.accounts()) != 1 || len(ben.transactions("")) != own {
		t.Errorf("the member sees %+v and %d entries", seen, len(ben.transactions("")))
	}
	ben.refused(http.MethodGet, "/v1/accounts/"+savings.Id.String(), nil, 404, "not_found")
	ben.refused(http.MethodPut, path+"/assignment", assign(nil), 403, "not_manager")
	ben.refused(http.MethodPatch, path, map[string]any{"name": "x"}, 403, "not_manager")
	ben.refused(http.MethodDelete, path, nil, 403, "not_manager")

	// A member changes the shares. The rest stays unassigned.
	ben.do(http.MethodPut, path+"/assignment", assign(&h.Id, share{anna.me.Id, "33.33"}, share{ben.me.Id, "33.33"}), http.StatusOK, &a)
	if a.UnassignedPercent != "33.34" || a.MySharePercent != "33.33" {
		t.Errorf("%+v", a)
	}
	ben.refused(http.MethodPut, path+"/assignment", assign(&h.Id, share{anna.me.Id, "60"}, share{ben.me.Id, "40.01"}), 422, "shares_exceed")
	ben.refused(http.MethodPut, path+"/assignment", assign(&h.Id, share{uuid.New(), "1"}), 422, "invalid_request")

	// Two changes at once never add up to more than 100 percent.
	var wg sync.WaitGroup
	for _, shares := range []share{{anna.me.Id, "90"}, {ben.me.Id, "90"}} {
		wg.Go(func() { anna.send(http.MethodPut, path+"/assignment", assign(&h.Id, shares)) })
	}
	wg.Wait()
	if n := f.count(t, "SELECT COALESCE(sum(percent), 0)::int FROM account_shares WHERE account_id = $1", current.Id); n != 90 {
		t.Errorf("shares add up to %d", n)
	}

	// Taking it back removes the shares and the others no longer see it.
	anna.do(http.MethodPut, path+"/assignment", assign(nil), http.StatusOK, &a)
	if a.Space.Kind != "personal" || a.MySharePercent != "100.00" || len(a.Shares) != 0 || len(ben.accounts()) != 0 || len(ben.transactions("")) != 0 {
		t.Errorf("%+v", a)
	}
	if len(anna.transactions("&account_id="+current.Id.String())) != own {
		t.Error("the move lost entries")
	}
}

func TestMoneyIsExact(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	current := anna.account(bankstub.CurrentIBAN)
	path := "/v1/accounts/" + current.Id.String() + "/assignment"
	for _, tc := range []struct{ balance, percent, want string }{
		{"100.0000", "33.33", "33.33"},
		{"-100.0100", "50", "-50.01"}, // half away from zero
		{"0.0300", "50", "0.02"},
		{"999999999999.9900", "33.33", "333300000000.00"},
	} {
		f.exec(t, "UPDATE balances SET amount = $1::text::numeric WHERE account_id = $2", tc.balance, current.Id)
		var a gen.Account
		anna.do(http.MethodPut, path, assign(&h.Id, share{anna.me.Id, tc.percent}), http.StatusOK, &a)
		if a.MyBalance == nil || *a.MyBalance != tc.want || a.Balance.Amount != tc.balance {
			t.Errorf("%s of %s%%: %v, balance %v", tc.balance, tc.percent, a.MyBalance, a.Balance)
		}
	}
}

func TestLeaveAndDelete(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	ben.connect()
	h := makeHousehold(t, anna, ben)
	mine := anna.account(bankstub.CurrentIBAN)
	anna.do(http.MethodPut, "/v1/accounts/"+mine.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	// Both connected the same bank account.
	same := ""
	for _, a := range ben.accounts() {
		if a.Space.Kind == "personal" && *a.Iban == bankstub.CurrentIBAN {
			same = a.Id.String()
		}
	}
	ben.refused(http.MethodPut, "/v1/accounts/"+same+"/assignment", assign(&h.Id), 409, "account_already_in_household")
	theirs := ben.account(bankstub.SavingsIBAN)
	ben.do(http.MethodPut, "/v1/accounts/"+theirs.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	if len(anna.accounts()) != 3 {
		t.Fatalf("%d accounts", len(anna.accounts()))
	}

	settings := gen.InterestTaxSettings{Enabled: new(true), Rate: "25", RemainingAllowance: "20", AnnualAllowance: "1000", RemainingYear: f.clock.Now().UTC().Year()}
	path := "/v1/spaces/" + h.Id.String() + "/interest-tax-settings"
	ben.do(http.MethodPut, path, settings, 200, nil)
	anna.do(http.MethodPut, "/v1/spaces/"+anna.me.PersonalSpaceId.String()+"/interest-tax-settings", settings, 200, nil)
	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/leave", nil, http.StatusNoContent, nil)
	ben.refused(http.MethodGet, path, nil, 404, "not_found")
	var kept gen.InterestTaxSettings
	anna.get(path, &kept)
	if !cmp.Equal(kept, settings) {
		t.Fatal("household settings changed on leave")
	}
	if len(anna.accounts()) != 2 || len(ben.accounts()) != 2 {
		t.Errorf("after leaving: %d and %d accounts", len(anna.accounts()), len(ben.accounts()))
	}
	ben.refused(http.MethodGet, "/v1/households/"+h.Id.String(), nil, 404, "not_found")
	if n := f.count(t, "SELECT count(*) FROM account_shares WHERE user_id = $1", ben.me.Id); n != 0 {
		t.Errorf("%d shares of the member who left", n)
	}

	anna.do(http.MethodPut, "/v1/account-arrangements", gen.AccountArrangements{Selected: "bank", Sort: "amount", Arrangements: []gen.AccountArrangement{}}, 200, nil)

	// The last member ends the household, and the deletion removes every row of the person.
	anna.deleteAccount()
	if f.bank.EndedSessions() != 1 {
		t.Errorf("ended sessions: %d", f.bank.EndedSessions())
	}
	if rec := anna.send(http.MethodGet, "/v1/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("the session stays: %d", rec.Code)
	}
	for _, table := range []string{"account_arrangement_settings", "interest_tax_settings", "users", "spaces", "space_members", "accounts", "bank_connections", "bank_applications"} {
		want := map[string]int{"users": 1, "spaces": 1, "space_members": 1, "accounts": 2, "bank_connections": 1, "bank_applications": 1}[table]
		if got := f.count(t, "SELECT count(*) FROM "+table); got != want {
			t.Errorf("%s: %d rows, want %d", table, got, want)
		}
	}
}

func TestDeleteWithAnAccountInTheHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	mine := anna.account(bankstub.CurrentIBAN)
	anna.do(http.MethodPut, "/v1/accounts/"+mine.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	ben.do(http.MethodPost, "/v1/households/"+h.Id.String()+"/invitations", map[string]any{"email": eve}, http.StatusCreated, nil)
	rec := anna.send(http.MethodPost, "/v1/auth/v1/accounts/current/deletion", anna.deletionProof())
	if rec.Code != http.StatusConflict || !bytes.Contains(rec.Body.Bytes(), []byte("dependent_records")) {
		t.Fatalf("expected refusal, got %d", rec.Code)
	}
	if len(ben.accounts()) != 1 || f.bank.EndedSessions() != 0 {
		t.Fatal("refusal changed the household")
	}
	anna.do(http.MethodPut, "/v1/accounts/"+mine.Id.String()+"/assignment", assign(nil), http.StatusOK, nil)
	anna.deleteAccount()
	if len(ben.accounts()) != 0 || f.count(t, "SELECT count(*) FROM transactions") != 0 {
		t.Error("rows of the deleted person stay")
	}
	var left gen.Household
	ben.get("/v1/households/"+h.Id.String(), &left)
	if len(left.Members) != 1 {
		t.Errorf("%d members", len(left.Members))
	}
}

func TestInvitations(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben, other := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	var h gen.Household
	anna.do(http.MethodPost, "/v1/households", map[string]any{"name": "Home"}, http.StatusCreated, &h)
	anna.refused(http.MethodPost, "/v1/households", map[string]any{"name": "Two"}, 409, "household_exists")
	path := "/v1/households/" + h.Id.String() + "/invitations"

	// The answer does not tell whether an address may sign in.
	var known, unknown gen.Invitation
	anna.do(http.MethodPost, path, map[string]any{"email": " Grace@Example.com "}, http.StatusCreated, &known)
	anna.do(http.MethodPost, path, map[string]any{"email": "nobody@example.org"}, http.StatusCreated, &unknown)
	if known.State != unknown.State || known.Email != grace {
		t.Errorf("%+v and %+v", known, unknown)
	}

	// Only the invited address answers it.
	var received gen.ReceivedInvitationList
	other.get("/v1/invitations", &received)
	if len(received.Items) != 0 {
		t.Fatal("another address sees the invitation")
	}
	accept := "/v1/invitations/" + known.Id.String() + "/accept"
	other.refused(http.MethodPost, accept, nil, 404, "not_found")
	other.refused(http.MethodPost, "/v1/invitations/"+known.Id.String()+"/decline", nil, 404, "not_found")

	f.exec(t, "UPDATE household_invitations SET expires_at = now() - interval '1 second' WHERE id = $1", known.Id)
	ben.refused(http.MethodPost, accept, nil, 404, "not_found")
	ben.get("/v1/invitations", &received)
	if len(received.Items) != 0 {
		t.Error("an expired invitation is shown")
	}

	anna.do(http.MethodDelete, path+"/"+unknown.Id.String(), nil, http.StatusNoContent, nil)
	anna.do(http.MethodPost, path, map[string]any{"email": eve}, http.StatusCreated, &known)
	other.do(http.MethodPost, "/v1/invitations/"+known.Id.String()+"/decline", nil, http.StatusNoContent, nil)
	var list gen.InvitationList
	anna.get(path, &list)
	states := map[gen.InvitationState]int{}
	for _, i := range list.Items {
		states[i.State]++
	}
	if states["declined"] != 1 || states["withdrawn"] != 1 || states["expired"] != 1 {
		t.Errorf("%v", states)
	}
	other.refused(http.MethodGet, path, nil, 404, "not_found")
}

func TestHouseholdPersonShares(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	var h gen.Household
	p.do(http.MethodPost, "/v1/households", map[string]string{"name": "Home"}, http.StatusCreated, &h)
	path := "/v1/households/" + h.Id.String() + "/people"
	body := map[string]string{"name": "Alex"}
	other.refused(http.MethodPost, path, body, 404, "not_found")
	p.do(http.MethodPost, path, body, http.StatusCreated, &h)
	if len(h.Members) != 1 || h.People == nil || len(*h.People) != 1 {
		t.Fatal("entry changed membership")
	}
	id := (*h.People)[0].Id
	a := p.manualAccount("Shared", "current", "0")
	path = "/v1/accounts/" + a.Id.String() + "/assignment"
	p.do(http.MethodPut, path, assign(&h.Id), http.StatusOK, &a)
	if a.MySharePercent != "50.00" || a.PersonShares == nil || len(*a.PersonShares) != 1 || (*a.PersonShares)[0].Percent != "50.00" {
		t.Fatal("wrong equal split")
	}
	allocation := assign(&h.Id, share{p.me.Id, "60"})
	allocation["person_shares"] = []map[string]any{{"person_id": id, "percent": "40"}}
	p.do(http.MethodPut, path, allocation, http.StatusOK, &a)
	p.refused(http.MethodPut, path, assign(&h.Id, share{p.me.Id, "100"}), 422, "shares_exceed")
	p.do(http.MethodPut, path, assign(&h.Id, share{p.me.Id, "55"}), http.StatusOK, &a)
	if a.UnassignedPercent != "5.00" || (*a.PersonShares)[0].Percent != "40.00" {
		t.Fatal("legacy edit lost allocation")
	}
	p.do(http.MethodPut, path, assign(nil), http.StatusOK, &a)
	if len(*a.PersonShares) != 0 {
		t.Fatal("private account kept household shares")
	}
}

func TestOnlyOneHouseholdClaim(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, first, second := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	var h gen.Household
	owner.do(http.MethodPost, "/v1/households", map[string]string{"name": "Home"}, http.StatusCreated, &h)
	path := "/v1/households/" + h.Id.String()
	owner.do(http.MethodPost, path+"/people", map[string]string{"name": "Alex"}, http.StatusCreated, &h)
	target := (*h.People)[0].Id
	a := owner.manualAccount("Shared", "current", "0")
	owner.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	owner.addRule(owner.category(h.Id, "contributions").Id, 10, map[string]any{"person_id": target, "purpose": "Deposit"})
	booking := owner.enter(a.Id, "300", "Alex", "Deposit")
	f.withModel(t)
	owner.switchAI(h.Id, true)
	income := incomeBody(a.Id, "400", today()[:8]+"01")
	income.PersonId = &target
	owner.do(http.MethodPost, "/v1/recurring-incomes", income, 204, nil)
	owner.book(a.Id, today(), "-1000", "Rent")
	check := func(joined bool) uuid.UUID {
		t.Helper()
		var r gen.RecurringReport
		owner.get("/v1/recurring", &r)
		if len(r.Groups) != 0 {
			t.Fatal("participant schedule in personal income")
		}
		owner.get("/v1/recurring?view=household", &r)
		if len(r.Groups) != 1 || len(r.Groups[0].Items) != 1 {
			t.Fatal("missing household schedule")
		}
		schedule := r.Groups[0].Items[0]
		equalAmounts(t, *schedule.Outstanding, "100")
		var lines []gen.HouseholdComparison
		owner.get(path+"/comparison?month="+today()[:7], &lines)
		for _, line := range lines {
			if (!joined && line.PersonId != nil && *line.PersonId == target) || (joined && line.UserId != nil && *line.UserId == first.me.Id) {
				equalAmounts(t, line.Paid, "300")
				equalAmounts(t, line.Cost, "500")
				return schedule.Id
			}
		}
		t.Fatal("missing comparison")
		return uuid.Nil
	}
	original := check(false)
	invite := func(email string) string {
		t.Helper()
		var i gen.Invitation
		owner.do(http.MethodPost, path+"/invitations", map[string]any{"email": email, "person_id": target}, http.StatusCreated, &i)
		return "/v1/invitations/" + i.Id.String() + "/accept"
	}
	one, two := invite(grace), invite(eve)
	second.refused(http.MethodPost, one, nil, 404, "not_found")
	first.do(http.MethodPost, one, nil, http.StatusOK, &h)
	if len(h.Members) != 2 || len(*h.People) != 0 {
		t.Fatal("claim did not replace entry")
	}
	second.refused(http.MethodPost, two, nil, 404, "not_found")
	if check(true) != original {
		t.Fatal("claim replaced schedule")
	}
	pending := func() bool {
		t.Helper()
		for _, space := range first.aiStatus().Spaces {
			if space.SpaceId == h.Id {
				return space.Pending != nil && *space.Pending
			}
		}
		t.Fatal("missing household status")
		return false
	}
	if !pending() {
		t.Fatal("no new confirmation required")
	}
	first.switchAI(h.Id, true)
	if pending() {
		t.Fatal("confirmation not applied")
	}
	first.get("/v1/accounts/"+a.Id.String(), &a)
	if a.MySharePercent != "50.00" || len(*a.PersonShares) != 0 {
		t.Fatal("claim changed allocation")
	}
	if got := owner.transaction(booking.Id); got.MatchedUserId == nil || *got.MatchedUserId != first.me.Id || got.MatchedPersonId != nil {
		t.Fatal("claim lost an earlier rule match")
	}
	first.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	month := today()[:7]
	if sum, n := first.counted("person", "currency=EUR&figure=spending&from="+month+"&to="+month); sum != "-300.00" || n != 1 {
		t.Fatalf("claimed contribution: got %s on %d rows", sum, n)
	}
	first.do(http.MethodPost, path+"/leave", nil, http.StatusNoContent, nil)
	if got := owner.transaction(booking.Id); got.MatchedUserId != nil || got.CategoryId != nil {
		t.Fatal("departure left a targeted category behind")
	}
	owner.get(path, &h)
	if len(h.Members) != 1 || len(*h.People) != 0 {
		t.Fatal("departure recreated entry")
	}
}

func TestRegisterAndRemoveHouseholdPerson(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner := f.signIn(t, ada)
	var h gen.Household
	owner.do(http.MethodPost, "/v1/households", map[string]string{"name": "Home"}, http.StatusCreated, &h)
	path := "/v1/households/" + h.Id.String() + "/people"
	owner.do(http.MethodPost, path, map[string]string{"name": "Alex"}, http.StatusCreated, &h)
	person := (*h.People)[0]
	path += "/" + person.Id.String()
	a := owner.manualAccount("Shared", "current", "0")
	owner.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	owner.importFile(a.Id.String(), upload{file: "Date,Amount,Purpose,IBAN\n" + today() + ",300,Deposit,DE89370400440532013000\n"})
	row := owner.entries(a.Id, "Deposit")[0]
	edit := map[string]any{"name": "Alex", "updated_at": person.UpdatedAt, "ibans": []string{}, "transaction_id": row.Id}
	owner.do(http.MethodPut, path, edit, http.StatusOK, &h)
	owner.refused(http.MethodPut, path, edit, 400, "invalid_request")
	got := owner.transaction(row.Id)
	if got.MatchedPersonId == nil || *got.MatchedPersonId != person.Id || got.CategoryId == nil {
		t.Fatal("missing match")
	}
	allocation := assign(&h.Id, share{owner.me.Id, "50"})
	allocation["person_shares"] = []map[string]any{{"person_id": person.Id, "percent": "40"}}
	owner.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", allocation, http.StatusOK, nil)
	owner.book(a.Id, today(), "-1000", "Rent")
	owner.book(a.Id, "2020-01-03", "-0.04", "Shop")
	var comparison []gen.HouseholdComparison
	owner.get("/v1/households/"+h.Id.String()+"/comparison?month="+today()[:7], &comparison)
	if len(comparison) != 2 {
		t.Fatal("missing comparison")
	}
	for _, line := range comparison {
		if line.PersonId != nil {
			equalAmounts(t, line.Paid, "300")
			equalAmounts(t, line.Cost, "400")
			equalAmounts(t, line.TotalCost, "400.02")
			equalAmounts(t, *line.Difference, "-100")
			equalAmounts(t, *line.TotalDifference, "-100.02")
			equalAmounts(t, *line.SharedCost, "1000")
			equalAmounts(t, *line.TotalBalance, "-700.04")
		} else {
			equalAmounts(t, line.Cost, "500")
			equalAmounts(t, *line.Balance, "-700")
			equalAmounts(t, line.Paid, "0")
		}
	}
	var data, outside gen.DataExport
	owner.get("/v1/exports/data", &data)
	f.signIn(t, eve).get("/v1/exports/data", &outside)
	if outside.Household != nil || data.Household == nil || data.Household.People == nil || data.Household.PersonShares == nil {
		t.Fatal("wrong household in export")
	}
	people, shares := *data.Household.People, *data.Household.PersonShares
	if len(people) != 1 || people[0].Id != person.Id || len(people[0].Ibans) != 1 || people[0].Ibans[0] != "DE89370400440532013000" ||
		len(shares) != 1 || shares[0].PersonId == nil || *shares[0].PersonId != person.Id || shares[0].Percent != "40.00" {
		t.Fatal("missing registration or allocation in export")
	}
	remove := map[string]any{"updated_at": (*h.People)[0].UpdatedAt, "allocations": []any{}}
	owner.refused(http.MethodPost, path+"/remove", remove, 400, "invalid_request")
	remove["allocations"] = []map[string]any{{"account_id": a.Id, "percent": "40.00", "user_id": owner.me.Id}}
	owner.do(http.MethodPost, path+"/remove", remove, http.StatusOK, &h)
	got = owner.transaction(row.Id)
	if got.MatchedPersonId != nil || got.CategoryId != nil {
		t.Fatal("obsolete contribution")
	}
	owner.get("/v1/accounts/"+a.Id.String(), &a)
	if a.MySharePercent != "90.00" {
		t.Fatal("missing replacement share")
	}
}

func TestPersonalAccountArrangements(t *testing.T) {
	t.Parallel()
	const path = "/v1/account-arrangements"
	f := newFixture(t)
	if r := f.send(t, call{method: "GET", path: path}); r.Code != 401 {
		t.Fatal(r.Code)
	}
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	anna.connect()
	h := makeHousehold(t, anna, ben)
	shared := anna.account(bankstub.CurrentIBAN).Id
	anna.do("PUT", "/v1/accounts/"+shared.String()+"/assignment", assign(&h.Id), 200, nil)
	var v gen.AccountArrangements
	ben.get(path, &v)
	if v.Revision != 0 || v.Selected != "kind" || v.Sort != "name" || v.Arrangements == nil {
		t.Fatal("unexpected defaults")
	}
	id := uuid.New()
	v.Selected = id.String()
	v.Arrangements = []gen.AccountArrangement{{Id: id, Name: "First", Groups: []gen.AccountGroup{}, Unsorted: gen.AccountPlacements{anna.account(bankstub.SavingsIBAN).Id}}}
	ben.refused("PUT", path, v, 400, "invalid_request")
	v.Arrangements[0].Unsorted = gen.AccountPlacements{shared, shared}
	ben.refused("PUT", path, v, 400, "invalid_request")
	v.Arrangements[0].Unsorted = gen.AccountPlacements{shared}
	c := call{method: "PUT", path: path, body: v, cookie: ben.cookies, csrf: ben.cookie("__Host-cashflut_csrf"), origin: "https://other.example"}
	if r := f.send(t, c); r.Code != 403 {
		t.Fatal(r.Code)
	}
	c.origin = appURL
	for revision := range 2 {
		c.body = v
		results := make(chan int, 2)
		for range 2 {
			go func() { results <- f.send(t, c).Code }()
		}
		a, b := <-results, <-results
		if min(a, b) != 200 || max(a, b) != 409 {
			t.Fatalf("concurrent saves %d %d", a, b)
		}
		ben.get(path, &v)
		if v.Revision != int64(revision+1) {
			t.Fatal(v.Revision)
		}
	}
	var own gen.AccountArrangements
	anna.get(path, &own)
	if len(own.Arrangements) != 0 {
		t.Fatal("shared settings")
	}
	own = v
	own.Revision = 0
	own.Arrangements[0].Name = "Second"
	anna.do("PUT", path, own, 200, nil)
	ben.do("POST", "/v1/households/"+h.Id.String()+"/leave", nil, 204, nil)
	ben.refused("PUT", path, v, 400, "invalid_request")
	ben.get(path, &v)
	if v.Arrangements[0].Name != "First" || len(v.Arrangements[0].Unsorted) != 0 {
		t.Fatal("stale placement or wrong owner")
	}
	ben.do("PUT", path, v, 200, nil)
	anna.get(path, &own)
	if len(own.Arrangements[0].Unsorted) != 1 {
		t.Fatal("lost placement")
	}
}

func TestAccountPages(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	a := p.account(bankstub.CurrentIBAN)
	f.exec(t, `INSERT INTO accounts(id,space_id,managed_by,name,kind,currency)
 SELECT uuidv7(),space_id,managed_by,'Same','current','EUR' FROM accounts CROSS JOIN generate_series(1,501) WHERE id=$1`, a.Id)
	f.exec(t, `UPDATE accounts SET currency='XXX' WHERE name='Same'`)
	f.exec(t, `INSERT INTO balances (id,space_id,account_id,as_of,amount,currency)
 SELECT uuidv7(),space_id,id,current_date-i,12,CASE WHEN i=1 THEN 'EUR' ELSE 'USD' END
 FROM accounts CROSS JOIN generate_series(1,2) i WHERE name='Same'`)
	seen := map[uuid.UUID]bool{}
	cursor := ""
	for {
		var list gen.AccountList
		p.get("/v1/accounts?limit=200"+cursor, &list)
		for _, x := range list.Items {
			if seen[x.Id] || len(x.Balances) == 0 || (x.Name == "Same" && len(x.Balances) != 2) {
				t.Fatal("duplicate or split row")
			}
			seen[x.Id] = true
		}
		if list.NextCursor == nil {
			break
		}
		cursor = "&cursor=" + *list.NextCursor
	}
	ids := make([]uuid.UUID, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	v := gen.AccountArrangements{Selected: "kind", Sort: "name"}
	for range 4 {
		v.Arrangements = append(v.Arrangements, gen.AccountArrangement{Id: uuid.New(), Name: "Large", Groups: []gen.AccountGroup{}, Unsorted: ids})
	}
	p.do("PUT", "/v1/account-arrangements", v, 200, nil)
	if len(seen) != 503 {
		t.Fatal(len(seen))
	}
}

func TestDeletedAccountPlacement(t *testing.T) {
	t.Parallel()
	const path = "/v1/account-arrangements"
	f := newFixture(t)
	owner := f.signIn(t, ada)
	gone := owner.manualAccount("Old", "cash", "5.00")
	kept := owner.manualAccount("Current", "cash", "8.00")
	layout := gen.AccountArrangement{Id: uuid.New(), Name: "Cash", Groups: []gen.AccountGroup{{Id: uuid.New(), Name: "Wallet", Accounts: []uuid.UUID{gone.Id, kept.Id}}}, Unsorted: []uuid.UUID{}}
	v := gen.AccountArrangements{Selected: layout.Id.String(), Sort: "manual", Arrangements: []gen.AccountArrangement{layout}}
	owner.do(http.MethodPut, path, v, 200, nil)
	owner.do(http.MethodDelete, "/v1/accounts/"+gone.Id.String(), nil, 204, nil)
	owner.get(path, &v)
	if diff := cmp.Diff([]uuid.UUID{kept.Id}, v.Arrangements[0].Groups[0].Accounts); diff != "" {
		t.Fatal(diff)
	}
	owner.do(http.MethodPut, path, v, 200, nil)
	if f.count(t, `SELECT count(*) FROM account_arrangement_settings WHERE settings::text LIKE '%' || $1::text || '%'`, gone.Id.String()) != 0 {
		t.Fatal("the deleted placement survived the next save")
	}
}

func TestAccountSharePages(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	p.connect()
	var h gen.Household
	p.do("POST", "/v1/households", map[string]string{"name": "Home"}, 201, &h)
	a := p.account(bankstub.CurrentIBAN)
	p.do("PUT", "/v1/accounts/"+a.Id.String()+"/assignment", assign(&h.Id), 200, nil)
	f.exec(t, `INSERT INTO accounts(id,space_id,managed_by,name,kind,currency)
 SELECT uuidv7(),space_id,managed_by,'Same','current','EUR' FROM accounts CROSS JOIN generate_series(1,100) WHERE id=$1`, a.Id)
	f.exec(t, `INSERT INTO household_people(space_id,name) SELECT space_id,'Person '||i FROM accounts CROSS JOIN generate_series(1,50) i WHERE id=$1`, a.Id)
	f.exec(t, `INSERT INTO household_person_shares(space_id,account_id,person_id,percent) SELECT a.space_id,a.id,p.id,1 FROM accounts a JOIN household_people p ON p.space_id=a.space_id WHERE p.user_id IS NULL AND a.name='Same'`)
	var list gen.AccountList
	p.get("/v1/accounts?limit=200", &list)
	var total int
	for _, item := range list.Items {
		if item.PersonShares != nil {
			total += len(*item.PersonShares)
		}
	}
	var data gen.DataExport
	p.get("/v1/exports/data", &data)
	if total != 5050 || len(*data.Household.PersonShares) != total {
		t.Fatalf("listed %d, exported %d", total, len(*data.Household.PersonShares))
	}
}

func TestArrangementRequestBody(t *testing.T) {
	t.Parallel()
	const path = "/v1/account-arrangements"
	const fields = `"selected":"bank","sort":"amount","arrangements":[]}`
	f := newFixture(t)
	p := f.signIn(t, ada)
	const nested = `{"revision":0,"selected":"bank","sort":"amount","arrangements":[{"id":"01970000-0000-7000-8000-000000000001","name":"Saved","unsorted":[],"groups":[{"id":"01970000-0000-7000-8000-000000000002","name":"Group","accounts":[],"bucket":"daily"}]}]}`
	for name, body := range map[string]string{
		"missing revision": `{` + fields,
		"null revision":    `{"revision":null,` + fields,
		"extra field":      `{"revision":0,"user_id":null,` + fields,
		"revision case":    `{"Revision":0,` + fields,
		"arrangement case": strings.Replace(nested, `"groups"`, `"Groups"`, 1),
		"group case":       strings.Replace(nested, `"accounts"`, `"Accounts"`, 1),
		"null bucket":      strings.Replace(nested, `"daily"`, `null`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			client := *p
			client.t = t
			client.refused("PUT", path, body, 400, "invalid_request")
			var settings gen.AccountArrangements
			client.get(path, &settings)
			if settings.Revision != 0 || settings.Selected != "kind" || settings.Sort != "name" || len(settings.Arrangements) != 0 {
				t.Fatal("invalid request changed settings")
			}
		})
	}
	var saved gen.AccountArrangements
	p.do("PUT", path, `{"revision":0,`+fields, 200, &saved)
	if saved.Revision != 1 || saved.Selected != "bank" {
		t.Fatal("explicit revision zero failed")
	}
}

func TestDisabledAccountPlacement(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	manager, member := f.signIn(t, ada), f.signIn(t, grace)
	connection := manager.connect()
	id := manager.account(bankstub.CurrentIBAN).Id
	household := makeHousehold(t, manager, member)
	manager.share(id, household.Id, nil)

	const path = "/v1/account-arrangements"
	layout := gen.AccountArrangement{Id: uuid.New(), Name: "Home", Groups: []gen.AccountGroup{}, Unsorted: gen.AccountPlacements{id}}
	settings := gen.AccountArrangements{Selected: layout.Id.String(), Sort: "manual", Arrangements: []gen.AccountArrangement{layout}}
	var saved, visible gen.AccountArrangements
	member.do(http.MethodPut, path, settings, 200, &saved)
	manager.switchAccount(id, connection.Id, false)
	member.get(path, &visible)
	if len(visible.Arrangements[0].Unsorted) != 0 || visible.Revision != saved.Revision {
		t.Fatal("disabled placement remained visible or changed the revision")
	}
	member.refused(http.MethodPut, path, saved, 400, "invalid_request")
	member.refused(http.MethodGet, "/v1/accounts?cursor="+id.String(), nil, 400, "invalid_request")

	manager.switchAccount(id, connection.Id, true)
	member.get(path, &visible)
	if diff := cmp.Diff(saved, visible); diff != "" {
		t.Fatal(diff)
	}
}

func TestHouseholdSharesBatch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member, other := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	h := makeHousehold(t, owner, member)
	base := "/v1/households/" + h.Id.String()
	owner.do("POST", base+"/people", map[string]string{"name": "Guest"}, 201, &h)
	guest := (*h.People)[0].Id
	path := base + "/shares"
	first := owner.manualAccount("First", "current", "0").Id
	second := owner.manualAccount("Second", "current", "0").Id
	if bytes.Compare(first[:], second[:]) > 0 {
		first, second = second, first
	}
	owner.share(first, h.Id, nil)
	owner.share(second, h.Id, nil)
	original := func(a, b, c string) gen.OriginalSplit {
		return gen.OriginalSplit{Shares: []gen.ShareInput{{UserId: member.me.Id, Percent: b}, {UserId: owner.me.Id, Percent: a}}, PersonShares: []gen.PersonShare{{PersonId: guest, Percent: c}}}
	}
	start := original("33.33", "33.33", "33.33")
	expected := map[uuid.UUID]gen.OriginalSplit{first: start, second: start}
	split := func(id uuid.UUID, a, b, c string) gen.AccountSplit {
		return gen.AccountSplit{AccountId: id, Original: expected[id], Shares: []gen.ShareInput{{UserId: owner.me.Id, Percent: a}, {UserId: member.me.Id, Percent: b}}, PersonShares: []gen.PersonShare{{PersonId: guest, Percent: c}}}
	}
	batch := func(rows ...gen.AccountSplit) gen.HouseholdSharesInput {
		return gen.HouseholdSharesInput{Accounts: rows}
	}
	read := func(id uuid.UUID) gen.Account {
		t.Helper()
		var result gen.Account
		owner.get("/v1/accounts/"+id.String(), &result)
		return result
	}
	a, b := split(first, "40", "40", "20"), split(second, "40", "40", "20")
	member.do("PATCH", path, batch(b, a), 204, nil)
	if read(first).MySharePercent != "40.00" || read(second).MySharePercent != "40.00" {
		t.Fatal("common allocation missing")
	}
	expected[first], expected[second] = original("40", "40", "20"), original("40", "40", "20")
	a = split(first, "40", "40", "20")
	stale := split(second, "50", "50", "0")
	b = split(second, "0", "66.67", "33.33")
	member.do("PATCH", path, batch(a, b), 204, nil)
	before := []gen.Account{read(first), read(second)}
	if before[1].MySharePercent != "0.00" || (*before[1].PersonShares)[0].Percent != "33.33" {
		t.Fatal("individual allocation missing")
	}
	expected[second] = original("0", "66.67", "33.33")
	changed := split(first, "100", "0", "0")
	owner.refused("PATCH", path, batch(changed, stale), 409, "shares_changed")
	stale.Original = original("0", "66.67", "33.32")
	owner.refused("PATCH", path, batch(changed, stale), 409, "shares_changed")
	duplicate := split(second, "20", "30", "50")
	duplicate.Shares[1].UserId = owner.me.Id
	unknown := split(second, "20", "30", "50")
	unknown.PersonShares[0].PersonId = uuid.New()
	missing := split(second, "50", "50", "0")
	missing.PersonShares = []gen.PersonShare{}
	for _, invalid := range []gen.AccountSplit{changed, duplicate, unknown, missing, split(second, "20", "30", "49.99")} {
		member.refused("PATCH", path, batch(invalid, changed), 422, "invalid_request")
	}
	member.refused("PATCH", path, batch(changed, split(second, "20", "30", "50.01")), 422, "shares_exceed")
	for _, bad := range []string{"-1", "1.111"} {
		member.refused("PATCH", path, batch(split(second, bad, "30", "50")), 422, "invalid_request")
	}
	member.refused("PATCH", path, gen.HouseholdSharesInput{Accounts: []gen.AccountSplit{}}, 422, "invalid_request")
	other.refused("PATCH", path, batch(a), 404, "not_found")
	private := member.manualAccount("Private", "current", "0")
	var foreign gen.Household
	other.do("POST", "/v1/households", map[string]string{"name": "Other"}, 201, &foreign)
	outside := other.manualAccount("Outside", "current", "0")
	other.share(outside.Id, foreign.Id, nil)
	for _, id := range []uuid.UUID{private.Id, outside.Id} {
		expected[id] = start
		member.refused("PATCH", path, batch(changed, split(id, "50", "50", "0")), 404, "not_found")
	}
	for i, id := range []uuid.UUID{first, second} {
		after := read(id)
		if !cmp.Equal(before[i].Shares, after.Shares) || !cmp.Equal(before[i].PersonShares, after.PersonShares) {
			t.Fatal("failed batch changed allocations")
		}
	}
	stale.Original = expected[second]
	owner.do("PATCH", path, batch(changed, stale), 204, nil)
	if read(first).MySharePercent != "100.00" || read(second).MySharePercent != "50.00" {
		t.Fatal("reviewed allocation missing")
	}
}
