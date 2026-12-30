// SPDX-License-Identifier: Elastic-2.0

package httpserver_test

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/bankstub"
)

// pictureOf is an empty picture of this size.
func pictureOf(t *testing.T, format string, width, height int) string {
	t.Helper()
	var buf bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height)), nil)
	} else {
		err = png.Encode(&buf, image.NewGray(image.Rect(0, 0, width, height)))
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func picturePath(account uuid.UUID) string { return "/v1/accounts/" + account.String() + "/picture" }

func pictureContent(id uuid.UUID) string { return "/v1/account-pictures/" + id.String() + "/content" }

func logoContent(id uuid.UUID) string { return "/v1/bank-logos/" + id.String() + "/content" }

func (p *person) addPicture(account uuid.UUID) uuid.UUID {
	p.t.Helper()
	var out gen.Account
	p.do(http.MethodPut, picturePath(account), upload{file: pictureOf(p.t, "png", 4, 2)}, http.StatusOK, &out)
	if out.PictureId == nil {
		p.t.Fatal("no picture after the upload")
	}
	return *out.PictureId
}

func (p *person) banks() map[string]gen.Bank {
	p.t.Helper()
	var list gen.BankList
	p.get("/v1/banks?country=DE", &list)
	out := map[string]gen.Bank{}
	for _, b := range list.Items {
		out[b.Name] = b
	}
	return out
}

func (p *person) showsLogo(id *uuid.UUID) {
	p.t.Helper()
	if id == nil {
		p.t.Fatal("no logo")
	}
	rec := p.send(http.MethodGet, logoContent(*id), nil)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") != "no-store" {
		p.t.Fatalf("logo = %d %v", rec.Code, rec.Header())
	}
	if _, err := png.Decode(rec.Body); err != nil {
		p.t.Error(err)
	}
}

func TestBankLogos(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	p.showsLogo(c.LogoId)
	for _, a := range p.accounts() {
		if a.Institution == nil || a.Institution.Name != bankstub.BankName || a.Institution.Country != "DE" || a.LogoId == nil || *a.LogoId != *c.LogoId {
			t.Errorf("account = %+v", a.Institution)
		}
	}

	banks := p.banks()
	p.showsLogo(banks[bankstub.BankName].LogoId)
	if banks[bankstub.PlainBankName].LogoId != nil {
		t.Error("a logo for the bank without one")
	}
	broken := banks[bankstub.BrokenBankName].LogoId
	if broken == nil {
		t.Fatal("the broken logo is not listed")
	}
	p.refused(http.MethodGet, logoContent(*broken), nil, 404, "not_found")
	p.refused(http.MethodGet, logoContent(uuid.New()), nil, 404, "not_found")
	if rec := f.send(t, call{method: http.MethodGet, path: logoContent(*c.LogoId)}); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d", rec.Code)
	}
	if log := f.log.String(); !strings.Contains(log, "fetching the logo of a bank failed") {
		t.Error("the log misses the logo failure")
	}
	checkLogoLog(t, f.log.String())
}

func TestAnOldConnectionGetsItsLogo(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	c := p.connect()
	// A connection from before the logos.
	f.exec(t, "DELETE FROM bank_logos")
	if got := p.connection(); got.LogoId != nil {
		t.Fatal("a logo before the sync")
	}
	syncNow(p, c.Id.String())
	p.showsLogo(p.connection().LogoId)
	p.showsLogo(p.account(bankstub.CurrentIBAN).LogoId)

	// The list is read again after 30 days, and a list that fails does not fail the sync.
	f.exec(t, "UPDATE bank_logos SET listed_at = listed_at - interval '31 days'")
	old := func() int {
		return f.count(t, "SELECT count(*) FROM bank_logos WHERE listed_at < now() - interval '30 days'")
	}
	for _, fails := range []bool{true, false} {
		f.bank.FailBankList(fails)
		f.hoursPass(t, 9)
		if n := queueDue(t, f, f.connections); n != 1 {
			t.Fatalf("%d runs", n)
		}
		f.run(t)
		if run := p.connection().LastRun; run.State != "succeeded" {
			t.Fatalf("run = %+v", run)
		}
		if (old() != 0) != fails || !strings.Contains(f.log.String(), "listing the banks after a sync failed") {
			t.Errorf("list fails = %t: %d old banks", fails, old())
		}
	}
	checkLogoLog(t, f.log.String())
}

func checkLogoLog(t *testing.T, log string) {
	t.Helper()
	for line := range strings.SplitSeq(log, "\n") {
		if !strings.Contains(line, "logo") && !strings.Contains(line, "listing the banks") {
			continue
		}
		if strings.Contains(line, bankstub.BankName) || strings.Contains(line, "/brands/") {
			t.Error("the logo or bank list log names a bank or gives its logo address")
		}
	}
}

func TestInstitutionOfAnAccount(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben := f.signIn(t, ada), f.signIn(t, grace)
	h := makeHousehold(t, anna, ben)
	anna.connect()
	depot := anna.manualAccount("Depot", "depot", "100")
	path := "/v1/accounts/" + depot.Id.String()
	choice := map[string]any{"institution": map[string]any{"name": bankstub.BankName, "country": "DE"}}

	var got gen.Account
	anna.do(http.MethodPatch, path, choice, http.StatusOK, &got)
	if got.Institution == nil || got.Institution.Name != bankstub.BankName || got.Name != "Depot" {
		t.Errorf("account = %+v", got)
	}
	anna.showsLogo(got.LogoId)
	anna.do(http.MethodPut, path+"/assignment", assign(&h.Id), http.StatusOK, nil)
	ben.showsLogo(ben.get1(depot.Id).LogoId)
	ben.refused(http.MethodPatch, path, choice, 403, "not_manager")

	var data gen.DataExport
	anna.get("/v1/exports/data", &data)
	if i := slices.IndexFunc(data.Accounts, func(a gen.ExportAccount) bool { return a.Id == depot.Id }); i < 0 ||
		data.Accounts[i].Institution == nil || data.Accounts[i].Institution.Name != bankstub.BankName {
		t.Error("the export misses the institution")
	}

	for name, body := range map[string]map[string]any{
		"both":         {"institution": choice["institution"], "clear_institution": true},
		"no name":      {"institution": map[string]any{"name": " ", "country": "DE"}},
		"long name":    {"institution": map[string]any{"name": strings.Repeat("ä", 201), "country": "DE"}},
		"zero byte":    {"institution": map[string]any{"name": "a\x00", "country": "DE"}},
		"bad country":  {"institution": map[string]any{"name": "a", "country": "de"}},
		"nothing true": {"clear_institution": false},
	} {
		t.Run(name, func(*testing.T) { anna.refused(http.MethodPatch, path, body, 400, "invalid_request") })
	}
	connected := "/v1/accounts/" + anna.account(bankstub.CurrentIBAN).Id.String()
	anna.refused(http.MethodPatch, connected, choice, 409, "account_connected")
	anna.refused(http.MethodPatch, connected, map[string]any{"clear_institution": true}, 409, "account_connected")

	anna.do(http.MethodPatch, path, map[string]any{"clear_institution": true}, http.StatusOK, &got)
	if got.Institution != nil || got.LogoId != nil {
		t.Errorf("after clearing: %+v", got.Institution)
	}
}

func TestAccountPictures(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	anna, ben, stranger := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	h := makeHousehold(t, anna, ben)
	depot := anna.manualAccount("Depot", "depot", "100")
	path := picturePath(depot.Id)

	small := pictureOf(t, "png", 4, 2)
	for name, tc := range map[string]struct {
		file   string
		status int
		code   gen.ProblemCode
	}{
		"PDF":             {pdf, 422, "file_type_unsupported"},
		"GIF":             {"GIF89a", 422, "file_type_unsupported"},
		"cut PNG":         {small[:len(small)-20], 422, "file_type_unsupported"},
		"only a start":    {small[:8], 422, "file_type_unsupported"},
		"too many pixels": {pictureOf(t, "png", 2001, 1), 422, "file_type_unsupported"},
		"too large":       {small + strings.Repeat("x", 1<<20), 413, "too_large"},
		"far too large":   {small + strings.Repeat("x", 10<<20), 413, "too_large"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := anna.refused(http.MethodPut, path, upload{file: tc.file}, tc.status, tc.code); got.Detail == nil || strings.Contains(*got.Detail, "PDF") || strings.Contains(*got.Detail, "10 MiB") {
				t.Errorf("detail = %v", got.Detail)
			}
		})
	}
	anna.refused(http.MethodDelete, path, nil, 404, "not_found")
	if len(f.stored(t)) != 0 {
		t.Fatal("a refused picture stays")
	}

	first := anna.addPicture(depot.Id)
	rec := anna.send(http.MethodGet, pictureContent(first), nil)
	if rec.Code != http.StatusOK || rec.Body.String() != small || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("picture = %d %v", rec.Code, rec.Header())
	}
	photo := pictureOf(t, "jpeg", 2000, 10)
	var replaced gen.Account
	anna.do(http.MethodPut, path, upload{file: photo}, http.StatusOK, &replaced)
	second := *replaced.PictureId
	if second == first {
		t.Error("a new picture has the old id")
	}
	anna.refused(http.MethodGet, pictureContent(first), nil, 404, "not_found")
	f.deleteDue(t)
	if got := len(f.stored(t)); got != 1 {
		t.Errorf("%d files after a replacement", got)
	}

	// The picture follows the account into the household, and only the manager changes it.
	ben.refused(http.MethodGet, pictureContent(second), nil, 404, "not_found")
	anna.do(http.MethodPut, "/v1/accounts/"+depot.Id.String()+"/assignment", assign(&h.Id), http.StatusOK, nil)
	if got := ben.get1(depot.Id).PictureId; got == nil || *got != second {
		t.Fatal("the member does not see the picture")
	}
	if rec := ben.send(http.MethodGet, pictureContent(second), nil); rec.Code != http.StatusOK || rec.Body.String() != photo || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("picture for a member = %d", rec.Code)
	}
	ben.refused(http.MethodPut, path, upload{file: small}, 403, "not_manager")
	ben.refused(http.MethodDelete, path, nil, 403, "not_manager")
	stranger.refused(http.MethodGet, pictureContent(second), nil, 404, "not_found")
	if rec := f.send(t, call{method: http.MethodGet, path: pictureContent(second)}); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d", rec.Code)
	}

	f.useStore(nil)
	f.handler = f.build(t, f.connections, ada, grace, eve)
	anna.refused(http.MethodPut, path, upload{file: small}, 503, "file_storage_unavailable")
	anna.refused(http.MethodGet, pictureContent(second), nil, 503, "file_storage_unavailable")
	anna.do(http.MethodDelete, path, nil, http.StatusNoContent, nil)
	if anna.get1(depot.Id).PictureId != nil {
		t.Error("the picture is still there")
	}
}

func TestAConnectedAccountKeepsItsPicture(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := f.signIn(t, ada)
	var a gen.Account
	p.do(http.MethodPost, "/v1/accounts", map[string]any{
		"name": "Mine", "kind": "current", "currency": "EUR", "balance": "1", "date": today(), "iban": bankstub.CurrentIBAN,
	}, http.StatusCreated, &a)
	picture := p.addPicture(a.Id)
	p.connectExisting(a.Id.String())
	got := p.get1(a.Id)
	if !got.Connected || got.PictureId == nil || *got.PictureId != picture || got.LogoId == nil || got.Institution == nil {
		t.Fatalf("connected account = %+v", got)
	}
	p.refused(http.MethodPut, picturePath(a.Id), upload{file: pictureOf(t, "png", 1, 1)}, 409, "account_connected")
	p.do(http.MethodDelete, picturePath(a.Id), nil, http.StatusNoContent, nil)
	if p.get1(a.Id).PictureId != nil {
		t.Error("the picture is still there")
	}
}

func TestHouseholdPicture(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	owner, member, other := f.signIn(t, ada), f.signIn(t, grace), f.signIn(t, eve)
	h := makeHousehold(t, owner, member)
	path := "/v1/households/" + h.Id.String()
	owner.do(http.MethodPost, path+"/people", map[string]string{"name": "Alex"}, 201, &h)
	picture := "/v1/household-people/" + (*h.People)[0].Id.String() + "/picture"
	data := pictureOf(t, "png", 4, 2)
	member.do(http.MethodPut, picture, upload{file: data}, 204, nil)
	owner.get(path, &h)
	url := "/v1/household-person-pictures/" + (*h.People)[0].PictureId.String() + "/content"
	other.refused(http.MethodGet, url, nil, 404, "not_found")
	if r := owner.send(http.MethodGet, url, nil); r.Code != 200 || r.Body.String() != data {
		t.Fatal("picture changed")
	}
	owner.do(http.MethodDelete, picture, nil, 204, nil)
	member.refused(http.MethodGet, url, nil, 404, "not_found")
}
