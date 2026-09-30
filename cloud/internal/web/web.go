// Package web serves the admin web app, built by apps/admin and embedded in
// the binary, so the admin and the API share one origin: no CORS, and the
// session never leaves it. The container build puts the app in dist/; a
// plain `go build` has none and says so.
package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

//go:embed all:dist
var dist embed.FS

// cspFor allows only this origin for code, styles, fonts and API calls.
// Media comes from the bucket (content, the storage origin: presigned links,
// and the browser uploads parts to it) and local previews (data:, blob:).
// Pages add a per-response nonce for the few <style> elements libraries
// insert at run time; nothing else may run or style inline.
//
// captcha, set only on the public host while signup has a challenge,
// admits Cloudflare Turnstile: its script and the frame it draws in.
func cspFor(nonce, content string, captcha bool) string {
	style := "style-src 'self'"
	if nonce != "" {
		style += " 'nonce-" + nonce + "'"
	}
	media := ""
	if content != "" {
		media = " " + content
	}
	script, frame := "script-src 'self'", "frame-src 'none'"
	if captcha {
		script += " " + turnstileOrigin
		frame = "frame-src " + turnstileOrigin
	}
	return "default-src 'self'; " + script + "; " + style + "; font-src 'self'; " +
		"img-src 'self' data: blob:" + media + "; media-src 'self' blob:" + media + "; connect-src 'self'" + media + "; " +
		frame + "; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
}

// turnstileOrigin serves Cloudflare Turnstile's script and challenge frame.
const turnstileOrigin = "https://challenges.cloudflare.com"

// noncePlaceholder is what each page's <meta name="csp-nonce"> holds in the
// build; the handler swaps in the response's nonce.
const noncePlaceholder = "__CSP_NONCE__"

func newNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b) // CSP allows - and _; no escaping in HTML
}

// pageFor is the build's page for a kind of host: each console is its own
// bundle, so an organization's console never ships the platform's code.
func pageFor(kind string) string {
	switch kind {
	case "platform":
		return "platform.html"
	case "tenant":
		return "org.html"
	default:
		return "public.html"
	}
}

const notBuilt = `<!doctype html><meta charset="utf-8"><title>NEXIQ</title>
<p>The admin web app is not bundled in this build. Build the container image
(<code>docker build -f cloud/Dockerfile .</code>), or run it from
<code>apps/admin</code> with <code>npm run dev</code>.`

// Orgs finds the organization a tenant host names.
type Orgs interface {
	OrgBySlug(ctx context.Context, slug string) (*store.Organization, error)
	OrgByFormerSlug(ctx context.Context, slug string) (*store.Organization, error)
}

// Options are what the handler needs to tell hosts apart.
type Options struct {
	Hosts tenancy.Resolver
	Orgs  Orgs
	Log   *slog.Logger
	// ContentOrigin is the media bucket's origin (scheme://host), which
	// pages may load media from and upload to; "" without storage.
	ContentOrigin string
	// Signup is what the public host tells its signup page; nil: signup is
	// off.
	Signup *Signup
}

// Signup configures the public host's signup page.
type Signup struct {
	// TurnstileSiteKey draws the challenge; "" has none (development).
	TurnstileSiteKey string `json:"turnstile_site_key,omitempty"`
	// TermsVersion is the version of the terms being accepted.
	TermsVersion string `json:"terms_version"`
}

// Handler serves the app: files under assets/ carry content hashes and are
// cached for a year; any other path the build does not contain is a client
// route and gets the host's console page, never cached.
//
// With a base domain the host decides what is served: the app on admin.,
// app. and an organization's own host; a 301 to the new host for a slug the
// organization has since changed; a 404 for anything else, so a typo never
// shows a sign-in page that looks like a real tenant's.
func Handler(o Options) http.Handler {
	root, err := fs.Sub(dist, "dist")
	if err != nil {
		panic("web: " + err.Error())
	}
	return handler(root, o)
}

// Config is /config.js: what the app needs to know about the host it was
// loaded from, set as window.__NEXIQ__ before the app starts.
type Config struct {
	// Kind is "platform", "public", "tenant", or "api" in single-host mode.
	Kind string `json:"kind"`
	// Slug is the organization of a tenant host.
	Slug string `json:"slug,omitempty"`
	// AppURL and AdminURL are the public and platform consoles, "" in
	// single-host mode.
	AppURL   string `json:"app_url"`
	AdminURL string `json:"admin_url"`
	// Signup is set on the public host while self-serve signup is on.
	Signup *Signup `json:"signup,omitempty"`
}

// verdict is what a host gets: the app, a redirect, or a 404.
type verdict struct {
	status   int
	location string
	config   Config
}

func resolve(r *http.Request, o Options) verdict {
	h := o.Hosts.Resolve(r.Host)
	v := verdict{status: http.StatusOK, config: Config{
		Kind: h.Kind.String(), AppURL: o.Hosts.URL("app", "/"), AdminURL: o.Hosts.URL("admin", "/"),
	}}
	if o.Hosts.Base == "" {
		v.config.AppURL, v.config.AdminURL = "", ""
		return v
	}
	switch h.Kind {
	case tenancy.Public:
		v.config.Signup = o.Signup
		return v
	case tenancy.Platform:
		return v
	case tenancy.Tenant:
	default:
		v.status = http.StatusNotFound
		return v
	}
	v.config.Slug = h.Slug
	org, err := o.Orgs.OrgBySlug(r.Context(), h.Slug)
	if err == nil {
		if org.DeletedAt != nil {
			v.status = http.StatusNotFound
		}
		return v
	}
	if !errors.Is(err, store.ErrNotFound) {
		return lookupFailed(r, o, err)
	}
	org, err = o.Orgs.OrgByFormerSlug(r.Context(), h.Slug)
	switch {
	case err == nil && org.DeletedAt == nil:
		v.status, v.location = http.StatusMovedPermanently, o.Hosts.URL(org.Slug, r.URL.RequestURI())
	case err == nil || errors.Is(err, store.ErrNotFound):
		v.status = http.StatusNotFound
	default:
		return lookupFailed(r, o, err)
	}
	return v
}

func lookupFailed(r *http.Request, o Options, err error) verdict {
	if o.Log != nil {
		o.Log.ErrorContext(r.Context(), "look up the organization of a host", "host", r.Host, "err", err)
	}
	return verdict{status: http.StatusServiceUnavailable}
}

var notFoundPage = template.Must(template.New("404").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Not found · NEXIQ</title>
<style nonce="{{.Nonce}}">body{font-family:system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1rem;color:#1f2328}h1{font-size:1.5rem}</style></head>
<body>
<h1>There is no workspace here</h1>
<p>Check the address, or find the workspaces you belong to{{if .AppURL}} at <a href="{{.AppURL}}">{{.AppURL}}</a>{{end}}.</p>
</body></html>`))

func handler(root fs.FS, o Options) http.Handler {
	pages := map[string][]byte{}
	for _, name := range []string{"platform.html", "org.html", "public.html", "index.html"} {
		if b, err := fs.ReadFile(root, name); err == nil {
			pages[name] = b
		}
	}
	files := http.FileServerFS(root)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Only GET and HEAD are served here.")
			return
		}
		// Only a lookup key into the embedded build (an fs.FS, which refuses
		// ".." outright), never a filesystem path.
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/") // nosemgrep: go.lang.security.filepath-clean-misuse.filepath-clean-misuse
		h := w.Header()
		h.Set("Content-Security-Policy", cspFor("", o.ContentOrigin, false))
		h.Set("X-Content-Type-Options", "nosniff")

		if name == "config.js" {
			httpx.SetRoute(r.Context(), "GET /config.js")
			v := resolve(r, o)
			if v.status == http.StatusServiceUnavailable {
				httpx.WriteProblem(w, r, v.status, "unavailable", "Try again in a moment.")
				return
			}
			if v.status == http.StatusNotFound {
				v.config.Kind = "unknown"
			}
			body, _ := json.Marshal(v.config)
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Type", "text/javascript; charset=utf-8")
			_, _ = w.Write([]byte("window.__NEXIQ__ = " + string(body) + ";\n"))
			return
		}

		// The pages themselves are served only as the app, never as files.
		if name != "" && !strings.HasSuffix(name, ".html") && !strings.HasPrefix(name, ".") {
			if st, err := fs.Stat(root, name); err == nil && !st.IsDir() {
				httpx.SetRoute(r.Context(), "GET /{file}")
				if strings.HasPrefix(name, "assets/") {
					h.Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					h.Set("Cache-Control", "public, max-age=3600")
				}
				files.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(name, "assets/") {
				// A stale page asking for an asset from an older release.
				httpx.SetRoute(r.Context(), "GET /{file}")
				http.NotFound(w, r)
				return
			}
		}

		httpx.SetRoute(r.Context(), "GET /{app}")
		v := resolve(r, o)
		switch v.status {
		case http.StatusOK:
		case http.StatusMovedPermanently:
			h.Set("Cache-Control", "public, max-age=3600")
			http.Redirect(w, r, v.location, v.status)
			return
		case http.StatusNotFound:
			// Its own nonce, like the app's pages: the policy allows no
			// other inline style.
			nonce := newNonce()
			h.Set("Content-Security-Policy", cspFor(nonce, o.ContentOrigin, false))
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			_ = notFoundPage.Execute(w, struct{ Nonce, AppURL string }{nonce, v.config.AppURL})
			return
		default:
			httpx.WriteProblem(w, r, v.status, "unavailable", "Try again in a moment.")
			return
		}
		// Every response has its own nonce, so a page is never reused from a
		// cache (a 304 would pair an old page with a new nonce).
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Type", "text/html; charset=utf-8")
		page, ok := pages[pageFor(v.config.Kind)]
		if !ok {
			page, ok = pages["index.html"]
		}
		if !ok {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(notBuilt))
			return
		}
		nonce := newNonce()
		captcha := v.config.Signup != nil && v.config.Signup.TurnstileSiteKey != ""
		h.Set("Content-Security-Policy", cspFor(nonce, o.ContentOrigin, captcha))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(bytes.ReplaceAll(page, []byte(noncePlaceholder), []byte(nonce)))
		}
	})
}
