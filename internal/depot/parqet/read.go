// SPDX-License-Identifier: Elastic-2.0

package parqet

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"math/big"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/depot"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// maxID is the longest ID that is stored.
const maxID = 200

// cashPrefix keeps the ID of a cash part apart from the one of the securities.
const cashPrefix = "cash:"

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func validID(id string) bool {
	return strings.TrimSpace(id) != "" && len(id) <= maxID && !strings.ContainsRune(id, 0)
}

// label makes a text of the provider safe to store and to show.
func label(text string) string {
	runes := []rune(strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "")))
	return strings.TrimSpace(string(runes[:min(len(runes), maxID)]))
}

// Portfolios implements depot.Provider.
func (p *Provider) Portfolios(ctx context.Context, access secret.String) ([]depot.Portfolio, error) {
	var answer struct {
		Items *[]struct {
			ID          string   `json:"id"`
			Name        string   `json:"name"`
			Currency    string   `json:"currency"`
			Brokers     []string `json:"distinctBrokers"`
			SubAccounts []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"subAccounts"`
		} `json:"items"`
	}
	if err := p.call(ctx, access, http.MethodGet, "/portfolios", nil, &answer); err != nil {
		return nil, err
	}
	if answer.Items == nil {
		return nil, depot.ErrUnreadable
	}
	out := make([]depot.Portfolio, 0, len(*answer.Items))
	for _, x := range *answer.Items {
		if !validID(x.ID) || !currencyPattern.MatchString(x.Currency) {
			return nil, depot.ErrUnreadable
		}
		portfolio := depot.Portfolio{ID: x.ID, Name: label(x.Name), Currency: x.Currency, Brokers: []string{}, SubAccounts: map[string]string{}}
		for _, b := range x.Brokers {
			portfolio.Brokers = append(portfolio.Brokers, label(b))
		}
		for _, s := range x.SubAccounts {
			portfolio.SubAccounts[s.ID] = label(s.Name)
		}
		out = append(out, portfolio)
	}
	slices.SortFunc(out, func(a, b depot.Portfolio) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

type holding struct {
	ID       string  `json:"id"`
	Nickname *string `json:"nickname"`
	Asset    struct {
		Type string `json:"type"`
		Name string `json:"name"`
		ISIN string `json:"isin"`
	} `json:"asset"`
	SubAccount string `json:"subAccount"`
	Currency   string `json:"currency"`
	Locked     *bool  `json:"isLocked"`
	Quote      *struct {
		Currency string `json:"currency"`
		Datetime string `json:"datetime"`
		FX       *struct {
			OriginalCurrency string `json:"originalCurrency"`
		} `json:"fx"`
	} `json:"quote"`
	Performance struct {
		Unrealized struct {
			InInterval struct {
				Gain jsontext.Value `json:"gainGross"`
			} `json:"inInterval"`
		} `json:"unrealizedGains"`
	} `json:"performance"`
	Position *struct {
		Shares        jsontext.Value `json:"shares"`
		PurchasePrice jsontext.Value `json:"purchasePrice"`
		CurrentPrice  jsontext.Value `json:"currentPrice"`
		CurrentValue  jsontext.Value `json:"currentValue"`
		Sold          *bool          `json:"isSold"`
	} `json:"position"`
}

func optional(raw jsontext.Value) *string {
	if _, text, ok := decimal(raw); ok {
		return &text
	}
	return nil
}

// position reads an open holding. It reports false when its value is not known for sure: the
// numbers of a locked holding are placeholders, and a value in another currency is not converted.
func (h *holding) position(currency string) (depot.Position, *big.Rat, bool) {
	out := depot.Position{HoldingID: h.ID, Currency: currency}
	if h.Locked == nil || *h.Locked || h.Position == nil {
		return out, nil, false
	}
	value, text, ok := decimal(h.Position.CurrentValue)
	if !ok {
		return out, nil, false
	}
	out.Value = text
	// A converted price names the currency of the answer. Without a price the holding does.
	unit := h.Currency
	if h.Quote != nil && h.Quote.Currency != "" {
		unit = h.Quote.Currency
	}
	if unit != currency {
		return out, nil, false
	}
	out.Name = label(h.Asset.Name)
	if h.Nickname != nil && label(*h.Nickname) != "" {
		out.Name = label(*h.Nickname)
	}
	if isin := label(h.Asset.ISIN); isin != "" {
		out.ISIN = &isin
	}
	out.Shares, out.PurchasePrice, out.CurrentPrice = optional(h.Position.Shares), optional(h.Position.PurchasePrice), optional(h.Position.CurrentPrice)
	out.Gain = optional(h.Performance.Unrealized.InInterval.Gain)
	if h.Quote != nil {
		if at, err := time.Parse(time.RFC3339, h.Quote.Datetime); err == nil {
			at = at.UTC()
			out.QuotedAt = &at
		}
		if h.Quote.FX != nil && currencyPattern.MatchString(h.Quote.FX.OriginalCurrency) {
			out.QuoteCurrency = &h.Quote.FX.OriginalCurrency
		}
	}
	return out, value, true
}

// Parts implements depot.Provider. Parqet says neither when it read the broker nor what a cash
// holding is for, so BrokerAt stays nil and the person says what a cash part is.
func (p *Provider) Parts(ctx context.Context, access secret.String, portfolioID, currency string) ([]depot.Part, error) {
	in := struct {
		PortfolioIDs []string `json:"portfolioIds"`
		Currency     string   `json:"currency"`
	}{[]string{portfolioID}, currency}
	var answer struct {
		Holdings *[]holding `json:"holdings"`
	}
	if err := p.call(ctx, access, http.MethodPost, "/performance", in, &answer); err != nil {
		return nil, err
	}
	if answer.Holdings == nil {
		return nil, depot.ErrUnreadable
	}
	return parts(*answer.Holdings, currency)
}

func parts(holdings []holding, currency string) ([]depot.Part, error) {
	securities := depot.Part{ID: depot.PartSecurities, Currency: currency, Positions: []depot.Position{}}
	cash := []depot.Part{}
	sum, complete, dated := new(big.Rat), true, true
	seen := map[string]bool{}
	for i := range holdings {
		h := &holdings[i]
		// Without an ID and a type of its own, a holding belongs to no part for sure.
		if !validID(h.ID) || seen[h.ID] || h.Asset.Type == "" {
			return nil, depot.ErrUnreadable
		}
		seen[h.ID] = true
		sold := h.Position != nil && h.Position.Sold != nil && *h.Position.Sold && h.Locked != nil && !*h.Locked
		if h.Asset.Type == "cash" {
			cash = append(cash, h.cash(currency, sold))
			continue
		}
		if sold {
			continue
		}
		position, value, ok := h.position(currency)
		// Whether a holding without this mark is sold is not known.
		if !ok || h.Position.Sold == nil {
			complete = false
			continue
		}
		sum.Add(sum, value)
		securities.Positions = append(securities.Positions, position)
		if position.QuotedAt == nil {
			dated = false
		} else if securities.QuotedAt == nil || position.QuotedAt.Before(*securities.QuotedAt) {
			securities.QuotedAt = position.QuotedAt
		}
	}
	if !dated {
		securities.QuotedAt = nil
	}
	if text, ok := amount(sum); ok && complete {
		securities.Amount = text
	} else {
		securities.Positions = []depot.Position{}
	}
	slices.SortFunc(cash, func(a, b depot.Part) int { return cmp.Compare(a.ID, b.ID) })
	return append([]depot.Part{securities}, cash...), nil
}

// cash makes a part of a cash holding. An emptied one is worth nothing.
func (h *holding) cash(currency string, sold bool) depot.Part {
	part := depot.Part{ID: cashPrefix + h.ID, SubAccount: h.SubAccount, Currency: currency, Positions: []depot.Position{}}
	if h.Nickname != nil {
		part.Name = label(*h.Nickname)
	}
	if currencyPattern.MatchString(h.Currency) {
		part.Currency = h.Currency
	}
	if part.Currency != currency {
		return part
	}
	if sold {
		part.Amount = "0"
		return part
	}
	_, value, ok := h.position(currency)
	if !ok {
		return part
	}
	if text, ok := amount(value); ok {
		part.Amount = text
	}
	return part
}
