// SPDX-License-Identifier: Elastic-2.0

// Package bankstub is a fake Enable Banking API for tests and Compose. It authorizes at once and
// cannot verify a signature, so it never runs where real data is.
package bankstub

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxBody         = 1 << 16
	consentSeconds  = 180 * 24 * 60 * 60
	codeExpired     = "EXPIRED_SESSION"
	codeRevoked     = "REVOKED_SESSION"
	codeClosed      = "CLOSED_SESSION"
	codeRateLimit   = "ASPSP_RATE_LIMIT_EXCEEDED"
	codeRejected    = "UNAUTHORIZED_ACCESS"
	codeWrongInput  = "WRONG_REQUEST_PARAMETERS"
	codeServerError = "ASPSP_ERROR"
)

// Options configure a Server.
type Options struct {
	// BrowserURL is the base URL the browser reaches the stub at. Empty means the host of the
	// request.
	BrowserURL string
	// Now is the clock. Nil means time.Now.
	Now func() time.Time
}

// Server is the fake API. It is safe for concurrent use.
type Server struct {
	browserURL string
	now        func() time.Time
	mux        *http.ServeMux

	mu                         sync.Mutex
	accounts                   [2][]entry
	savingsProduct             string
	mixed                      bool
	untypedBalances            []stubBalance
	omitSavingsIBAN            bool
	sparse                     bool
	requiredHeaders            []string
	reported                   [2][]Balance
	codes                      map[string]consent
	sessions                   map[string]*session
	uids                       map[string]uid
	rateLimited                bool
	manualWait, backgroundWait time.Duration
	rejected                   bool
	listFails                  bool
	failPage                   int
	ended                      int
	withheld                   [2]bool
}

type entry struct {
	Entry
	date  string
	cents int64
}

type session struct {
	// failure is the error code the session answers with, empty while it works.
	failure    string
	validUntil time.Time
	uids       [2]string
}

type uid struct {
	session *session
	account int
}

// New returns a Server. The dates of the history are fixed now, so they stay the same for as long
// as the server runs.
func New(o Options) *Server {
	s := &Server{
		browserURL: strings.TrimSuffix(o.BrowserURL, "/"),
		now:        o.Now,
		mux:        http.NewServeMux(),
		codes:      map[string]consent{},
		sessions:   map[string]*session{},
		uids:       map[string]uid{},
	}
	if s.now == nil {
		s.now = time.Now
	}

	for i, list := range history() {
		for _, e := range list {
			cents, _ := parseCents(e.Amount)
			s.accounts[i] = append(s.accounts[i], entry{Entry: e, date: s.day(e.DaysAgo), cents: cents})
		}
	}

	s.mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	s.mux.HandleFunc("GET /authorize", s.authorize)
	s.mux.HandleFunc("GET /aspsps", s.api(s.banks))
	s.mux.HandleFunc("GET "+logoRoot+"{country}/{name}/{transformation...}", logo)
	s.mux.HandleFunc("POST /auth", s.api(s.startAuth))
	s.mux.HandleFunc("POST /sessions", s.api(s.createSession))
	s.mux.HandleFunc("GET /sessions/{id}", s.api(s.getSession))
	s.mux.HandleFunc("DELETE /sessions/{id}", s.api(s.endSession))
	s.mux.HandleFunc("GET /accounts/{uid}/details", s.api(s.account(s.details)))
	s.mux.HandleFunc("GET /accounts/{uid}/balances", s.api(s.account(s.balances)))
	s.mux.HandleFunc("GET /accounts/{uid}/transactions", s.api(s.account(s.transactions)))

	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// ExpireSessions lets every existing session answer that its consent expired.
func (s *Server) ExpireSessions() { s.failSessions(codeExpired) }

// RevokeSessions lets every existing session answer that its consent was revoked.
func (s *Server) RevokeSessions() { s.failSessions(codeRevoked) }

func (s *Server) failSessions(code string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, v := range s.sessions {
		if v.failure == "" {
			v.failure = code
		}
	}
}

// SetWaits refuses each kind of read independently for the indicated duration.
func (s *Server) SetWaits(manual, background time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.manualWait, s.backgroundWait = manual, background
}

// SetRequiredHeaders names the headers about the person that every bank asks for in an attended read.
func (s *Server) SetRequiredHeaders(names ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requiredHeaders = names
}

// SetRateLimited lets every call for account data answer that the bank limits the requests.
func (s *Server) SetRateLimited(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rateLimited = on
}

// SetRejectApplications lets every API call, the bank list included, answer 401.
func (s *Server) SetRejectApplications(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejected = on
}

// FailBankList lets the list of the banks answer 500.
func (s *Server) FailBankList(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listFails = on
}

// FailPage lets the n-th and every later transaction page of an account answer 500. Zero ends it.
func (s *Server) FailPage(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failPage = n
}

// EndedSessions counts the sessions ended by the API.
func (s *Server) EndedSessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.ended
}

// Withhold leaves an account out of every later session, as when a person renews a consent without
// it.
func (s *Server) Withhold(accountIndex int) error {
	if accountIndex < 0 || accountIndex >= len(s.accounts) {
		return errors.New("bankstub: unknown account")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.withheld[accountIndex] = true

	return nil
}

// AddTransaction adds an entry to the account with the index CurrentAccount or SavingsAccount.
func (s *Server) AddTransaction(accountIndex int, e Entry) error {
	if accountIndex < 0 || accountIndex >= len(s.accounts) {
		return errors.New("bankstub: unknown account")
	}

	cents, err := parseCents(e.Amount)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[accountIndex] = append(s.accounts[accountIndex], entry{Entry: e, date: s.day(e.DaysAgo), cents: cents})

	return nil
}

// BookPending books the oldest pending entry of an account under a new reference, as a bank does.
func (s *Server) BookPending(accountIndex int, reference string) error {
	if accountIndex < 0 || accountIndex >= len(s.accounts) {
		return errors.New("bankstub: unknown account")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.accounts[accountIndex] {
		if e := &s.accounts[accountIndex][i]; e.Pending {
			e.Pending, e.Reference = false, reference

			return nil
		}
	}

	return errors.New("bankstub: no pending entry")
}

var amountPattern = regexp.MustCompile(`^-?[0-9]{1,12}(\.[0-9]{1,2})?$`)

func parseCents(amount string) (int64, error) {
	if !amountPattern.MatchString(amount) {
		return 0, errors.New("bankstub: invalid amount")
	}

	whole, fraction, _ := strings.Cut(amount, ".")

	return strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
}

func formatCents(c int64) string {
	sign := ""
	if c < 0 {
		sign, c = "-", -c
	}

	return fmt.Sprintf("%s%d.%02d", sign, c/100, c%100)
}

func (s *Server) day(ago int) string {
	return s.now().UTC().AddDate(0, 0, -ago).Format(time.DateOnly)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"code": status, "error": code, "message": "stub error"})
}

// api checks the token of a call.
func (s *Server) api(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		rejected := s.rejected
		s.mu.Unlock()

		if rejected || !wellFormed(r.Header.Get("Authorization")) {
			fail(w, http.StatusUnauthorized, codeRejected)

			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next(w, r)
	}
}

// wellFormed reports whether the header holds an RS256 JWT with a key id.
func wellFormed(header string) bool {
	token, ok := strings.CutPrefix(header, "Bearer ")
	parts := strings.Split(token, ".")
	if !ok || len(parts) != 3 {
		return false
	}

	var decoded [3][]byte
	for i, p := range parts {
		b, err := base64.RawURLEncoding.DecodeString(p)
		if err != nil || len(b) == 0 {
			return false
		}
		decoded[i] = b
	}

	var head struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}

	return json.Unmarshal(decoded[0], &head) == nil && head.Alg == "RS256" && head.Kid != "" && json.Valid(decoded[1])
}

type bankRef struct {
	Name    string `json:"name"`
	Country string `json:"country"`
}

type consent struct {
	bank       bankRef
	validUntil time.Time
}

func catalog() []bankRef {
	return []bankRef{
		{Name: "Alpenbank", Country: "AT"},
		{Name: BankName, Country: BankCountry},
		{Name: PlainBankName, Country: BankCountry},
		{Name: BrokenBankName, Country: BankCountry},
	}
}

func (s *Server) banks(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	fails, required := s.listFails, s.requiredHeaders
	s.mu.Unlock()
	if fails {
		fail(w, http.StatusInternalServerError, codeServerError)

		return
	}

	list := []map[string]any{}
	c := r.URL.Query().Get("country")
	for _, b := range catalog() {
		if c != "" && c != b.Country {
			continue
		}
		item := map[string]any{"name": b.Name, "country": b.Country, "psu_types": []string{"personal"}}
		if b.Country == BankCountry {
			item["maximum_consent_validity"] = consentSeconds
		}
		if len(required) > 0 {
			item["required_psu_headers"] = required
		}
		if b.Name == BankName {
			item["bic"] = "STUBDEFF"
		}
		if b.Name == BankName || b.Name == BrokenBankName {
			// On the host of the request, which the server reaches. No browser asks for it.
			item["logo"] = (&url.URL{Scheme: "http", Host: r.Host, Path: logoRoot + b.Country + "/" + b.Name + "/"}).String()
		}
		list = append(list, item)
	}

	writeJSON(w, http.StatusOK, map[string]any{"aspsps": list})
}

func webURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)

	return u, err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (s *Server) startAuth(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Access struct {
			ValidUntil time.Time `json:"valid_until"`
		} `json:"access"`
		ASPSP       bankRef `json:"aspsp"`
		State       string  `json:"state"`
		RedirectURL string  `json:"redirect_url"`
	}

	err := json.NewDecoder(r.Body).Decode(&in)
	_, ok := webURL(in.RedirectURL)
	index := slices.Index(catalog(), in.ASPSP)
	if err != nil || !ok || in.State == "" || index < 0 || in.Access.ValidUntil.IsZero() {
		fail(w, http.StatusUnprocessableEntity, codeWrongInput)

		return
	}

	base := s.browserURL
	if base == "" {
		base = "http://" + r.Host
	}

	query := url.Values{
		"bank":         {strconv.Itoa(index)},
		"redirect_url": {in.RedirectURL},
		"state":        {in.State},
		"valid_until":  {in.Access.ValidUntil.Format(time.RFC3339)},
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url":              base + "/authorize?" + query.Encode(),
		"authorization_id": rand.Text(),
	})
}

// authorize is the page of the bank. It grants at once and sends the browser back.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	target, ok := webURL(q.Get("redirect_url"))
	until, err := time.Parse(time.RFC3339, q.Get("valid_until"))
	banks := catalog()
	index, indexErr := strconv.Atoi(q.Get("bank"))
	if !ok || err != nil || indexErr != nil || index < 0 || index >= len(banks) {
		http.Error(w, "invalid request", http.StatusBadRequest)

		return
	}

	code := rand.Text()
	s.mu.Lock()
	s.codes[code] = consent{bank: banks[index], validUntil: until}
	s.mu.Unlock()

	back := target.Query()
	back.Set("code", code)
	back.Set("state", q.Get("state"))
	target.RawQuery = back.Encode()
	// The stub redirects wherever it is told, as it serves tests and Compose only.
	http.Redirect(w, r, target.String(), http.StatusFound) //nolint:gosec // see above
}

var accountInfo = [2]struct{ iban, name, kind, hash string }{
	CurrentAccount: {CurrentIBAN, CurrentName, "CACC", "stub-hash-current"},
	SavingsAccount: {SavingsIBAN, SavingsName, "CACC", "stub-hash-savings"},
}

// SetSavingsProduct changes the description and product on later bank reads.
func (s *Server) SetSavingsProduct(product string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.savingsProduct = product
}

// OmitSavingsIBAN controls whether the bank supplies an IBAN for savings.
func (s *Server) OmitSavingsIBAN(omit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.omitSavingsIBAN = omit
}

// SetSparse lets the bank send accounts without a description and a product, and of each entry only the
// amount, the direction, the state and the booking date.
func (s *Server) SetSparse(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sparse = on
}

// SetBalances replaces the balances of an account. Nil brings back the calculated ones, and an empty
// list means that the bank gives none.
func (s *Server) SetBalances(accountIndex int, balances []Balance) error {
	if accountIndex < 0 || accountIndex >= len(s.accounts) {
		return errors.New("bankstub: unknown account")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reported[accountIndex] = balances
	return nil
}

type stubBalance struct{ unit, value string }

// MixCurrencies makes the current account report two balances without an account currency.
func (s *Server) MixCurrencies() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mixed = true
}

// UntypedBalance reports a balance without a usable currency on the current account.
func (s *Server) UntypedBalance(withEUR bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.untypedBalances = []stubBalance{{"XXX", "0"}}
	if withEUR {
		s.untypedBalances = append(s.untypedBalances, stubBalance{"EUR", "100"})
	}
}

func (s *Server) accountJSON(id string, i int) map[string]any {
	a := accountInfo[i]
	product := "Girokonto"
	unit := "EUR"
	if s.untypedBalances != nil && i == CurrentAccount {
		unit = "XXX"
	} else if s.mixed && i == CurrentAccount {
		unit = ""
	}
	if i == SavingsAccount {
		product = "Tagesgeld"
		if s.omitSavingsIBAN {
			a.iban = ""
		}
		if s.savingsProduct != "" {
			product, a.name = s.savingsProduct, s.savingsProduct
		}
	}

	if s.sparse {
		product, a.name = "", ""
	}

	return map[string]any{
		"uid": id, "identification_hash": a.hash, "account_id": map[string]any{"iban": a.iban},
		"name": "Stub Holder", "details": a.name, "product": product, "currency": unit, "cash_account_type": a.kind,
	}
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)

	s.mu.Lock()
	defer s.mu.Unlock()

	grant, ok := s.codes[in.Code]
	if !ok {
		fail(w, http.StatusUnprocessableEntity, codeWrongInput)

		return
	}
	delete(s.codes, in.Code)

	id := rand.Text()
	v := &session{validUntil: grant.validUntil}
	accounts := []map[string]any{}
	for i := range v.uids {
		if s.withheld[i] {
			continue
		}
		v.uids[i] = rand.Text()
		s.uids[v.uids[i]] = uid{session: v, account: i}
		accounts = append(accounts, s.accountJSON(v.uids[i], i))
	}
	s.sessions[id] = v

	writeJSON(w, http.StatusOK, map[string]any{
		"session_id": id,
		"accounts":   accounts,
		"aspsp":      grant.bank,
		"access":     map[string]any{"valid_until": grant.validUntil.Format(time.RFC3339)},
	})
}

// lookup returns the session, or answers why it cannot be used. An unknown one is closed, as
// after a restart of the stub. The caller holds the lock.
func (s *Server) lookup(w http.ResponseWriter, v *session) bool {
	switch {
	case v == nil:
		fail(w, http.StatusUnauthorized, codeClosed)
	case v.failure != "":
		fail(w, http.StatusUnauthorized, v.failure)
	default:
		return true
	}

	return false
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v := s.sessions[r.PathValue("id")]
	if !s.lookup(w, v) {
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "AUTHORIZED",
		"accounts": slices.DeleteFunc(slices.Clone(v.uids[:]), func(id string) bool { return id == "" }),
		"access":   map[string]any{"valid_until": v.validUntil.Format(time.RFC3339)},
	})
}

func (s *Server) endSession(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v := s.sessions[r.PathValue("id")]
	if !s.lookup(w, v) {
		return
	}

	v.failure = codeClosed
	s.ended++
	w.WriteHeader(http.StatusNoContent)
}

// account resolves the uid of a call. The next handler runs with the lock held.
func (s *Server) account(next func(http.ResponseWriter, *http.Request, int)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()

		u, ok := s.uids[r.PathValue("uid")]
		if !s.lookup(w, u.session) || !ok {
			return
		}

		wait := s.backgroundWait
		if r.Header.Get("Psu-Ip-Address") != "" {
			wait = s.manualWait
		}
		if wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)))
		}
		if s.rateLimited || wait > 0 {
			fail(w, http.StatusTooManyRequests, codeRateLimit)

			return
		}

		next(w, r, u.account)
	}
}

func (s *Server) details(w http.ResponseWriter, r *http.Request, i int) {
	writeJSON(w, http.StatusOK, s.accountJSON(r.PathValue("uid"), i))
}

var openingCents = [2]int64{CurrentAccount: 150000, SavingsAccount: 800000}

func (s *Server) balances(w http.ResponseWriter, _ *http.Request, i int) {
	if s.reported[i] != nil {
		list := []map[string]any{}
		for _, b := range s.reported[i] {
			list = append(list, map[string]any{
				"name": b.Type, "balance_type": b.Type, "reference_date": s.day(b.DaysAgo),
				"balance_amount": map[string]any{"currency": b.Currency, "amount": b.Amount},
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"balances": list})

		return
	}

	sum := openingCents[i]
	for _, e := range s.accounts[i] {
		if !e.Pending {
			sum += e.cents
		}
	}

	var list []map[string]any
	for _, kind := range []string{"ITAV", "CLBD"} {
		list = append(list, map[string]any{
			"name": kind, "balance_type": kind, "reference_date": s.day(0),
			"balance_amount": map[string]any{"currency": "EUR", "amount": formatCents(sum)},
		})
	}

	if i == CurrentAccount {
		entries := s.untypedBalances
		if s.mixed {
			entries = []stubBalance{{"USD", "40"}, {"EUR", "100"}}
		} else if entries != nil {
			list = nil
		}
		for _, entry := range entries {
			list = append(list, map[string]any{"balance_type": "ITBD", "reference_date": s.day(0), "balance_amount": map[string]any{"currency": entry.unit, "amount": entry.value}})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"balances": list})
}

// transactions serves the history in two pages, newest first. It ignores the date filter, as some
// banks do.
func (s *Server) transactions(w http.ResponseWriter, r *http.Request, i int) {
	page := 1
	switch r.URL.Query().Get("continuation_key") {
	case "":
	case "page-2":
		page = 2
	default:
		fail(w, http.StatusUnprocessableEntity, codeWrongInput)

		return
	}

	if s.failPage > 0 && page >= s.failPage {
		fail(w, http.StatusInternalServerError, codeServerError)

		return
	}

	all := slices.Clone(s.accounts[i])
	slices.SortStableFunc(all, func(a, b entry) int { return strings.Compare(b.date, a.date) })

	half := (len(all) + 1) / 2
	rows, next := all[:half], any("page-2")
	if page == 2 {
		rows, next = all[half:], nil
	}

	list := []map[string]any{}
	for _, e := range rows {
		e.Sparse = e.Sparse || s.sparse
		list = append(list, transactionJSON(e))
	}

	writeJSON(w, http.StatusOK, map[string]any{"transactions": list, "continuation_key": next})
}

func transactionJSON(e entry) map[string]any {
	indicator, party, cents := "CRDT", "debtor", e.cents
	if cents < 0 {
		indicator, party, cents = "DBIT", "creditor", -cents
	}

	status := "BOOK"
	if e.Pending {
		status = "PDNG"
	}

	if e.Currency == "" {
		e.Currency = "EUR"
	}
	t := map[string]any{
		"transaction_amount":     map[string]any{"currency": e.Currency, "amount": formatCents(cents)},
		"credit_debit_indicator": indicator,
		"status":                 status,
		"booking_date":           e.date,
	}
	if e.Note != "" {
		t["note"] = e.Note
	}
	if e.CodeText+e.Code != "" {
		t["bank_transaction_code"] = map[string]any{"description": e.CodeText, "code": e.Code, "sub_code": e.SubCode}
	}
	if e.BalanceAfter != "" {
		t["balance_after_transaction"] = map[string]any{"currency": "EUR", "amount": e.BalanceAfter}
	}
	if e.Clock != "" {
		t["booking_date"] = e.date + "T" + e.Clock + "Z"
	}
	if e.Sparse {
		return t
	}
	// A bank may give the same entry a new id on every call.
	t["transaction_id"] = rand.Text()
	t["value_date"] = e.date
	t["remittance_information"] = []string{e.Purpose}
	if e.Code == "" {
		t["bank_transaction_code"] = map[string]any{"code": "PMNT", "description": e.CodeText}
	}
	if e.Reference != "" {
		t["entry_reference"] = e.Reference
	}
	if e.Counterparty != "" {
		t[party] = map[string]any{"name": e.Counterparty}
	}
	if e.CounterpartyIBAN != "" {
		t[party+"_account"] = map[string]any{"iban": e.CounterpartyIBAN}
	}
	if e.MerchantCode != "" {
		t["merchant_category_code"] = e.MerchantCode
	}

	return t
}

// OpenSessions counts sessions that still grant access.
func (s *Server) OpenSessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, v := range s.sessions {
		if v.failure == "" {
			n++
		}
	}
	return n
}
