// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/alert"
	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/push"
	"github.com/ostendorf-cloud/cashflut/internal/push/pushtest"
)

// withAlerts is withPush with the messages about money.
func (f *fixture) withAlerts(t *testing.T) (*pushtest.Server, *push.Service) {
	t.Helper()
	server, options := f.withPush(t)
	options.Alerts = alert.New(f.pool, contract.New(f.pool, f.clock.Now), f.clock.Now)
	f.push = push.New(options)
	f.handler = f.build(t, f.connections, ada, grace, eve)
	return server, f.push
}

func TestPushSettingsRoutes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, other := f.signIn(t, ada), f.signIn(t, grace)
	presets := gen.PushSettings{
		ConsentEnding: true, SyncFailing: true, UnusualCharge: true, DoubleCharge: true, LowLeftover: true,
		NoticeDate: true, DepositEnding: true, OfferEnding: true, LowLeftoverBelow: "0",
	}
	var got gen.PushSettings
	p.get("/v1/push/settings", &got)
	if diff := cmp.Diff(presets, got); diff != "" {
		t.Error(diff)
	}

	// It works while push is off.
	p.do(http.MethodPatch, "/v1/push/settings", map[string]any{"double_charge": false, "deposit_ending": false, "offer_ending": false}, http.StatusOK, nil)
	p.do(http.MethodPatch, "/v1/push/settings", map[string]any{"low_leftover_below": "250.50"}, http.StatusOK, &got)
	want := presets
	want.DoubleCharge, want.LowLeftoverBelow = false, "250.5"
	want.DepositEnding, want.OfferEnding = false, false
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
	for _, bad := range []string{"-1", "1,50", "1.00001", "1000000000000000", ""} {
		p.refused(http.MethodPatch, "/v1/push/settings", map[string]any{"low_leftover_below": bad}, http.StatusBadRequest, "invalid_request")
	}
	other.get("/v1/push/settings", &got)
	if diff := cmp.Diff(presets, got); diff != "" {
		t.Errorf("another person: %s", diff)
	}

	var export gen.DataExport
	p.get("/v1/exports/data", &export)
	if diff := cmp.Diff(want, export.NotificationSettings); diff != "" {
		t.Errorf("export: %s", diff)
	}
	other.get("/v1/exports/data", &export)
	if diff := cmp.Diff(presets, export.NotificationSettings); diff != "" {
		t.Errorf("export without settings: %s", diff)
	}

	f.exec(t, `INSERT INTO notification_marks (id, user_id, kind, subject) VALUES (gen_random_uuid(), $1, 'notice_date', 'x')`, p.me.Id)
	p.deleteAccount()
	for _, table := range []string{"notification_settings", "notification_marks"} {
		if n := f.count(t, "SELECT count(*) FROM "+table+" WHERE user_id = $1", p.me.Id); n != 0 {
			t.Errorf("%d rows of %s after the deletion", n, table)
		}
	}
}

func TestEveryMemberHearsAboutTheHousehold(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	household := makeHousehold(t, anna, ben)
	private := anna.manualAccount("Private", "current", "1000")
	common := anna.manualAccount("Common", "current", "1000")
	anna.share(common.Id, household.Id, map[uuid.UUID]string{anna.me.Id: "100", ben.me.Id: "0"})
	server, service := f.withAlerts(t)
	anna.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/anna"), http.StatusCreated, nil)
	ben.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/ben"), http.StatusCreated, nil)

	// Two equal bookings of the bank, on the household account and on the private one.
	twice := func(account gen.Account, amount string) {
		for range 2 {
			anna.book(account.Id, today(), amount, "Bakery")
		}
		f.exec(t, "UPDATE transactions SET source = 'bank' WHERE account_id = $1", account.Id)
	}
	received := func() (paths []string) {
		f.notify(t, service)
		for _, m := range server.Received() {
			if m.Kind != push.KindDoubleCharge {
				t.Errorf("received %s", m.Kind)
			}
			paths = append(paths, m.Path)
		}
		slices.Sort(paths)
		return paths
	}
	// Without an income the month would be below zero, which has an alert of its own.
	anna.book(private.Id, today(), "100", "Employer")
	twice(private, "-3")
	if diff := cmp.Diff([]string{"/anna"}, received()); diff != "" {
		t.Fatalf("a private account: %s, log: %s", diff, f.log)
	}
	twice(common, "-7")
	f.clock.Advance(time.Hour)
	if diff := cmp.Diff([]string{"/anna", "/anna", "/ben"}, received()); diff != "" {
		t.Fatalf("a household account: %s, log: %s", diff, f.log)
	}

	// What the household pays counts for each member with the own share.
	anna.do(http.MethodPost, "/v1/contracts", contractBody(common.Id, "Rent", "20", "monthly", today()), http.StatusCreated, nil)
	signals := contract.New(f.pool, f.clock.Now)
	for who, want := range map[*person]string{anna: "20.00", ben: ""} {
		got, err := signals.Signals(t.Context(), who.me.Id, time.Now().UTC())
		if err != nil {
			t.Fatal(err)
		}
		var sum string
		for _, payment := range got.Payments {
			sum = payment.Amount.FloatString(2)
		}
		if sum != want || len(got.States) != 1 {
			t.Errorf("%s: %q of %d contracts, want %q", who.me.Email, sum, len(got.States), want)
		}
	}
}

func TestAFirstSyncAnnouncesNoOldBooking(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	server, service := f.withAlerts(t)
	p.do(http.MethodPost, "/v1/push/subscriptions", subscription(server, "/a"), http.StatusCreated, nil)
	p.connect()
	f.run(t)
	// Every booking is older than what still counts as news.
	f.exec(t, "UPDATE transactions SET booking_date = booking_date - 30")
	f.notify(t, service)
	for _, kind := range server.Kinds() {
		if kind == push.KindDoubleCharge || kind == push.KindUnusualCharge {
			t.Errorf("received %s, log: %s", kind, f.log)
		}
	}
}

func TestHouseholdExpiryAlerts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, a, b)
	for kind, payout := range map[string]string{"fixed_term": "at_end", "savings": "monthly"} {
		account := a.manualAccount(kind, kind, "1000")
		var created gen.AccountInterest
		a.do(http.MethodPost, "/v1/accounts/"+account.Id.String()+"/interest-terms", map[string]any{"valid_from": today(), "rate": "2", "payout": payout, "ends_on": ago(-5)}, http.StatusCreated, &created)
		a.share(account.Id, h.Id, nil)
	}
	service := alert.New(f.pool, contract.New(f.pool, f.clock.Now), f.clock.Now)
	now := f.clock.Now()
	for _, mode := range []gen.HouseholdCountingMode{"contributions", "share"} {
		a.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: mode}, 204, nil)
		for _, p := range []*person{a, b} {
			want := 2
			if mode == "contributions" && p == a {
				want = 0
			}
			for _, charge := range []*time.Time{nil, &now} {
				got, err := service.Due(t.Context(), p.me.Id, alert.Wanted{Double: charge, DepositEnding: true, OfferEnding: true})
				if err != nil || len(got) != want {
					t.Fatalf("expiry alerts %d, want %d: %v", len(got), want, err)
				}
			}
		}
	}
}
