// SPDX-License-Identifier: Elastic-2.0

package category

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
)

// Proposal contains only fields that can be reviewed and saved locally.
type Proposal struct {
	Name string
	Kind string
	Rule *RuleInput
}

func normalizedName(name string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFD.String(name))
}

func similarName(a, b string) bool {
	if a == b || strings.TrimSuffix(a, "s") == strings.TrimSuffix(b, "s") {
		return true
	}
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(y) < 5 || len(y)-len(x) > 1 {
		return false
	}
	i := 0
	for i < len(x) && x[i] == y[i] {
		i++
	}
	if i == len(x) {
		return true
	}
	return string(x[i+1-(len(y)-len(x)):]) == string(y[i+1:])
}

func (d Proposal) validCategory(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, parent, except *uuid.UUID) (bool, error) {
	if d.Kind != "income" && d.Kind != "spending" && d.Kind != "saving" {
		return false, nil
	}
	if d.Name != strings.TrimSpace(d.Name) || utf8.RuneCountInString(d.Name) > 50 {
		return false, nil
	}
	for _, r := range d.Name {
		if !unicode.IsLetter(r) && !strings.ContainsRune(" -&'", r) {
			return false, nil
		}
	}
	key := normalizedName(d.Name)
	if utf8.RuneCountInString(key) < 2 {
		return false, nil
	}
	rows, err := q.ListCategoriesOfSpace(ctx, space)
	if err != nil {
		return false, fmt.Errorf("read category names: %w", err)
	}
	valid := parent == nil
	for _, c := range rows {
		if parent != nil && c.ID == *parent && c.ParentID == nil && c.Kind == d.Kind {
			valid = true
		}
		if similarName(key, normalizedName(Label(c.Name, c.Key))) {
			return false, nil
		}
		if c.Key != nil {
			for _, localized := range defaultNames[*c.Key] {
				if similarName(key, normalizedName(localized)) {
					return false, nil
				}
			}
		}
	}
	if !valid || len(rows) >= maxCategories {
		return false, nil
	}
	args := sqlcgen.PendingProposalsParams{SpaceID: space}
	for {
		pending, err := q.PendingProposals(ctx, args)
		if err != nil {
			return false, fmt.Errorf("read proposed names: %w", err)
		}
		for _, p := range pending {
			args.AfterID = p.ID
			if p.Kind != "category" || except != nil && p.ID == *except {
				continue
			}
			var other Proposal
			if json.Unmarshal(p.Draft, &other) != nil {
				return false, fault.Invalid
			}
			if similarName(key, normalizedName(other.Name)) {
				return false, nil
			}
		}
		if len(pending) < 500 {
			break
		}
	}
	return true, nil
}

func ruleKey(in RuleInput) string {
	key := in.CategoryID.String()
	// A draft for both directions keeps the key it had before rules had one.
	if d := in.direction(); d != DirectionBoth {
		key += "/" + d
	}
	if in.CounterpartyIBAN != nil {
		return key + "/iban/" + *in.CounterpartyIBAN
	}
	if in.Counterparty != nil {
		return key + "/name/" + strings.ToLower(strings.TrimSpace(*in.Counterparty))
	}
	return ""
}

// Propose stores a validated draft. No match or an earlier rejection leaves the payment alone.
func (d Proposal) Propose(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, target *uuid.UUID) (*uuid.UUID, error) {
	kind, key := "category", normalizedName(d.Name)
	if d.Rule != nil {
		in, err := d.Rule.check()
		if err != nil {
			return nil, nil
		}
		d.Rule = &in
		kind, key = "rule", ruleKey(in)
		if duplicate, err := existingRule(ctx, q, space, in); err != nil || duplicate {
			return nil, err
		}
	} else if valid, err := d.validCategory(ctx, q, space, target, nil); err != nil || !valid {
		return nil, err
	}
	hash := sha256.Sum256([]byte(key))
	draft, err := json.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("encode draft: %w", err)
	}
	id, err := q.SaveProposal(ctx, sqlcgen.SaveProposalParams{SpaceID: space, Kind: kind, Fingerprint: hash[:], Draft: draft, Target: target})
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store draft: %w", err)
	}
	return &id, nil
}

func previewVersion(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, ruleID *uuid.UUID, in RuleInput) (string, error) {
	state, err := q.PreviewEvidence(ctx, space)
	if err != nil {
		return "", fmt.Errorf("check rule preview: %w", err)
	}
	data, err := json.Marshal([]any{space, ruleID, in, state})
	if err != nil {
		return "", fmt.Errorf("encode rule preview: %w", err)
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

// Approve runs inside the same locked transaction as validation of the linked rows.
func (d Proposal) Approve(ctx context.Context, q *sqlcgen.Queries, user, space, id uuid.UUID, parent *uuid.UUID, version string) (*uuid.UUID, error) {
	if d.Rule != nil {
		in, err := d.Rule.check()
		if err != nil {
			return nil, err
		}
		c, err := find(ctx, q, user, in.CategoryID)
		if err != nil {
			return nil, err
		}
		if c.SpaceID != space || fixed(c) {
			return nil, fault.Invalid
		}
		if duplicate, e := existingRule(ctx, q, space, in); e != nil {
			return nil, e
		} else if duplicate {
			return nil, fault.PreviewChanged
		}
		if in, err = in.resolve(ctx, q, user, nil); err != nil {
			return nil, err
		}
		actual, err := previewVersion(ctx, q, space, nil, in)
		if err != nil {
			return nil, err
		}
		if actual != version {
			return nil, fault.PreviewChanged
		}
		ruleID, _, err := store(ctx, q, user, nil, in)
		if err != nil {
			return nil, err
		}
		hits, err := q.ListRuleMatches(ctx, sqlcgen.ListRuleMatchesParams{SpaceID: space, RuleID: ruleID, MaxRows: 2})
		if err != nil {
			return nil, fmt.Errorf("check rule matches: %w", err)
		}
		if len(hits) < 2 {
			return nil, fault.PreviewChanged
		}
		return nil, nil
	}
	valid, err := d.validCategory(ctx, q, space, parent, &id)
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, fault.PreviewChanged
	}
	key := uuid.Must(uuid.NewV7())
	if err = q.InsertCategory(ctx, sqlcgen.InsertCategoryParams{ID: key, SpaceID: space, ParentID: parent, Name: &d.Name, Kind: d.Kind, Position: ownPosition}); err != nil {
		return nil, fmt.Errorf("create category: %w", err)
	}
	return &key, nil
}

// Labels of the starting set in both languages.
var defaultNames = map[string][2]string{
	"income": {"Income", "Einnahmen"},

	"income.salary": {"Salary", "Gehalt"},

	"income.refunds": {"Refunds", "Erstattungen"},

	"income.interest": {"Interest and dividends", "Zinsen und Dividenden"},

	"income.other": {"Other income", "Sonstige Einnahmen"},
	"housing":      {"Housing", "Wohnen"},

	"housing.rent": {"Rent and mortgage", "Miete und Kredit"},

	"housing.energy": {"Energy and utilities", "Energie und Nebenkosten"},

	"housing.internet": {"Internet and phone", "Internet und Telefon"},

	"housing.furnishing": {"Furnishing and repairs", "Einrichtung und Reparaturen"},
	"living":             {"Living", "Leben"},

	"living.groceries": {"Groceries", "Lebensmittel"},

	"living.drugstore": {"Drugstore", "Drogerie"},

	"living.eating_out": {"Eating out", "Auswärts essen"},
	"mobility":          {"Mobility", "Mobilität"},

	"mobility.car": {"Car", "Auto"},

	"mobility.fuel": {"Fuel and charging", "Tanken und Laden"},

	"mobility.public_transport": {"Public transport", "Öffentlicher Verkehr"},
	"insurance":                 {"Insurance and provision", "Versicherung und Vorsorge"},
	"health":                    {"Health", "Gesundheit"},
	"leisure":                   {"Leisure", "Freizeit"},

	"leisure.subscriptions": {"Streaming and media", "Streaming und Medien"},

	"leisure.sport": {"Sport", "Sport"},

	"leisure.travel": {"Travel", "Reisen"},

	"leisure.hobbies": {"Hobbies", "Hobbys"},
	"shopping":        {"Shopping", "Einkäufe"},

	"shopping.clothing": {"Clothing", "Kleidung"},

	"shopping.electronics": {"Electronics", "Elektronik"},
	"gifts":                {"Gifts", "Geschenke"},
	"taxes":                {"Taxes and fees", "Steuern und Gebühren"},
	"savings":              {"Savings and investments", "Sparen und Anlegen"},
	"transfers":            {"Transfers between own accounts", "Umbuchungen zwischen eigenen Konten"},

	"transfers.household": {"Transfers between household accounts", "Umbuchungen zwischen Haushaltskonten"},
	"contributions":       {"Contributions of members", "Beiträge der Mitglieder"},

	"living.food_delivery": {"Food delivery", "Essenslieferungen"},

	"mobility.parking": {"Parking", "Parken"},

	"mobility.car_sharing_and_rental": {"Car sharing and rental", "Carsharing und Mietwagen"},

	"mobility.repairs_and_maintenance": {"Repairs and maintenance", "Reparaturen und Wartung"},
	"digital":                          {"Digital", "Digitales"},

	"digital.apps_and_software": {"Apps and software", "Apps und Software"},

	"digital.servers_and_domains": {"Servers and domains", "Server und Domains"},

	"digital.ai_services": {"AI services", "KI-Dienste"},
	"donations":           {"Donations", "Spenden"},
}

func existingRule(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, in RuleInput) (bool, error) {
	found, err := q.EquivalentRule(ctx, sqlcgen.EquivalentRuleParams{SpaceID: space, CategoryID: in.CategoryID, Counterparty: in.Counterparty, CounterpartyIban: in.CounterpartyIBAN, Purpose: in.Purpose, AmountMin: in.AmountMin, AmountMax: in.AmountMax, MerchantCategoryCode: in.MerchantCategoryCode, Direction: in.direction()})
	if err != nil {
		return false, fmt.Errorf("check existing rule: %w", err)
	}
	return found, nil
}
