// SPDX-License-Identifier: Elastic-2.0

package depot

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

// MaxPortfolios is the most portfolios of a page: each needs a request of its own.
const MaxPortfolios = 10

// Contents is a portfolio with its parts.
type Contents struct {
	Portfolio
	Parts []FoundPart
}

// FoundPart is a part with what Cashflut knows about it.
type FoundPart struct {
	Part
	// SubAccountName is empty for the default one.
	SubAccountName string
	// Excluded says that the bank connection often already has this part.
	Excluded bool
	// LinkedAccount is the own account that takes its value from the part.
	LinkedAccount *uuid.UUID
}

// Portfolios reads a page of the portfolios with their parts from the provider, ordered by ID. The
// cursor is the ID of the last one of the page before.
func (s *Service) Portfolios(ctx context.Context, userID, id uuid.UUID, limit *int, cursor *string) (out []Contents, next *string, err error) {
	n := MaxPortfolios
	if limit != nil {
		n = *limit
	}
	if n < 1 || n > MaxPortfolios {
		return nil, nil, page.ErrInvalid
	}
	after := ""
	if cursor != nil {
		after = *cursor
	}
	c, err := s.take(ctx, userID, id)
	if err != nil {
		return nil, nil, s.refusal(ctx, "taking a depot connection failed", err)
	}
	links, err := s.links(ctx, userID, id)
	if err == nil {
		out, next, err = c.contents(ctx, n, after, links)
	}
	c.end(ctx, err)
	if err != nil {
		return nil, nil, s.refusal(ctx, "listing the portfolios failed", err)
	}
	for i := range out {
		for j := range out[i].Parts {
			part := &out[i].Parts[j]
			for _, l := range links {
				if l.PortfolioID == out[i].ID && l.PartID == part.ID {
					part.LinkedAccount = &l.AccountID
				}
			}
		}
	}
	return out, next, nil
}

func (s *Service) links(ctx context.Context, userID, id uuid.UUID) (rows []sqlcgen.ListDepotMappingsRow, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		rows, err = db.ListDepotMappings(ctx, q, sqlcgen.ListDepotMappingsParams{UserID: userID, ConnectionID: &id})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the depot links: %w", err)
	}
	return rows, nil
}

func (c *session) contents(ctx context.Context, n int, after string, links []sqlcgen.ListDepotMappingsRow) (out []Contents, next *string, err error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	active, anyEnabled := enabledPortfolios(links)
	if !anyEnabled {
		return []Contents{}, nil, nil
	}
	portfolios, err := c.portfolios(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range portfolios {
		if enabled, known := active[p.ID]; known && !enabled {
			continue
		}
		if p.ID <= after {
			continue
		}
		if len(out) == n {
			return out, &out[n-1].ID, nil
		}
		readable, err := c.canReadPortfolio(ctx, p.ID)
		if err != nil {
			return nil, nil, err
		}
		if !readable {
			continue
		}
		parts, err := c.parts(ctx, p.ID, p.Currency)
		if err != nil {
			return nil, nil, err
		}
		contents := Contents{Portfolio: p}
		for _, part := range parts {
			if slices.ContainsFunc(links, func(l sqlcgen.ListDepotMappingsRow) bool {
				return !l.Enabled && l.PortfolioID == p.ID && l.PartID == part.ID
			}) {
				continue
			}
			contents.Parts = append(contents.Parts, FoundPart{
				Part: part, SubAccountName: p.SubAccounts[part.SubAccount],
			})
		}
		out = append(out, contents)
	}
	return out, nil, nil
}

// Target names a part of a portfolio and what it is for the person.
type Target struct{ PortfolioID, PartID, Kind string }

func (t Target) valid() bool {
	switch t.Kind {
	case account.PartSecurities, account.PartClearing, account.PartSavings:
	default:
		return false
	}
	usable := func(id string, most int) bool {
		return strings.TrimSpace(id) != "" && len(id) <= most && !strings.ContainsRune(id, 0)
	}
	return usable(t.PortfolioID, 200) && usable(t.PartID, 300) &&
		(t.Kind == account.PartSecurities) == (t.PartID == PartSecurities)
}

// Link accepts only a replay of an existing association.
func (s *Service) Link(ctx context.Context, userID, id, accountID uuid.UUID, t Target) (Connection, error) {
	if !t.valid() {
		return Connection{}, fault.Invalid
	}
	c, err := s.Get(ctx, userID, id)
	if err != nil {
		return Connection{}, err
	}
	for _, l := range c.Links {
		if l.AccountID == accountID && l.ManagedBy == userID && t.PortfolioID == l.PortfolioID && t.PartID == l.PartID && t.Kind == l.Kind {
			return c, nil
		}
	}
	return Connection{}, fault.NotFound
}

func portfolioInstitution(brokers []string) (*string, *string) {
	if len(brokers) == 1 {
		switch strings.ToLower(strings.ReplaceAll(brokers[0], " ", "")) {
		case "traderepublic":
			return new("Trade Republic"), new("DE")
		case "scalablecapital":
			return new("Scalable Capital"), new("DE")
		}
	}
	return nil, nil
}

// discover runs under the lease and space locks in the same transaction as the first values.
func (c *session) discover(ctx context.Context, q *sqlcgen.Queries, links []sqlcgen.ListDepotMappingsRow, read map[string][]Part) error {
	space, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: c.userID, Kind: "personal"})
	if err != nil {
		return fmt.Errorf("locate personal space: %w", err)
	}
	type identity struct{ portfolio, part string }
	seen := map[identity]sqlcgen.ListDepotMappingsRow{}
	for _, l := range links {
		seen[identity{l.PortfolioID, l.PartID}] = l
	}
	for _, p := range c.catalog {
		parts, ok := read[p.ID]
		if !ok {
			continue
		}
		broker, country := portfolioInstitution(p.Brokers)
		for _, part := range parts {
			k := identity{p.ID, part.ID}
			if mapped, exists := seen[k]; exists {
				if mapped.Enabled && broker != nil {
					if err := q.FillPortfolioInstitution(ctx, sqlcgen.FillPortfolioInstitutionParams{AccountID: mapped.AccountID, LinkID: mapped.LinkID, InstitutionName: broker, InstitutionCountry: country}); err != nil {
						return fmt.Errorf("fill portfolio institution: %w", err)
					}
				}
				continue
			}
			seen[k] = sqlcgen.ListDepotMappingsRow{}
			kind, source := "current", account.PartClearing
			name := part.Name
			if part.ID == PartSecurities {
				kind, source = "depot", account.PartSecurities
				name = p.Name
			}
			if name == "" {
				name = p.SubAccounts[part.SubAccount]
			}
			if name == "" {
				name = "Parqet"
			}
			id, link := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
			if err := q.CreatePortfolioAccount(ctx, sqlcgen.CreatePortfolioAccountParams{InstitutionName: broker, InstitutionCountry: country, ID: id, SpaceID: space.ID, ManagedBy: c.userID, Name: name, Kind: kind, Currency: part.Currency}); err != nil {
				return fmt.Errorf("create portfolio account: %w", err)
			}
			if err := q.InsertDepotLink(ctx, sqlcgen.InsertDepotLinkParams{ID: link, SpaceID: space.ID, AccountID: id, Kind: source, Currency: part.Currency, StartedAt: c.s.now()}); err != nil {
				return fmt.Errorf("create portfolio link: %w", err)
			}
			n, err := q.InsertDepotMapping(ctx, sqlcgen.InsertDepotMappingParams{ID: uuid.Must(uuid.NewV7()), UserID: c.userID, ConnectionID: c.id, LinkID: link, Provider: ProviderParqet, PortfolioID: p.ID, PartID: part.ID})
			if err != nil {
				return fmt.Errorf("map portfolio account: %w", err)
			}
			if n == 0 {
				// Another connection already owns this part. Discard only the uncommitted account and its link.
				if err := q.DeleteAccount(ctx, sqlcgen.DeleteAccountParams{ID: id, ManagedBy: c.userID}); err != nil {
					return fmt.Errorf("discard duplicate part: %w", err)
				}
			}
		}
		if err := q.LabelDepotPortfolio(ctx, sqlcgen.LabelDepotPortfolioParams{UserID: c.userID, ConnectionID: c.id, PortfolioID: p.ID, PortfolioName: &p.Name}); err != nil {
			return fmt.Errorf("label portfolio: %w", err)
		}
	}
	return nil
}
