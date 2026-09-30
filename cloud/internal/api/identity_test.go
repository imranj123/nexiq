package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

func login(t *testing.T, h http.Handler, email, password, slug string) response {
	t.Helper()
	return do(t, h, http.MethodPost, "/v1/auth/login", "", slug, `{"email":"`+email+`","password":"`+password+`"}`)
}

func session(t *testing.T, res response) map[string]any {
	t.Helper()
	if res.code != http.StatusOK || res.body["status"] != "signed_in" {
		t.Fatalf("not signed in: %d %s", res.code, res.raw)
	}
	s, _ := res.body["session"].(map[string]any)
	return s
}

func TestLoginToAnOrganization(t *testing.T) {
	f := newAPIFixture(t, nil)
	f.member(t, "ed@acme.test", store.RoleEditor)
	s := session(t, login(t, f.h, "  ED@Acme.TEST ", testPassword, "acme"))
	org, _ := s["org"].(map[string]any)
	if s["token"] == nil || s["scope"] != "org" || s["role"] != "editor" || org["slug"] != "acme" {
		t.Fatalf("session %v", s)
	}
	tok := s["token"].(string)
	me := do(t, f.h, http.MethodGet, "/v1/me", tok, "acme", "")
	if me.code != http.StatusOK || me.body["role"] != "editor" || me.body["scope"] != "org" {
		t.Fatalf("me: %d %s", me.code, me.raw)
	}
}

// An owner must use a second factor: the first sign-in sets one up, later
// ones ask for it, and each code works once.
func TestOwnerSetsUpAndUsesAnAuthenticator(t *testing.T) {
	f := newAPIFixture(t, nil)
	res := login(t, f.h, "owner@acme.test", testPassword, "acme")
	if res.code != http.StatusOK || res.body["status"] != "mfa_enrollment_required" || res.body["session"] != nil {
		t.Fatalf("login: %d %s", res.code, res.raw)
	}
	ch := res.body["challenge"].(string)
	if r := do(t, f.h, http.MethodPost, "/v1/auth/mfa/enroll/confirm", "", "", `{"challenge":"`+ch+`","code":"000000"}`); r.code != http.StatusConflict {
		t.Fatalf("confirm before start: %d %s", r.code, r.raw)
	}
	en := do(t, f.h, http.MethodPost, "/v1/auth/mfa/enroll", "", "", `{"challenge":"`+ch+`"}`)
	secret, _ := en.body["secret"].(string)
	if en.code != http.StatusOK || secret == "" || en.body["otpauth_uri"] == nil {
		t.Fatalf("enroll: %d %s", en.code, en.raw)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/auth/mfa/enroll/confirm", "", "", `{"challenge":"`+ch+`","code":"123456"}`); r.code != http.StatusUnauthorized || r.problem(t) != "invalid_code" {
		t.Fatalf("wrong code: %d %s", r.code, r.raw)
	}
	code, _ := auth.TOTPCode(secret, auth.TOTPStep(time.Now()))
	done := do(t, f.h, http.MethodPost, "/v1/auth/mfa/enroll/confirm", "", "", `{"challenge":"`+ch+`","code":"`+code+`"}`)
	s := session(t, done)
	codes, _ := done.body["recovery_codes"].([]any)
	if s["token"] == nil || len(codes) != 10 || s["role"] != "owner" {
		t.Fatalf("enrolled: %s", done.raw)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/auth/mfa/enroll", "", "", `{"challenge":"`+ch+`"}`); r.code != http.StatusUnauthorized {
		t.Fatalf("challenge reused: %d %s", r.code, r.raw)
	}

	// Next time: a code is asked for, and the code just used is refused.
	res = login(t, f.h, "owner@acme.test", testPassword, "acme")
	if res.body["status"] != "mfa_required" {
		t.Fatalf("second login: %s", res.raw)
	}
	ch = res.body["challenge"].(string)
	if r := do(t, f.h, http.MethodPost, "/v1/auth/mfa", "", "", `{"challenge":"`+ch+`","code":"`+code+`"}`); r.code != http.StatusUnauthorized || r.problem(t) != "invalid_code" {
		t.Fatalf("replayed code: %d %s", r.code, r.raw)
	}
	rc := codes[0].(string)
	session(t, do(t, f.h, http.MethodPost, "/v1/auth/mfa", "", "", `{"challenge":"`+ch+`","recovery_code":"`+rc+`"}`))
	res = login(t, f.h, "owner@acme.test", testPassword, "acme")
	ch = res.body["challenge"].(string)
	if r := do(t, f.h, http.MethodPost, "/v1/auth/mfa", "", "", `{"challenge":"`+ch+`","recovery_code":"`+rc+`"}`); r.code != http.StatusUnauthorized {
		t.Fatalf("recovery code reused: %d %s", r.code, r.raw)
	}
	// Five wrong codes end the challenge.
	for range 4 {
		do(t, f.h, http.MethodPost, "/v1/auth/mfa", "", "", `{"challenge":"`+ch+`","code":"000000"}`)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/auth/mfa", "", "", `{"challenge":"`+ch+`","code":"000000"}`); r.problem(t) != "challenge_invalid" {
		t.Fatalf("after five wrong codes: %d %s", r.code, r.raw)
	}
}

// Members sign in to their account first and pick an organization.
func TestAccountSessionChoosesAnOrganization(t *testing.T) {
	f := newAPIFixture(t, nil)
	ed := addMember(t, f.store, f.acmeID, "ed@acme.test", store.RoleEditor)
	globex := globexID(t, f)
	if _, err := f.store.AddMembership(context.Background(), globex, ed.ID, store.RoleViewer, nil); err != nil {
		t.Fatal(err)
	}
	s := session(t, login(t, f.h, "ed@acme.test", testPassword, ""))
	if s["scope"] != "account" || s["org"] != nil {
		t.Fatalf("account session %v", s)
	}
	tok := s["token"].(string)
	if orgs := decodeArray(t, do(t, f.h, http.MethodGet, "/v1/account/orgs", tok, "", "").raw); len(orgs) != 2 {
		t.Fatalf("orgs: %v", orgs)
	}
	if r := do(t, f.h, http.MethodGet, "/v1/devices", tok, "", ""); r.code != http.StatusForbidden || r.problem(t) != "organization_required" {
		t.Fatalf("org operation with an account session: %d %s", r.code, r.raw)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/account/org-session", tok, "", `{"org_slug":"initech"}`); r.code != http.StatusNotFound {
		t.Fatalf("an organization not joined: %d %s", r.code, r.raw)
	}
	orgTok := session(t, do(t, f.h, http.MethodPost, "/v1/account/org-session", tok, "", `{"org_slug":"globex"}`))["token"].(string)
	if r := do(t, f.h, http.MethodGet, "/v1/devices", orgTok, "globex", ""); r.code != http.StatusOK {
		t.Fatalf("in globex: %d %s", r.code, r.raw)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/devices/claim", orgTok, "globex", `{"code":"ABCD1234"}`); r.code != http.StatusForbidden {
		t.Fatalf("a viewer claiming: %d %s", r.code, r.raw)
	}
}

func TestMyOrgsListsMemberships(t *testing.T) {
	f := newAPIFixture(t, nil)
	tok := mobileSession(t, f.store, "owner@acme.test", "")
	res := do(t, f.h, http.MethodGet, "/v1/account/orgs", tok, "", "")
	if list := decodeArray(t, res.raw); res.code != http.StatusOK || len(list) != 1 || list[0].(map[string]any)["role"] != "owner" {
		t.Fatalf("my orgs: %d %s", res.code, res.raw)
	}
}

// Every refusal answers the same, so none reveals which accounts or
// organizations exist.
func TestLoginRefusalsAreIndistinguishable(t *testing.T) {
	f := newAPIFixture(t, nil)
	var detail any
	for _, tc := range []struct{ email, password, slug string }{
		{"owner@acme.test", "wrong password!", "acme"}, // wrong password
		{"nobody@acme.test", testPassword, "acme"},     // unknown account
		{"owner@acme.test", testPassword, "no-such"},   // unknown organization
		{"owner@acme.test", testPassword, "globex"},    // another organization
		{"boss@nexiq.app", testPassword, "acme"},       // staff into an organization
	} {
		res := login(t, f.h, tc.email, tc.password, tc.slug)
		if res.code != http.StatusUnauthorized || res.problem(t) != "invalid_credentials" {
			t.Errorf("%+v: %d %s", tc, res.code, res.raw)
		}
		if detail == nil {
			detail = res.body["detail"]
		} else if res.body["detail"] != detail {
			t.Errorf("%+v: detail %q differs from %q", tc, res.body["detail"], detail)
		}
	}
}

func TestMeInEachScope(t *testing.T) {
	f := newAPIFixture(t, nil)
	if _, err := f.store.CreateWorkspace(context.Background(), f.acmeID, "Lobby"); err != nil {
		t.Fatal(err)
	}
	res := f.acme(t, http.MethodGet, "/v1/me", "")
	org, _ := res.body["org"].(map[string]any)
	ws, _ := res.body["workspaces"].([]any)
	if res.code != http.StatusOK || res.body["email"] != "owner@acme.test" || org["slug"] != "acme" || len(ws) != 1 ||
		res.body["role"] != "owner" {
		t.Fatalf("me: %d %s", res.code, res.raw)
	}
	res = do(t, f.h, http.MethodGet, "/v1/me", f.masterToken, "", "")
	if ws, _ := res.body["workspaces"].([]any); res.code != http.StatusOK || res.body["org"] != nil || ws == nil ||
		res.body["scope"] != "platform" || res.body["role"] != "platform_admin" {
		t.Fatalf("staff me: %d %s", res.code, res.raw)
	}
}

func TestLogoutRevokesTheToken(t *testing.T) {
	f := newAPIFixture(t, nil)
	if res := do(t, f.h, http.MethodPost, "/v1/auth/logout", f.acmeToken, "", ""); res.code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/me", ""); res.code != http.StatusUnauthorized || res.problem(t) != "unauthorized" {
		t.Fatalf("after logout: %d %s", res.code, res.raw)
	}
}

func TestTenantBoundaries(t *testing.T) {
	f := newAPIFixture(t, nil)
	account := mobileSession(t, f.store, "owner@acme.test", "")
	for _, tc := range []struct {
		name, token, slug string
		code              int
		problem           string
	}{
		{"no session", "", "acme", http.StatusUnauthorized, "unauthorized"},
		{"forged session", "not-a-token", "acme", http.StatusUnauthorized, "unauthorized"},
		{"another organization named", f.acmeToken, "globex", http.StatusForbidden, "organization_mismatch"},
		{"unknown organization named", f.acmeToken, "no-such-org", http.StatusForbidden, "organization_mismatch"},
		{"staff outside a support session", f.masterToken, "", http.StatusForbidden, "platform_console_only"},
		{"an account session", account, "", http.StatusForbidden, "organization_required"},
	} {
		res := do(t, f.h, http.MethodGet, "/v1/devices", tc.token, tc.slug, "")
		if res.code != tc.code || res.problem(t) != tc.problem {
			t.Errorf("%s: %d %s, want %d %s", tc.name, res.code, res.raw, tc.code, tc.problem)
		}
	}
	// Organization members never reach the platform.
	if res := do(t, f.h, http.MethodGet, "/v1/platform/orgs", f.acmeToken, "", ""); res.code != http.StatusForbidden {
		t.Fatalf("owner on the platform: %d %s", res.code, res.raw)
	}
	ctx := context.Background()
	if _, err := f.store.SuspendOrg(ctx, f.acmeID, "unpaid"); err != nil {
		t.Fatal(err)
	}
	if res := f.acme(t, http.MethodGet, "/v1/devices", ""); res.code != http.StatusForbidden || res.problem(t) != "organization_suspended" {
		t.Fatalf("suspended: %d %s", res.code, res.raw)
	}
	if _, err := f.store.ReactivateOrg(ctx, f.acmeID); err != nil {
		t.Fatal(err)
	}
	// Removed members lose their sessions at once.
	ed := addMember(t, f.store, f.acmeID, "ed@acme.test", store.RoleEditor)
	edTok := mobileSession(t, f.store, "ed@acme.test", "acme")
	if err := f.store.RemoveMembership(ctx, f.acmeID, ed.ID); err != nil {
		t.Fatal(err)
	}
	if res := do(t, f.h, http.MethodGet, "/v1/devices", edTok, "acme", ""); res.code != http.StatusUnauthorized {
		t.Fatalf("removed member: %d %s", res.code, res.raw)
	}
	// An organization that newly requires a second factor stops sessions
	// that did not prove one.
	viewer := addMember(t, f.store, f.acmeID, "vi@acme.test", store.RoleViewer)
	tok, _, err := f.store.CreateSession(ctx, store.NewSession{
		UserID: viewer.ID, Scope: store.ScopeOrg, Kind: store.KindMobile,
		OrgID: f.acmeID, Idle: time.Hour, TTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res := do(t, f.h, http.MethodGet, "/v1/devices", tok, "", ""); res.code != http.StatusOK {
		t.Fatalf("before the policy: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/org", `{"mfa_required":true}`); res.code != http.StatusOK || res.body["mfa_required"] != true {
		t.Fatalf("require MFA: %d %s", res.code, res.raw)
	}
	if res := do(t, f.h, http.MethodGet, "/v1/devices", tok, "", ""); res.code != http.StatusForbidden || res.problem(t) != "mfa_required" {
		t.Fatalf("after the policy: %d %s", res.code, res.raw)
	}
	// Deleting the organization ends everything in it.
	if _, err := f.store.DeleteOrg(ctx, f.acmeID); err != nil {
		t.Fatal(err)
	}
	if res := f.acme(t, http.MethodGet, "/v1/devices", ""); res.code != http.StatusUnauthorized {
		t.Fatalf("deleted: %d %s", res.code, res.raw)
	}
}

func TestSignInIsThrottledPerAccount(t *testing.T) {
	f := newAPIFixture(t, nil)
	f.member(t, "ed@acme.test", store.RoleEditor)
	for i := range 10 {
		if res := login(t, f.h, "ed@acme.test", "wrong password!", "acme"); res.code != http.StatusUnauthorized {
			t.Fatalf("failure %d: %d %s", i+1, res.code, res.raw)
		}
	}
	// Past the limit even the right password is refused, so guessing on
	// cannot tell a hit from a miss.
	res := login(t, f.h, "ed@acme.test", testPassword, "acme")
	if res.code != http.StatusTooManyRequests || res.problem(t) != "rate_limited" || res.header.Get("Retry-After") == "" {
		t.Fatalf("after 10 failures: %d %v %s", res.code, res.header, res.raw)
	}
	// Another account is unaffected; staff here sign in to the console,
	// which needs an authenticator.
	if res := login(t, f.h, "boss@nexiq.app", testPassword, ""); res.code != http.StatusOK || res.body["status"] != "mfa_enrollment_required" {
		t.Fatalf("another account: %d %s", res.code, res.raw)
	}
	if _, err := f.store.PurgeRateLimits(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	session(t, login(t, f.h, "ed@acme.test", testPassword, "acme"))
}

// With a base domain the API host no longer signs staff in: that is the
// console's job.
func TestStaffSignInOnlyOnTheConsole(t *testing.T) {
	s := seed(t)
	srv := newAPIServer(s, tenancy.Resolver{Base: "nexiq.test"}, nil)
	res := doHost(t, srv.h, "api.nexiq.test", http.MethodPost, "/v1/auth/login", "", "",
		`{"email":"boss@nexiq.app","password":"`+testPassword+`"}`, nil)
	if res.code != http.StatusUnauthorized {
		t.Fatalf("staff on api.: %d %s", res.code, res.raw)
	}
}

func TestPasswordRehashOnSignIn(t *testing.T) {
	f := newAPIFixture(t, nil)
	f.member(t, "old@acme.test", store.RoleEditor)
	ctx := context.Background()
	u, _ := f.store.UserByEmail(ctx, "old@acme.test")
	// A hash made with weaker parameters, as an older release would have.
	if err := f.store.RehashPassword(ctx, u.ID, weakHash(testPassword)); err != nil {
		t.Fatal(err)
	}
	session(t, login(t, f.h, "old@acme.test", testPassword, "acme"))
	u, _ = f.store.UserByEmail(ctx, "old@acme.test")
	if auth.NeedsRehash(u.PasswordHash) {
		t.Fatalf("still weak: %s", u.PasswordHash)
	}
}
