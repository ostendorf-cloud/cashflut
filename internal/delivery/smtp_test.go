// SPDX-License-Identifier: Elastic-2.0

package delivery

import (
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/cashflut/internal/config"
)

func TestAccountMail(t *testing.T) {
	t.Parallel()
	c := New(t.Context(), config.SMTP{Host: "smtp.example.com"}, "https://app.example.com", slog.Default())
	release := make(chan struct{})
	defer close(release)
	for range 8 {
		if !c.Submit(func(ctx context.Context) {
			select {
			case <-release:
			case <-ctx.Done():
			}
		}) {
			t.Fatal("early refusal")
		}
	}
	if c.Submit(func(context.Context) { t.Error("ran refused job") }) {
		t.Fatal("queue is unbounded")
	}
	s, ok := c.Mail.(sender)
	if !ok {
		t.Fatal("missing sender")
	}
	for purpose, path := range map[accounts.MailPurpose]string{accounts.DeletionConfirmation: "delete", accounts.Confirmation: "verify"} {
		body := s.content(accounts.Message{Purpose: purpose, Token: "sample"})
		if !strings.HasSuffix(body, "https://app.example.com/en-US/account/"+path+"#sample") {
			t.Fatal("missing link")
		}
	}
	if strings.Contains(s.content(accounts.Message{Purpose: accounts.DeletionCompleted, Token: "sample"}), "sample") {
		t.Fatal("completion includes a link")
	}
}
