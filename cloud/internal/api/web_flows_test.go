package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/authn"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// browser is a client on one host: it keeps the session cookie and sends
// what the web app sends.
type browser struct {
	t      *testing.T
	h      http.Handler
	host   string
	cookie string
}

func (b *browser) do(method, path, body string, extra ...[2]string) response {
	b.t.Helper()
	hdr := http.Header{}
	if b.cookie != "" {
		hdr.Set("Cookie", authn.CookieName+"="+b.cookie)
	}
	hdr.Set(authn.CSRFHeader, authn.CSRFValue)
	hdr.Set("Origin", "https://"+b.host)
	for _, kv := range extra {
		if kv[1] == "" {
			hdr.Del(kv[0])
		} else {
			hdr.Set(kv[0], kv[1])
		}
	}
	res := doHost(b.t, b.h, b.host, method, path, "", "", body, hdr)
	for _, c := range (&http.Response{Header: res.header}).Cookies() {
		if c.Name == authn.CookieName {
			b.cookie = c.Value
			if c.MaxAge < 0 {
				b.cookie = ""
			}
		}
	}
	return res
}

func (b *browser) login(email string) response {
	b.t.Helper()
	return b.do(http.MethodPost, "/v1/auth/login", `{"email":"`+email+`","password":"`+testPassword+`"}`)
}

const base = "nexiq.test"

func webServer(t *testing.T) (*store.Store, *apiServer) {
	t.Helper()
	s := seed(t)
	return s, newAPIServer(s, tenancy.Resolver{Base: base, Scheme: "https"}, nil)
}

func TestWebSessionsAreHostBoundCookies(t *testing.T) {
	s, srv := webServer(t)
	acme, _ := s.OrgBySlug(context.Background(), "acme")
	addMember(t, s, acme.ID, "ed@acme.test", store.RoleEditor)

	b := &browser{t: t, h: srv.h, host: "acme." + base}
	res := b.login("ed@acme.test")
	sess := session(t, res)
	if sess["token"] != nil || b.cookie == "" {
		t.Fatalf("a browser got a token in the body, or no cookie: %s %v", res.raw, res.header)
	}
	c := (&http.Response{Header: res.header}).Cookies()[0]
	if !c.Secure || !c.HttpOnly || c.Path != "/" || c.Domain != "" || c.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie attributes: %+v", c)
	}
	if r := b.do(http.MethodGet, "/v1/me", ""); r.code != http.StatusOK || r.body["role"] != "editor" {
		t.Fatalf("me: %d %s", r.code, r.raw)
	}

	// The cookie is worthless on any other host.
	for _, host := range []string{"globex." + base, "app." + base, "admin." + base} {
		other := &browser{t: t, h: srv.h, host: host, cookie: b.cookie}
		if r := other.do(http.MethodGet, "/v1/me", ""); r.code != http.StatusUnauthorized {
			t.Errorf("cookie on %s: %d %s", host, r.code, r.raw)
		}
	}
	// And a browser cookie is not a bearer token on the API host.
	if r := doHost(t, srv.h, "api."+base, http.MethodGet, "/v1/me", b.cookie, "", "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("cookie as a bearer token: %d %s", r.code, r.raw)
	}
	// Nor is a bearer token honoured on a web host.
	mob := mobileSession(t, s, "ed@acme.test", "acme")
	if r := doHost(t, srv.h, "acme."+base, http.MethodGet, "/v1/me", mob, "", "", nil); r.code != http.StatusUnauthorized {
		t.Fatalf("bearer on a web host: %d %s", r.code, r.raw)
	}
	// Unknown hosts serve nothing.
	if r := doHost(t, srv.h, "evil.example", http.MethodGet, "/v1/me", "", "", "", nil); r.code != http.StatusNotFound || r.problem(t) != "unknown_host" {
		t.Fatalf("unknown host: %d %s", r.code, r.raw)
	}

	// Signing out clears the cookie and ends the session.
	old := b.cookie
	if r := b.do(http.MethodPost, "/v1/auth/logout", ""); r.code != http.StatusNoContent || b.cookie != "" {
		t.Fatalf("logout: %d cookie %q", r.code, b.cookie)
	}
	b.cookie = old
	if r := b.do(http.MethodGet, "/v1/me", ""); r.code != http.StatusUnauthorized {
		t.Fatalf("after logout: %d", r.code)
	}
}

func TestCSRF(t *testing.T) {
	s, srv := webServer(t)
	acme, _ := s.OrgBySlug(context.Background(), "acme")
	addMember(t, s, acme.ID, "ed@acme.test", store.RoleEditor)
	b := &browser{t: t, h: srv.h, host: "acme." + base}
	session(t, b.login("ed@acme.test"))

	for name, hdr := range map[string][2]string{
		"no custom header":      {authn.CSRFHeader, ""},
		"another site's origin": {"Origin", "https://evil.example"},
		"another tenant":        {"Origin", "https://globex." + base},
		"cross-site fetch":      {"Sec-Fetch-Site", "cross-site"},
	} {
		if r := b.do(http.MethodPost, "/v1/playlists", `{"name":"x"}`, hdr); r.code != http.StatusForbidden || r.problem(t) != "csrf_check_failed" {
			t.Errorf("%s: %d %s", name, r.code, r.raw)
		}
	}
	// Signing in is guarded too (login CSRF).
	anon := &browser{t: t, h: srv.h, host: "acme." + base}
	if r := anon.do(http.MethodPost, "/v1/auth/login", `{"email":"ed@acme.test","password":"x"}`, [2]string{authn.CSRFHeader, ""}); r.code != http.StatusForbidden {
		t.Fatalf("login without the header: %d", r.code)
	}
	// Reads need no header, and the mobile API needs none.
	if r := b.do(http.MethodGet, "/v1/playlists", "", [2]string{authn.CSRFHeader, ""}); r.code != http.StatusOK {
		t.Fatalf("GET without the header: %d %s", r.code, r.raw)
	}
	if r := b.do(http.MethodPost, "/v1/playlists", `{"name":"x"}`); r.code != http.StatusCreated {
		t.Fatalf("a proper request: %d %s", r.code, r.raw)
	}
}

// Signing in on app. and continuing into an organization.
func TestHandoffFromTheAppHost(t *testing.T) {
	s, srv := webServer(t)
	ctx := context.Background()
	acme, _ := s.OrgBySlug(ctx, "acme")
	globex, _ := s.OrgBySlug(ctx, "globex")
	ed := addMember(t, s, acme.ID, "ed@acme.test", store.RoleEditor)
	if _, err := s.AddMembership(ctx, globex.ID, ed.ID, store.RoleViewer, nil); err != nil {
		t.Fatal(err)
	}

	app := &browser{t: t, h: srv.h, host: "app." + base}
	if sess := session(t, app.login("ed@acme.test")); sess["scope"] != "account" {
		t.Fatalf("app. session %v", sess)
	}
	if r := app.do(http.MethodGet, "/v1/devices", ""); r.code != http.StatusForbidden {
		t.Fatalf("org operation on app.: %d", r.code)
	}
	ho := app.do(http.MethodPost, "/v1/account/handoff", `{"org_slug":"acme"}`)
	link, _ := ho.body["url"].(string)
	if ho.code != http.StatusOK || !strings.HasPrefix(link, "https://acme."+base+"/auth/handoff?code=") {
		t.Fatalf("handoff: %d %s", ho.code, ho.raw)
	}
	code := tokenIn(t, link)

	// The code is for acme's host only, and works once.
	if r := (&browser{t: t, h: srv.h, host: "globex." + base}).do(http.MethodPost, "/v1/auth/handoff", `{"code":"`+code+`"}`); r.code != http.StatusUnauthorized {
		t.Fatalf("redeemed on another host: %d", r.code)
	}
	acmeB := &browser{t: t, h: srv.h, host: "acme." + base}
	if sess := session(t, acmeB.do(http.MethodPost, "/v1/auth/handoff", `{"code":"`+code+`"}`)); sess["role"] != "editor" {
		t.Fatalf("handoff session %v", sess)
	}
	if r := acmeB.do(http.MethodGet, "/v1/devices", ""); r.code != http.StatusOK {
		t.Fatalf("after handoff: %d %s", r.code, r.raw)
	}
	if r := (&browser{t: t, h: srv.h, host: "acme." + base}).do(http.MethodPost, "/v1/auth/handoff", `{"code":"`+code+`"}`); r.code != http.StatusUnauthorized {
		t.Fatalf("handoff reused: %d", r.code)
	}
	// Not into an organization the account does not belong to.
	if r := app.do(http.MethodPost, "/v1/account/handoff", `{"org_slug":"initech"}`); r.code != http.StatusNotFound {
		t.Fatalf("handoff elsewhere: %d", r.code)
	}
}

// Staff sign in on the console only, always with a second factor, and
// reach a tenant only through a support session.
func TestConsoleAndSupportSessions(t *testing.T) {
	s, srv := webServer(t)
	ctx := context.Background()
	boss, _ := s.UserByEmail(ctx, "boss@nexiq.app")
	secret, _ := auth.NewTOTPSecret()
	sealed, _ := testBox().Seal(secret, "totp")
	if err := s.EnableMFA(ctx, boss.ID, sealed, nil); err != nil {
		t.Fatal(err)
	}

	// Not on a tenant's host, not on app.
	for _, host := range []string{"acme." + base, "app." + base} {
		if r := (&browser{t: t, h: srv.h, host: host}).login("boss@nexiq.app"); r.code != http.StatusUnauthorized {
			t.Errorf("staff sign-in on %s: %d %s", host, r.code, r.raw)
		}
	}
	console := &browser{t: t, h: srv.h, host: "admin." + base}
	res := console.login("boss@nexiq.app")
	if res.body["status"] != "mfa_required" {
		t.Fatalf("console login: %s", res.raw)
	}
	code, _ := auth.TOTPCode(secret, auth.TOTPStep(time.Now()))
	if sess := session(t, console.do(http.MethodPost, "/v1/auth/mfa", `{"challenge":"`+res.body["challenge"].(string)+`","code":"`+code+`"}`)); sess["scope"] != "platform" {
		t.Fatalf("console session %v", sess)
	}
	// A challenge must be finished where it started.
	res2 := console.login("boss@nexiq.app")
	if r := (&browser{t: t, h: srv.h, host: "acme." + base}).do(http.MethodPost, "/v1/auth/mfa", `{"challenge":"`+res2.body["challenge"].(string)+`","code":"000000"}`); r.code != http.StatusUnauthorized || r.problem(t) != "challenge_invalid" {
		t.Fatalf("challenge on another host: %d %s", r.code, r.raw)
	}

	if r := console.do(http.MethodGet, "/v1/devices", ""); r.code != http.StatusUnauthorized && r.code != http.StatusForbidden {
		t.Fatalf("staff without a support session: %d", r.code)
	}
	acme, _ := s.OrgBySlug(ctx, "acme")
	start := console.do(http.MethodPost, "/v1/platform/orgs/"+acme.ID+"/support-sessions", `{"reason":"ticket 42","minutes":15}`)
	link, _ := start.body["url"].(string)
	if start.code != http.StatusCreated || !strings.HasPrefix(link, "https://acme."+base+"/auth/handoff?code=") {
		t.Fatalf("start support: %d %s", start.code, start.raw)
	}
	supportID := start.body["session"].(map[string]any)["id"].(string)
	tenant := &browser{t: t, h: srv.h, host: "acme." + base}
	if sess := session(t, tenant.do(http.MethodPost, "/v1/auth/handoff", `{"code":"`+tokenIn(t, link)+`"}`)); sess["role"] != "admin" {
		t.Fatalf("support session %v", sess)
	}
	me := tenant.do(http.MethodGet, "/v1/me", "")
	if sup, _ := me.body["support"].(map[string]any); me.code != http.StatusOK || sup["reason"] != "ticket 42" {
		t.Fatalf("me in support: %d %s", me.code, me.raw)
	}
	if r := tenant.do(http.MethodPost, "/v1/playlists", `{"name":"fixed by support"}`); r.code != http.StatusCreated {
		t.Fatalf("acting in support: %d %s", r.code, r.raw)
	}
	// Account settings are not reachable through someone else's
	// organization.
	if r := tenant.do(http.MethodPost, "/v1/account/password", `{"current_password":"x","new_password":"y"}`); r.code != http.StatusForbidden {
		t.Fatalf("account operation in support: %d", r.code)
	}
	audit, _, err := s.AuditPage(ctx, store.AuditFilter{OrgID: acme.ID, Action: "support."}, nil, 10)
	if err != nil || len(audit) < 2 {
		t.Fatalf("support audit: %v %v", audit, err)
	}
	for _, e := range audit {
		if e.ActorType != store.ActorStaff {
			t.Errorf("support entry by %s", e.ActorType)
		}
	}

	if r := console.do(http.MethodPost, "/v1/platform/support-sessions/"+supportID+"/end", ""); r.code != http.StatusOK || r.body["active"] != false {
		t.Fatalf("end support: %d %s", r.code, r.raw)
	}
	if r := tenant.do(http.MethodGet, "/v1/me", ""); r.code != http.StatusUnauthorized {
		t.Fatalf("after support ended: %d", r.code)
	}
}
