// SPDX-License-Identifier: Elastic-2.0

package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/ostendorf-cloud/cashflut/internal/seal"
	"github.com/ostendorf-cloud/cashflut/internal/secret"
)

// The defaults of the settings of the service.
const (
	DefaultSessionTTL       = 7 * 24 * time.Hour
	DefaultDBWait           = time.Minute
	DefaultEnableBankingURL = "https://api.enablebanking.com"
)

// Database holds what the server or the migration needs to reach PostgreSQL.
type Database struct {
	URL secret.String
	// Wait is how long the start waits for the database.
	Wait time.Duration
}

// Service holds the settings that only the server needs.
type Service struct {
	Database Database
	// AccountsDatabase is the same database with the role of the sign-in.
	AccountsDatabase Database
	// PublicURL is the origin of the API. It equals AppURL when both share a host.
	PublicURL string
	// AppURL is the address of the web app, which is also the allowed origin.
	AppURL string
	// AllowedHosts are the values of the Host header that are answered.
	AllowedHosts       []string
	OIDCName, OIDCKind string
	OIDCIssuer         string
	OIDCClientID       string
	OIDCClientSecret   secret.String
	AllowedEmails      []string
	EncryptionKey      []byte
	SessionTTL         time.Duration
	// TrustedProxyHeader names the header with the address of the client, set by a proxy.
	TrustedProxyHeader string
	// EnableBankingURL is the address of the API of Enable Banking.
	EnableBankingURL string
	// VAPID is empty while the server sends no notifications.
	VAPID VAPID
	SMTP  SMTP
	// AI is empty while no model is set up.
	AI AI
	// Files says where files are kept. It is empty without a store.
	Files Files
}

type reader struct {
	getenv Getenv
	errs   []error
}

func (r *reader) value(name string) string {
	v, _ := r.getenv(Prefix + name)
	return v
}

func (r *reader) fail(name, format string, args ...any) {
	r.errs = append(r.errs, fmt.Errorf("%s%s: "+format, append([]any{Prefix, name}, args...)...))
}

func (r *reader) required(name string) string {
	v := r.value(name)
	if v == "" {
		r.fail(name, "is required")
	}
	return v
}

// secret reads a required secret from the variable or from the file that <name>_FILE names.
func (r *reader) secret(name string) secret.String {
	value := r.optionalSecret(name)
	if value == "" {
		r.fail(name, "is required")
	}
	return value
}

// optionalSecret reads a secret that may be missing.
func (r *reader) optionalSecret(name string) secret.String {
	value, file := r.value(name), r.value(name+"_FILE")
	switch {
	case value != "" && file != "":
		r.fail(name, "set it or %s%s_FILE, not both", Prefix, name)
	case file != "":
		content, err := os.ReadFile(file) //nolint:gosec // The operator names the file.
		if err != nil {
			r.fail(name+"_FILE", "%v", err)
			break
		}
		value = strings.TrimRight(string(content), "\r\n")
	}
	return secret.String(value)
}

func (r *reader) duration(name string, fallback, minimum, maximum time.Duration) time.Duration {
	v := r.value(name)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < minimum || d > maximum {
		r.fail(name, "want a duration from %s to %s, got %q", minimum, maximum, v)
		return fallback
	}
	return d
}

func (r *reader) database(name string) Database {
	return Database{URL: r.secret(name), Wait: r.duration("DB_WAIT", DefaultDBWait, 0, time.Hour)}
}

// LoadDatabase reads the settings of `migrate`, which connects as the owner of the tables.
func LoadDatabase(getenv Getenv) (Database, error) {
	r := &reader{getenv: getenv}
	d := r.database("MIGRATE_DATABASE_URL")
	return d, errors.Join(r.errs...)
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

// web reads an address of a web server: scheme and host, nothing else. The result is spelled like
// the Origin header of a browser.
func (r *reader) web(name, value string) *url.URL {
	if value == "" {
		return &url.URL{}
	}
	u, err := url.Parse(strings.TrimSuffix(value, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.User != nil || strings.Contains(value, "#") {
		r.fail(name, "want an address such as https://api.example.com")
		return &url.URL{}
	}
	host := strings.ToLower(u.Host)
	host = strings.TrimSuffix(host, map[string]string{"http": ":80", "https": ":443"}[u.Scheme])
	return &url.URL{Scheme: u.Scheme, Host: strings.TrimSuffix(host, ":")}
}

// sameSite reports whether a browser sends the cookies of one address with the requests of a page
// of the other one. The port does not matter.
func sameSite(a, b *url.URL) bool {
	if a.Scheme != b.Scheme {
		return false
	}
	if a.Hostname() == b.Hostname() {
		return true
	}
	site := func(u *url.URL) string {
		if _, err := netip.ParseAddr(u.Hostname()); err == nil {
			return ""
		}
		domain, err := publicsuffix.EffectiveTLDPlusOne(u.Hostname())
		if err != nil {
			return ""
		}
		return domain
	}
	return site(a) != "" && site(a) == site(b)
}

// LoadService reads the settings of the server. The error lists every problem and holds no secret.
func LoadService(getenv Getenv) (Service, error) {
	r := &reader{getenv: getenv}
	s := Service{
		Database:           r.database("DATABASE_URL"),
		AccountsDatabase:   r.database("ACCOUNTS_DATABASE_URL"),
		OIDCClientID:       r.required("OIDC_CLIENT_ID"),
		OIDCClientSecret:   r.secret("OIDC_CLIENT_SECRET"),
		OIDCIssuer:         r.required("OIDC_ISSUER"),
		SessionTTL:         r.duration("SESSION_TTL", DefaultSessionTTL, time.Minute, 90*24*time.Hour),
		TrustedProxyHeader: r.value("TRUSTED_PROXY_HEADER"),
		EnableBankingURL:   r.value("ENABLEBANKING_URL"),
	}
	s.VAPID = r.vapid()
	s.AI = r.ai()
	s.Files = r.files()
	app := r.web("APP_URL", r.required("APP_URL"))
	public := app
	if v := r.value("PUBLIC_URL"); v != "" {
		public = r.web("PUBLIC_URL", v)
	}
	s.PublicURL, s.AppURL = public.String(), app.String()
	s.SMTP = r.smtp(s.AppURL)
	// Plain HTTP sends the session in the clear, so it is for this machine only.
	local := public.Scheme == "http" && loopback(public.Hostname())
	if s.PublicURL != "" && s.AppURL != "" && !sameSite(public, app) {
		r.fail("PUBLIC_URL", "needs the scheme and the registrable domain of %sAPP_URL: a browser sends the session to the same site only", Prefix)
	}
	if app.Scheme == "http" && !loopback(app.Hostname()) {
		r.fail("APP_URL", "needs https, except on a loopback address")
	}
	if public != app && public.Scheme == "http" && !loopback(public.Hostname()) {
		r.fail("PUBLIC_URL", "needs https, except on a loopback address")
	}
	if issuer, err := url.Parse(s.OIDCIssuer); s.OIDCIssuer != "" && (err != nil || issuer.Host == "" || (issuer.Scheme != "https" && (issuer.Scheme != "http" || !local))) {
		r.fail("OIDC_ISSUER", "needs https, except while %sPUBLIC_URL is a loopback address", Prefix)
	} else if issuer != nil {
		s.OIDCName = strings.TrimSpace(r.value("OIDC_NAME"))
		if s.OIDCName == "" {
			s.OIDCName = issuer.Hostname()
		}
		s.OIDCKind = map[string]string{"accounts.google.com": "google", "login.microsoftonline.com": "microsoft", "appleid.apple.com": "apple"}[strings.ToLower(issuer.Hostname())]
		icon := r.value("OIDC_ICON")
		switch {
		case icon != "" && (icon != "keycloak" || s.OIDCKind != ""):
			r.fail("OIDC_ICON", "use keycloak only for an unrecognized provider or leave empty")
		case icon != "":
			s.OIDCKind = icon
		case s.OIDCKind == "":
			s.OIDCKind = "oidc"
		}
	}
	if s.EnableBankingURL == "" {
		s.EnableBankingURL = DefaultEnableBankingURL
	}
	// Plain HTTP carries the token of an application, so it is for a local setup only.
	if u, err := url.Parse(s.EnableBankingURL); err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && (u.Scheme != "http" || !local)) {
		r.fail("ENABLEBANKING_URL", "needs https, except while %sPUBLIC_URL is a loopback address", Prefix)
	}
	for e := range strings.SplitSeq(r.value("ALLOWED_EMAILS"), ",") {
		if e = strings.TrimSpace(e); e != "" {
			s.AllowedEmails = append(s.AllowedEmails, e)
		}
	}
	if len(s.AllowedEmails) == 0 {
		r.fail("ALLOWED_EMAILS", "is required: nobody could sign in")
	}
	if public.Host != "" {
		s.AllowedHosts = []string{public.Host}
	}
	for h := range strings.SplitSeq(r.value("ALLOWED_HOSTS"), ",") {
		if h = strings.TrimSpace(h); h != "" {
			if strings.ContainsAny(h, "/ ") {
				r.fail("ALLOWED_HOSTS", "want host names with an optional port, got %q", h)
				continue
			}
			if _, _, err := net.SplitHostPort(h); err != nil {
				h = strings.Trim(h, "[]")
			}
			s.AllowedHosts = append(s.AllowedHosts, h)
		}
	}
	if key := r.secret("SECRETS_ENCRYPTION_KEY"); key != "" {
		parsed, err := seal.ParseKey(key.Reveal())
		if err != nil {
			r.fail("SECRETS_ENCRYPTION_KEY", "%v", err)
		}
		s.EncryptionKey = parsed
	}
	if err := errors.Join(r.errs...); err != nil {
		return Service{}, err
	}
	return s, nil
}
