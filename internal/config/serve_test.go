// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/config"
)

func environment(change map[string]string) config.Getenv {
	values := map[string]string{
		"CASHFLUT_DATABASE_URL": "postgres://app@db/cashflut", "CASHFLUT_ACCOUNTS_DATABASE_URL": "postgres://accounts@db/cashflut", "CASHFLUT_PUBLIC_URL": "https://app.example.com",
		"CASHFLUT_APP_URL": "https://app.example.com", "CASHFLUT_OIDC_ISSUER": "https://id.example.com",
		"CASHFLUT_OIDC_CLIENT_ID": "c", "CASHFLUT_OIDC_CLIENT_SECRET": "s", "CASHFLUT_ALLOWED_EMAILS": "a@example.com",
		"CASHFLUT_SECRETS_ENCRYPTION_KEY": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	}
	maps.Copy(values, change)
	return func(key string) (string, bool) { v, ok := values[key]; return v, ok }
}

func TestLoadService(t *testing.T) {
	t.Parallel()
	s, err := config.LoadService(environment(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s.EnableBankingURL != config.DefaultEnableBankingURL {
		t.Errorf("%+v", s)
	}
	for name, change := range map[string]map[string]string{
		"ENABLEBANKING_URL":     {"CASHFLUT_ENABLEBANKING_URL": "http://bank.example.com"},
		"PUBLIC_URL":            {"CASHFLUT_PUBLIC_URL": "http://app.example.com"},
		"APP_URL: is required":  {"CASHFLUT_APP_URL": "", "CASHFLUT_PUBLIC_URL": ""},
		"ACCOUNTS_DATABASE_URL": {"CASHFLUT_ACCOUNTS_DATABASE_URL": ""},
		"ALLOWED_EMAILS":        {"CASHFLUT_ALLOWED_EMAILS": ""},
		"DATABASE_URL":          {"CASHFLUT_DATABASE_URL": ""},
	} {
		if _, err := config.LoadService(environment(change)); err == nil || !strings.Contains(err.Error(), "CASHFLUT_"+name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	local := map[string]string{
		"CASHFLUT_PUBLIC_URL": "http://localhost:3000", "CASHFLUT_APP_URL": "http://localhost:3000",
		"CASHFLUT_ENABLEBANKING_URL": "http://bank-stub:8091",
	}
	if _, err := config.LoadService(environment(local)); err != nil {
		t.Errorf("a local setup: %v", err)
	}
}

func TestMigrationNeedsItsOwnURL(t *testing.T) {
	t.Parallel()
	if _, err := config.LoadDatabase(environment(nil)); err == nil {
		t.Error("migrate takes the URL of the server")
	}
}

func keys(t *testing.T) (public, private string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(key.Bytes())
}

func TestWebPushSettings(t *testing.T) {
	t.Parallel()
	public, private := keys(t)
	otherPublic, _ := keys(t)
	set := func(public, private, subject string) map[string]string {
		return map[string]string{"CASHFLUT_VAPID_PUBLIC_KEY": public, "CASHFLUT_VAPID_PRIVATE_KEY": private, "CASHFLUT_VAPID_SUBJECT": subject}
	}
	for name, change := range map[string]map[string]string{"nothing": nil, "a subject alone": set("", "", "mailto:a@example.com")} {
		if s, err := config.LoadService(environment(change)); err != nil || s.VAPID.Enabled() {
			t.Errorf("%s: push is on, %v", name, err)
		}
	}
	for _, subject := range []string{"mailto:a@example.com", "https://example.com"} {
		s, err := config.LoadService(environment(set(public, private, subject)))
		if err != nil || !s.VAPID.Enabled() || s.VAPID.PublicKey != public || s.VAPID.PrivateKey.Reveal() != private {
			t.Errorf("%s: %v", subject, err)
		}
	}
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte(private+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromFile := set(public, "", "mailto:a@example.com")
	fromFile["CASHFLUT_VAPID_PRIVATE_KEY_FILE"] = file
	if s, err := config.LoadService(environment(fromFile)); err != nil || !s.VAPID.Enabled() {
		t.Errorf("a key in a file: %v", err)
	}
	for name, tc := range map[string]struct {
		change map[string]string
		names  string
	}{
		"only the public key":  {set(public, "", "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"only the private key": {set("", private, "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no pair":              {set(otherPublic, private, "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no key":               {set(public, "not-a-key", "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no subject":           {set(public, private, ""), "VAPID_SUBJECT"},
		"a bare address":       {set(public, private, "a@example.com"), "VAPID_SUBJECT"},
	} {
		_, err := config.LoadService(environment(tc.change))
		if err == nil || !strings.Contains(err.Error(), "CASHFLUT_"+tc.names) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, key := range []string{public, private, otherPublic, "not-a-key"} {
			if strings.Contains(err.Error(), key) {
				t.Errorf("%s: the error shows a key: %v", name, err)
			}
		}
	}
}

func TestProviderLabel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ host, name, icon, label, kind string }{
		{"id.example.com:8443/realms/main", "  ", "", "id.example.com", "oidc"},
		{"id.example.com", " Example ID ", "keycloak", "Example ID", "keycloak"},
		{"accounts.google.com", "", "", "accounts.google.com", "google"},
		{"login.microsoftonline.com", "", "", "login.microsoftonline.com", "microsoft"},
		{"appleid.apple.com", "", "", "appleid.apple.com", "apple"},
		{"accounts.google.com", "", "keycloak", "", ""},
		{"id.example.com", "", "Keycloak", "", ""},
		{"id.example.com", "", "other", "", ""},
	} {
		s, err := config.LoadService(environment(map[string]string{"CASHFLUT_OIDC_ISSUER": "https://" + tc.host, "CASHFLUT_OIDC_NAME": tc.name, "CASHFLUT_OIDC_ICON": tc.icon}))
		if tc.kind == "" {
			if err == nil || !strings.Contains(err.Error(), "CASHFLUT_OIDC_ICON") {
				t.Error("expected an icon error")
			}
			continue
		}
		if err != nil || s.OIDCName != tc.label || s.OIDCKind != tc.kind {
			t.Errorf("wrong provider for %s", tc.host)
		}
	}
}

func TestSMTP(t *testing.T) {
	t.Parallel()
	env := map[string]string{"CASHFLUT_SMTP_HOST": "smtp.example.com", "CASHFLUT_SMTP_FROM": "Cashflut <mail@example.com>"}
	s, err := config.LoadService(environment(env))
	if err != nil || s.SMTP.Port != "587" || s.SMTP.TLS != "starttls" {
		t.Fatal("missing SMTP defaults")
	}
	for k, v := range map[string]string{"HOST": "", "PORT": "65536", "USER": "mailer", "PASSWORD": "sample", "TLS": "off", "FROM": "a@example.com\r\nBcc: b@example.com"} {
		bad := maps.Clone(env)
		bad["CASHFLUT_SMTP_"+k] = v
		if _, err := config.LoadService(environment(bad)); err == nil || !strings.Contains(err.Error(), "SMTP") {
			t.Errorf("accepted invalid %s", k)
		}
	}
}

func TestAPIAddress(t *testing.T) {
	t.Parallel()
	const site = "needs the scheme and the registrable domain of CASHFLUT_APP_URL"
	for name, tc := range map[string]struct{ app, public, want, host, refused string }{
		"empty":                     {app: "https://app.example.com", want: "https://app.example.com", host: "app.example.com"},
		"equal":                     {app: "https://app.example.com", public: "https://app.example.com/", want: "https://app.example.com", host: "app.example.com"},
		"equal in another spelling": {app: "https://app.example.com", public: "https://App.Example.com:443", want: "https://app.example.com", host: "app.example.com"},
		"a sibling":                 {app: "https://app.example.com", public: "https://api.example.com", want: "https://api.example.com", host: "api.example.com"},
		"a sibling with a port":     {app: "https://app.example.com", public: "https://api.example.com:8443", want: "https://api.example.com:8443", host: "api.example.com:8443"},
		"the parent":                {app: "https://app.example.co.uk", public: "https://example.co.uk", want: "https://example.co.uk", host: "example.co.uk"},
		"a port of this machine":    {app: "http://localhost:3000", public: "http://localhost:8080", want: "http://localhost:8080", host: "localhost:8080"},
		"a port of an address":      {app: "http://[::1]:3000", public: "http://[::1]:8080", want: "http://[::1]:8080", host: "[::1]:8080"},
		"another site":              {app: "https://app.example.com", public: "https://api.example.org", refused: site},
		"a shared public suffix":    {app: "https://app.co.uk", public: "https://api.co.uk", refused: site},
		"a shared private suffix":   {app: "https://app.github.io", public: "https://api.github.io", refused: site},
		"another loopback name":     {app: "http://localhost:3000", public: "http://127.0.0.1:8080", refused: site},
		"another address":           {app: "https://192.0.2.1", public: "https://192.0.2.2", refused: site},
		"another scheme":            {app: "https://app.example.com", public: "http://api.example.com", refused: site},
		"plain HTTP":                {app: "http://app.example.com", public: "http://api.example.com", refused: "needs https"},
		"a path":                    {app: "https://app.example.com", public: "https://api.example.com/v1", refused: "want an address"},
		"a query":                   {app: "https://app.example.com", public: "https://api.example.com?", refused: "want an address"},
		"a fragment":                {app: "https://app.example.com", public: "https://api.example.com#", refused: "want an address"},
		"a person":                  {app: "https://app.example.com", public: "https://a@api.example.com", refused: "want an address"},
		"no scheme":                 {app: "https://app.example.com", public: "api.example.com", refused: "want an address"},
		"no host":                   {app: "https://app.example.com", public: "https://:443", refused: "want an address"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, err := config.LoadService(environment(map[string]string{"CASHFLUT_APP_URL": tc.app, "CASHFLUT_PUBLIC_URL": tc.public, "CASHFLUT_ALLOWED_HOSTS": "cashflut.internal"}))
			if tc.refused != "" {
				if err == nil || !strings.Contains(err.Error(), "CASHFLUT_PUBLIC_URL: "+tc.refused) {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if s.PublicURL != tc.want || s.AppURL != tc.app {
				t.Errorf("API %s, app %s", s.PublicURL, s.AppURL)
			}
			if !slices.Equal(s.AllowedHosts, []string{tc.host, "cashflut.internal"}) {
				t.Errorf("hosts = %v", s.AllowedHosts)
			}
		})
	}
}
