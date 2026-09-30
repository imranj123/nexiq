package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

func serve(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func page(name string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(`<!doctype html><meta name="csp-nonce" content="__CSP_NONCE__"><div id=root data-page=` + name + `></div>`)}
}

var app = fstest.MapFS{
	"platform.html":       page("platform"),
	"org.html":            page("org"),
	"public.html":         page("public"),
	"assets/index-abc.js": {Data: []byte("console.log(1)")},
	"favicon.svg":         {Data: []byte("<svg/>")},
}

// built is what the admin's build puts in dist/, served on a single host.
func built() http.Handler { return handler(app, Options{}) }

// orgs is acme, formerly acme-old, and gone, deleted.
type orgs struct{ fail bool }

func (o orgs) OrgBySlug(_ context.Context, slug string) (*store.Organization, error) {
	switch {
	case o.fail:
		return nil, errors.New("db down")
	case slug == "acme":
		return &store.Organization{ID: "org_1", Slug: "acme", Status: "active"}, nil
	case slug == "gone":
		deleted := time.Now()
		return &store.Organization{ID: "org_2", Slug: "gone", Status: "active", DeletedAt: &deleted}, nil
	}
	return nil, store.ErrNotFound
}

func (o orgs) OrgByFormerSlug(_ context.Context, slug string) (*store.Organization, error) {
	if slug == "acme-old" {
		return o.OrgBySlug(context.Background(), "acme")
	}
	return nil, store.ErrNotFound
}

func hosted(o orgs) http.Handler {
	return handler(app, Options{Hosts: tenancy.Resolver{Base: "nexiq.test"}, Orgs: o})
}

func get(h http.Handler, host, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r.Host = host
	h.ServeHTTP(rec, r)
	return rec
}

func TestHostsDecideWhatIsServed(t *testing.T) {
	h := hosted(orgs{})
	for _, tc := range []struct {
		host   string
		status int
	}{
		{"admin.nexiq.test", http.StatusOK},
		{"app.nexiq.test", http.StatusOK},
		{"nexiq.test", http.StatusOK},
		{"acme.nexiq.test", http.StatusOK},
		{"ACME.nexiq.test:443", http.StatusOK},
		{"nobody.nexiq.test", http.StatusNotFound},
		{"gone.nexiq.test", http.StatusNotFound},
		{"api.nexiq.test", http.StatusNotFound},
		{"devices.nexiq.test", http.StatusNotFound},
		{"a.b.nexiq.test", http.StatusNotFound},
		{"evil.example", http.StatusNotFound},
	} {
		rec := get(h, tc.host, "/displays")
		if rec.Code != tc.status {
			t.Errorf("%s: %d, want %d", tc.host, rec.Code, tc.status)
		}
		if tc.status == http.StatusNotFound && strings.Contains(rec.Body.String(), "id=root") {
			t.Errorf("%s: served the app on a 404", tc.host)
		}
		if tc.status == http.StatusNotFound {
			// The 404 page styles itself only through the response's nonce.
			nonce := regexp.MustCompile(`'nonce-([^']+)'`).FindStringSubmatch(rec.Header().Get("Content-Security-Policy"))
			if nonce == nil || !strings.Contains(rec.Body.String(), `<style nonce="`+nonce[1]+`">`) {
				t.Errorf("%s: 404 style not allowed by its policy %q", tc.host, rec.Header().Get("Content-Security-Policy"))
			}
			if strings.Contains(rec.Body.String(), "style=") {
				t.Errorf("%s: 404 page has a style attribute the policy blocks", tc.host)
			}
		}
	}
	// Assets are the same everywhere and need no lookup.
	if rec := get(hosted(orgs{fail: true}), "nobody.nexiq.test", "/assets/index-abc.js"); rec.Code != http.StatusOK {
		t.Fatalf("asset: %d", rec.Code)
	}
}

func TestEachConsoleIsItsOwnPage(t *testing.T) {
	h := hosted(orgs{})
	for host, want := range map[string]string{
		"admin.nexiq.test": "data-page=platform",
		"app.nexiq.test":   "data-page=public",
		"nexiq.test":       "data-page=public",
		"acme.nexiq.test":  "data-page=org",
	} {
		rec := get(h, host, "/some/route")
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %q, want %s", host, rec.Body.String(), want)
		}
	}
	// The pages are never served as plain files, which would let a tenant
	// host load the platform console's bundle.
	if rec := get(h, "acme.nexiq.test", "/platform.html"); !strings.Contains(rec.Body.String(), "data-page=org") {
		t.Fatalf("/platform.html on a tenant host: %q", rec.Body.String())
	}
	if rec := get(built(), "localhost:8787", "/"); !strings.Contains(rec.Body.String(), "data-page=public") {
		t.Fatalf("single host: %q", rec.Body.String())
	}
}

func TestMediaComesOnlyFromTheBucket(t *testing.T) {
	h := handler(app, Options{ContentOrigin: "https://media.content.nexiq-media.net"})
	csp := get(h, "localhost:8787", "/").Header().Get("Content-Security-Policy")
	for _, want := range []string{
		"img-src 'self' data: blob: https://media.content.nexiq-media.net;",
		"media-src 'self' blob: https://media.content.nexiq-media.net;",
		"connect-src 'self' https://media.content.nexiq-media.net;",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("csp %q lacks %q", csp, want)
		}
	}
	if strings.Contains(csp, "https:;") || strings.Contains(csp, "https: ") {
		t.Errorf("csp %q still allows any https origin", csp)
	}
}

func TestPagesCarryAFreshStyleNonce(t *testing.T) {
	h := hosted(orgs{})
	nonces := map[string]bool{}
	for range 3 {
		rec := get(h, "acme.nexiq.test", "/")
		csp := rec.Header().Get("Content-Security-Policy")
		_, after, ok := strings.Cut(csp, "style-src 'self' 'nonce-")
		if !ok {
			t.Fatalf("no style nonce in %q", csp)
		}
		nonce, _, _ := strings.Cut(after, "'")
		if !strings.Contains(rec.Body.String(), `content="`+nonce+`"`) || strings.Contains(rec.Body.String(), "__CSP_NONCE__") {
			t.Fatalf("page does not carry nonce %s: %q", nonce, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("cache-control %q", rec.Header().Get("Cache-Control"))
		}
		nonces[nonce] = true
	}
	if len(nonces) != 3 {
		t.Fatalf("nonces were reused: %v", nonces)
	}
	// Other responses allow no inline style at all.
	if csp := get(h, "acme.nexiq.test", "/favicon.svg").Header().Get("Content-Security-Policy"); strings.Contains(csp, "nonce") {
		t.Fatalf("asset CSP %q", csp)
	}
}

func TestRenamedSlugRedirects(t *testing.T) {
	rec := get(hosted(orgs{}), "acme-old.nexiq.test", "/displays?tab=online")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "https://acme.nexiq.test/displays?tab=online" {
		t.Fatalf("%d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestLookupFailureIsNotA404(t *testing.T) {
	if rec := get(hosted(orgs{fail: true}), "acme.nexiq.test", "/"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("%d", rec.Code)
	}
}

func TestConfigScriptDescribesTheHost(t *testing.T) {
	h := hosted(orgs{})
	for host, want := range map[string]string{
		"acme.nexiq.test":   `{"kind":"tenant","slug":"acme","app_url":"https://app.nexiq.test/","admin_url":"https://admin.nexiq.test/"}`,
		"admin.nexiq.test":  `"kind":"platform"`,
		"app.nexiq.test":    `"kind":"public"`,
		"nobody.nexiq.test": `"kind":"unknown"`,
	} {
		rec := get(h, host, "/config.js")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "window.__NEXIQ__ = ") ||
			!strings.Contains(rec.Body.String(), want) || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %q", host, rec.Code, rec.Body.String())
		}
	}
	rec := get(built(), "localhost:8787", "/config.js")
	if !strings.Contains(rec.Body.String(), `{"kind":"api","app_url":"","admin_url":""}`) {
		t.Fatalf("single host: %q", rec.Body.String())
	}
}

func TestClientRoutesGetTheApp(t *testing.T) {
	h := built()
	for _, p := range []string{"/", "/displays", "/displays/dev_1", "/public.html"} {
		rec := serve(t, h, http.MethodGet, p)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "id=root") {
			t.Fatalf("%s: %d %q", p, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "script-src 'self'") {
			t.Fatalf("%s headers: %v", p, rec.Header())
		}
	}
}

func TestAssetsAreCachedForever(t *testing.T) {
	h := built()
	rec := serve(t, h, http.MethodGet, "/assets/index-abc.js")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("asset: %d %v", rec.Code, rec.Header())
	}
	if rec := serve(t, h, http.MethodGet, "/assets/index-old.js"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: %d, want 404 rather than the app", rec.Code)
	}
	if rec := serve(t, h, http.MethodGet, "/favicon.svg"); rec.Header().Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("favicon: %v", rec.Header())
	}
}

func TestOnlyReads(t *testing.T) {
	if rec := serve(t, built(), http.MethodPost, "/"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", rec.Code)
	}
}

func TestUnbuiltBinaryExplainsItself(t *testing.T) {
	rec := serve(t, handler(fstest.MapFS{".gitkeep": {}}, Options{}), http.MethodGet, "/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "not bundled") {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
}

// Signup's settings reach only the public host, and only its pages may run
// the Turnstile challenge.
func TestSignupSettingsAndTheChallengeAreThePublicHostsOnly(t *testing.T) {
	h := handler(app, Options{
		Hosts: tenancy.Resolver{Base: "nexiq.test"}, Orgs: orgs{},
		Signup: &Signup{TurnstileSiteKey: "0x4AAA", TermsVersion: "2026-09-01"},
	})
	if body := get(h, "app.nexiq.test", "/config.js").Body.String(); !strings.Contains(body,
		`"signup":{"turnstile_site_key":"0x4AAA","terms_version":"2026-09-01"}`) {
		t.Fatalf("public config: %s", body)
	}
	for _, host := range []string{"acme.nexiq.test", "admin.nexiq.test"} {
		if body := get(h, host, "/config.js").Body.String(); strings.Contains(body, "signup") {
			t.Errorf("%s was told about signup: %s", host, body)
		}
		if csp := get(h, host, "/").Header().Get("Content-Security-Policy"); strings.Contains(csp, "cloudflare") ||
			!strings.Contains(csp, "frame-src 'none'") {
			t.Errorf("%s policy: %s", host, csp)
		}
	}
	csp := get(h, "app.nexiq.test", "/signup").Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self' https://challenges.cloudflare.com") ||
		!strings.Contains(csp, "frame-src https://challenges.cloudflare.com") {
		t.Fatalf("public policy: %s", csp)
	}
	// Without a site key there is no challenge to admit.
	h = handler(app, Options{Hosts: tenancy.Resolver{Base: "nexiq.test"}, Orgs: orgs{}, Signup: &Signup{TermsVersion: "1"}})
	if csp := get(h, "app.nexiq.test", "/signup").Header().Get("Content-Security-Policy"); strings.Contains(csp, "cloudflare") {
		t.Fatalf("no site key: %s", csp)
	}
}
