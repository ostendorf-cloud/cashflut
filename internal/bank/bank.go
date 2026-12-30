// SPDX-License-Identifier: Elastic-2.0

// Package bank is what Cashflut needs from a provider of bank data. A provider maps its own types
// to these, and none of its types leaves its package. No error of a provider holds a key, a code, a
// session id or anything about an account.
package bank

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// ProviderEnableBanking names Enable Banking in the database and in the API.
const ProviderEnableBanking = "enablebanking"

// The errors a provider answers with. Every other error means that the request failed.
var (
	// ErrUnreadable indicates that a bank reply could not be decoded completely.
	ErrUnreadable = errors.New("unreadable bank response")
	// ErrConsentExpired says that the consent of the session has ended.
	ErrConsentExpired = errors.New("the consent has expired")
	// ErrConsentRevoked says that the bank or the person closed the session.
	ErrConsentRevoked = errors.New("the consent was revoked")
	// ErrRateLimited says that the bank allows no further request for now.
	ErrRateLimited = errors.New("the bank limits the requests")
	// ErrRejected says that the provider does not accept the application id and key.
	ErrRejected = errors.New("the provider rejects the application")
	// ErrUnknownBank says that the list of the country has no bank of that name.
	ErrUnknownBank = errors.New("unknown bank")
)

// Credentials are the own application of a person at the provider.
type Credentials struct {
	ApplicationID string
	// PrivateKey is an RSA key in PEM.
	PrivateKey secret.String
}

// Details contains only the additional booking fields that a person can read.
type Details struct {
	DebtorName, CreditorName, TransactionDate   string
	EntryReference, ReferenceNumber, EndToEndID string
	BankDescription, BankSubcode, Note          string
	OriginalAmount, OriginalCurrency            string
	ExchangeRate, UnitCurrency, RateType        string
	BalanceAfter, BalanceCurrency               string
}

// Provider makes the client of one application.
type Provider interface {
	// Client returns ErrRejected when the key cannot be read. It sends no request.
	Client(Credentials) (Client, error)
	StoredDetails([]byte) Details
	// StoredTitle reads TitleText and TitleKind from the Raw of a transaction that was stored
	// earlier. The kind is empty when Raw does not say it. It sends no request and returns
	// ErrUnreadable for anything else than an entry.
	StoredTitle(raw json.RawMessage) (text, kind string, err error)
	// Logo reads the picture behind the LogoURL of a bank, which is a PNG. It needs no credentials.
	Logo(ctx context.Context, address string) ([]byte, error)
}

// Bank is a bank that can be connected.
type Bank struct {
	BIC     string
	Name    string
	Country string
	// LogoURL is the address of its logo for Provider.Logo, or empty. No browser gets it.
	LogoURL string
}

// ConsentRequest starts a consent.
type ConsentRequest struct {
	Bank        Bank
	State       string
	RedirectURL string
}

// Session is a given consent.
type Session struct {
	ID secret.String
	// ValidUntil is when the consent ends.
	ValidUntil time.Time
	Accounts   []Account
}

// The kinds of accounts.
const (
	KindCurrent   = "current"
	KindSavings   = "savings"
	KindFixedTerm = "fixed_term"
	KindCard      = "card"
	KindLoan      = "loan"
	KindOther     = "other"
)

// Account is one account of a session.
type Account struct {
	// UID names the account in this session only.
	UID string
	// IdentificationHash stays the same across sessions. It can be empty.
	IdentificationHash string
	IBAN               string
	// Currency has three capital letters.
	Currency string
	Kind     string
	// KindUncertain says that the bank gives no clear evidence for the kind.
	KindUncertain bool
}

// Balance is the balance of an account at one day.
type Balance struct {
	// Amount is a signed decimal such as -12.34.
	Amount   string
	Currency string
	// Date is YYYY-MM-DD.
	Date string
}

// Transaction is one entry of an account.
type Transaction struct {
	// Reference is the entry reference of the bank. It can be empty or repeat.
	Reference string
	// BookingDate is YYYY-MM-DD. ValueDate can be empty.
	BookingDate string
	ValueDate   string
	// Amount is a signed decimal. Negative is spent.
	Amount               string
	Currency             string
	CounterpartyName     string
	CounterpartyIBAN     string
	Purpose              string
	BankCode             string
	MerchantCategoryCode string
	// TitleText is a text of the bank besides the counterparty and the purpose, or empty. TitleKind
	// is one of the kinds of package title, at least the direction.
	TitleText, TitleKind string
	// BookedAt is set only when the bank gives a time with the booking date.
	BookedAt time.Time
	// BalanceAfter is what the account held after the entry, or nil.
	BalanceAfter *Money
	// Booked is false for a pending entry.
	Booked bool
	// Raw is the entry as the provider sent it.
	Raw json.RawMessage
}

// Money is a signed decimal in a currency.
type Money struct{ Amount, Currency string }

// Page is one page of transactions.
type Page struct {
	Entries []Transaction
	Refused []Refusal
	Shape   EntryShape
}

// BalanceShape counts the balances a bank sent, before any is left out. The keys of Types are the
// documented types, "missing" and "unknown", never a text of the bank.
type BalanceShape struct {
	Count int
	Types map[string]int
}

// EntryShape counts the entries a bank sent, before any is left out. Fields says how many had a
// field, under fixed names.
type EntryShape struct {
	Count, Booked, Pending int
	Fields                 map[string]int
}

// Add adds the counts of another page.
func (s *EntryShape) Add(o EntryShape) {
	s.Count, s.Booked, s.Pending = s.Count+o.Count, s.Booked+o.Booked, s.Pending+o.Pending
	if s.Fields == nil {
		s.Fields = map[string]int{}
	}
	for name, n := range o.Fields {
		s.Fields[name] += n
	}
}

// Client calls the provider with one application.
type Client interface {
	Attended(ctx context.Context, country, name string, data RequestData) (Client, error)
	Countries(ctx context.Context) ([]string, error)
	Banks(ctx context.Context, country string) ([]Bank, error)
	// Authorize starts a consent that lasts as long as the bank allows and returns the address the
	// person has to open.
	Authorize(ctx context.Context, request ConsentRequest) (string, error)
	// CreateSession trades the code of the redirect for a session.
	CreateSession(ctx context.Context, code string) (Session, error)
	// AccountKind reads the product of a legacy account without a stored default, and whether it is
	// uncertain.
	AccountKind(ctx context.Context, uid string) (kind string, uncertain bool, err error)
	// EndSession ends a consent.
	EndSession(ctx context.Context, sessionID secret.String) error
	// Balances returns the preferred snapshot for each applicable currency.
	Balances(ctx context.Context, uid, currency string) ([]Balance, BalanceShape, error)
	// Transactions calls yield once per page. from is YYYY-MM-DD, or empty for the longest history
	// the bank gives. An error of yield ends the read and is returned.
	Transactions(ctx context.Context, uid, from, currency string, yield func(Page) error) error
}

// Refusal holds only bounded shape information. A negative digit count means unavailable.
type Refusal struct {
	JSONType, Sign              string
	WholeDigits, FractionDigits int
	CurrencyEmpty               bool
}

// RequestData contains only browser fields supported for manual reads.
type RequestData struct {
	IP, UserAgent, Referer, Accept, Charset, Encoding, Language string
}

// ErrRequestData means the required browser details are missing or unreadable.
var ErrRequestData = errors.New("required request data unavailable")

// RateLimit carries the provider's wait without retaining the provider error.
type RateLimit struct{ RetryAfter time.Duration }

func (e *RateLimit) Error() string { return ErrRateLimited.Error() }
func (e *RateLimit) Unwrap() error { return ErrRateLimited }
