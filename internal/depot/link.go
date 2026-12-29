// SPDX-License-Identifier: Elastic-2.0

package depot

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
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

// coveredByBank reports whether the cash of a broker usually comes through the bank connection.
func coveredByBank(brokers []string) bool {
	return slices.ContainsFunc(brokers, func(name string) bool {
		plain := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, name)
		return strings.Contains(plain, "traderepublic")
	})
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
	out, next, err = c.contents(ctx, n, after)
	c.end(ctx, err)
	if err != nil {
		return nil, nil, s.refusal(ctx, "listing the portfolios failed", err)
	}
	links, err := s.links(ctx, userID)
	if err != nil {
		return nil, nil, err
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

func (s *Service) links(ctx context.Context, userID uuid.UUID) (rows []sqlcgen.ListDepotMappingsRow, err error) {
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		rows, err = q.ListDepotMappings(ctx, sqlcgen.ListDepotMappingsParams{UserID: userID})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the depot links: %w", err)
	}
	return rows, nil
}

func (c *session) contents(ctx context.Context, n int, after string) (out []Contents, next *string, err error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	portfolios, err := c.portfolios(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range portfolios {
		if p.ID <= after {
			continue
		}
		if len(out) == n {
			return out, &out[n-1].ID, nil
		}
		parts, err := c.parts(ctx, p.ID, p.Currency)
		if err != nil {
			return nil, nil, err
		}
		contents := Contents{Portfolio: p}
		for _, part := range parts {
			contents.Parts = append(contents.Parts, FoundPart{
				Part: part, SubAccountName: p.SubAccounts[part.SubAccount],
				Excluded: part.ID != PartSecurities && coveredByBank(p.Brokers),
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

// Link lets a part give the value of an account. It reads the part first and stores the link
// together with its first value, so that no account is ever linked to an unknown part. The same part
// again changes nothing, and another part ends the link before.
func (s *Service) Link(ctx context.Context, userID, id, accountID uuid.UUID, t Target) (c Connection, err error) {
	if !t.valid() {
		return c, fault.Invalid
	}
	same := false
	err = s.tx(ctx, userID, func(q *sqlcgen.Queries) error {
		if c, err = s.one(ctx, q, userID, id); err != nil {
			return err
		}
		same = slices.ContainsFunc(c.Links, func(l sqlcgen.ListDepotMappingsRow) bool { return l.AccountID == accountID && t.is(l) })
		return account.CheckManaged(ctx, q, userID, accountID)
	})
	if err != nil || same {
		return c, err
	}
	taken, err := s.take(ctx, userID, id)
	if err != nil {
		return c, s.refusal(ctx, "taking a depot connection failed", err)
	}
	part, err := taken.part(ctx, t)
	if err == nil {
		err = taken.link(ctx, accountID, t, part)
	}
	if err != nil {
		taken.end(ctx, err)
		return c, s.refusal(ctx, "linking an account failed", err)
	}
	return s.Get(ctx, userID, id)
}

func (t Target) is(l sqlcgen.ListDepotMappingsRow) bool {
	return t == Target{PortfolioID: l.PortfolioID, PartID: l.PartID, Kind: l.Kind}
}

// part reads the part from the provider. The portfolio must be one of the person.
func (c *session) part(ctx context.Context, t Target) (Part, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	portfolios, err := c.portfolios(ctx)
	if err != nil {
		return Part{}, err
	}
	i := slices.IndexFunc(portfolios, func(p Portfolio) bool { return p.ID == t.PortfolioID })
	if i < 0 {
		return Part{}, fault.DepotPartUnavailable
	}
	parts, err := c.parts(ctx, t.PortfolioID, portfolios[i].Currency)
	if err != nil {
		return Part{}, err
	}
	part, ok := find(parts, t.PartID)
	if !ok || part.Amount == "" {
		return Part{}, fault.DepotPartUnavailable
	}
	return part, nil
}

func (c *session) link(ctx context.Context, accountID uuid.UUID, t Target, part Part) error {
	return c.s.tx(ctx, c.userID, func(q *sqlcgen.Queries) error {
		row, err := c.lock(ctx, q)
		if err != nil {
			return err
		}
		if err := account.LockSpaces(ctx, q, c.userID); err != nil {
			return err
		}
		a, err := account.LockForDepot(ctx, q, c.userID, accountID, t.Kind, part.Currency)
		if err != nil {
			return err
		}
		now := c.s.now()
		active, err := q.GetActiveDepotLink(ctx, accountID)
		switch {
		case err == nil:
			// Only the own connection may replace its link. Another one is unlinked first.
			links, err := q.ListDepotMappings(ctx, sqlcgen.ListDepotMappingsParams{UserID: c.userID, ConnectionID: &c.id})
			if err != nil {
				return fmt.Errorf("list the depot links: %w", err)
			}
			if !slices.ContainsFunc(links, func(l sqlcgen.ListDepotMappingsRow) bool { return l.LinkID == active.ID }) {
				return fault.AccountDepotLinked
			}
			if err := endLink(ctx, q, c.userID, active.ID, now); err != nil {
				return err
			}
		case !db.IsNoRows(err):
			return fmt.Errorf("look for a depot link: %w", err)
		}
		linkID := uuid.Must(uuid.NewV7())
		if err := q.InsertDepotLink(ctx, sqlcgen.InsertDepotLinkParams{
			ID: linkID, SpaceID: a.SpaceID, AccountID: accountID, Kind: t.Kind, Currency: part.Currency, StartedAt: now,
		}); err != nil {
			return fmt.Errorf("store the depot link: %w", err)
		}
		if err := q.InsertDepotMapping(ctx, sqlcgen.InsertDepotMappingParams{
			ID: uuid.Must(uuid.NewV7()), UserID: c.userID, ConnectionID: c.id, LinkID: linkID, Provider: ProviderParqet,
			PortfolioID: t.PortfolioID, PartID: t.PartID,
		}); db.IsUniqueViolation(err) {
			return fault.DepotPartLinked
		} else if err != nil {
			return fmt.Errorf("store the mapping: %w", err)
		}
		if err := store(ctx, q, linkID, accountID, a.SpaceID, part, now); err != nil {
			return err
		}
		if err := c.settle(ctx, q, row, outcome{}); err != nil {
			return err
		}
		return events.Announce(ctx, q, c.userID)
	})
}
