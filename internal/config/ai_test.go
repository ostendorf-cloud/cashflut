// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ai "github.com/ostendorf-cloud/ai-go"

	"github.com/ostendorf-cloud/cashflut/internal/config"
)

func TestAISettings(t *testing.T) {
	t.Parallel()
	const token = "example-secret-token"
	on := func(change map[string]string) map[string]string {
		values := map[string]string{
			"CASHFLUT_AI_URL": "http://ai.example.com:11434/v1/", "CASHFLUT_AI_MODEL": "example-model",
			"CASHFLUT_AI_DAILY_TOKENS": "200000", "CASHFLUT_AI_TOKEN": token,
		}
		for k, v := range change {
			values[k] = v
		}
		return values
	}
	for name, change := range map[string]map[string]string{"off": nil, "effort alone": {"CASHFLUT_AI_REASONING_EFFORT": "none"}, "a token alone": {"CASHFLUT_AI_TOKEN": token}} {
		if s, err := config.LoadService(environment(change)); err != nil || s.AI.Enabled() || s.AI.Token != "" {
			t.Errorf("%s: %+v, %v", name, s.AI, err)
		}
	}
	s, err := config.LoadService(environment(on(nil)))
	if err != nil || !s.AI.Enabled() || s.AI.URL != "http://ai.example.com:11434/v1" || s.AI.Model != "example-model" || s.AI.ReasoningEffort != "" || s.AI.DailyTokens != 200000 || s.AI.Token.Reveal() != token {
		t.Errorf("on: %+v, %v", s.AI, err)
	}
	if s, err := config.LoadService(environment(on(map[string]string{"CASHFLUT_AI_TOKEN": ""}))); err != nil || !s.AI.Enabled() {
		t.Errorf("without a token: %v", err)
	}
	for _, effort := range []string{"", "none", "high"} {
		t.Run("effort "+effort, func(t *testing.T) {
			s, err := config.LoadService(environment(on(map[string]string{"CASHFLUT_AI_REASONING_EFFORT": effort})))
			if err != nil || !s.AI.Enabled() || s.AI.ReasoningEffort != effort {
				t.Errorf("effort %q: %v", s.AI.ReasoningEffort, err)
			}
		})
	}
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err = config.LoadService(environment(on(map[string]string{"CASHFLUT_AI_TOKEN": "", "CASHFLUT_AI_TOKEN_FILE": file})))
	if err != nil || s.AI.Token.Reveal() != token {
		t.Errorf("a token from a file: %v", err)
	}
	for want, change := range map[string]map[string]string{
		"set CASHFLUT_AI_URL":          {"CASHFLUT_AI_URL": ""},
		"set CASHFLUT_AI_MODEL":        {"CASHFLUT_AI_MODEL": ""},
		"set CASHFLUT_AI_DAILY_TOKENS": {"CASHFLUT_AI_DAILY_TOKENS": ""},
		"CASHFLUT_AI_DAILY_TOKENS":     {"CASHFLUT_AI_DAILY_TOKENS": "0"},
		"want a whole number":          {"CASHFLUT_AI_DAILY_TOKENS": "9999"},
		"from 10000 to 1000000000":     {"CASHFLUT_AI_DAILY_TOKENS": "1000000001"},
		"CASHFLUT_AI_URL: want":        {"CASHFLUT_AI_URL": "ftp://ai.example.com"},
		"an address such as":           {"CASHFLUT_AI_URL": "https://user:" + token + "@ai.example.com/v1"},
		"such as https":                {"CASHFLUT_AI_URL": "https://ai.example.com/v1?key=" + token},
		"https://ai.example.com/v1":    {"CASHFLUT_AI_URL": "https://ai.example.com/v1#x"},
		"CASHFLUT_AI_URL":              {"CASHFLUT_AI_URL": "/v1"},
	} {
		_, err := config.LoadService(environment(on(change)))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), token) {
			t.Errorf("%s: %v", want, err)
		}
	}
}

func TestOperatorConfig(t *testing.T) {
	t.Parallel()
	for name, settings := range map[string]config.AI{
		"off":    {},
		"local":  {URL: "http://127.0.0.1:11434/v1", Model: "local", ReasoningEffort: "none"},
		"hosted": {URL: "https://ai.example.com/v1", Model: "hosted", Token: "example", ReasoningEffort: "high"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := settings.OperatorConfig()
			if cfg.AllowLocalOwn || cfg.OperatorReasoningEffort != settings.ReasoningEffort {
				t.Fatal("unexpected local access or reasoning setting")
			}
			service, err := ai.New(cfg, nil, ai.Secret{})
			if err != nil {
				t.Fatal(err)
			}
			choice, err := service.Resolve(t.Context(), "space")
			if !settings.Enabled() {
				if !errors.Is(err, ai.ErrNoModel) {
					t.Fatalf("disabled operator: %v", err)
				}
				return
			}
			want := ai.Model{Provider: ai.OpenAI, Endpoint: settings.URL, Name: settings.Model}
			if err != nil || choice.Source != ai.Operator || choice.Model != want {
				t.Fatalf("operator selection failed: %v", err)
			}
		})
	}
}
