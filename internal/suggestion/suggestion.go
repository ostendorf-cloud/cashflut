// SPDX-License-Identifier: Elastic-2.0

// Package suggestion lets the model of each space suggest a category for the transactions that no
// rule and no transfer sorted. A suggestion counts nowhere until a person sets it.
//
// No log line and no error of this package holds a text, a name, an amount or an answer: a line
// names only the kind of failure.
package suggestion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/fault"
	"github.com/ostendorf-cloud/cashflut/internal/metrics"
	"github.com/ostendorf-cloud/cashflut/internal/model"
)

const (
	// interval is how often Run looks for transactions.
	interval = 30 * time.Second
	// announceEvery limits the events of a long run: each makes the open pages read everything again.
	announceEvery = 30 * time.Second
	// lease is longer than a request may take, so two processes never ask for one space at once.
	lease = 4 * time.Minute
	// pause is how long a space waits after a failed request.
	pause = 5 * time.Minute
	// skipFor is how long a transaction of a failed request is left out, so that it does not block
	// the others.
	skipFor = time.Hour
	// settleTimeout is what the write after a request may take, also while the server stops.
	settleTimeout = 5 * time.Second
)

// Options are the inputs of a Service.
type Options struct {
	Pool   *pgxpool.Pool
	Models *model.Service
	// Allowed reports whether a person with this address may still use the installation. Nil allows
	// everybody.
	Allowed func(email string) bool
	// Metrics counts the requests. Nil counts nothing.
	Metrics *metrics.Metrics
	// Logger is slog.Default() when nil.
	Logger *slog.Logger
	// Now is the clock, time.Now when nil.
	Now func() time.Time
}

// Service keeps the switches of the spaces and asks the model.
type Service struct {
	o Options

	mu          sync.Mutex
	pausedUntil map[uuid.UUID]time.Time
	// skipped holds until when a transaction is left out.
	skipped map[uuid.UUID]time.Time
}

// New returns a service.
func New(o Options) *Service {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Service{o: o, pausedUntil: map[uuid.UUID]time.Time{}, skipped: map[uuid.UUID]time.Time{}}
}

func (s *Service) available() bool { return s.o.Models != nil }

func lockSpace(ctx context.Context, q *sqlcgen.Queries, id uuid.UUID) error {
	_, err := q.LockSpace(ctx, id)
	if db.IsNoRows(err) {
		return fault.NotFound
	}
	if err != nil {
		return fmt.Errorf("lock the space: %w", err)
	}
	return nil
}

// Dismiss removes a suggestion. The model is not asked for the transaction again.
func (s *Service) Dismiss(ctx context.Context, userID, id uuid.UUID) error {
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		spaceID, err := q.GetTransactionSpace(ctx, sqlcgen.GetTransactionSpaceParams{ID: id, UserID: userID})
		if db.IsNoRows(err) {
			return fault.NotFound
		}
		if err != nil {
			return fmt.Errorf("find the transaction: %w", err)
		}
		if err := lockSpace(ctx, q, spaceID); err != nil {
			return err
		}
		n, err := q.DismissSuggestion(ctx, sqlcgen.DismissSuggestionParams{ID: id, SpaceID: spaceID})
		if err != nil {
			return fmt.Errorf("dismiss the suggestion: %w", err)
		}
		if n == 0 {
			return fault.NotFound
		}
		return events.Announce(ctx, q, userID)
	})
}

// Run asks for what is due at once and then every 30 seconds, until ctx ends. It returns at once
// while no model is set up.
func (s *Service) Run(ctx context.Context) {
	if !s.available() {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Sweep(ctx); err != nil && ctx.Err() == nil {
			s.o.Logger.ErrorContext(ctx, "ai: asking for suggestions failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// member is a space and the person as whom it is worked on.
type member struct{ space, user uuid.UUID }

// switchedOn returns the spaces that are on, each with its first member who is still allowed.
func (s *Service) switchedOn(ctx context.Context) (out []member, err error) {
	err = db.InTx(ctx, s.o.Pool, func(q *sqlcgen.Queries) error {
		rows, err := q.ListAIMembers(ctx)
		if err != nil {
			return fmt.Errorf("list the spaces: %w", err)
		}
		for _, row := range rows {
			if len(out) > 0 && out[len(out)-1].space == row.SpaceID {
				continue
			}
			if s.o.Allowed != nil {
				email, err := q.GetUserEmail(ctx, row.UserID)
				if db.IsNoRows(err) {
					continue
				}
				if err != nil {
					return fmt.Errorf("find the person: %w", err)
				}
				if !s.o.Allowed(email) {
					continue
				}
			}
			out = append(out, member{space: row.SpaceID, user: row.UserID})
		}
		return nil
	})
	return out, err
}

// Sweep takes the switched-on spaces in turn, one transaction each, while any space can continue.
func (s *Service) Sweep(ctx context.Context) error {
	if !s.available() {
		return nil
	}
	spaces, err := s.switchedOn(ctx)
	if err != nil {
		return err
	}
	runs := map[uuid.UUID]uuid.UUID{}
	changed, announced := map[uuid.UUID]uuid.UUID{}, s.o.Now()
	announce := func() {
		announced = s.o.Now()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
		defer cancel()
		for _, user := range changed {
			err := db.InUserTx(ctx, s.o.Pool, user, func(q *sqlcgen.Queries) error { return events.Announce(ctx, q, user) })
			if err != nil {
				s.o.Logger.WarnContext(ctx, "ai: announcing the suggestions failed")
			}
		}
		clear(changed)
	}
	defer announce()
	for len(spaces) > 0 {
		var left []member
		for _, m := range spaces {
			if ctx.Err() != nil {
				return nil
			}
			if _, ok := runs[m.space]; !ok {
				runs[m.space], err = uuid.NewV7()
				if err != nil {
					return fmt.Errorf("create sorting run: %w", err)
				}
			}
			step, err := s.once(ctx, m.user, m.space, runs[m.space])
			if err != nil {
				return err
			}
			switch step {
			case Asked:
				changed[m.space] = m.user
				left = append(left, m)
			case Idle, Spent, Failed:
				// Leave this space out of the next round.
			}
			if s.o.Now().Sub(announced) >= announceEvery {
				announce()
			}
		}
		spaces = left
	}
	return nil
}

// Step says what Once did.
type Step int

// The steps.
const (
	// Idle means that there is nothing to ask for the space now.
	Idle Step = iota
	// Asked means that the model answered about one transaction.
	Asked
	// Spent means that the budget of the day has no room for the request.
	Spent
	// Failed means that the request failed, or that one failed a short time ago.
	Failed
)

var errIdle = errors.New("nothing to ask")

// question is one prepared request.
type question struct {
	people       []sqlcgen.ListPeopleNamesRow
	name, iban   string
	intermediary bool
	request      ai.Request
	// labels maps what the model may answer to the category.
	labels      map[string]uuid.UUID
	transaction uuid.UUID
	readAt      time.Time
	revision    uuid.UUID
	run         uuid.UUID
	sent        bool
	skipped     []uuid.UUID
	group       []sqlcgen.RecipientPageRow
	params      sqlcgen.RecipientPageParams
	safe        bool
}

// Once asks the model about one transaction of a space, as a member of it. No database transaction
// is open while the model answers.
func (s *Service) Once(ctx context.Context, userID, spaceID uuid.UUID) (Step, error) {
	run, err := uuid.NewV7()
	if err != nil {
		return Idle, fmt.Errorf("create sorting run: %w", err)
	}
	return s.once(ctx, userID, spaceID, run)
}

func (s *Service) once(ctx context.Context, userID, spaceID, run uuid.UUID) (Step, error) {
	if !s.available() {
		return Idle, nil
	}
	if s.paused(spaceID) {
		return Failed, nil
	}
	q, err := s.prepare(ctx, userID, spaceID)
	switch {
	case errors.Is(err, errIdle):
		return Idle, nil
	case err != nil:
		return Idle, fmt.Errorf("prepare a sorting request: %w", err)
	}
	q.run = run
	d := model.Dispatch{People: q.people, Reserved: func() { q.sent = true }, User: userID, Space: spaceID, Revision: q.revision, Check: func(ctx context.Context, queries *sqlcgen.Queries) error {
		ok, err := queries.CurrentSuggestionInput(ctx, sqlcgen.CurrentSuggestionInputParams{ID: q.transaction, SpaceID: spaceID, ReadAt: q.readAt})
		if err != nil {
			return fmt.Errorf("check input: %w", err)
		}
		if !ok {
			return errIdle
		}
		return nil
	}}
	resp, failure := s.o.Models.Complete(ctx, d, q.request, true)
	if err := s.settle(ctx, userID, spaceID, q, resp, failure); err != nil {
		return Idle, fmt.Errorf("store sorting answer: %w", err)
	}
	if model.Limited(failure) {
		return Spent, nil
	}
	if errors.Is(failure, errIdle) || errors.Is(failure, fault.AISwitchedOff) {
		return Idle, nil
	}
	if failure != nil {
		return Failed, nil
	}
	return Asked, nil
}

// prepare takes the lease of the space, finds the next candidate, builds the request and reads
// its disclosure. It changes nothing when there is nothing to ask.
func (s *Service) prepare(ctx context.Context, userID, spaceID uuid.UUID) (out question, err error) {
	err = db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if err := lockSpace(ctx, q, spaceID); errors.Is(err, fault.NotFound) {
			return errIdle
		} else if err != nil {
			return err
		}
		now := s.o.Now().UTC()
		n, err := q.LeaseAISpace(ctx, sqlcgen.LeaseAISpaceParams{SpaceID: spaceID, Now: now, LeasedUntil: now.Add(lease)})
		if err != nil {
			return fmt.Errorf("take the lease: %w", err)
		}
		if n == 0 {
			return errIdle
		}
		skipped := s.skippedNow()
		next := func() (sqlcgen.NextUnaskedTransactionRow, error) {
			row, err := q.NextUnaskedTransaction(ctx, sqlcgen.NextUnaskedTransactionParams{SpaceID: spaceID, Skipped: skipped})
			if db.IsNoRows(err) {
				return row, errIdle
			}
			if err != nil {
				return row, fmt.Errorf("find a transaction: %w", err)
			}
			return row, nil
		}
		if _, err := next(); err != nil {
			return err
		}
		// The bank sync stores its rows before it sorts them: the model gets nothing a rule sorts.
		if err := category.Sort(ctx, q, spaceID); err != nil {
			return err
		}
		row, err := next()
		if err != nil {
			return err
		}
		if out, err = s.question(ctx, q, spaceID, row); err != nil {
			return err
		}
		d, err := q.ReadDisclosure(ctx, spaceID)
		if err != nil {
			return fmt.Errorf("read consent: %w", err)
		}
		if d.Pending || d.DisclosureRevision == nil {
			return errIdle
		}
		out.revision = *d.DisclosureRevision
		out.params = sqlcgen.RecipientPageParams{SpaceID: spaceID, Representative: row.ID, ReadAt: row.UpdatedAt}
		out.skipped = skipped
		out.group, err = recipient(ctx, q, out.params)
		if err != nil {
			return err
		}
		out.safe = d.AutoApply && !d.AutomationPending && strings.TrimSpace(row.CounterpartyName+row.CounterpartyIban) != ""
		out.intermediary = Intermediary(row.CounterpartyName)
		out.safe = out.safe && !out.intermediary
		return nil
	})
	return out, err
}

// Intermediary identifies recipients whose payments must be reviewed separately.
func Intermediary(recipient string) bool {
	name := strings.ToLower(recipient)
	for _, processor := range []string{"paypal", "klarna", "stripe", "sumup", "adyen", "amazon pay", "google pay", "apple pay", "mollie"} {
		if strings.Contains(name, processor) {
			return true
		}
	}
	return false
}

// settle counts what the request used, ends the lease and stores the answer.
func (s *Service) settle(ctx context.Context, userID, spaceID uuid.UUID, asked question, resp ai.Result, failure error) error {
	var suggested *uuid.UUID
	var raw *int16
	var answer struct {
		Category   string `json:"category"`
		Confidence *int16 `json:"confidence"`
		Name       string `json:"name"`
		Kind       string `json:"kind"`
		Parent     string `json:"parent"`
		Rule       bool   `json:"rule"`
	}
	if failure != nil {
		if !model.Limited(failure) && !errors.Is(failure, errIdle) && !errors.Is(failure, fault.AISwitchedOff) {
			s.fail(spaceID, asked.group)
			s.o.Logger.WarnContext(ctx, "ai: the request to the model failed", "kind", "failed")
		}
	} else {
		if json.Unmarshal([]byte(resp.Answer), &answer) != nil {
			answer.Category = ""
		} else {
			if id, ok := asked.labels[answer.Category]; ok {
				suggested = &id
				raw = answer.Confidence
			}
		}
	}
	outcome := "none"
	if failure != nil {
		outcome = "failed"
	}
	if asked.sent {
		defer func() { s.o.Metrics.AIRequest(ctx, outcome) }()
		s.o.Metrics.AITokens(ctx, model.Tokens(resp.Usage))
	}

	// The write also runs while the server stops: the request is paid for.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	return db.InUserTx(ctx, s.o.Pool, userID, func(q *sqlcgen.Queries) error {
		if err := lockSpace(ctx, q, spaceID); errors.Is(err, fault.NotFound) {
			// The space ended or the person left it while the model answered.
			return nil
		} else if err != nil {
			return err
		}
		if err := q.EndModelLease(ctx, sqlcgen.EndModelLeaseParams{SpaceID: spaceID, Revision: asked.revision}); err != nil {
			return fmt.Errorf("end model lease: %w", err)
		}
		if failure != nil {
			return nil
		}
		d, err := q.ReadDisclosure(ctx, spaceID)
		if err != nil {
			return fmt.Errorf("read disclosure: %w", err)
		}
		if d.Pending || d.DisclosureRevision == nil || *d.DisclosureRevision != asked.revision {
			return nil
		}
		if !d.Enabled {
			return nil
		}
		current, err := recipient(ctx, q, asked.params)
		if err != nil {
			return err
		}
		if len(current) == 0 || !slices.Equal(current, asked.group) {
			return nil
		}
		if suggested != nil || answer.Category == none {
			row, err := q.NextUnaskedTransaction(ctx, sqlcgen.NextUnaskedTransactionParams{SpaceID: spaceID, Skipped: asked.skipped})
			if db.IsNoRows(err) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("check labels: %w", err)
			}
			check, err := s.question(ctx, q, spaceID, row)
			if err != nil {
				return err
			}
			if !maps.Equal(check.labels, asked.labels) {
				return nil
			}
		}
		args := sqlcgen.ApplyAnswerParams{SpaceID: spaceID, RunID: asked.run, Candidate: suggested}
		safe := asked.safe && d.AutoApply && !d.AutomationPending
		var rest []uuid.UUID
		for _, r := range current {
			if !r.Compatible || (asked.intermediary && r.ID != asked.transaction) {
				safe = false
				rest = append(rest, r.ID)
			} else {
				args.Ids = append(args.Ids, r.ID)
			}
		}
		if suggested != nil && raw != nil && *raw >= 0 && *raw <= 100 {
			counts, err := q.SortingEvidence(ctx, sqlcgen.SortingEvidenceParams{SpaceID: spaceID, Representative: asked.transaction, Candidate: *suggested, RunID: asked.run})
			if err != nil {
				return fmt.Errorf("read scoring evidence: %w", err)
			}
			score, ok := (evidence{counts.Manual, counts.Matching, counts.Automatic, counts.Corrected}).adjusted(int(*raw))
			if ok && score >= 0 && score <= 100 {
				adjusted := int16(score)
				args.Score, args.Raw = &adjusted, raw
				args.Automatic = safe && adjusted >= d.AutoApplyThreshold
			}
		}
		if answer.Rule && suggested != nil && len(args.Ids) >= 2 && len(rest) == 0 && !asked.intermediary {
			in := category.RuleInput{CategoryID: *suggested, Priority: 100, Direction: new(direction(current))}
			if asked.iban != "" {
				in.CounterpartyIBAN = &asked.iban
			} else {
				in.Counterparty = &asked.name
			}
			args.ProposalID, err = (category.Proposal{Rule: &in}).Propose(ctx, q, spaceID, suggested)
		} else if answer.Category == none && !answer.Rule && answer.Name != "" {
			var parent *uuid.UUID
			if id, ok := asked.labels[answer.Parent]; ok {
				parent = &id
			}
			if answer.Parent == "" || parent != nil {
				args.ProposalID, err = (category.Proposal{Name: answer.Name, Kind: answer.Kind}).Propose(ctx, q, spaceID, parent)
			}
		}
		if err != nil {
			return err
		}
		n, err := q.ApplyAnswer(ctx, args)
		if err != nil {
			return fmt.Errorf("store answer: %w", err)
		}
		if n != int64(len(args.Ids)) {
			return fault.PreviewChanged
		}
		if len(rest) > 0 {
			if _, err = q.ApplyAnswer(ctx, sqlcgen.ApplyAnswerParams{SpaceID: spaceID, Ids: rest}); err != nil {
				return fmt.Errorf("mark mixed group: %w", err)
			}
		}
		if args.Automatic {
			outcome = "applied"
		} else if suggested != nil {
			outcome = "suggested"
		}
		return nil
	})
}

func (s *Service) paused(space uuid.UUID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.o.Now().Before(s.pausedUntil[space])
}

func (s *Service) fail(space uuid.UUID, group []sqlcgen.RecipientPageRow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pausedUntil[space] = s.o.Now().Add(pause)
	until := s.o.Now().Add(skipFor)
	for _, row := range group {
		s.skipped[row.ID] = until
	}
}

// skippedNow returns the transactions to leave out and forgets those that are due again.
func (s *Service) skippedNow() []uuid.UUID {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.o.Now()
	for id, until := range s.pausedUntil {
		if !now.Before(until) {
			delete(s.pausedUntil, id)
		}
	}
	out := []uuid.UUID{}
	for id, until := range s.skipped {
		if now.Before(until) {
			out = append(out, id)
		} else {
			delete(s.skipped, id)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return out
}

// direction is the one every booking of the group has. A mixed group and one with a zero amount
// have none.
func direction(group []sqlcgen.RecipientPageRow) string {
	for _, r := range group {
		if r.Sign != group[0].Sign {
			return category.DirectionBoth
		}
	}
	switch {
	case len(group) > 0 && group[0].Sign < 0:
		return category.DirectionCost
	case len(group) > 0 && group[0].Sign > 0:
		return category.DirectionIncome
	}
	return category.DirectionBoth
}

func recipient(ctx context.Context, q *sqlcgen.Queries, p sqlcgen.RecipientPageParams) ([]sqlcgen.RecipientPageRow, error) {
	var rows []sqlcgen.RecipientPageRow
	for {
		page, err := q.RecipientPage(ctx, p)
		if err != nil {
			return nil, fmt.Errorf("read recipient: %w", err)
		}
		rows = append(rows, page...)
		if len(page) < 500 {
			return rows, nil
		}
		p.AfterID = page[len(page)-1].ID
	}
}
