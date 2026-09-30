// Package captcha checks that a signup came from a person: Cloudflare
// Turnstile's challenge, verified server-side.
package captcha

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SiteVerifyURL is Turnstile's verification endpoint.
const SiteVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// Turnstile verifies challenge tokens with Cloudflare.
type Turnstile struct {
	Secret string
	// URL defaults to SiteVerifyURL; tests point it elsewhere.
	URL  string
	HTTP *http.Client
}

// NewTurnstile returns a verifier with the site's secret key.
func NewTurnstile(secret string) *Turnstile {
	return &Turnstile{Secret: secret, URL: SiteVerifyURL, HTTP: &http.Client{Timeout: 10 * time.Second}}
}

// Verify reports whether token is a solved, unused challenge. remoteIP
// may be empty. An error means Cloudflare could not be asked.
func (t *Turnstile) Verify(ctx context.Context, token, remoteIP string) (bool, error) {
	if strings.TrimSpace(token) == "" || len(token) > 2048 {
		return false, nil
	}
	form := url.Values{"secret": {t.Secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.URL, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := t.HTTP.Do(req)
	if err != nil {
		return false, fmt.Errorf("turnstile: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("turnstile: status %d", res.StatusCode)
	}
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out); err != nil {
		return false, fmt.Errorf("turnstile: %w", err)
	}
	return out.Success, nil
}
