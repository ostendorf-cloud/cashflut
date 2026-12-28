// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"net/url"
	"strconv"
	"strings"

	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// The limits of the tokens of a day.
const (
	minDailyTokens = 10_000
	maxDailyTokens = 1_000_000_000
)

// AI is the model of the operator.
type AI struct {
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
	address, model, budget := r.value("AI_URL"), r.value("AI_MODEL"), r.value("AI_DAILY_TOKENS")
	token := r.optionalSecret("AI_TOKEN")
	if address == "" && model == "" && budget == "" {
		// A token alone switches nothing on.
		return AI{}
	}
	var missing []string
	for _, s := range []struct{ name, value string }{{"AI_URL", address}, {"AI_MODEL", model}, {"AI_DAILY_TOKENS", budget}} {
		if s.value == "" {
			missing = append(missing, Prefix+s.name)
		}
	}
	if len(missing) > 0 {
		r.fail("AI_URL", "AI needs an address, a model and a budget: set %s", strings.Join(missing, " and "))
		return AI{}
	}
	// Plain HTTP is allowed, because only the operator sets the address.
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(address, "#") {
		r.fail("AI_URL", "want an address such as https://ai.example.com/v1")
	}
	tokens, err := strconv.ParseInt(budget, 10, 64)
	if err != nil || tokens < minDailyTokens || tokens > maxDailyTokens {
		r.fail("AI_DAILY_TOKENS", "want a whole number from %d to %d", minDailyTokens, maxDailyTokens)
	}
	return AI{
		URL: strings.TrimRight(address, "/"), Model: model,
		ReasoningEffort: r.value("AI_REASONING_EFFORT"), DailyTokens: tokens, Token: token,
	}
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
