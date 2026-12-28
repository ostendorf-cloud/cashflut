// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// The limits of the tokens of a day.
const (
	minDailyTokens = 10_000
	maxDailyTokens = 1_000_000_000
)

// AI holds the installation model and space policy.
type AI struct {
	AllowOwn           bool
	OperatorSubjects   []string
	SubjectDailyTokens *int64
	// URL is the address before /chat/completions.
	URL             string
	Model           string
	ReasoningEffort string
	// DailyTokens is the budget of a day for the whole installation.
	DailyTokens int64
	// Token may be empty: many servers have none.
	Token secret.String
}

// Enabled reports whether a model is configured.
func (a AI) Enabled() bool { return a.URL != "" }

// ai reads the settings of the model. Address, model and budget all empty means that AI is off. No
// error holds the address or the token.
func (r *reader) ai() AI {
	policy := r.modelPolicy()
	address, model, budget := r.value("AI_URL"), r.value("AI_MODEL"), r.value("AI_DAILY_TOKENS")
	token := r.optionalSecret("AI_TOKEN")
	if address == "" && model == "" && budget == "" {
		// A token alone switches nothing on.
		return policy
	}
	var missing []string
	for _, s := range []struct{ name, value string }{{"AI_URL", address}, {"AI_MODEL", model}, {"AI_DAILY_TOKENS", budget}} {
		if s.value == "" {
			missing = append(missing, Prefix+s.name)
		}
	}
	if len(missing) > 0 {
		r.fail("AI_URL", "AI needs an address, a model and a budget: set %s", strings.Join(missing, " and "))
		return policy
	}
	// ai-go restricts HTTP to private and loopback addresses.
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(address, "#") {
		r.fail("AI_URL", "want an address such as https://ai.example.com/v1")
	}
	tokens, err := strconv.ParseInt(budget, 10, 64)
	if err != nil || tokens < minDailyTokens || tokens > maxDailyTokens {
		r.fail("AI_DAILY_TOKENS", "want a whole number from %d to %d", minDailyTokens, maxDailyTokens)
	}
	policy.URL, policy.Model = strings.TrimRight(address, "/"), model
	policy.ReasoningEffort = r.value("AI_REASONING_EFFORT")
	switch policy.ReasoningEffort {
	case "", "none", "minimal", "low", "medium", "high", "xhigh", "max":
	default:
		r.fail("AI_REASONING_EFFORT", "leave empty or use none, minimal, low, medium, high, xhigh or max")
	}
	policy.DailyTokens, policy.Token = tokens, token
	return policy
}

// OperatorConfig translates installation settings for ai-go. An omitted key
// lets local servers accept a request without an Authorization header.
func (a AI) OperatorConfig() ai.Config {
	if !a.Enabled() {
		return ai.Config{}
	}
	operator := &ai.Credentials{
		Model: ai.Model{Provider: ai.OpenAI, Endpoint: a.URL, Name: a.Model},
	}
	if a.Token != "" {
		operator.Key = ai.NewSecret(a.Token.Reveal())
	}
	return ai.Config{Operator: operator, OperatorReasoningEffort: a.ReasoningEffort, AllowLocalOperator: true}
}

func (r *reader) modelPolicy() AI {
	a := AI{AllowOwn: true}
	switch r.value("AI_ALLOW_OWN") {
	case "", "true":
	case "false":
		a.AllowOwn = false
	default:
		r.fail("AI_ALLOW_OWN", "want true or false")
	}
	if raw := r.value("AI_OPERATOR_SUBJECTS"); raw != "" {
		for part := range strings.SplitSeq(raw, ",") {
			id, err := uuid.Parse(part)
			if err != nil || len(part) != 36 || id == uuid.Nil {
				r.fail("AI_OPERATOR_SUBJECTS", "want comma-separated space UUIDs")
				break
			}
			a.OperatorSubjects = append(a.OperatorSubjects, id.String())
		}
	}
	if raw := r.value("AI_SUBJECT_DAILY_TOKENS"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			r.fail("AI_SUBJECT_DAILY_TOKENS", "want a nonnegative whole number")
		} else {
			a.SubjectDailyTokens = &n
		}
	}
	return a
}

// Admission uses one ledger for both features. An unset own limit would
// bypass accounting in ai-go, so count up to the capacity of the ledger.
func (a AI) Admission(store ai.BudgetStore, sorting bool) ai.Admission {
	limit := a.DailyTokens
	if sorting {
		limit /= 2
	}
	own := int64(math.MaxInt64)
	return ai.Admission{Store: store, OperatorSubjects: a.OperatorSubjects, InstallationLimit: &limit, OperatorLimit: a.SubjectDailyTokens, OwnLimit: &own}
}
