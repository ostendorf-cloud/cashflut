// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
)

func TestReviewGroupChanges(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	one := p.enter(a.Id, "-1", "Shop", "weekly")
	path := "/v1/spaces/" + space.String() + "/sorting"
	read := func() gen.SortingGroup {
		var page gen.SortingPage
		p.get(path+"?section=unsorted", &page)
		if len(page.Groups) != 1 || page.Groups[0].Count != page.Unsorted {
			t.Fatalf("expected one group: %+v", page)
		}
		return page.Groups[0]
	}
	g := read()
	two := p.enter(a.Id, "-2", "SHOP", "weekly")
	food := p.category(space, "living.groceries").Id
	body := map[string]any{"action": "assign", "id": g.Id, "version": g.Version, "category_id": food}
	p.do(http.MethodPost, path, body, 409, nil)
	p.open(one.Id, nil)
	p.open(two.Id, nil)
	g = read()
	if g.Count != 2 {
		t.Fatal("missing second booking")
	}
	body["version"] = g.Version
	p.do(http.MethodPost, path, body, 204, nil)
	p.sorted(one.Id, &food, "manual")
	p.sorted(two.Id, &food, "manual")
}

func TestVisitCutoff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p, b := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, p, b)
	a := p.manualAccount("Cash", "cash", "100")
	p.do(http.MethodPut, "/v1/accounts/"+a.Id.String()+"/assignment", assign(&h.Id), 200, nil)
	food := p.category(h.Id, "living.groceries").Id
	insert := func() {
		x := p.enter(a.Id, "-1", "Shop", "weekly")
		f.exec(t, `UPDATE transactions SET category_source='ai',category_id=$1,ai_run_id=uuidv7(),ai_applied_at=clock_timestamp(),ai_raw_score=95,ai_score=95 WHERE id=$2`, food, x.Id)
	}
	path := "/v1/spaces/" + h.Id.String() + "/sorting"
	read := func(user *person, want int) gen.SortingPage {
		var page gen.SortingPage
		user.get(path+"?section=recent", &page)
		if page.Recent != want || len(page.Groups) != want {
			t.Fatalf("want %d recent, got %+v", want, page)
		}
		return page
	}
	insert()
	first := read(p, 1)
	insert()
	ack := func(page gen.SortingPage) {
		p.do(http.MethodPost, path, map[string]any{"action": "acknowledge", "through": page.Through}, 204, nil)
	}
	ack(first)
	ack(read(p, 1))
	ack(first)
	read(p, 0)
	read(b, 2)
}

func TestCategoryProposal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	model := f.withModel(t)
	p.switchAI(space, true)
	path := "/v1/spaces/" + space.String() + "/sorting"
	read := func(want int) gen.SortingPage {
		var page gen.SortingPage
		p.get(path+"?section=proposals", &page)
		if len(page.Groups) != want {
			t.Fatalf("expected %d proposals, got %+v", want, page)
		}
		return page
	}
	send := func(label string) gen.Transaction {
		model.answer(func(int) reply {
			return reply{status: 200, content: `{"category":"-","confidence":0,"kind":"spending","name":"` + label + `","rule":false,"parent":""}`}
		})
		x := p.enter(a.Id, "-1", "Shop", "weekly")
		f.sweep(t)
		p.open(x.Id, nil)
		return x
	}
	send("LebensmitteL")
	read(0)
	send("Observatory")
	g := read(1).Groups[0]
	p.do(http.MethodPost, path, map[string]any{"action": "reject", "id": g.Id, "version": g.Version}, 204, nil)
	send("OBServatory")
	read(0)
	x := send("Archery")
	page := read(1)
	g = page.Groups[0]
	if g.CategoryKind == nil || *g.CategoryKind != "spending" || g.Label != "Archery" || page.Suggested != 1 || page.Unsorted != 3 {
		t.Fatal("proposal partition")
	}
	p.do(http.MethodPost, path, map[string]any{"action": "approve", "id": g.Id, "version": g.Version}, 204, nil)
	got := p.transaction(x.Id)
	if got.CategoryId == nil || got.CategorySource == nil || *got.CategorySource != "manual" {
		t.Fatal("missing manual category")
	}
	read(0)
}

func TestRuleProposal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	model := f.withModel(t)
	p.switchAI(space, true)
	path := "/v1/spaces/" + space.String() + "/sorting"
	model.answer(func(int) reply {
		return reply{status: 200, content: `{"category":"living / groceries","confidence":94,"kind":"","name":"","rule":true,"parent":""}`}
	})
	first := p.enter(a.Id, "-1", "Shop", "weekly")
	p.enter(a.Id, "-2", "Shop", "weekly")
	f.sweep(t)
	var page gen.SortingPage
	p.get(path+"?section=proposals", &page)
	if len(page.Groups) != 1 || page.Groups[0].Rule == nil {
		t.Fatalf("missing rule: %+v", page)
	}
	g := page.Groups[0]
	food := p.category(space, "living.groceries").Id
	p.open(first.Id, &food)
	rule := map[string]any{"category_id": food, "priority": 100, "counterparty": "Shop", "purpose": "weekly"}
	preview := p.previewRule(rule)
	if preview.Changed != 2 || preview.Version == nil {
		t.Fatal("wrong preview")
	}
	body := map[string]any{"action": "approve", "id": g.Id, "version": g.Version, "rule": rule, "preview_version": preview.Version}
	rule["priority"] = 101
	p.refused(http.MethodPost, path, body, http.StatusConflict, "preview_changed")
	p.open(first.Id, &food)
	other := p.enter(a.Id, "-3", "Other Shop", "weekly")
	commit := f.pendingManual(t, space, other.Id)
	p.enter(a.Id, "-4", "Elsewhere", "later")
	body["preview_version"] = p.previewRule(rule).Version
	commit()
	p.refused(http.MethodPost, path, body, http.StatusConflict, "preview_changed")
	p.open(first.Id, &food)
	body["preview_version"] = p.previewRule(rule).Version
	p.do(http.MethodPost, path, body, 204, nil)
	p.sorted(first.Id, &food, "rule")
}

// Start before a later writer but take the space lock only after preview.
// PostgreSQL now() in this edit will precede the latest committed update.
func (f *fixture) pendingManual(t *testing.T, space, id uuid.UUID) func() {
	t.Helper()
	ctx := t.Context()
	tx, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	return func() {
		t.Helper()
		if _, err := tx.Exec(ctx, "SELECT id FROM spaces WHERE id=$1 FOR UPDATE", space); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "UPDATE transactions SET category_source='manual', category_id=NULL, updated_at=now() WHERE id=$1", id); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSortingPages(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	for range 51 {
		p.enter(a.Id, "-1", "Shop", "weekly")
	}
	food := p.category(space, "living.groceries").Id
	in := ruleBody(food, 100, map[string]any{"counterparty": "Shop"})
	first := p.previewRule(in)
	in["cursor"] = first.NextCursor
	last := p.previewRule(in)
	if first.Matched != 51 || last.Changed != 51 || len(first.Items) != 50 || len(last.Items) != 1 || *first.Version != *last.Version {
		t.Fatal("inconsistent preview pages")
	}
	path := "/v1/spaces/" + space.String() + "/sorting?section=unsorted"
	var page gen.SortingPage
	p.get(path, &page)
	if len(page.Groups) != 1 || page.Groups[0].Count != 51 {
		t.Fatal("split recipient")
	}
	path += "&reference=" + page.Groups[0].Id.String()
	p.get(path, &page)
	if len(page.Items) != 50 || page.NextCursor == nil {
		t.Fatal("missing cursor")
	}
	var end gen.SortingPage
	p.get(path+"&cursor="+page.NextCursor.String(), &end)
	if len(end.Items) != 1 || end.NextCursor != nil {
		t.Fatal("missing final page")
	}
	for _, row := range page.Items {
		if row.Id == end.Items[0].Id {
			t.Fatal("repeated payment")
		}
	}
	for _, existing := range []bool{false, true} {
		delete(in, "cursor")
		if existing {
			r := p.addRule(food, 100, map[string]any{"counterparty": "Shop"})
			in["rule_id"] = r.Id
		}
		older := p.enter(a.Id, "-1", "Shop", "weekly")
		commit := f.pendingManual(t, space, older.Id)
		p.enter(a.Id, "-1", "Other", "later")
		before := p.previewRule(in)
		commit()
		in["cursor"] = before.NextCursor
		after := p.previewRule(in)
		if *before.Version == *after.Version {
			t.Fatalf("missed earlier transaction committing late, existing=%t", existing)
		}
		delete(in, "cursor")
		start := p.previewRule(in)
		p.enter(a.Id, "-2", "Shop", "weekly")
		in["cursor"] = start.NextCursor
		next := p.previewRule(in)
		if start.Version == nil || next.Version == nil || *next.Version == *start.Version || len(next.Items) != start.Matched-50 {
			t.Fatal("preview failed to detect insertion")
		}
	}
}

func TestSortingThresholdAndConsent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	model := f.withModel(t)
	path := "/v1/spaces/" + space.String() + "/ai"
	p.switchAI(space, true)
	food := p.category(space, "living.groceries").Id
	answer := func(score string) {
		model.answer(func(int) reply {
			return reply{status: 200, content: `{"category":"living / groceries","confidence":` + score + `,"kind":"","name":"","rule":false,"parent":""}`}
		})
	}
	answer("100")
	old := p.enter(a.Id, "-1", "Old consent", "weekly")
	f.sweep(t)
	p.open(old.Id, &food)
	for _, s := range p.aiStatus().Spaces {
		if s.SpaceId == space {
			p.do(http.MethodPut, path+"/confirmation", map[string]any{"revision": s.Revision, "acknowledge_automation": true}, 200, nil)
		}
	}
	configure := func(enabled bool, threshold int) {
		p.do(http.MethodPut, path, map[string]any{"enabled": true, "auto_apply": enabled, "auto_apply_threshold": threshold}, 200, nil)
	}
	configure(false, 0)
	disabled := p.enter(a.Id, "-1", "Disabled", "weekly")
	f.sweep(t)
	p.open(disabled.Id, &food)
	configure(true, 100)
	perfect := p.enter(a.Id, "-1", "Perfect", "weekly")
	f.sweep(t)
	p.sorted(perfect.Id, &food, "ai")
	answer("99")
	below := p.enter(a.Id, "-1", "Below", "weekly")
	f.sweep(t)
	p.open(below.Id, &food)
	answer("101")
	invalid := p.enter(a.Id, "-1", "Invalid", "weekly")
	f.sweep(t)
	p.open(invalid.Id, &food)
	answer("100")
	mixed := p.enter(a.Id, "-1", "Mixed", "weekly")
	refund := p.enter(a.Id, "1", "Mixed", "weekly")
	f.sweep(t)
	p.open(mixed.Id, nil)
	p.open(refund.Id, &food)
	if len(model.requests()) != 6 {
		t.Fatal("mixed group caused an extra call")
	}
	model.answer(func(int) reply {
		return reply{status: 200, content: `{"category":"living / groceries","kind":"","name":"","rule":false,"parent":""}`}
	})
	missing := p.enter(a.Id, "-1", "Missing", "weekly")
	f.sweep(t)
	// ai-go rejects the incomplete response before it reaches settlement.
	p.open(missing.Id, nil)
}

func TestSortingProposalOff(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	space := p.me.PersonalSpaceId
	a := p.manualAccount("Cash", "cash", "100")
	model := f.withModel(t)
	p.switchAI(space, true)
	model.answer(func(int) reply {
		return reply{status: 200, content: `{"category":"-","confidence":0,"kind":"spending","name":"Archery","rule":false,"parent":""}`}
	})
	p.enter(a.Id, "-1", "Shop", "weekly")
	f.sweep(t)
	p.switchAI(space, false)
	var page gen.SortingPage
	p.get("/v1/spaces/"+space.String()+"/sorting", &page)
	if page.Proposals != 0 || page.Unsorted != 1 || page.Suggested != 0 {
		t.Fatal("stale proposal after disablement")
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE proposal_id IS NOT NULL"); n != 0 {
		t.Fatal("stale proposal link")
	}
}

func TestStaleRuleDraft(t *testing.T) {
	for _, mode := range []string{"move", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			p := f.signIn(t, ada)
			h := makeHousehold(t, p, f.signIn(t, grace))
			space := p.me.PersonalSpaceId
			a := p.manualAccount("Cash", "cash", "100")
			b := p.manualAccount("Box", "cash", "100")
			model := f.withModel(t)
			p.switchAI(space, true)
			model.answer(func(int) reply {
				return reply{status: 200, content: `{"category":"living / groceries","confidence":94,"kind":"","name":"","rule":true,"parent":""}`}
			})
			p.enter(a.Id, "-1", "Shop", "weekly")
			p.enter(b.Id, "-1", "Shop", "weekly")
			f.sweep(t)
			path := "/v1/spaces/" + space.String() + "/sorting"
			var page gen.SortingPage
			p.get(path+"?section=proposals", &page)
			g := page.Groups[0]
			if mode == "move" {
				p.do(http.MethodPut, "/v1/accounts/"+b.Id.String()+"/assignment", assign(&h.Id), 200, nil)
			} else {
				p.addRule(p.category(space, "living.groceries").Id, 99, map[string]any{"counterparty": "SHOP"})
			}
			p.get(path+"?section=proposals", &page)
			if len(page.Groups) != 0 {
				t.Fatal("stale draft")
			}
			p.do(http.MethodPost, path, map[string]any{"action": "approve", "id": g.Id, "version": g.Version}, 409, nil)
		})
	}
}

func TestStoredPurposeLabels(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	a := p.manualAccount("Cash", "cash", "100")
	row := p.enter(a.Id, "-1", "Shop", "Order")
	const prefix = "mandatereference:one,creditorid:two,remittanceinformation:"
	for _, tc := range []struct{ name, purpose, title string }{{"Shop", "Order, 1", "Shop"}, {"", "Order, 1", "Order, 1"}, {"", "", ""}} {
		raw := prefix + tc.purpose
		f.exec(t, "UPDATE transactions SET source='bank',purpose=$1,counterparty_name=$2 WHERE id=$3", raw, tc.name, row.Id)
		var got gen.Transaction
		p.get("/v1/transactions/"+row.Id.String(), &got)
		if got.Purpose != tc.purpose || (tc.title != "" && (got.Title == nil || *got.Title != tc.title)) || (tc.title == "" && got.TitleKey == nil) {
			t.Fatal("unexpected transaction label")
		}
		if f.count(t, "SELECT count(*) FROM transactions WHERE id=$1 AND purpose=$2", row.Id, raw) != 1 {
			t.Fatal("stored purpose changed")
		}
		if tc.title != "" {
			var page gen.SortingPage
			p.get("/v1/spaces/"+p.me.PersonalSpaceId.String()+"/sorting?section=unsorted", &page)
			if len(page.Groups) != 1 || page.Groups[0].Label != tc.title {
				t.Fatal("unexpected sorting label")
			}
		}
	}
}
