// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"context"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/parqetstub"
)

func TestInterestCRUDPermissionsAndValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben, stranger := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	h := makeHousehold(t, anna, ben)
	today := f.clock.Now().UTC()
	jan1 := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	midYear := time.Date(today.Year(), time.June, 30, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	nextJan1 := time.Date(today.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
	afterNextJan1 := time.Date(today.Year()+2, time.January, 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)

	savings := anna.manualAccount("Savings", "savings", "10000")
	f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, $3::date, 10000, 'EUR') ON CONFLICT (account_id, as_of) DO UPDATE SET amount = 10000`, anna.me.PersonalSpaceId, savings.Id, jan1)
	current := anna.manualAccount("Current", "current", "500")
	deposit := anna.manualAccount("Deposit", "fixed_term", "10000")

	// Move savings into household after adding a term to prove ON UPDATE CASCADE keeps terms.
	var created gen.AccountInterest
	anna.do(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": jan1, "rate": "2.375", "payout": "monthly",
	}, http.StatusCreated, &created)
	if len(created.Terms) != 1 || created.Current == nil || created.Current.Rate != "2.375" || created.Year == nil {
		t.Fatalf("unexpected create answer: %+v", created)
	}
	termID := created.Terms[0].Id

	// Move into household: terms stay intact, household member reads and cannot write, stranger gets 404.
	anna.share(savings.Id, h.Id, nil)

	var memberView gen.AccountInterest
	ben.get("/v1/accounts/"+savings.Id.String()+"/interest", &memberView)
	if len(memberView.Terms) != 1 || memberView.Terms[0].Id != termID || memberView.Current == nil {
		t.Fatalf("household member view: %+v", memberView)
	}
	ben.refused(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": midYear, "rate": "3", "payout": "monthly",
	}, http.StatusForbidden, "not_manager")
	ben.refused(http.MethodPut, "/v1/accounts/"+savings.Id.String()+"/interest-terms/"+termID.String(), map[string]any{
		"valid_from": jan1, "rate": "3", "payout": "monthly",
	}, http.StatusForbidden, "not_manager")
	ben.refused(http.MethodDelete, "/v1/accounts/"+savings.Id.String()+"/interest-terms/"+termID.String(), nil, http.StatusForbidden, "not_manager")

	stranger.refused(http.MethodGet, "/v1/accounts/"+savings.Id.String()+"/interest", nil, http.StatusNotFound, "not_found")
	stranger.refused(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": midYear, "rate": "3", "payout": "monthly",
	}, http.StatusNotFound, "not_found")
	stranger.refused(http.MethodPut, "/v1/accounts/"+savings.Id.String()+"/interest-terms/"+termID.String(), map[string]any{
		"valid_from": jan1, "rate": "3", "payout": "monthly",
	}, http.StatusNotFound, "not_found")
	stranger.refused(http.MethodDelete, "/v1/accounts/"+savings.Id.String()+"/interest-terms/"+termID.String(), nil, http.StatusNotFound, "not_found")

	// Savings overlap on same valid_from.
	anna.refused(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": jan1, "rate": "3", "payout": "monthly",
	}, http.StatusConflict, "interest_term_overlaps")

	// Update term.
	var updated gen.AccountInterest
	anna.do(http.MethodPut, "/v1/accounts/"+savings.Id.String()+"/interest-terms/"+termID.String(), map[string]any{
		"valid_from": jan1, "rate": "2", "payout": "monthly",
		"ends_on": nextJan1, "amount_limit": "50000", "base_rate": "1",
	}, http.StatusOK, &updated)
	if updated.Current == nil || updated.Current.Rate != "2" || updated.Terms[0].EndsOn == nil || *updated.Terms[0].EndsOn != nextJan1 {
		t.Fatalf("unexpected update answer: %+v", updated)
	}

	// Changing account kind and back keeps the stored terms.
	anna.do(http.MethodPatch, "/v1/accounts/"+savings.Id.String(), map[string]any{"kind": "current"}, http.StatusOK, nil)
	var asCurrent gen.AccountInterest
	anna.get("/v1/accounts/"+savings.Id.String()+"/interest", &asCurrent)
	if len(asCurrent.Terms) != 0 || asCurrent.Current != nil {
		t.Fatalf("expected empty view as current, got %+v", asCurrent)
	}
	anna.do(http.MethodPatch, "/v1/accounts/"+savings.Id.String(), map[string]any{"kind": "savings"}, http.StatusOK, nil)
	var back gen.AccountInterest
	anna.get("/v1/accounts/"+savings.Id.String()+"/interest", &back)
	if len(back.Terms) != 1 || back.Terms[0].Id != termID {
		t.Fatalf("terms lost across kind change: %+v", back)
	}

	// Deposit overlaps and touching endpoints.
	anna.do(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": jan1, "rate": "3.125", "payout": "at_end", "ends_on": nextJan1,
	}, http.StatusCreated, nil)
	anna.refused(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": midYear, "rate": "3", "payout": "at_end", "ends_on": afterNextJan1,
	}, http.StatusConflict, "interest_term_overlaps")
	// Touching end == next valid_from is allowed.
	anna.do(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": nextJan1, "rate": "2.75", "payout": "yearly", "ends_on": afterNextJan1,
	}, http.StatusCreated, nil)

	// Invalid requests: wrong account kind, wrong fields per kind, out-of-range year.
	anna.refused(http.MethodPost, "/v1/accounts/"+current.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2027-01-01", "rate": "2", "payout": "monthly",
	}, http.StatusBadRequest, "invalid_request")
	anna.refused(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2027-02-01", "rate": "2", "payout": "at_end",
	}, http.StatusBadRequest, "invalid_request")
	anna.refused(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2027-02-01", "rate": "2", "payout": "monthly", "base_rate": "1",
	}, http.StatusBadRequest, "invalid_request")
	anna.refused(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2029-01-01", "rate": "2", "payout": "monthly", "ends_on": "2030-01-01",
	}, http.StatusBadRequest, "invalid_request")
	anna.refused(http.MethodPost, "/v1/accounts/"+deposit.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2029-01-01", "rate": "2", "payout": "at_end", "ends_on": "2030-01-01", "amount_limit": "1000",
	}, http.StatusBadRequest, "invalid_request")
	anna.refused(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "1899-12-31", "rate": "2", "payout": "monthly",
	}, http.StatusBadRequest, "invalid_request")
	anna.refused(http.MethodPost, "/v1/accounts/"+savings.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2201-01-01", "rate": "2", "payout": "monthly",
	}, http.StatusBadRequest, "invalid_request")

	// Multi-currency account refuses interest writes.
	multi := anna.manualAccount("Multi", "savings", "1000")
	f.exec(t, `UPDATE accounts SET currency = 'XXX' WHERE id = $1`, multi.Id)
	f.exec(t, `INSERT INTO additional_bank_balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, '2027-01-15', 500, 'USD')`, anna.me.PersonalSpaceId, multi.Id)
	anna.refused(http.MethodPost, "/v1/accounts/"+multi.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2027-01-01", "rate": "2", "payout": "monthly",
	}, http.StatusBadRequest, "invalid_request")

	// Export holds interest_terms and both new notification settings.
	var exported gen.DataExport
	anna.get("/v1/exports/data", &exported)
	if !exported.NotificationSettings.DepositEnding || !exported.NotificationSettings.OfferEnding {
		t.Errorf("export notification settings: %+v", exported.NotificationSettings)
	}
	foundSav, foundDep := 0, 0
	for _, a := range exported.Accounts {
		if a.Id == savings.Id {
			foundSav = len(a.InterestTerms)
		}
		if a.Id == deposit.Id {
			foundDep = len(a.InterestTerms)
		}
	}
	if foundSav != 1 || foundDep != 2 {
		t.Errorf("exported interest terms: savings=%d deposit=%d, want 1 and 2", foundSav, foundDep)
	}

	// Delete term.
	anna.do(http.MethodDelete, "/v1/accounts/"+savings.Id.String()+"/interest-terms/"+termID.String(), nil, http.StatusNoContent, nil)
	anna.get("/v1/accounts/"+savings.Id.String()+"/interest", &back)
	if len(back.Terms) != 0 {
		t.Fatalf("term not deleted: %+v", back.Terms)
	}

	// No log line holds a rate or an amount.
	logs := searchable(t, f.log.String())
	for _, sensitive := range []string{"2.375", "3.125", "50000", "10000"} {
		if strings.Contains(logs, sensitive) {
			t.Errorf("log holds sensitive value %q", sensitive)
		}
	}
}

func TestInterestTermLimitAndSuggestion(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna := f.signIn(t, ada)
	today := f.clock.Now().UTC()
	// Two consecutive full month ends before today: e.g. end of month-2 and end of month-1.
	endPrev := time.Date(today.Year(), today.Month(), 0, 0, 0, 0, 0, time.UTC)
	endPrev2 := time.Date(endPrev.Year(), endPrev.Month(), 0, 0, 0, 0, 0, time.UTC)
	periodStart := endPrev2.AddDate(0, 0, 1)
	daysInPeriod := int(endPrev.Sub(endPrev2) / (24 * time.Hour))
	daysInYear := 365
	if (endPrev.Year()%4 == 0 && endPrev.Year()%100 != 0) || endPrev.Year()%400 == 0 {
		daysInYear = 366
	}
	// 10000 EUR at 2% for daysInPeriod days.
	interestAmt := new(big.Rat).Mul(big.NewRat(200, 1), big.NewRat(int64(daysInPeriod), int64(daysInYear))).FloatString(2)

	// Suggestion from two month-end interest bookings on a savings account.
	sav := anna.manualAccount("SugSavings", "savings", "10000")
	interestCat := anna.category(anna.me.PersonalSpaceId, "income.interest").Id
	anna.book(sav.Id, endPrev2.Format(time.DateOnly), interestAmt, "Bank Interest", interestCat)
	anna.book(sav.Id, endPrev.Format(time.DateOnly), interestAmt, "Bank Interest", interestCat)
	f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, $3::date, 10000, 'EUR') ON CONFLICT (account_id, as_of) DO UPDATE SET amount = 10000`, anna.me.PersonalSpaceId, sav.Id, endPrev2.Format(time.DateOnly))
	f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, $3::date, 10000, 'EUR') ON CONFLICT (account_id, as_of) DO UPDATE SET amount = 10000`, anna.me.PersonalSpaceId, sav.Id, endPrev.Format(time.DateOnly))

	var view gen.AccountInterest
	anna.get("/v1/accounts/"+sav.Id.String()+"/interest", &view)
	if view.Suggestion == nil || view.Suggestion.Rate != "2" || view.Suggestion.Payout != gen.InterestPayoutMonthly || view.Suggestion.Payments != 2 || view.Suggestion.ValidFrom != periodStart.Format(time.DateOnly) {
		t.Fatalf("unexpected suggestion: %+v", view.Suggestion)
	}

	// Entering the same rate clears the suggestion.
	anna.do(http.MethodPost, "/v1/accounts/"+sav.Id.String()+"/interest-terms", map[string]any{
		"valid_from": periodStart.Format(time.DateOnly), "rate": "2", "payout": "monthly",
	}, http.StatusCreated, &view)
	if view.Suggestion != nil {
		t.Fatalf("expected nil suggestion after matching rate entered, got %+v", view.Suggestion)
	}

	// Limit of 100 terms per account.
	limited := anna.manualAccount("Limited", "savings", "1000")
	for i := range 100 {
		day := fmt.Sprintf("%04d-01-01", 2000+i)
		f.exec(t, `INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout) VALUES (gen_random_uuid(), $1, $2, 'savings', $3::date, 2, 'monthly')`, anna.me.PersonalSpaceId, limited.Id, day)
	}
	anna.refused(http.MethodPost, "/v1/accounts/"+limited.Id.String()+"/interest-terms", map[string]any{
		"valid_from": "2150-01-01", "rate": "2", "payout": "monthly",
	}, http.StatusConflict, "limit_reached")
}

func TestDailyBalancesAcrossDepotLink(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Savings", "savings", "25")
	start := f.clock.Now().UTC()
	day := func(n int) string { return start.AddDate(0, 0, n).Format(time.DateOnly) }
	id, path := p.connectDepot("client-sc")
	f.pass(t, 48*time.Hour)
	f.parqet.Set("client-sc", parqetstub.Portfolio{ID: "sc", Currency: "EUR", Holdings: []parqetstub.Holding{cash("f", "Tagesgeld", "30")}})
	// A mapping that already existed before automatic discovery.
	f.exec(t, `WITH l AS (INSERT INTO depot_links(id,space_id,account_id,kind,currency,started_at) SELECT uuidv7(),space_id,id,'savings','EUR',$3 FROM accounts WHERE id=$1 RETURNING id)
 INSERT INTO depot_mappings(id,user_id,connection_id,link_id,provider,portfolio_id,part_id)
 SELECT uuidv7(),$2,$4,id,'parqet','sc','cash:f' FROM l`, a.Id, p.me.Id, f.clock.Now(), id)
	p.refresh(path)
	p.do(http.MethodPut, path+"/links/"+a.Id.String(), partOf("sc", "cash:f", "savings"), 200, nil)
	f.pass(t, 24*time.Hour)
	p.do(http.MethodDelete, path, nil, 204, nil)
	f.pass(t, 72*time.Hour)
	p.book(a.Id, day(3), "2", "On unlinking")
	p.book(a.Id, day(4), "3", "After unlinking")
	p.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/balance", map[string]any{"date": day(6), "amount": "40"}, http.StatusOK, nil)

	ctx := t.Context()
	err := db.InUserTx(ctx, f.pool, p.me.Id, func(q *sqlcgen.Queries) error {
		daily, err := q.ListDailyBalances(ctx, sqlcgen.ListDailyBalancesParams{FromDay: day(0), ToDay: day(6), AccountIds: []uuid.UUID{a.Id}})
		if err != nil {
			return err
		}
		balances := map[string]string{}
		for _, row := range daily {
			balances[row.Day] = fixed(t, row.Balance)
		}
		// A manual balance is stored for the day before the date entered.
		for i, want := range []string{"25.00", "25.00", "30.00", "30.00", "33.00", "40.00", "40.00"} {
			d := day(i)
			rows, err := q.ListBalanceCourse(ctx, sqlcgen.ListBalanceCourseParams{Month: d[:7] + "-01", Today: d, View: "person", UserID: p.me.Id})
			if err != nil {
				return err
			}
			var course string
			for _, row := range rows {
				if row.AccountID == a.Id.String() {
					course = fixed(t, row.Balance)
				}
			}
			if got := balances[d]; got != course || course != want {
				t.Errorf("%s: daily %s, course %s, want %s", d, got, course, want)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDailyBalancesWithLongHistory(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Savings", "savings", "25")
	const days = 1200
	start := f.clock.Now().UTC().AddDate(0, 0, -days-1)
	f.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
		SELECT gen_random_uuid(), $1, $2, $3::date + i, i, 'EUR'
		FROM generate_series(0, $4::int - 1) i`, p.me.PersonalSpaceId, a.Id, start, days)
	err := db.InUserTx(t.Context(), f.pool, p.me.Id, func(q *sqlcgen.Queries) error {
		// Re-reading the entire history for each day takes several seconds.
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		rows, err := q.ListDailyBalances(ctx, sqlcgen.ListDailyBalancesParams{
			FromDay: start.Format(time.DateOnly), ToDay: start.AddDate(0, 0, days-1).Format(time.DateOnly), AccountIds: []uuid.UUID{a.Id},
		})
		if err != nil {
			return err
		}
		if len(rows) != days {
			return fmt.Errorf("got %d balances, want %d", len(rows), days)
		}
		for i, row := range rows {
			if row.Day != start.AddDate(0, 0, i).Format(time.DateOnly) || fixed(t, row.Balance) != fmt.Sprintf("%d.00", i) {
				return fmt.Errorf("unexpected balance on day %d", i)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestInterestTaxSettings(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b, c := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	h := makeHousehold(t, a, b)
	path := "/v1/spaces/" + h.Id.String() + "/interest-tax-settings"
	private := "/v1/spaces/" + a.me.PersonalSpaceId.String() + "/interest-tax-settings"
	var v gen.InterestTaxSettings
	a.get(path, &v)
	if v.Enabled == nil || *v.Enabled || v.RemainingYear != f.clock.Now().UTC().Year() {
		t.Fatal("expected default off")
	}
	c.do(http.MethodGet, path, nil, 404, nil)
	v.Enabled = new(true)
	v.Rate = "25"
	v.RemainingAllowance = "20"
	c.do(http.MethodPut, path, v, 404, nil)
	a.do(http.MethodPut, path, v, 200, nil)
	var got gen.InterestTaxSettings
	b.get(path, &got)
	if !cmp.Equal(got, v) {
		t.Fatal("household settings differ")
	}
	body := map[string]any{
		"rate": "10", "annual_allowance": "1000", "remaining_allowance": "20", "remaining_year": v.RemainingYear,
	}
	for _, name := range []string{"missing", "null"} {
		t.Run(name, func(t *testing.T) {
			if name == "null" {
				body["enabled"] = nil
			}
			b.refused(http.MethodPut, path, body, 400, "invalid_request")
			var saved gen.InterestTaxSettings
			a.get(path, &saved)
			if !cmp.Equal(saved, v) {
				t.Fatal("invalid update changed household settings")
			}
		})
	}
	body["enabled"] = false
	b.do(http.MethodPut, path, body, 200, nil)
	a.get(path, &got)
	if got.Enabled == nil || *got.Enabled {
		t.Fatal("explicit false did not disable the estimate")
	}
	a.do(http.MethodPut, path, v, 200, nil)
	for _, rate := range []string{"-1", "100.0001", "2.34567", "1e1"} {
		got.Rate = rate
		b.do(http.MethodPut, path, got, 400, nil)
	}
	got = v
	got.RemainingYear--
	b.do(http.MethodPut, path, got, 400, nil)
	got = v
	for _, amount := range []string{"1001", "0.001", "-1"} {
		got.RemainingAllowance = amount
		b.do(http.MethodPut, path, got, 400, nil)
	}
	v.Rate = "0"
	a.do(http.MethodPut, private, v, 200, nil)
	b.do(http.MethodGet, private, nil, 404, nil)
	f.exec(t, "UPDATE interest_tax_settings SET remaining_year=remaining_year-1 WHERE space_id=$1", h.Id)
	b.get(path, &got)
	if got.RemainingAllowance != v.AnnualAllowance || got.Rate != "25" {
		t.Fatal("invalid rollover")
	}
	var data gen.DataExport
	b.get("/v1/exports/data", &data)
	if len(data.InterestTaxSettings) != 1 || data.InterestTaxSettings[0].Settings.RemainingAllowance != "20" {
		t.Fatal("expected only stored household settings")
	}
}
