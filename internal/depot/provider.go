// SPDX-License-Identifier: Elastic-2.0

package depot

import (
	"context"
	"errors"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// ProviderParqet is the stored name of Parqet.
const ProviderParqet = "parqet"

// The reasons a provider can fail for. An error of a provider holds nothing of its answer.
var (
	// ErrExpired says that the provider does not take the access token.
	ErrExpired = errors.New("the depot provider refuses the access token")
	// ErrReconnect says that only a new consent helps.
	ErrReconnect = errors.New("the depot provider asks for a new consent")
	// ErrSuspended says that the provider suspended the account. The tokens stay valid.
	ErrSuspended = errors.New("the depot provider suspended the account")
	// ErrRateLimited says that the provider allows no further request for now.
	ErrRateLimited = errors.New("the depot provider limits the requests")
	// ErrNotFound says that the provider does not know the portfolio.
	ErrNotFound = errors.New("the depot provider does not know the portfolio")
	// ErrUnreadable says that the answer has an unknown form.
	ErrUnreadable = errors.New("the answer of the depot provider cannot be read")
	// ErrUnavailable says that the provider does not answer.
	ErrUnavailable = errors.New("the depot provider does not answer")
)

// RateLimit is ErrRateLimited with the wait the provider asks for, zero when it names none.
type RateLimit struct{ RetryAfter time.Duration }

func (e *RateLimit) Error() string { return ErrRateLimited.Error() }
func (e *RateLimit) Unwrap() error { return ErrRateLimited }

// Tokens are the access to the portfolios of a person.
type Tokens struct {
	Access, Refresh secret.String
	// ExpiresAt is the end of the access token, zero when the provider does not say.
	ExpiresAt time.Time
}

// Portfolio is a portfolio of a person.
type Portfolio struct {
	ID, Name, Currency string
	Brokers            []string
	// SubAccounts holds the names of its sub-accounts by their ID.
	SubAccounts map[string]string
}

// PartSecurities is the ID of the part with all priced positions of a portfolio. Every cash holding
// is a part of its own.
const PartSecurities = "securities"

// Part is what can give the value of one account.
type Part struct {
	ID string
	// Name and SubAccount are what the person sees at the provider. SubAccount is an ID.
	Name, SubAccount string
	Currency         string
	// Amount is a decimal with up to four digits after the point. It is empty when the provider gives
	// no complete value.
	Amount    string
	Positions []Position
	// BrokerAt is when the provider read the broker, and QuotedAt the oldest price. Nil is unknown.
	BrokerAt, QuotedAt *time.Time
}

// Position is an open position. The numbers are exact decimals. Nil is unknown.
type Position struct {
	HoldingID, Name, Currency, Value          string
	ISIN, QuoteCurrency                       *string
	Shares, PurchasePrice, CurrentPrice, Gain *string
	QuotedAt                                  *time.Time
}

// Provider reads the portfolios of people. Every method that sends a request returns one of the
// errors above.
type Provider interface {
	// ConsentURL is the page where a person allows Cashflut to read. verifier is the secret of PKCE.
	ConsentURL(clientID, redirectURL, state, verifier string) string
	Exchange(ctx context.Context, clientID, redirectURL, code, verifier string) (Tokens, error)
	// Refresh returns new tokens. The old refresh token may no longer work after it.
	Refresh(ctx context.Context, clientID string, refresh secret.String) (Tokens, error)
	Portfolios(ctx context.Context, access secret.String) ([]Portfolio, error)
	// Parts reads the parts of a portfolio in its currency, the securities first.
	Parts(ctx context.Context, access secret.String, portfolioID, currency string) ([]Part, error)
}
