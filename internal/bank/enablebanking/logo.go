// SPDX-License-Identifier: Elastic-2.0

package enablebanking

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	eb "github.com/ostendorf-cloud/enablebanking-go"
)

const (
	// productionLogos is where the logos of the production API are.
	productionLogos = "https://enablebanking.com"
	logoPath        = "/brands/"
	// logoFormat asks for a PNG that is 96 pixels high.
	logoFormat    = "-/format/png/-/resize/x96/"
	logoTimeout   = 10 * time.Second
	maxLogoBytes  = 256 << 10
	maxLogoPixels = 4096
)

// origin is the scheme, host and port of an address, or empty for one that is not on the web.
func origin(u *url.URL) string {
	port := u.Port()
	switch {
	case u.Hostname() == "":
		return ""
	case u.Scheme == "https" && port == "":
		port = "443"
	case u.Scheme == "http" && port == "":
		port = "80"
	case u.Scheme != "https" && u.Scheme != "http":
		return ""
	}

	return u.Scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

// logoOrigin is the origin of the logos for an API: the site of Enable Banking for the production
// API, else the API itself.
func logoOrigin(baseURL string) string {
	base, err := url.Parse(baseURL)
	if err != nil {
		return ""
	}
	production, err := url.Parse(eb.ProductionURL)
	if err == nil && origin(base) == origin(production) {
		if base, err = url.Parse(productionLogos); err != nil {
			return ""
		}
	}

	return origin(base)
}

// logoAddress parses the address of a logo. It is false for one that the server must not call: the
// provider names the address, and the server is in a network of its own.
func logoAddress(allowed, address string) (*url.URL, bool) {
	if allowed == "" || strings.ContainsAny(address, `?#\`) {
		return nil, false
	}
	u, err := url.Parse(address)
	if err != nil || u.User != nil || origin(u) != allowed || !strings.HasPrefix(u.Path, logoPath) || strings.Contains(u.Path, "..") {
		return nil, false
	}

	return u, true
}

// Logo implements bank.Provider. An address names the bank, so no error holds one: the errors of
// net/http do and are not wrapped.
func (p *Provider) Logo(ctx context.Context, address string) ([]byte, error) {
	u, ok := logoAddress(p.logos, address)
	if !ok {
		return nil, errors.New("enablebanking: get logo: address not allowed")
	}

	ctx, cancel := context.WithTimeout(ctx, logoTimeout)
	defer cancel()
	target := strings.TrimSuffix(u.String(), "/") + "/" + logoFormat
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, errors.New("enablebanking: get logo: invalid address")
	}
	// No retry: the next view of the logo asks again.
	resp, err := p.http.Do(req)
	if err != nil {
		return nil, errors.New("enablebanking: get logo: request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("enablebanking: get logo: unexpected status")
	}
	content, err := io.ReadAll(io.LimitReader(resp.Body, maxLogoBytes+1))
	if err != nil {
		return nil, errors.New("enablebanking: get logo: answer cut off")
	}
	if len(content) > maxLogoBytes {
		return nil, errors.New("enablebanking: get logo: too large")
	}

	// The size first: a small file can hold a picture that fills the memory.
	config, err := png.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return nil, errors.New("enablebanking: get logo: not a PNG")
	}
	if config.Width > maxLogoPixels || config.Height > maxLogoPixels {
		return nil, errors.New("enablebanking: get logo: too many pixels")
	}
	if _, err := png.Decode(bytes.NewReader(content)); err != nil {
		return nil, errors.New("enablebanking: get logo: broken PNG")
	}

	return content, nil
}
