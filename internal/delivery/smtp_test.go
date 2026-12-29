// SPDX-License-Identifier: Elastic-2.0

package delivery

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
	"time"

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

func TestDeliveryRequiresTLS(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"tls", "starttls", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			cert := httptest.NewTLSServer(http.NotFoundHandler())
			defer cert.Close()
			roots := x509.NewCertPool()
			roots.AddCert(cert.Certificate())
			listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = listener.Close() }()
			host, port, err := net.SplitHostPort(listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			result := make(chan error, 1)
			go func() {
				conn, err := listener.Accept()
				if err == nil {
					defer func() { _ = conn.Close() }()
					deadline, _ := ctx.Deadline()
					if err = conn.SetDeadline(deadline); err == nil {
						err = receiveMail(conn, cert.TLS, mode)
					}
				}
				result <- err
			}()
			s := sender{SMTP: config.SMTP{Host: host, Port: port, TLS: "starttls", User: "test", Password: "dummy", From: &mail.Address{Address: "sender@example.com"}}}
			if mode == "tls" {
				s.TLS = mode
			}
			err = s.deliver(ctx, "person@example.com", "test link\r\n", roots)
			if mode == "unavailable" {
				if !errors.Is(err, errDelivery) {
					t.Fatal("expected refusal without TLS")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if err := <-result; err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Only the greeting and the request to upgrade may arrive in clear text.
func receiveMail(conn net.Conn, cfg *tls.Config, mode string) error {
	if mode == "tls" {
		conn = tls.Server(conn, cfg)
	}
	peer := textproto.NewConn(conn)
	exchange := func(reply, command string) error {
		if err := peer.PrintfLine("%s", reply); err != nil {
			return err
		}
		line, err := peer.ReadLine()
		if err != nil {
			return err
		}
		if !strings.HasPrefix(line, command) {
			return errors.New("unexpected SMTP command")
		}
		return nil
	}
	if err := exchange("220 ready", "EHLO "); err != nil {
		return err
	}
	if mode != "tls" {
		if mode == "unavailable" {
			if err := exchange("250 localhost", "STARTTLS"); err != nil {
				return err
			}
			if err := exchange("502 unavailable", ""); !errors.Is(err, io.EOF) {
				return errors.New("client continued without TLS")
			}
			return nil
		}
		if err := exchange("250-localhost\r\n250 STARTTLS", "STARTTLS"); err != nil {
			return err
		}
		if err := peer.PrintfLine("220 ready"); err != nil {
			return err
		}
		peer = textproto.NewConn(tls.Server(conn, cfg))
		line, err := peer.ReadLine()
		if err != nil || !strings.HasPrefix(line, "EHLO ") {
			return errors.New("missing secure greeting")
		}
	}
	for _, step := range [][2]string{{"250-localhost\r\n250 AUTH PLAIN", "AUTH PLAIN "}, {"235 ok", "MAIL FROM:"}, {"250 ok", "RCPT TO:"}, {"250 ok", "DATA"}, {"354 send", "test link"}, {"250 ok", "QUIT"}} {
		if err := exchange(step[0], step[1]); err != nil {
			return err
		}
		if step[1] == "test link" {
			if line, err := peer.ReadLine(); err != nil || line != "." {
				return errors.New("missing message end")
			}
		}
	}
	return peer.PrintfLine("221 bye")
}
