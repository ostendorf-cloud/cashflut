// SPDX-License-Identifier: Elastic-2.0

// Package enablebanking is the bank.Provider on top of the Enable Banking API.
package enablebanking

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

const (
	psuType = "personal"
	service = "AIS"
	// defaultConsent is asked for when the bank names no maximum.
	defaultConsent = 90 * 24 * time.Hour
	// consentMargin keeps the asked end below the limit when clocks differ a little.
	consentMargin = time.Minute
	// maxPages bounds one transaction read.
	maxPages = 1000
)

var (
	_ bank.Provider = (*Provider)(nil)
	_ bank.Client   = (*client)(nil)
)

// Provider makes Enable Banking clients.
type Provider struct {
	baseURL string
	http    *http.Client
	now     func() time.Time
}

// New returns a Provider for the API at baseURL. An empty baseURL means the production API and a
// nil httpClient a client with a timeout. Redirects are never followed. Plain http is accepted for
// a loopback host and for a host name without a dot, such as a Compose service.
func New(baseURL string, httpClient *http.Client) *Provider {
	if baseURL == "" {
		baseURL = eb.ProductionURL
	}

	h := &http.Client{Timeout: 30 * time.Second}
	if httpClient != nil {
		copied := *httpClient
		h = &copied
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	// The library takes plain http for loopback names only, so a service name is swapped in below.
	if u, err := url.Parse(baseURL); err == nil && u.Scheme == "http" && isServiceName(u.Hostname()) {
		next := h.Transport
		if next == nil {
			next = http.DefaultTransport
		}
		h.Transport = hostRewrite{host: u.Host, next: next}
		u.Host = "localhost"
		baseURL = u.String()
	}

	return &Provider{baseURL: baseURL, http: h, now: time.Now}
}

func isServiceName(host string) bool {
	return host != "" && host != "localhost" && !strings.ContainsAny(host, ".:")
}

type hostRewrite struct {
	host string
	next http.RoundTripper
}

func (t hostRewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Host, r.Host = t.host, t.host

	return t.next.RoundTrip(r)
}

// Client implements bank.Provider. It sends no request.
func (p *Provider) Client(c bank.Credentials) (bank.Client, error) {
	signer, err := eb.NewSigner(c.ApplicationID, []byte(c.PrivateKey.Reveal()))
	if err != nil {
		return nil, fmt.Errorf("enablebanking: read key: %w", bank.ErrRejected)
	}

	api, err := eb.New(signer, eb.WithBaseURL(p.baseURL), eb.WithHTTPClient(p.http))
	if err != nil {
		return nil, errors.New("enablebanking: invalid base URL")
	}

	return &client{api: api, now: p.now}, nil
}

type client struct {
	api *eb.Client
	psu eb.PSUHeaders
	now func() time.Time
}

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

func (c *client) aspsps(ctx context.Context, country string) ([]eb.ASPSP, error) {
	list, err := c.api.ListASPSPs(ctx, eb.ListASPSPsOptions{Country: country, PSUType: psuType, Service: service})
	if err != nil {
		return nil, mapError(err)
	}

	return list, nil
}

// Countries lists the distinct countries in a stable order for pagination.
func (c *client) Countries(ctx context.Context) ([]string, error) {
	list, err := c.aspsps(ctx, "")
	if err != nil {
		return nil, err
	}
	codes := []string{}
	for _, a := range list {
		if countryPattern.MatchString(a.Country) {
			codes = append(codes, a.Country)
		}
	}
	slices.Sort(codes)
	return slices.Compact(codes), nil
}

// Attended returns a separate client so a later background read cannot reuse these headers.
func (c *client) Attended(ctx context.Context, country, name string, d bank.RequestData) (bank.Client, error) {
	if d.IP == "" || d.UserAgent == "" {
		return nil, bank.ErrRequestData
	}
	list, err := c.aspsps(ctx, country)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a.Country != country || a.Name != name {
			continue
		}
		copyClient := *c
		p := eb.PSUHeaders{IPAddress: d.IP, UserAgent: d.UserAgent}
		fields := map[string]struct {
			dest  *string
			value string
		}{
			"Psu-Ip-Address": {&p.IPAddress, d.IP}, "Psu-User-Agent": {&p.UserAgent, d.UserAgent},
			"Psu-Referer": {&p.Referer, d.Referer}, "Psu-Accept": {&p.Accept, d.Accept},
			"Psu-Accept-Charset": {&p.AcceptCharset, d.Charset}, "Psu-Accept-Encoding": {&p.AcceptEncoding, d.Encoding},
			"Psu-Accept-Language": {&p.AcceptLanguage, d.Language},
		}
		for _, h := range a.RequiredPSUHeaders {
			field := fields[http.CanonicalHeaderKey(h)]
			if field.value == "" {
				return nil, bank.ErrRequestData
			}
			*field.dest = field.value
		}
		copyClient.psu = p
		return &copyClient, nil
	}
	return nil, bank.ErrRequestData
}

// Banks implements bank.Client.
func (c *client) Banks(ctx context.Context, country string) ([]bank.Bank, error) {
	if !countryPattern.MatchString(country) {
		return nil, errors.New("enablebanking: list banks: invalid country")
	}

	list, err := c.aspsps(ctx, country)
	if err != nil {
		return nil, err
	}

	out := make([]bank.Bank, 0, len(list))
	for _, a := range list {
		out = append(out, bank.Bank{Name: a.Name, Country: a.Country, BIC: a.BIC})
	}

	return out, nil
}

// Authorize implements bank.Client.
func (c *client) Authorize(ctx context.Context, r bank.ConsentRequest) (string, error) {
	if !countryPattern.MatchString(r.Bank.Country) {
		return "", bank.ErrUnknownBank
	}

	list, err := c.aspsps(ctx, r.Bank.Country)
	if err != nil {
		return "", err
	}

	for _, a := range list {
		if a.Name != r.Bank.Name || a.Country != r.Bank.Country {
			continue
		}

		validity := a.MaximumConsentValidity
		if validity <= 0 {
			validity = defaultConsent
		}
		if validity > 2*consentMargin {
			validity -= consentMargin
		}

		resp, err := c.api.StartAuth(ctx, eb.StartAuthRequest{
			ASPSP:       eb.ASPSPRef{Name: a.Name, Country: a.Country},
			State:       r.State,
			RedirectURL: r.RedirectURL,
			ValidUntil:  c.now().UTC().Add(validity),
			PSUType:     psuType,
		})
		if err != nil {
			return "", mapError(err)
		}

		// The person's browser opens this address, so no other scheme passes.
		if u, err := url.Parse(resp.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return "", errors.New("enablebanking: start auth: invalid address")
		}

		return resp.URL, nil
	}

	return "", bank.ErrUnknownBank
}

// CreateSession implements bank.Client.
func (c *client) CreateSession(ctx context.Context, code string) (bank.Session, error) {
	s, err := c.api.CreateSession(ctx, code)
	if err != nil {
		return bank.Session{}, mapError(err)
	}

	out := bank.Session{ID: secret.String(s.ID), ValidUntil: s.ValidUntil, Accounts: []bank.Account{}}
	for _, a := range s.Accounts {
		// Without a uid the bank gives no access to the account.
		if a.UID == "" {
			continue
		}
		out.Accounts = append(out.Accounts, mapAccount(a))
	}

	return out, nil
}

// AccountKind implements bank.Client.
func (c *client) AccountKind(ctx context.Context, uid string) (string, error) {
	a, err := c.api.GetAccountDetailsWithPSU(ctx, uid, c.psu)
	if err != nil {
		return "", mapError(err)
	}
	return accountKind(a.CashAccountType, a.Details, a.Product), nil
}

// EndSession implements bank.Client.
func (c *client) EndSession(ctx context.Context, sessionID secret.String) error {
	if err := c.api.DeleteSession(ctx, sessionID.Reveal()); err != nil {
		return mapError(err)
	}

	return nil
}

// balanceOrder puts booked balances before available ones and, among them, the most current
// first: interim booked, closing booked, opening booked, previously closed booked, interim
// available, closing available, expected.
var balanceOrder = []eb.BalanceType{
	eb.BalanceInterimBooked,
	eb.BalanceClosingBooked,
	eb.BalanceOpeningBooked,
	eb.BalancePreviouslyClosedBooked,
	eb.BalanceInterimAvailable,
	eb.BalanceClosingAvailable,
	eb.BalanceExpected,
}

// Balances implements bank.Client. A balance without a date counts for today.
func (c *client) Balances(ctx context.Context, uid, currency string) ([]bank.Balance, error) {
	all, err := c.api.GetBalancesWithPSU(ctx, uid, c.psu)
	if err != nil {
		return nil, mapError(err)
	}

	groups := map[string][]eb.Balance{}
	for _, b := range all {
		unit := b.Amount.Currency
		if currency != "" && currency != "XXX" && currency != unit {
			continue
		}
		if unit == "XXX" || !currencyPattern.MatchString(unit) {
			return nil, errors.New("enablebanking: invalid balance currency")
		}
		groups[unit] = append(groups[unit], b)
	}
	var out []bank.Balance
	for _, unit := range slices.Sorted(maps.Keys(groups)) {
		b, ok := eb.PickBalance(groups[unit], balanceOrder...)
		if !ok {
			continue
		}
		balance, err := c.snapshot(b)
		if err != nil {
			return nil, err
		}
		out = append(out, balance)
	}
	return out, nil
}

func (c *client) snapshot(b eb.Balance) (bank.Balance, error) {
	if !amountPattern.MatchString(b.Amount.Value) {
		return bank.Balance{}, errors.New("enablebanking: get balances: invalid amount")
	}

	amount := b.Amount.Value
	if b.CreditDebitIndicator == string(eb.CreditDebitDebit) {
		amount = signed(amount, true)
	}

	day := b.ReferenceDate
	if day.IsZero() {
		day = b.LastChangeDateTime
	}
	if day.IsZero() {
		day = c.now().UTC()
	}

	return bank.Balance{Amount: amount, Currency: b.Amount.Currency, Date: day.Format(time.DateOnly)}, nil
}

// Transactions implements bank.Client.
func (c *client) Transactions(ctx context.Context, uid, from, currency string, yield func([]bank.Transaction, []bank.Refusal) error) error {
	req := eb.TransactionsRequest{AccountUID: uid, PSU: &c.psu}
	if from == "" {
		req.Strategy = eb.StrategyLongest
	} else {
		day, err := time.Parse(time.DateOnly, from)
		if err != nil {
			return errors.New("enablebanking: get transactions: invalid start date")
		}
		req.DateFrom = day
	}

	seen := map[string]bool{}
	for range maxPages {
		page, err := c.api.GetTransactions(ctx, req)
		if err != nil {
			return mapError(err)
		}

		if len(page.Raw) == 0 || page.Raw[0] != '{' {
			return bank.ErrUnreadable
		}
		// The worker commits bookings as soon as we yield a page.
		if seen[page.ContinuationKey] {
			return bank.ErrUnreadable
		}
		rows, refused := mapPage(page.Transactions, from, currency)
		if err := yield(rows, refused); err != nil {
			return err
		}

		if page.ContinuationKey == "" {
			return nil
		}
		seen[page.ContinuationKey] = true
		req.ContinuationKey = page.ContinuationKey
	}

	return bank.ErrUnreadable
}
