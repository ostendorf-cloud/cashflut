// SPDX-License-Identifier: Elastic-2.0

package question

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/fault"

	"github.com/google/uuid"

	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/model"
	"github.com/ostendorf-cloud/cashflut/internal/redact"
)

const (
	maxRequests = 5
	maxCalls    = 8
	// maxAnswerTokens leaves room for a model that reasons before it answers.
	maxAnswerTokens = 2048

	// earlier is how many questions of the conversation the model gets.
	earlier = 5
)

// refusal ends a run with a code a person reads.
type refusal string

func (r refusal) Error() string { return string(r) }

// errGone ends a run whose question was deleted or given up: nothing more is read, sent or stored.
var errGone = errors.New("the question does not run any more")

// stillRuns returns errGone when the question of the run is not running. Deleting a conversation,
// leaving a household and deleting the account all remove it.
func (r *run) stillRuns(ctx context.Context, q *sqlcgen.Queries) error {
	ok, err := q.QuestionRuns(ctx, sqlcgen.QuestionRunsParams{ID: r.question.ID, UserID: r.userID})
	if err != nil {
		return fmt.Errorf("find the question: %w", err)
	}
	if !ok {
		return errGone
	}
	scope, err := q.ConversationScope(ctx, sqlcgen.ConversationScopeParams{ID: r.conversation, UserID: r.userID})
	if db.IsNoRows(err) {
		return errGone
	}
	if err != nil {
		return fmt.Errorf("read context: %w", err)
	}
	if scope.SpaceID == nil || *scope.SpaceID != *r.question.SpaceID || scope.DisclosureRevision == nil || *scope.DisclosureRevision != r.question.revision {
		return refusal(Interrupted)
	}
	d, err := q.ReadDisclosure(ctx, *r.question.SpaceID)
	if db.IsNoRows(err) {
		return refusal(Interrupted)
	}
	if err != nil {
		return fmt.Errorf("read consent: %w", err)
	}
	if !d.Enabled || d.Pending || d.DisclosureRevision == nil || *d.DisclosureRevision != r.question.revision {
		return refusal(SwitchedOff)
	}
	return nil
}

// run is the work on one question.
type run struct {
	people               []sqlcgen.ListPeopleNamesRow
	s                    *Service
	userID, conversation uuid.UUID
	question             Question
	redactor             *redact.Redactor
	categories           categories
	// spaceID is the only space used by this run.
	spaceID uuid.UUID
	values  values
	queries []Query
	// household is the household whose data a query returned, or nil.
	household *uuid.UUID
}

// answer works on a stored question and stores what came of it.
func (s *Service) answer(userID, conversation uuid.UUID, asked Question) {
	ctx, cancel := context.WithTimeout(s.base, runFor)
	defer cancel()
	r := &run{s: s, userID: userID, conversation: conversation, question: asked, values: values{}, queries: []Query{}}
	parts, err := r.loop(ctx)
	code := ""
	var refused refusal
	switch {
	case errors.Is(err, errGone):
		return
	case err == nil && parts == nil && len(r.queries) == 0:
		code = NoAnswer
	case err == nil:
	case s.base.Err() != nil:
		code = Interrupted
	case errors.As(err, &refused):
		code = string(refused)
	case ctx.Err() != nil:
		code = ModelFailed
	default:
		code = Interrupted
		s.o.Logger.ErrorContext(ctx, "ai: answering a question failed", "question_id", asked.ID, "error", err)
	}
	ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	if err := r.store(ctx, parts, code); err != nil {
		s.o.Logger.ErrorContext(ctx, "ai: storing an answer failed", "question_id", asked.ID, "error", err)
	}
}

// loop asks the model until it answers with a text that can be shown. No database transaction is
// open while the model answers.
func (r *run) loop(ctx context.Context) ([]Part, error) {
	messages, tools, err := r.prepare(ctx)
	if err != nil {
		return nil, err
	}
	calls, corrected := 0, false
	for n := range maxRequests {
		request := ai.Request{Messages: messages, Tools: tools, MaxTokens: maxAnswerTokens}
		if n == maxRequests-1 || calls >= maxCalls {
			request.Tools = nil
		}
		resp, failure := r.s.o.Models.Complete(ctx, model.Dispatch{People: r.people, User: r.userID, Space: r.spaceID, Revision: r.question.revision, Check: r.stillRuns}, request, false)
		r.s.o.Metrics.AITokens(ctx, model.Tokens(resp.Usage))
		if model.Limited(failure) {
			return nil, refusal(BudgetSpent)
		}
		if errors.Is(failure, fault.AISwitchedOff) {
			return nil, refusal(SwitchedOff)
		}
		var denied refusal
		if errors.As(failure, &denied) || errors.Is(failure, errGone) {
			return nil, failure
		}
		if len(resp.ToolCalls) > 0 && failure == nil && len(request.Tools) > 0 {
			r.s.o.Metrics.AIRequest(ctx, "queried")
			messages = append(messages, ai.Message{Role: "assistant", Content: resp.Answer, ToolCalls: resp.ToolCalls})
			for _, call := range resp.ToolCalls {
				result := noMoreCalls
				if calls < maxCalls {
					calls++
					if result, err = r.call(ctx, call); err != nil {
						return nil, err
					}
				}
				messages = append(messages, ai.Message{Role: "tool", Content: result, ToolCallID: call.ID})
			}
			continue
		}
		if failure != nil {
			r.s.o.Metrics.AIRequest(ctx, "failed")
			return nil, refusal(ModelFailed)
		}
		parts, ok := render(resp.Answer, r.values)
		if ok {
			r.s.o.Metrics.AIRequest(ctx, "answered")
			return parts, nil
		}
		r.s.o.Metrics.AIRequest(ctx, "rejected")
		if corrected {
			break
		}
		corrected = true
		messages = append(messages,
			ai.Message{Role: "assistant", Content: r.redactor.Clean(resp.Answer)},
			ai.Message{Role: "user", Content: correction})
	}
	return nil, nil
}

// prepare reads what the first request holds.
func (r *run) prepare(ctx context.Context) (messages []ai.Message, tools []ai.Tool, err error) {
	var on switches
	var before []sqlcgen.ListQuestionsRow
	err = db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		people, err := q.ListPeopleNames(ctx)
		if err != nil {
			return fmt.Errorf("list the names: %w", err)
		}
		r.people = people
		known := make([]redact.Person, len(people))
		for i, p := range people {
			known[i] = redact.Person{Name: p.Name, Email: p.Email}
		}
		r.redactor = redact.New(known)
		if on, err = readSwitches(ctx, q, r.userID); err != nil {
			return err
		}
		if err := r.stillRuns(ctx, q); err != nil {
			return err
		}
		r.spaceID = *r.question.SpaceID
		on.household = on.householdID != nil && r.spaceID == *on.householdID
		if on.household {
			r.household = on.householdID
		}
		spaces := []uuid.UUID{r.spaceID}
		if r.categories, err = readCategories(ctx, q, spaces, r.redactor); err != nil {
			return err
		}
		before, err = q.ListQuestions(ctx, sqlcgen.ListQuestionsParams{UserID: r.userID, ConversationID: r.conversation})
		if err != nil {
			return fmt.Errorf("list the earlier questions: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	labels, err := model.Encode(r.categories.labels)
	if err != nil {
		return nil, nil, err
	}
	views := "The only view is person."
	if on.household {
		views = "The only view is household."
	}
	system := instruction + "\n\nToday is " + r.s.o.Now().UTC().Format(time.DateOnly) + ". " + views + "\n\nCategories:\n" + string(labels)
	messages = []ai.Message{{Role: "system", Content: system}}

	// The earlier questions with what they queried, never their answers or results.
	var history []sqlcgen.ListQuestionsRow
	for _, row := range before {
		if row.ID == r.question.ID && row.WithholdText {
			return nil, nil, refusal(Interrupted)
		}
		if row.ID != r.question.ID && !row.WithholdText {
			history = append(history, row)
		}
	}
	for _, row := range history[max(len(history)-earlier, 0):] {
		var queries []Query
		if err := json.Unmarshal(row.Queries, &queries); err != nil {
			return nil, nil, fmt.Errorf("read the queries: %w", err)
		}
		ran := make([]arguments, len(queries))
		for i, q := range queries {
			ran[i] = r.arguments(q)
		}
		encoded, err := model.Encode(ran)
		if err != nil {
			return nil, nil, err
		}
		messages = append(messages,
			ai.Message{Role: "user", Content: r.redactor.Clean(row.Question)},
			ai.Message{Role: "assistant", Content: "Queries run for this question: " + string(encoded)})
	}
	messages = append(messages, ai.Message{Role: "user", Content: r.redactor.Clean(r.question.Question)})
	return messages, toolList(on.household), nil
}

// arguments are what an earlier query was asked, towards the model.
type arguments struct {
	Tool        string   `json:"tool"`
	View        string   `json:"view,omitempty"`
	From        string   `json:"from,omitempty"`
	To          string   `json:"to,omitempty"`
	CompareFrom string   `json:"compare_from,omitempty"`
	CompareTo   string   `json:"compare_to,omitempty"`
	Categories  []string `json:"categories,omitempty"`
	Text        string   `json:"text,omitempty"`
}

func (r *run) arguments(q Query) arguments {
	out := arguments{
		Tool: q.Tool, View: q.View, From: q.From, To: q.To, CompareFrom: q.CompareFrom, CompareTo: q.CompareTo,
		Text: r.clean(q.Text),
	}
	// Only the labels of categories the model may see now.
	seen := map[string]bool{}
	for _, id := range q.CategoryIDs {
		if label, ok := r.categories.labelOf[id]; ok && !seen[label] {
			seen[label] = true
			out.Categories = append(out.Categories, label)
		}
	}
	return out
}

// store writes the answer. A question of a deleted conversation stores nothing.
func (r *run) store(ctx context.Context, parts []Part, code string) error {
	return db.InUserTx(ctx, r.s.o.Pool, r.userID, func(q *sqlcgen.Queries) error {
		spaces, err := q.ListAISpaces(ctx, r.userID)
		if err != nil {
			return fmt.Errorf("find the spaces: %w", err)
		}
		// Without a space the person was deleted.
		if len(spaces) == 0 {
			return nil
		}
		// Marking the conversation locks the row of the household, so the household is locked first,
		// as in every change that takes both.
		if err := account.LockSpaces(ctx, q, r.userID); err != nil {
			return err
		}
		queries := r.queries
		if r.household != nil {
			on, err := readSwitches(ctx, q, r.userID)
			if err != nil {
				return err
			}
			// The person left the household meanwhile: nothing of it stays.
			if on.householdID == nil || *on.householdID != *r.household {
				parts, queries, code = nil, []Query{}, Interrupted
			}
		}
		params := sqlcgen.FinishQuestionParams{ID: r.question.ID, UserID: r.userID, State: Answered}
		if code != "" {
			params.State, params.ErrorCode, parts = Failed, &code, nil
		}
		if parts != nil {
			if params.Answer, err = model.Encode(parts); err != nil {
				return err
			}
		}
		if params.Queries, err = model.Encode(queries); err != nil {
			return err
		}
		n, err := q.FinishQuestion(ctx, params)
		if err != nil {
			return fmt.Errorf("finish the question: %w", err)
		}
		if n == 0 {
			return nil
		}
		if r.household != nil && len(queries) > 0 {
			err := q.SetConversationHousehold(ctx, sqlcgen.SetConversationHouseholdParams{
				ID: r.conversation, UserID: r.userID, HouseholdID: *r.household,
			})
			if err != nil {
				return fmt.Errorf("mark the conversation: %w", err)
			}
		}
		if err := q.TouchConversation(ctx, sqlcgen.TouchConversationParams{ID: r.conversation, UserID: r.userID}); err != nil {
			return fmt.Errorf("touch the conversation: %w", err)
		}
		return events.Tell(ctx, q, r.userID)
	})
}

// clean is what a text is towards the model. It is cut only after Clean, so that no cut number slips
// through.
func (r *run) clean(text string) string {
	runes := []rune(r.redactor.Clean(text))
	return strings.TrimSpace(string(runes[:min(len(runes), maxText)]))
}
