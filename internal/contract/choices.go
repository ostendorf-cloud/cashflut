// SPDX-License-Identifier: Elastic-2.0

package contract

import (
	"cmp"
	"context"
	"fmt"
	"math/big"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/page"
)

// Link identifies the schedule and occurrence a payment belongs to. Reason explains an inactive choice.
type Link struct {
	Target             uuid.UUID
	Name, Reason       string
	Income, Explicit   bool
	HistoryUnavailable bool
	Due                time.Time
}

type pattern struct {
	share *big.Rat
	id    uuid.UUID
	until time.Time
	terms Terms
}

func (in *input) loadChoices(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, income bool, from time.Time) (time.Time, error) {
	in.income = income
	in.patterns = make(map[uuid.UUID][]pattern)
	opts := sqlcgen.ReadChoicesParams{UserID: user, MaxRows: pageRows}
	for {
		rows, err := q.ReadChoices(ctx, opts)
		if err != nil {
			return from, fmt.Errorf("read payment choices: %w", err)
		}
		in.choices = append(in.choices, rows...)
		if len(rows) < pageRows {
			break
		}
		opts.AfterID = &rows[len(rows)-1].TransactionID
	}
	args := sqlcgen.ReadPatternsParams{UserID: user, MaxRows: pageRows}
	for {
		rows, err := q.ReadPatterns(ctx, args)
		if err != nil {
			return from, fmt.Errorf("read previous patterns: %w", err)
		}
		for _, row := range rows {
			target := row.ContractID
			if income {
				target = row.RecurringIncomeID
			}
			if target == nil {
				continue
			}
			until, err := parseDay(row.UntilOn)
			if err != nil {
				return from, err
			}
			due, err := parseDay(row.DueOn)
			if err != nil {
				return from, err
			}
			t := Terms{AccountID: row.AccountID, Amount: row.Amount, Currency: row.Currency, Due: due, Party: Party{Name: row.CounterpartyName, IBAN: row.CounterpartyIban}, Interval: Interval(row.BillingInterval), IntervalUnit: value(row.IntervalUnit), IntervalCount: value(row.IntervalCount)}
			in.patterns[*target] = append(in.patterns[*target], pattern{share: new(big.Rat).Quo(rat(row.MySharePercent), big.NewRat(100, 1)), id: row.ID, until: until, terms: t})
			if first := t.step(due, -1).AddDate(0, 0, -t.window()); first.Before(from) {
				from = first
			}
		}
		if len(rows) < pageRows {
			break
		}
		args.AfterID = &rows[len(rows)-1].ID
	}
	for _, list := range in.patterns {
		slices.SortFunc(list, func(a, b pattern) int { return a.until.Compare(b.until) })
	}
	return from, nil
}

func periodAt(history []pattern, date time.Time) int {
	return sort.Search(len(history), func(i int) bool { return history[i].until.After(date) })
}

func (in input) at(c Contract, date time.Time) (Terms, uuid.UUID, bool) {
	history := in.patterns[c.ID]
	i := periodAt(history, date)
	boundary := i > 0 && date.Equal(history[i-1].until)
	if i < len(history) {
		return history[i].terms, history[i].id, boundary
	}
	return c.Terms, uuid.Nil, boundary
}

func (in input) resolve(ctx context.Context, today time.Time) view {
	through := in.through
	if through.Before(today) {
		through = today
	}
	out := view{charges: in.charges, rejections: in.rejections, links: map[uuid.UUID]Link{}, claimed: map[uuid.UUID]bool{}}
	byID := map[uuid.UUID]Contract{}
	for _, c := range in.contracts {
		byID[c.ID] = c
	}
	booked := map[uuid.UUID]*Charge{}
	for _, payment := range in.charges {
		if ctx.Err() != nil {
			return view{}
		}
		if payment.Date.After(through) {
			through = payment.Date
		}
		booked[payment.ID] = payment
	}
	reserved := map[uuid.UUID]bool{}
	occurrences := map[uuid.UUID]map[time.Time]*Charge{}
	for _, row := range in.choices {
		if ctx.Err() != nil {
			return view{}
		}
		id := row.TransactionID
		reserved[id] = true
		target := value(row.ContractID)
		if in.income {
			target = value(row.RecurringIncomeID)
		}
		link := Link{Target: target, Income: in.income, Explicit: true, Reason: "removed"}
		if row.ContractID != nil || row.RecurringIncomeID != nil {
			link.Reason = "ineligible"
			link.Due, _ = parseDay(row.DueOn)
			if c, ok := byID[target]; ok {
				link.Name = c.Name
				if payment := booked[id]; payment != nil {
					terms, _, _ := in.at(c, payment.Date)
					switch {
					case terms.Currency != payment.Currency:
						link.Reason = "currency"
					case !in.hasOccurrence(c, link.Due):
						link.Reason = "ineligible"
					default:
						link.Reason = ""
						if occurrences[target] == nil {
							occurrences[target] = map[time.Time]*Charge{}
						}
						occurrences[target][link.Due] = payment
						out.claimed[id] = true
					}
				}
			}
		}
		out.links[id] = link
	}
	in.reserveExact(ctx, reserved, occurrences, &out)
	if ctx.Err() != nil {
		return view{}
	}
	automatic := slices.DeleteFunc(slices.Clone(in.charges), func(c *Charge) bool { return c.Restricted || reserved[c.ID] })
	series := Detect(automatic, today)
	f := follower{charges: newIndex(automatic, series), claimed: out.claimed, links: out.links, income: in.income}
	var periods []State
	for _, c := range in.contracts {
		f.paid = occurrences[c.ID]
		f.start = time.Time{}
		history := in.patterns[c.ID]
		if in.income {
			for i, old := range history {
				amount, share := c.Amount, c.Share
				if i+1 < len(history) {
					amount, share = history[i+1].terms.Amount, history[i+1].share
				}
				c.Changes = append(c.Changes, AmountChange{Effective: old.until, Amount: amount, share: share})
			}
		}
		first := len(periods)
		active := first
		for i := 0; i <= len(history); i++ {
			if ctx.Err() != nil {
				return view{}
			}
			if in.income && f.start.After(through) {
				break
			}
			previous := c
			asOf := today
			f.end = time.Time{}
			if i < len(history) {
				old := history[i]
				previous.Terms, previous.Share = old.terms, old.share
				previous.Starts, previous.Ends, previous.Changes = c.Starts, c.Ends, c.Changes
				previous.Name, previous.SavedCategory, previous.CategoryName, previous.CategoryKind = c.Name, c.SavedCategory, c.CategoryName, c.CategoryKind
				f.end = old.until
				if !in.income {
					asOf = old.until.AddDate(0, 0, -1)
				}
				if !in.income || !old.until.After(today) {
					active++
				}
			}
			state := f.follow(ctx, previous, asOf)
			if in.income && len(history) > 0 {
				state.Amount = previous.Amount
			}
			periods = append(periods, state)
			f.start = f.end
		}
		current := periods[active]
		for _, period := range periods[first:active] {
			if due := period.NextDue(); due.Before(today) && due.Before(period.until) && !period.final(due) {
				period.Missing = due
			}
			if period.Missing.Before(today) && period.Missing.After(current.Missing) {
				current.Missing = period.Missing
			}
		}
		if in.income && len(history) > 0 {
			current.schedule = periods[first:]
		}
		out.states = append(out.states, current)
	}
	if len(automatic) > 0 {
		matchEarlier(ctx, periods, automatic, out.claimed, automatic[0].Date, out.links, in.income)
	}
	// A manual assignment can predate the normal matching window or a later
	// change of terms. The fallback category still comes from the newest claim.
	latest := make(map[uuid.UUID]*Charge, len(out.states))
	for _, payment := range in.charges {
		if out.claimed[payment.ID] {
			latest[out.links[payment.ID].Target] = payment
		}
	}
	for i := range out.states {
		state := &out.states[i]
		if last := latest[state.ID]; last != nil {
			state.Latest, state.LastCharge = last, last.Date
		}
	}
	// Transfers can suggest a schedule, but only exact or explicit links settle it.
	var transfers []*Charge
	for _, c := range in.charges {
		if c.HouseholdTransfer && c.Restricted && !reserved[c.ID] && !out.claimed[c.ID] {
			transfers = append(transfers, c)
		}
	}
	out.offered = Offered(append(series, Detect(transfers, today)...), out.claimed, in.rejections, today)
	return out
}

func stepAt(t Terms, date time.Time) int {
	n := ((date.Year()-t.Due.Year())*12 + int(date.Month()-t.Due.Month())) / max(1, t.months())
	if t.IntervalUnit == "week" {
		n = int((date.Unix()-t.Due.Unix())/86400) / (7 * int(t.IntervalCount))
	}
	for t.step(t.Due, n).After(date) {
		n--
	}
	for !t.step(t.Due, n+1).After(date) {
		n++
	}
	return n
}

func surrounding(t Terms, date time.Time) (time.Time, time.Time) {
	n := stepAt(t, date)
	return t.step(t.Due, n), t.step(t.Due, n+1)
}

func (in input) hasOccurrence(c Contract, date time.Time) bool {
	terms, _, _ := in.at(c, date)
	before, _ := surrounding(terms, date)
	return before.Equal(date) && !date.Before(c.Starts) && !c.final(date)
}

// A payment near a switch may be closer to an occurrence on the other schedule.
func (in input) nearestOccurrence(c Contract, date time.Time) time.Time {
	return in.nearestWithin(c, date, 0)
}

// A zero window asks for the nearest occurrence even outside automatic matching.
func (in input) nearestWithin(c Contract, date time.Time, window int) time.Time {
	history := in.patterns[c.ID]
	if len(history) == 0 {
		return nearest(c.Terms, date)
	}
	var start, best time.Time
	consider := func(t Terms, until time.Time) {
		probe := date
		if probe.Before(start) {
			probe = start
		}
		if !until.IsZero() && !probe.Before(until) {
			probe = until.AddDate(0, 0, -1)
		}
		if c.final(probe) {
			probe = c.Ends
		}
		before, after := surrounding(t, probe)
		for _, due := range []time.Time{before, after} {
			if c.final(due) || due.Before(start) || (!until.IsZero() && !due.Before(until)) {
				continue
			}
			// Visit occurrences in order so the earlier one wins a tie.
			if best.IsZero() || abs(days(due, date)) < abs(days(best, date)) {
				best = due
			}
		}
		start = until
	}
	if window > 0 {
		i := periodAt(history, date.AddDate(0, 0, -window))
		if i > 0 {
			start = history[i-1].until
		}
		history = history[i:]
	}
	for _, p := range history {
		consider(p.terms, p.until)
		if window > 0 && start.After(date.AddDate(0, 0, window)) {
			return best
		}
	}
	consider(c.Terms, time.Time{})
	return best
}

func nearest(t Terms, date time.Time) time.Time {
	if t.final(date) {
		date = t.Ends
	}
	before, after := surrounding(t, date)
	if t.final(after) || days(before, date) <= days(date, after) {
		return before
	}
	return after
}

func (s *Service) paymentInput(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, income bool) (input, error) {
	if !income {
		return s.fetch(ctx, q, user, Person)
	}
	in, _, err := readIncome(ctx, q, user, s.today(), Person, time.Time{}, recentYears)
	return in, err
}

// Candidate is a schedule in the same space, with the terms at the payment date.
type Candidate struct {
	ID uuid.UUID
	Terms
	Matches bool
}

// Options holds possible assignments, an inferred interval and the effective link.
type Options struct {
	Candidates []Candidate
	Interval   Interval
	Income     bool
	Link       *Link
}

// PaymentLink returns only the effective match, without computing candidates.
func (s *Service) PaymentLink(ctx context.Context, user, id uuid.UUID) (*Link, error) {
	opts, err := s.options(ctx, user, id, false)
	return opts.Link, err
}

// Options ranks compatible schedules for one visible transaction.
func (s *Service) Options(ctx context.Context, user, id uuid.UUID) (Options, error) {
	return s.options(ctx, user, id, true)
}

func (s *Service) options(ctx context.Context, user, id uuid.UUID, candidates bool) (Options, error) {
	var out Options
	var in input
	var row sqlcgen.ReadPaymentRow
	err := db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		var err error
		row, err = q.ReadPayment(ctx, sqlcgen.ReadPaymentParams{ID: id, UserID: user})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return err
		}
		in, err = s.paymentInput(ctx, q, user, row.Income)
		return err
	})
	if err != nil {
		return out, err
	}
	out.Income = row.Income
	v, err := s.compute(ctx, in)
	if err != nil {
		return out, err
	}
	if link, ok := v.links[id]; ok {
		// A reversal or conversion to a contribution can put the saved target
		// outside the schedules considered for this booking.
		if link.Reason == "ineligible" && row.TargetName != "" {
			link.HistoryUnavailable = row.Contribution
			link.Name = row.TargetName
			link.Income = row.RecurringIncomeID != nil
			link.Target = value(row.ContractID)
			if link.Income {
				link.Target = *row.RecurringIncomeID
			}
		}
		out.Link = &link
	}
	if !candidates || !row.Eligible {
		return out, nil
	}
	date, err := parseDay(row.BookingDate)
	if err != nil {
		return out, err
	}
	party := NewParty(row.CounterpartyName, row.CounterpartyIban, row.AccountIban).compared()
	for _, c := range in.contracts {
		t, _, _ := in.at(c, date)
		if c.SpaceID != row.SpaceID || t.Currency != row.Currency {
			continue
		}
		t.Name = c.Name
		t.Due = in.nearestOccurrence(c, date)
		matches := t.AccountID == row.AccountID && t.Party.compared().same(party) && around(rat(t.Amount), 10).has(rat(row.Amount)) && abs(days(t.Due, date)) <= t.window()
		if out.Link != nil && out.Link.Target == c.ID && !out.Link.Explicit {
			matches = true
		}
		out.Candidates = append(out.Candidates, Candidate{ID: c.ID, Terms: t, Matches: matches})
	}
	slices.SortFunc(out.Candidates, func(a, b Candidate) int {
		if a.Matches != b.Matches {
			if a.Matches {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Name, b.Name), slices.Compare(a.ID[:], b.ID[:]))
	})
	// Only evidence available on the booking date should prefill a new schedule.
	var earlier []*Charge
	for _, payment := range in.charges {
		if !payment.Restricted && payment.AccountID == row.AccountID && payment.Currency == row.Currency && !payment.Date.After(date) && (payment.ID == id || !v.links[payment.ID].Explicit) {
			earlier = append(earlier, payment)
		}
	}
	for _, series := range Detect(earlier, date) {
		if slices.ContainsFunc(series.Charges, func(c *Charge) bool { return c.ID == id }) {
			out.Interval = series.Interval
			break
		}
	}
	return out, nil
}

// Choice assigns a payment to a schedule or removes its assignment when Target is nil.
type Choice struct {
	Target, Recipient *uuid.UUID
	Due               *string
	Future            bool
}

// Choose serializes assignments with account moves and schedule edits.
func (s *Service) Choose(ctx context.Context, user, id uuid.UUID, choice Choice) error {
	return s.write(ctx, user, func(q *sqlcgen.Queries) error {
		row, err := lockPayment(ctx, q, user, id)
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return err
		}
		if choice.Target == nil {
			if choice.Future || choice.Due != nil {
				return fault.Invalid
			}
			return q.SaveChoice(ctx, sqlcgen.SaveChoiceParams{TransactionID: id, SpaceID: row.SpaceID})
		}
		if !row.Eligible {
			return fault.Invalid
		}
		in, err := s.paymentInput(ctx, q, user, row.Income)
		if err != nil {
			return err
		}
		for _, c := range in.contracts {
			if c.ID != *choice.Target {
				continue
			}
			date, err := parseDay(row.BookingDate)
			if err != nil {
				return err
			}
			terms, version, boundary := in.at(c, date)
			if c.SpaceID != row.SpaceID || terms.Currency != row.Currency {
				return fault.Invalid
			}
			due := in.nearestOccurrence(c, date)
			if choice.Future {
				if choice.Due != nil || date.Before(c.Starts) || c.final(date) || !validDay(date) || date.Before(AddMonths(s.today(), -12*maxDueAgeYears)) || date.After(AddMonths(s.today(), 12*maxFutureYears)) {
					return fault.Invalid
				}
				if row.Income && !boundary && len(in.patterns[c.ID]) >= maxPeriods {
					return fault.LimitReached
				}
				due = date
				if err := switchPattern(ctx, q, user, c, terms, version, boundary, row, choice); err != nil {
					return err
				}
			} else if choice.Due != nil {
				due, err = parseDay(*choice.Due)
				if err != nil || !validDay(due) || !in.hasOccurrence(c, due) {
					return fault.Invalid
				}
			}
			if due.Before(c.Starts) || c.final(due) {
				return fault.Invalid
			}
			return savePayment(ctx, q, id, c.ID, row, due)
		}
		return fault.NotFound
	})
}

func savePayment(ctx context.Context, q *sqlcgen.Queries, id, target uuid.UUID, row sqlcgen.ReadPaymentRow, due time.Time) error {
	params := sqlcgen.SaveChoiceParams{TransactionID: id, SpaceID: row.SpaceID, DueOn: day(due)}
	if row.Income {
		params.RecurringIncomeID = &target
	} else {
		params.ContractID = &target
	}
	return q.SaveChoice(ctx, params)
}

func switchPattern(ctx context.Context, q *sqlcgen.Queries, user uuid.UUID, c Contract, t Terms, version uuid.UUID, boundary bool, row sqlcgen.ReadPaymentRow, choice Choice) error {
	if !row.Income && version == uuid.Nil {
		if err := checkDocumentMove(ctx, q, user, c.ID, c.AccountID, row.AccountID, choice.Recipient); err != nil {
			return err
		}
	}
	if !boundary {
		if err := historyRoom(ctx, q, c.SpaceID, 1); err != nil {
			return err
		}
		p := sqlcgen.SavePatternParams{SpaceID: c.SpaceID, UntilOn: row.BookingDate, AccountID: t.AccountID, Amount: t.Amount, Currency: t.Currency, CounterpartyName: t.Party.Name, CounterpartyIban: t.Party.IBAN, DueOn: t.Due.Format(time.DateOnly), BillingInterval: string(t.Interval), IntervalCount: optional(t.IntervalCount), IntervalUnit: optional(t.IntervalUnit)}
		if row.Income {
			p.RecurringIncomeID = &c.ID
		} else {
			p.ContractID = &c.ID
		}
		if err := q.SavePattern(ctx, p); err != nil {
			return fmt.Errorf("save previous terms: %w", err)
		}
	}
	party := NewParty(row.CounterpartyName, row.CounterpartyIban, row.AccountIban)
	change := sqlcgen.ChangePatternParams{ID: c.ID, AccountID: row.AccountID, Amount: row.Amount, Currency: row.Currency, CounterpartyName: party.Name, CounterpartyIban: party.IBAN, DueOn: row.BookingDate}
	if version != uuid.Nil {
		change.ID = version
		return q.ChangePattern(ctx, change)
	}
	if row.Income {
		return q.ChangeIncomePattern(ctx, sqlcgen.ChangeIncomePatternParams(change))
	}
	return q.ChangeCostPattern(ctx, sqlcgen.ChangeCostPatternParams(change))
}

// Payments pages through the active claims of a schedule, newest first.
func (s *Service) Payments(ctx context.Context, user, target uuid.UUID, limit *int, cursor *string) (rows []sqlcgen.ListTransactionsRow, next *string, err error) {
	n, err := page.Limit(limit)
	if err != nil {
		return nil, nil, fault.Invalid
	}
	err = db.InUserTx(ctx, s.pool, user, func(q *sqlcgen.Queries) error {
		for _, income := range []bool{false, true} {
			in, err := s.paymentInput(ctx, q, user, income)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(in.contracts, func(c Contract) bool { return c.ID == target }) {
				continue
			}
			v, err := s.compute(ctx, in)
			if err != nil {
				return err
			}
			params := sqlcgen.ListTransactionsParams{UserID: user, Ids: []uuid.UUID{}, MaxRows: page.MaxLimit + 1}
			if cursor != nil {
				date, key, err := page.ParseDated(*cursor)
				if err != nil {
					return fault.Invalid
				}
				params.AfterDate, params.AfterID = &date, &key
			}
			for i := len(v.charges) - 1; i >= 0 && len(params.Ids) <= n; i-- {
				charge := v.charges[i]
				if v.links[charge.ID].Target == target && v.claimed[charge.ID] && (params.AfterDate == nil || charge.Date.Format(time.DateOnly) < *params.AfterDate || charge.Date.Format(time.DateOnly) == *params.AfterDate && slices.Compare(charge.ID[:], params.AfterID[:]) < 0) {
					params.Ids = append(params.Ids, charge.ID)
				}
			}
			if len(params.Ids) == 0 {
				return nil
			}
			rows, err = q.ListTransactions(ctx, params)
			if err != nil {
				return err
			}
			if len(rows) > n {
				last := rows[n-1]
				next = optional(page.Dated(last.BookingDate, last.ID))
				rows = rows[:n]
			}
			return nil
		}
		return fault.NotFound
	})
	return rows, next, err
}

func validateCategory(ctx context.Context, q *sqlcgen.Queries, space uuid.UUID, t Terms) error {
	if t.SavedCategory == nil {
		return nil
	}
	if t.ClearCategory {
		return fault.Invalid
	}
	ok, err := q.RecurringCategoryExists(ctx, sqlcgen.RecurringCategoryExistsParams{ID: *t.SavedCategory, SpaceID: space})
	if err != nil {
		return err
	}
	if !ok {
		return fault.Invalid
	}
	return nil
}

func linkNew(ctx context.Context, q *sqlcgen.Queries, user, target, space uuid.UUID, t Terms, income bool) error {
	if t.Booking == nil {
		return nil
	}
	row, err := lockPayment(ctx, q, user, *t.Booking)
	if db.IsNoRows(err) {
		return fault.NotFound
	}
	if err != nil {
		return err
	}
	if !row.Eligible || row.SpaceID != space || row.Currency != t.Currency || row.Income != income {
		return fault.Invalid
	}
	date, err := parseDay(row.BookingDate)
	if err != nil {
		return err
	}
	due := nearest(t, date)
	if due.Before(t.Starts) || t.final(due) {
		return fault.Invalid
	}
	return savePayment(ctx, q, *t.Booking, target, row, due)
}

func lockPayment(ctx context.Context, q *sqlcgen.Queries, user, id uuid.UUID) (sqlcgen.ReadPaymentRow, error) {
	if _, err := q.LockPayment(ctx, sqlcgen.LockPaymentParams{ID: id, UserID: user}); err != nil {
		return sqlcgen.ReadPaymentRow{}, err
	}
	return q.ReadPayment(ctx, sqlcgen.ReadPaymentParams{ID: id, UserID: user})
}

type occurrence struct {
	id  uuid.UUID
	due time.Time
}

// Index former accounts too, but only once per distinct set of matching terms.
func (in input) exactIndex(ctx context.Context) map[string]*Counterparties {
	type evidence struct {
		account          uuid.UUID
		currency, amount string
		party            compared
	}
	groups := map[string][]*Charge{}
	for _, c := range in.contracts {
		if ctx.Err() != nil {
			return nil
		}
		seen := map[evidence]bool{}
		add := func(t Terms) {
			amount := rat(t.Amount).RatString()
			key := evidence{t.AccountID, t.Currency, amount, t.Party.compared()}
			if !seen[key] {
				groups[amount] = append(groups[amount], &Charge{ID: c.ID, AccountID: t.AccountID, Currency: t.Currency, Party: t.Party})
				seen[key] = true
			}
		}
		add(c.Terms)
		for _, p := range in.patterns[c.ID] {
			add(p.terms)
		}
	}
	index := make(map[string]*Counterparties, len(groups))
	for amount, entries := range groups {
		index[amount] = ByCounterparty(entries)
	}
	return index
}

const widestWindow = 45

type exactSchedule struct {
	Contract
	nearest map[time.Time]time.Time
	seen    *Charge
}

func (in input) exactDue(c *exactSchedule, payment *Charge, paid map[time.Time]*Charge) (time.Time, bool) {
	// Only the calendar is shared. Eligibility still depends on the booking.
	due, ok := c.nearest[payment.Date]
	if !ok {
		due = in.nearestWithin(c.Contract, payment.Date, widestWindow)
		c.nearest[payment.Date] = due
	}
	if due.IsZero() || paid[due] != nil || due.Before(c.Starts) || c.final(due) {
		return time.Time{}, false
	}
	t, period, _ := in.at(c.Contract, due)
	window := t.window()
	if in.income && t.Interval == Monthly && payment.Date.Before(due) {
		window = 15
	}
	distance := abs(days(due, payment.Date))
	if distance > window || payment.AccountID != t.AccountID || payment.Currency != t.Currency || !t.Party.compared().same(payment.Party.compared()) || payment.Amount.Cmp(rat(t.Amount)) != 0 {
		return time.Time{}, false
	}
	_, booked, _ := in.at(c.Contract, payment.Date)
	return due, payment.Restricted || distance > t.window() || in.income && booked != period
}

// A booking with two matches may also contest a third. Check only occurrences
// that could otherwise be assigned, against the ambiguous bookings in range.
func (in input) contested(c *exactSchedule, due time.Time, ambiguous map[string]*Counterparties) bool {
	t, _, _ := in.at(c.Contract, due)
	index := ambiguous[rat(t.Amount).RatString()]
	if index == nil {
		return false
	}
	from, to := due.AddDate(0, 0, -widestWindow), due.AddDate(0, 0, widestWindow)
	for _, list := range index.Lists(&Charge{AccountID: t.AccountID, Currency: t.Currency, Party: t.Party}) {
		i := sort.Search(len(list), func(i int) bool { return !list[i].Date.Before(from) })
		for i < len(list) && !list[i].Date.After(to) {
			if other, _ := in.exactDue(c, list[i], nil); other.Equal(due) {
				return true
			}
			day := list[i].Date
			i += sort.Search(len(list)-i, func(j int) bool { return list[i+j].Date.After(day) })
		}
	}
	return false
}

// reserveExact keeps labeled movements out of detection. Only a unique
// counterparty, amount and occurrence can settle a confirmed entry.
func (in input) reserveExact(ctx context.Context, reserved map[uuid.UUID]bool, occurrences map[uuid.UUID]map[time.Time]*Charge, out *view) {
	if len(in.contracts) == 0 || len(in.charges) == 0 {
		return
	}
	byID := map[uuid.UUID]*exactSchedule{}
	for _, c := range in.contracts {
		byID[c.ID] = &exactSchedule{Contract: c, nearest: map[time.Time]time.Time{}}
	}
	index := in.exactIndex(ctx)
	candidates := map[occurrence]*Charge{}
	conflicts := map[string][]*Charge{}
	// Identical evidence on one day can only contest the first booking.
	type booking struct {
		account          uuid.UUID
		currency, amount string
		party            compared
	}
	var day time.Time
	repeated := map[booking]occurrence{}
	for _, payment := range in.charges {
		if ctx.Err() != nil {
			return
		}
		if reserved[payment.ID] || payment.Paired {
			continue
		}
		amount := payment.Amount.RatString()
		group := index[amount]
		if group == nil {
			continue
		}
		if !day.Equal(payment.Date) {
			day = payment.Date
			clear(repeated)
		}
		lists := group.Lists(payment)
		key := booking{payment.AccountID, payment.Currency, amount, payment.Party.compared()}
		// A name can distinguish bookings with the same IBAN only when
		// some matching terms omit the IBAN.
		if key.party.iban != "" && len(lists[1]) == 0 {
			key.party.name = ""
		}
		if prior, ok := repeated[key]; ok {
			if !prior.due.IsZero() {
				candidates[prior] = nil
			}
			continue
		}
		var match occurrence
		var special bool
	search:
		for _, list := range lists {
			for _, entry := range list {
				if ctx.Err() != nil {
					return
				}
				schedule := byID[entry.ID]
				if schedule.seen == payment {
					continue
				}
				schedule.seen = payment
				due, eligible := in.exactDue(schedule, payment, occurrences[entry.ID])
				if due.IsZero() {
					continue
				}
				if !match.due.IsZero() {
					conflicts[amount] = append(conflicts[amount], payment)
					special = false
					break search
				}
				match, special = occurrence{entry.ID, due}, eligible
			}
		}
		repeated[key] = match
		if !match.due.IsZero() {
			if _, exists := candidates[match]; exists || !special {
				candidates[match] = nil
			} else {
				candidates[match] = payment
			}
		}
	}
	ambiguous := map[string]*Counterparties{}
	for key, payment := range candidates {
		if ctx.Err() != nil {
			return
		}
		if payment == nil {
			continue
		}
		amount := payment.Amount.RatString()
		if len(conflicts[amount]) > 0 && ambiguous[amount] == nil {
			ambiguous[amount] = ByCounterparty(conflicts[amount])
		}
		if in.contested(byID[key.id], key.due, ambiguous) {
			continue
		}
		if occurrences[key.id] == nil {
			occurrences[key.id] = map[time.Time]*Charge{}
		}
		occurrences[key.id][key.due] = payment
		reserved[payment.ID] = true
		out.claimed[payment.ID] = true
		out.links[payment.ID] = Link{Target: key.id, Name: byID[key.id].Name, Income: in.income, Due: key.due}
	}
}
