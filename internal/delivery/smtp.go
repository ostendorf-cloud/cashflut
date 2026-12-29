// SPDX-License-Identifier: Elastic-2.0

// Package delivery sends account mail over authenticated TLS connections.
package delivery

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/ostendorf-cloud/accounts-go"

	"github.com/ostendorf-cloud/cashflut/internal/config"
)

type sender struct {
	config.SMTP
	origin string
	logger *slog.Logger
}

// New bounds both the number of outstanding deliveries and their duration.
func New(parent context.Context, c config.SMTP, origin string, logger *slog.Logger) *accounts.MailConfig {
	if c.Host == "" {
		return nil
	}
	slots := make(chan struct{}, 8)
	return &accounts.MailConfig{Mail: sender{c, origin, logger}, Submit: func(run func(context.Context)) bool {
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				ctx, cancel := context.WithTimeout(parent, 20*time.Second)
				defer cancel()
				run(ctx)
			}()
			return true
		default:
			logger.Warn("account mail queue full")
			return false
		}
	}}
}

func (s sender) content(m accounts.Message) string {
	switch m.Purpose {
	case accounts.Confirmation:
		return "Confirm your address. This link is valid for 24 hours.\r\nBestätige deine Adresse. Der Link gilt 24 Stunden.\r\n" + s.origin + "/en-US/account/verify#" + m.Token
	case accounts.DeletionConfirmation:
		return "Review and confirm account deletion within 30 minutes.\r\nPrüfe und bestätige die Kontolöschung innerhalb von 30 Minuten.\r\n" + s.origin + "/en-US/account/delete#" + m.Token
	case accounts.DeletionCompleted:
		return "We deleted your account.\r\nWir haben dein Konto gelöscht."
	case accounts.InvitationMail, accounts.InvitationConfirmation, accounts.PasswordReset, accounts.EmailSignIn, accounts.NewSignIn:
		return ""
	}
	return ""
}

var errDelivery = errors.New("account mail delivery failed")

func (s sender) Send(ctx context.Context, m accounts.Message) error {
	body := s.content(m)
	if body == "" {
		return nil
	}
	recipient, err := mail.ParseAddress(m.Recipient)
	if err != nil || recipient.Address != m.Recipient || strings.ContainsAny(m.Recipient, "\r\n") {
		return errDelivery
	}
	data := fmt.Sprintf("From: %s\r\nTo: %s\r\nDate: %s\r\nSubject: Cashflut account / Cashflut-Konto\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", s.From.String(), recipient.String(), time.Now().Format(time.RFC1123Z), body)
	if err := s.deliver(ctx, recipient.Address, data, nil); err != nil {
		s.logger.WarnContext(ctx, "account mail delivery failed")
		return errDelivery
	}
	return nil
}

func (s sender) deliver(ctx context.Context, to, data string, roots *x509.CertPool) error {
	raw, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, s.Port))
	if err != nil {
		return errDelivery
	}
	defer func() { _ = raw.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	cfg := &tls.Config{RootCAs: roots, ServerName: s.Host, MinVersion: tls.VersionTLS12}
	conn := raw
	if s.TLS == "tls" {
		conn = tls.Client(raw, cfg)
	}
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return errDelivery
	}
	if s.TLS != "tls" && client.StartTLS(cfg) != nil {
		return errDelivery
	}
	if s.User != "" && client.Auth(smtp.PlainAuth("", s.User, s.Password.Reveal(), s.Host)) != nil {
		return errDelivery
	}
	if client.Mail(s.From.Address) != nil || client.Rcpt(to) != nil {
		return errDelivery
	}
	w, err := client.Data()
	if err != nil {
		return errDelivery
	}
	if _, err = w.Write([]byte(data)); err != nil || w.Close() != nil {
		return errDelivery
	}
	_ = client.Quit()
	return nil
}
