// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"net/mail"
	"strconv"
	"strings"

	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// SMTP configures delivery of account messages. An empty host disables mail.
type SMTP struct {
	Host, Port, User, TLS string
	Password              secret.String
	From                  *mail.Address
}

func (r *reader) smtp(origin string) SMTP {
	c := SMTP{Host: r.value("SMTP_HOST"), Port: r.value("SMTP_PORT"), User: r.value("SMTP_USER"), Password: r.optionalSecret("SMTP_PASSWORD"), TLS: r.value("SMTP_TLS")}
	from := r.value("SMTP_FROM")
	if c == (SMTP{}) && from == "" {
		return c
	}
	if c.Host == "" || strings.ContainsAny(c.Host, ":/ \r\n\t@") {
		r.fail("SMTP_HOST", "set a host without a port")
	}
	if !strings.HasPrefix(origin, "https://") {
		r.fail("APP_URL", "mail requires HTTPS")
	}
	if c.Port == "" {
		c.Port = "587"
	}
	if port, err := strconv.ParseUint(c.Port, 10, 16); err != nil || port == 0 {
		r.fail("SMTP_PORT", "use a port from 1 to 65535")
	}
	if c.TLS == "" {
		c.TLS = "starttls"
	}
	if c.TLS != "starttls" && c.TLS != "tls" {
		r.fail("SMTP_TLS", "use starttls or tls")
	}
	if (c.User == "") != (c.Password == "") {
		r.fail("SMTP_USER", "set together with the password")
	}
	a, err := mail.ParseAddress(from)
	if err != nil || strings.ContainsAny(from+a.Address+a.Name, "\r\n") {
		r.fail("SMTP_FROM", "set one sender address")
	} else {
		c.From = a
	}
	return c
}
