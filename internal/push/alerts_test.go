// SPDX-License-Identifier: Elastic-2.0

package push_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/alert"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/push"
)

var newKinds = []string{push.KindDoubleCharge, push.KindLowLeftover, push.KindNoticeDate, push.KindUnusualCharge}

// money is a setup with a device, without the ending consent, and with data that makes each of the
// four kinds about money due. The clock stands at noon and moves only when a test moves it.
type money struct {
	*setup
	offset                  time.Duration
	space, account          uuid.UUID
	counterparty, lowAmount string
}

func newMoney(t *testing.T) *money {
	t.Helper()
	m := &money{setup: newSetup(t), space: uuid.New(), account: uuid.New(), counterparty: "Hidden Coffee Roasters", lowAmount: "-731.55"}
	noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	clock := func() time.Time { return noon.Add(m.offset) }
	options := m.options()
	options.Now = clock
	options.Alerts = alert.New(m.app, contract.New(m.app, clock), clock)
	m.service = push.New(options)
	m.device(t, "/phone")
	m.exec(t, "UPDATE bank_connections SET consent_expires_at = now() + interval '100 days'")

	m.exec(t, `INSERT INTO spaces (id, kind, name) VALUES ($1, 'personal', 'p')`, m.space)
	m.exec(t, `INSERT INTO space_members (id, space_id, kind, user_id) VALUES (gen_random_uuid(), $1, 'personal', $2)`, m.space, m.user)
	m.exec(t, `INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES ($1, $2, $3, 'Hidden account', 'current', 'EUR')`,
		m.account, m.space, m.user)
	m.exec(t, `UPDATE bank_connections SET last_synced_at=now() WHERE user_id=$1`, m.user)
	m.exec(t, `INSERT INTO account_links (id,user_id,bank_connection_id,account_id,provider_uid,fetch_state,balance_currencies) SELECT gen_random_uuid(),user_id,id,$2,'test','complete',ARRAY['EUR'] FROM bank_connections WHERE user_id=$1`, m.user, m.account)
	m.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency)
		VALUES (gen_random_uuid(), $1, $2, current_date, CAST($3::text AS numeric), 'EUR')`, m.space, m.account, m.lowAmount)
	for _, days := range []int{90, 60, 30} {
		m.book(t, noon, days, "-10", "Hidden Grocer")
	}
	m.book(t, noon, 0, "-99", "Hidden Grocer")
	m.book(t, noon, 0, "-4.50", m.counterparty)
	m.book(t, noon, 0, "-4.50", m.counterparty)
	m.exec(t, `INSERT INTO contracts (id, space_id, account_id, name, amount, currency, billing_interval, due_on,
			notice_count, notice_unit, ends_on, renewal_months)
		VALUES (gen_random_uuid(), $1, $2, 'Hidden gym', 20, 'EUR', 'yearly', $3, 10, 'day', $4, 12)`,
		m.space, m.account, noon.AddDate(0, 6, 0), noon.AddDate(0, 0, 20))
	return m
}

// book stores a booking of the bank from some days ago.
func (m *money) book(t *testing.T, noon time.Time, daysAgo int, amount, counterparty string) {
	t.Helper()
	m.exec(t, `INSERT INTO transactions (id, space_id, account_id, source_key, booking_date, amount, currency, counterparty_name, raw_payload, key_id)
		VALUES ($1, $2, $3, gen_random_uuid()::text, $4, CAST($5::text AS numeric), 'EUR', $6, 'r', 'k')`,
		uuid.Must(uuid.NewV7()), m.space, m.account, noon.AddDate(0, 0, -daysAgo), amount, counterparty)
}

func (m *money) save(t *testing.T, change push.Change) {
	t.Helper()
	if _, err := m.service.SaveSettings(t.Context(), m.user, change); err != nil {
		t.Fatal(err)
	}
}

// later moves the clock an hour on and runs a round.
func (m *money) later(t *testing.T) {
	t.Helper()
	m.offset += time.Hour
	m.once(t)
}

func (m *money) want(t *testing.T, kinds ...string) {
	t.Helper()
	slices.Sort(kinds)
	if got := m.server.Kinds(); !slices.Equal(got, kinds) {
		t.Fatalf("received %v, want %v, log: %s", got, kinds, m.log)
	}
}

func switchKind(kind string, on bool) push.Change {
	return map[string]push.Change{
		push.KindUnusualCharge: {UnusualCharge: &on},
		push.KindDoubleCharge:  {DoubleCharge: &on},
		push.KindLowLeftover:   {LowLeftover: &on},
		push.KindNoticeDate:    {NoticeDate: &on},
	}[kind]
}

func TestEachKindAboutMoneyIsSentOnce(t *testing.T) {
	t.Parallel()
	m := newMoney(t)
	m.once(t)
	m.want(t, newKinds...)
	m.later(t)
	m.want(t, newKinds...)
	for _, message := range m.server.Received() {
		if want := `{"kind":"` + message.Kind + `","locale":"de-DE"}`; message.Payload != want {
			t.Errorf("payload %s, want %s", message.Payload, want)
		}
	}
	for _, text := range []string{"Hidden", "731.55", "99.00", "4.50", m.account.String()} {
		if strings.Contains(m.log.String(), text) {
			t.Errorf("the log holds %q: %s", text, m.log)
		}
	}
	m.clean(t)
}

func TestAKindThatIsOffIsSentAfterItIsSwitchedOn(t *testing.T) {
	t.Parallel()
	// The charge kinds start over when they are switched on, so only what is stored later counts.
	for _, kind := range []string{push.KindLowLeftover, push.KindNoticeDate} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			m := newMoney(t)
			m.save(t, switchKind(kind, false))
			m.once(t)
			others := slices.DeleteFunc(slices.Clone(newKinds), func(k string) bool { return k == kind })
			m.want(t, others...)
			m.save(t, switchKind(kind, true))
			m.later(t)
			m.want(t, newKinds...)
		})
	}
	for _, kind := range []string{push.KindUnusualCharge, push.KindDoubleCharge} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			m := newMoney(t)
			m.save(t, switchKind(kind, false))
			m.once(t)
			others := slices.DeleteFunc(slices.Clone(newKinds), func(k string) bool { return k == kind })
			m.want(t, others...)
			m.save(t, switchKind(kind, true))
			m.later(t)
			m.want(t, others...)
			noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
			// One booking far above the usual ones that is also there twice.
			m.book(t, noon, 0, "-999", "Hidden Grocer")
			m.book(t, noon, 0, "-999", "Hidden Grocer")
			m.later(t)
			if got := m.server.Kinds(); !slices.Contains(got, kind) {
				t.Fatalf("received %v, log: %s", got, m.log)
			}
		})
	}
}

func TestABankMessageThatIsOffIsSentAfterItIsSwitchedOn(t *testing.T) {
	t.Parallel()
	s := newSetup(t)
	s.device(t, "/phone")
	off, on := false, true
	for _, change := range []push.Change{{ConsentEnding: &off}, {ConsentEnding: &on}} {
		if _, err := s.service.SaveSettings(t.Context(), s.user, change); err != nil {
			t.Fatal(err)
		}
		if !*change.ConsentEnding {
			s.once(t)
			if got := s.server.Kinds(); len(got) != 0 {
				t.Fatalf("received %v while off", got)
			}
		}
	}
	s.once(t)
	if got := s.server.Kinds(); !slices.Equal(got, []string{push.KindConsentEnding}) {
		t.Fatalf("received %v, log: %s", got, s.log)
	}
}

func TestTheKindsAboutMoneyAreCheckedOncePerHour(t *testing.T) {
	t.Parallel()
	m := newMoney(t)
	// Nothing about a notice date yet.
	m.exec(t, "UPDATE contracts SET ends_on = ends_on + 30")
	m.once(t)
	m.exec(t, "UPDATE contracts SET ends_on = ends_on - 30")
	m.offset += 45 * time.Minute
	m.once(t)
	if got := m.server.Kinds(); slices.Contains(got, push.KindNoticeDate) {
		t.Fatalf("checked again after 45 minutes: %v", got)
	}
	m.offset += 15 * time.Minute
	m.once(t)
	m.want(t, newKinds...)
}

func TestARefusedMessageAboutMoneyGoesOutWithTheNextCheck(t *testing.T) {
	t.Parallel()
	m := newMoney(t)
	m.server.Answer("/phone", http.StatusServiceUnavailable)
	m.once(t)
	m.want(t)
	if n := m.count(t, "SELECT count(*) FROM notification_marks"); n != 0 {
		t.Errorf("%d marks stay", n)
	}
	m.server.Answer("/phone", 0)
	m.later(t)
	m.want(t, newKinds...)
}

func TestAFailingCheckKeepsTheBankMessage(t *testing.T) {
	t.Parallel()
	m := newMoney(t)
	m.exec(t, "UPDATE bank_connections SET consent_expires_at = now() + interval '10 days'")
	m.exec(t, "REVOKE SELECT ON contracts FROM cashflut_app")
	if err := m.service.Once(context.WithoutCancel(t.Context())); err == nil {
		t.Error("no error")
	}
	m.want(t, push.KindConsentEnding)
}

// A device from before there were settings hears nothing old.
func TestNothingOldIsAnnouncedForADeviceWithoutSettings(t *testing.T) {
	t.Parallel()
	m := newMoney(t)
	m.exec(t, "DELETE FROM notification_settings")
	m.once(t)
	m.want(t, push.KindLowLeftover, push.KindNoticeDate)
}

func TestDepositAndOfferEndingNotifications(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		acctKind string
		payout   string
		kind     string
		enable   func(on bool) push.Change
	}{
		{
			name: "deposit_ending alone", acctKind: "fixed_term", payout: "at_end", kind: push.KindDepositEnding,
			enable: func(on bool) push.Change {
				off := false
				return push.Change{
					ConsentEnding: &off, SyncFailing: &off, UnusualCharge: &off, DoubleCharge: &off,
					LowLeftover: &off, NoticeDate: &off, DepositEnding: &on, OfferEnding: &off,
				}
			},
		},
		{
			name: "offer_ending alone", acctKind: "savings", payout: "monthly", kind: push.KindOfferEnding,
			enable: func(on bool) push.Change {
				off := false
				return push.Change{
					ConsentEnding: &off, SyncFailing: &off, UnusualCharge: &off, DoubleCharge: &off,
					LowLeftover: &off, NoticeDate: &off, DepositEnding: &off, OfferEnding: &on,
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := newMoney(t)
			noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
			accID := uuid.New()
			m.exec(t, `INSERT INTO accounts (id, space_id, managed_by, name, kind, currency) VALUES ($1, $2, $3, 'Secret Reserve', $4, 'EUR')`,
				accID, m.space, m.user, tc.acctKind)
			m.exec(t, `INSERT INTO balances (id, space_id, account_id, as_of, amount, currency) VALUES (gen_random_uuid(), $1, $2, current_date, 25000, 'EUR')`,
				m.space, accID)
			m.exec(t, `INSERT INTO interest_terms (id, space_id, account_id, kind, valid_from, rate, payout, ends_on)
				VALUES (gen_random_uuid(), $1, $2, $3, $4, 3.75, $5, $6)`,
				m.space, accID, tc.acctKind, noon.AddDate(0, -3, 0), tc.payout, noon.AddDate(0, 0, 7))
			// Only the tested switch is enabled; claimCheck must still run.
			m.save(t, tc.enable(true))
			m.once(t)
			m.want(t, tc.kind)
			// One message per date: a second check an hour later does not repeat it.
			m.later(t)
			m.want(t, tc.kind)
			for _, secret := range []string{"Secret Reserve", "25000", "3.75"} {
				if strings.Contains(m.log.String(), secret) {
					t.Errorf("log holds %q: %s", secret, m.log)
				}
			}
		})
	}
}

func TestLegacyMonthlyMarkCoversEuroAlert(t *testing.T) {
	t.Parallel()
	m := newMoney(t)
	m.exec(t, "INSERT INTO notification_marks(id,user_id,kind,subject) VALUES (uuidv7(),$1,'low_leftover','USD:' || to_char(now() AT TIME ZONE 'UTC','YYYY-MM'))", m.user)
	m.once(t)
	m.want(t, push.KindDoubleCharge, push.KindNoticeDate, push.KindUnusualCharge)
}
