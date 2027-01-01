// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

func (p *person) rules(space uuid.UUID) []gen.CategoryRule {
	p.t.Helper()
	var list gen.CategoryRuleList
	p.get("/v1/category-rules?space_id="+space.String(), &list)
	return list.Items
}

func (p *person) changeRule(id uuid.UUID, body map[string]any) gen.CategoryRule {
	p.t.Helper()
	var out gen.CategoryRule
	p.do(http.MethodPut, "/v1/category-rules/"+id.String(), body, http.StatusOK, &out)
	return out
}

func wantDirection(t *testing.T, r gen.CategoryRule, want gen.CategoryRuleDirection) {
	t.Helper()
	if r.Direction == nil || *r.Direction != want {
		t.Fatalf("direction %v, want %s", r.Direction, want)
	}
}

// nothing stores a booking of zero, which a bank delivers and a person cannot enter.
func (p *person) nothing(account uuid.UUID, counterparty, purpose string) gen.Transaction {
	p.t.Helper()
	out := p.enter(account, "1", counterparty, purpose)
	p.f.exec(p.t, "UPDATE transactions SET amount=0 WHERE id=$1", out.Id)
	return out
}

// One shop with a purchase, a refund of the same size, a booking of zero and a purchase set by hand.
type shop struct {
	*person
	account                     uuid.UUID
	purchase, refund, zero, own uuid.UUID
}

func newShop(t *testing.T, p *person) shop {
	t.Helper()
	a := p.manualAccount("Current", "current", "100").Id
	s := shop{person: p, account: a}
	s.purchase = p.enter(a, "-34.90", "Sample shop", "Order").Id
	s.refund = p.enter(a, "34.90", "Sample shop", "Order").Id
	s.zero = p.nothing(a, "Sample shop", "Order").Id
	by := p.enter(a, "-34.90", "Sample shop", "Order")
	health := p.category(p.me.PersonalSpaceId, "health").Id
	p.setCategory(by, &health)
	s.own = by.Id
	return s
}

func TestEachDirectionOfARule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := newShop(t, f.signIn(t, ada))
	target := s.category(s.me.PersonalSpaceId, "shopping").Id
	health := s.category(s.me.PersonalSpaceId, "health").Id
	for _, tc := range []struct {
		name, direction string
		conditions      map[string]any
		// The hits, and how many of them the manual value keeps.
		hits []uuid.UUID
		kept int
	}{
		{"omitted", "", nil, []uuid.UUID{s.purchase, s.refund, s.zero}, 1},
		{"both", "both", nil, []uuid.UUID{s.purchase, s.refund, s.zero}, 1},
		{"cost", "cost", nil, []uuid.UUID{s.purchase}, 1},
		{"income", "income", nil, []uuid.UUID{s.refund}, 0},
		{"cost within absolute bounds", "cost", map[string]any{"amount_min": "34.90", "amount_max": "34.90"}, []uuid.UUID{s.purchase}, 1},
		{"income within absolute bounds", "income", map[string]any{"amount_min": "34.90", "amount_max": "34.90"}, []uuid.UUID{s.refund}, 0},
		{"cost below the bound", "cost", map[string]any{"amount_min": "34.91"}, nil, 0},
		{"zero is no income", "income", map[string]any{"amount_max": "0"}, nil, 0},
		{"another condition fails", "cost", map[string]any{"purpose": "rent"}, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &person{f: f, t: t, cookies: s.cookies, me: s.me}
			body := ruleBody(target, 100, tc.conditions)
			body["counterparty"] = "sample"
			want := gen.CategoryRuleDirection("both")
			if tc.direction != "" {
				body["direction"] = tc.direction
				want = gen.CategoryRuleDirection(tc.direction)
			}
			preview := p.previewRule(body)
			if len(p.rules(p.me.PersonalSpaceId)) != 0 {
				t.Fatal("the preview stored a rule")
			}
			if preview.Matched != len(tc.hits)+tc.kept || preview.Changed != len(tc.hits) || len(preview.Items) != preview.Matched {
				t.Errorf("preview: %d matched, %d changed", preview.Matched, preview.Changed)
			}
			var rule gen.CategoryRule
			p.do(http.MethodPost, "/v1/category-rules", body, http.StatusCreated, &rule)
			wantDirection(t, rule, want)
			wantDirection(t, p.rules(p.me.PersonalSpaceId)[0], want)
			hit := map[uuid.UUID]bool{}
			for _, id := range tc.hits {
				hit[id] = true
			}
			for _, id := range []uuid.UUID{s.purchase, s.refund, s.zero} {
				if hit[id] {
					p.sorted(id, &target, "rule")
				} else {
					p.sorted(id, nil, "")
				}
			}
			p.sorted(s.own, &health, "manual")
			p.do(http.MethodDelete, "/v1/category-rules/"+rule.Id.String(), nil, http.StatusNoContent, nil)
			p.sorted(s.purchase, nil, "")
		})
	}
}

func TestAPurchaseAndItsRefundSortDifferently(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := newShop(t, f.signIn(t, ada))
	space := s.me.PersonalSpaceId
	shopping, refunds, gifts := s.category(space, "shopping").Id, s.category(space, "income.refunds").Id, s.category(space, "gifts").Id
	conditions := func(direction string) map[string]any {
		return map[string]any{"counterparty": "Sample shop", "direction": direction}
	}
	s.addRule(shopping, 100, conditions("cost"))
	income := s.addRule(refunds, 100, conditions("income"))
	s.sorted(s.purchase, &shopping, "rule")
	s.sorted(s.refund, &refunds, "rule")
	s.sorted(s.zero, nil, "")
	// New bookings sort the same way.
	later := s.enter(s.account, "-5", "Sample shop", "Order").Id
	back := s.enter(s.account, "5", "Sample shop", "Order").Id
	s.sorted(later, &shopping, "rule")
	s.sorted(back, &refunds, "rule")
	// The priority decides before the age, and a rule of the other direction never wins.
	s.addRule(gifts, 50, conditions("income"))
	s.sorted(s.purchase, &shopping, "rule")
	s.sorted(s.refund, &gifts, "rule")
	s.addRule(refunds, 50, conditions("both"))
	s.sorted(s.purchase, &refunds, "rule")
	s.sorted(s.refund, &refunds, "rule")
	s.sorted(s.zero, &refunds, "rule")
	// The preview of a rule that loses names the category of the winner.
	draft := ruleBody(shopping, 1000, conditions("both"))
	draft["rule_id"] = income.Id
	for _, m := range s.previewRule(draft).Items {
		want := &refunds
		if m.Transaction.Id == s.own {
			want = m.Transaction.CategoryId
		}
		if m.NewCategoryId == nil || *m.NewCategoryId != *want {
			t.Errorf("preview: %v, want %v", m.NewCategoryId, want)
		}
	}
	wantDirection(t, s.changeRule(income.Id, ruleBody(refunds, 100, map[string]any{"counterparty": "Sample shop"})), "income")
}

func TestChangingTheDirectionOfARule(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := newShop(t, f.signIn(t, ada))
	target := s.category(s.me.PersonalSpaceId, "shopping").Id
	body := func(direction string) map[string]any {
		out := ruleBody(target, 100, map[string]any{"counterparty": "Sample shop"})
		if direction != "" {
			out["direction"] = direction
		}
		return out
	}
	draft := func(id uuid.UUID, direction string) map[string]any {
		out := body(direction)
		out["rule_id"] = id
		return out
	}
	rule := s.addRule(target, 100, map[string]any{"counterparty": "Sample shop"})
	s.sorted(s.refund, &target, "rule")

	// Narrowing takes the category from the bookings that no longer fit.
	narrow := s.previewRule(draft(rule.Id, "cost"))
	if narrow.Matched != 2 || narrow.Changed != 2 {
		t.Fatalf("preview of a narrower rule: %+v", narrow)
	}
	s.sorted(s.refund, &target, "rule")
	wantDirection(t, s.changeRule(rule.Id, body("cost")), "cost")
	s.sorted(s.purchase, &target, "rule")
	s.sorted(s.refund, nil, "")
	s.sorted(s.zero, nil, "")

	// A client that does not know the field neither previews nor stores another direction.
	known, unknown := s.previewRule(draft(rule.Id, "cost")), s.previewRule(draft(rule.Id, ""))
	if unknown.Matched != 2 || unknown.Changed != 0 || *unknown.Version != *known.Version {
		t.Fatalf("preview without the field: %+v", unknown)
	}
	wantDirection(t, s.changeRule(rule.Id, body("")), "cost")
	if wide := s.previewRule(draft(rule.Id, "both")); wide.Matched != 4 || wide.Changed != 2 || *wide.Version == *known.Version {
		t.Fatalf("preview of a wider rule: %+v", wide)
	}
	wantDirection(t, s.changeRule(rule.Id, body("both")), "both")
	s.sorted(s.refund, &target, "rule")
	s.sorted(s.zero, &target, "rule")
}

func TestInvalidRuleDirections(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, eva := f.signIn(t, ada), f.signIn(t, eve)
	target := anna.category(anna.me.PersonalSpaceId, "shopping").Id
	rule := anna.addRule(target, 1, map[string]any{"purpose": "x", "direction": "cost"})
	path := "/v1/category-rules/" + rule.Id.String()
	for name, conditions := range map[string]map[string]any{
		"unknown":        {"purpose": "x", "direction": "spending"},
		"empty":          {"purpose": "x", "direction": ""},
		"direction only": {"direction": "income"},
	} {
		t.Run(name, func(t *testing.T) {
			p := &person{f: f, t: t, cookies: anna.cookies, me: anna.me}
			body := ruleBody(target, 1, conditions)
			p.refused(http.MethodPost, "/v1/category-rules", body, 400, "invalid_request")
			p.refused(http.MethodPost, "/v1/category-rules/preview", body, 400, "invalid_request")
			p.refused(http.MethodPut, path, body, 400, "invalid_request")
		})
	}
	wantDirection(t, anna.rules(anna.me.PersonalSpaceId)[0], "cost")
	// A stranger learns nothing about the stored value, also when the request leaves it out.
	own := eva.category(eva.me.PersonalSpaceId, "shopping").Id
	draft := ruleBody(own, 1, map[string]any{"purpose": "x"})
	eva.refused(http.MethodPut, path, draft, 404, "not_found")
	draft["rule_id"] = rule.Id
	eva.refused(http.MethodPost, "/v1/category-rules/preview", draft, 404, "not_found")
}

func TestAContributionRuleForOneDirection(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	joint := anna.manualAccount("Joint", "current", "100")
	anna.share(joint.Id, h.Id, nil)
	anna.do(http.MethodPut, "/v1/household-counting", gen.HouseholdCounting{Mode: "contributions"}, 204, nil)
	paid := anna.enter(joint.Id, "300", "Home", "Deposit")
	back := anna.enter(joint.Id, "-300", "Home", "Deposit")
	contributions := anna.category(h.Id, "contributions").Id
	// Set by hand, so that only the matched person can change.
	anna.setCategory(paid, &contributions)
	anna.setCategory(back, &contributions)
	target := map[string]any{"user_id": anna.me.Id, "purpose": "Deposit"}
	rule := anna.addRule(contributions, 10, target)
	month := today()[:7]
	check := func(direction, sum string, n int, matched ...uuid.UUID) {
		t.Helper()
		target["direction"] = direction
		wantDirection(t, anna.changeRule(rule.Id, ruleBody(contributions, 10, target)), gen.CategoryRuleDirection(direction))
		hit := map[uuid.UUID]bool{}
		for _, id := range matched {
			hit[id] = true
		}
		for _, id := range []uuid.UUID{paid.Id, back.Id} {
			if got := ben.transaction(id).MatchedUserId; (got != nil) != hit[id] || got != nil && *got != anna.me.Id {
				t.Errorf("%s: matched person of %s: %v", direction, id, got)
			}
		}
		if got, rows := anna.counted("person", "currency=EUR&figure=spending&from="+month+"&to="+month); got != sum || rows != n {
			t.Errorf("%s: %s on %d rows, want %s on %d", direction, got, rows, sum, n)
		}
	}
	check("both", "0.00", 2, paid.Id, back.Id)
	check("income", "-300.00", 1, paid.Id)
	check("cost", "300.00", 1, back.Id)

	var export gen.DataExport
	ben.get("/v1/exports/data", &export)
	if export.Household == nil || export.Household.Rules == nil || len(*export.Household.Rules) != 1 {
		t.Fatal("no rule in the export")
	}
	wantDirection(t, (*export.Household.Rules)[0], "cost")
}

func TestTheDirectionOfAProposedRule(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, amount string
		want         gen.CategoryRuleDirection
		opposite     string
	}{
		{"purchases", "-1", "cost", "income"},
		{"refunds", "1", "income", "cost"},
		{"zero", "0", "both", "cost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			space := p.me.PersonalSpaceId
			food := p.category(space, "living.groceries").Id
			a := p.manualAccount("Cash", "cash", "100")
			model := f.withModel(t)
			p.switchAI(space, true)
			model.answer(func(int) reply {
				return reply{status: 200, content: `{"category":"living / groceries","confidence":94,"kind":"","name":"","rule":true,"parent":""}`}
			})
			// A rule of the other direction hits none of the bookings.
			p.addRule(food, 100, map[string]any{"counterparty": "Shop", "direction": tc.opposite})
			add := func() gen.Transaction {
				if tc.amount == "0" {
					return p.nothing(a.Id, "Shop", "weekly")
				}
				return p.enter(a.Id, tc.amount, "Shop", "weekly")
			}
			first := add()
			add()
			f.sweep(t)
			path := "/v1/spaces/" + space.String() + "/sorting"
			read := func() []gen.SortingGroup {
				t.Helper()
				var page gen.SortingPage
				p.get(path+"?section=proposals", &page)
				return page.Groups
			}
			groups := read()
			if len(groups) != 1 || groups[0].Rule == nil || groups[0].Rule.Direction == nil || *groups[0].Rule.Direction != tc.want {
				t.Fatalf("proposal: %+v", groups)
			}
			rule := ruleBody(food, 100, map[string]any{"counterparty": "Shop", "direction": tc.want})
			preview := p.previewRule(rule)
			if preview.Matched != 2 {
				t.Fatalf("%d matched", preview.Matched)
			}
			body := map[string]any{"action": "approve", "id": groups[0].Id, "version": groups[0].Version, "rule": rule, "preview_version": preview.Version}
			if tc.want != "both" {
				// The preview of one direction approves no other.
				rule["direction"] = "both"
				p.refused(http.MethodPost, path, body, http.StatusConflict, "preview_changed")
				rule["direction"] = tc.want
			}
			p.do(http.MethodPost, path, body, 204, nil)
			p.sorted(first.Id, &food, "rule")
			if len(read()) != 0 || len(p.rules(space)) != 2 {
				t.Fatal("the approved rule is not stored once")
			}
			wantDirection(t, p.rules(space)[0], tc.want)
		})
	}
}

func TestADraftFromBeforeRulesHadADirection(t *testing.T) {
	t.Parallel()
	for _, closing := range []string{"both", "cost"} {
		t.Run(closing, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			space := p.me.PersonalSpaceId
			food := p.category(space, "living.groceries").Id
			a := p.manualAccount("Cash", "cash", "100")
			one, two := p.enter(a.Id, "-1", "Shop", "weekly").Id, p.enter(a.Id, "1", "Shop", "weekly").Id
			// Only an older server stores a draft without the field.
			draft, err := json.Marshal(map[string]any{"Name": "", "Kind": "", "Rule": map[string]any{"CategoryID": food, "Priority": 100, "Counterparty": "Shop"}})
			if err != nil {
				t.Fatal(err)
			}
			f.exec(t, `WITH p AS (INSERT INTO category_proposals(space_id,kind,state,fingerprint,draft,target_category_id)
				VALUES ($1,'rule','pending',sha256(convert_to($2,'UTF8')),$3,$4) RETURNING id)
				UPDATE transactions SET proposal_id=p.id,suggestion_source='ai',suggested_category_id=$4 FROM p WHERE transactions.id IN ($5,$6)`,
				space, fmt.Sprintf("%s/name/shop", food), draft, food, one, two)
			read := func() []gen.SortingGroup {
				t.Helper()
				var page gen.SortingPage
				p.get("/v1/spaces/"+space.String()+"/sorting?section=proposals", &page)
				return page.Groups
			}
			if got := read(); len(got) != 1 || got[0].Rule == nil || got[0].Rule.Direction == nil || *got[0].Rule.Direction != "both" {
				t.Fatalf("old draft: %+v", got)
			}
			p.addRule(food, 100, map[string]any{"counterparty": "Shop", "direction": closing})
			want := 1
			if closing == "both" {
				want = 0
			}
			if got := read(); len(got) != want {
				t.Fatalf("%d proposals after a rule for %s, want %d", len(got), closing, want)
			}
		})
	}
}
