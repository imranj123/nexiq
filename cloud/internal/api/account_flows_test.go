package api_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// apiFlows is the API host of a platform with a base domain, as the mobile
// app sees it, with its outgoing mail recorded.
type apiFlows struct {
	s   *store.Store
	srv *apiServer
}

func newFlows(t *testing.T) *apiFlows {
	t.Helper()
	s := seed(t)
	return &apiFlows{s: s, srv: newAPIServer(s, tenancy.Resolver{Base: base, Scheme: "https"}, nil)}
}

func (f *apiFlows) do(t *testing.T, method, path, token, slug, body string) response {
	t.Helper()
	return doHost(t, f.srv.h, "api."+base, method, path, token, slug, body, nil)
}

func TestPasswordReset(t *testing.T) {
	f := newFlows(t)
	acme, _ := f.s.OrgBySlug(context.Background(), "acme")
	addMember(t, f.s, acme.ID, "ed@acme.test", store.RoleEditor)
	old := mobileSession(t, f.s, "ed@acme.test", "acme")

	for _, email := range []string{"ed@acme.test", "nobody@acme.test"} {
		if r := f.do(t, http.MethodPost, "/v1/auth/password/forgot", "", "", `{"email":"`+email+`"}`); r.code != http.StatusAccepted {
			t.Fatalf("forgot %s: %d %s", email, r.code, r.raw)
		}
	}
	if n := f.srv.mail.count("nobody@acme.test", mail.ResetPassword); n != 0 {
		t.Fatal("mailed an unknown address")
	}
	msg := f.srv.mail.last(t, "ed@acme.test", mail.ResetPassword)
	if !strings.HasPrefix(msg.Data["action_url"], "https://app."+base+"/reset-password?token=") {
		t.Fatalf("link %s", msg.Data["action_url"])
	}
	tok := tokenIn(t, msg.Data["action_url"])

	if r := f.do(t, http.MethodPost, "/v1/auth/password/reset", "", "", `{"token":"`+tok+`","new_password":"short"}`); r.code != http.StatusUnprocessableEntity || r.problem(t) != "weak_password" {
		t.Fatalf("weak: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/auth/password/reset", "", "", `{"token":"`+tok+`","new_password":"a whole new passphrase"}`); r.code != http.StatusNoContent {
		t.Fatalf("reset: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/auth/password/reset", "", "", `{"token":"`+tok+`","new_password":"yet another passphrase"}`); r.code != http.StatusUnprocessableEntity || r.problem(t) != "token_invalid" {
		t.Fatalf("token reused: %d %s", r.code, r.raw)
	}
	// Everyone signed in is signed out; the new password works.
	if r := f.do(t, http.MethodGet, "/v1/me", old, "", ""); r.code != http.StatusUnauthorized {
		t.Fatalf("old session: %d", r.code)
	}
	if r := f.do(t, http.MethodPost, "/v1/auth/login", "", "acme", `{"email":"ed@acme.test","password":"a whole new passphrase"}`); r.body["status"] != "signed_in" {
		t.Fatalf("login with the new password: %s", r.raw)
	}
	f.srv.mail.last(t, "ed@acme.test", mail.SecurityNotice)

	// Asking over and over is limited per address.
	for range 3 {
		f.do(t, http.MethodPost, "/v1/auth/password/forgot", "", "", `{"email":"ed@acme.test"}`)
	}
	if r := f.do(t, http.MethodPost, "/v1/auth/password/forgot", "", "", `{"email":"ed@acme.test"}`); r.code != http.StatusTooManyRequests {
		t.Fatalf("forgot limit: %d", r.code)
	}
}

func TestChangePasswordAndSessions(t *testing.T) {
	f := newFlows(t)
	acme, _ := f.s.OrgBySlug(context.Background(), "acme")
	addMember(t, f.s, acme.ID, "ed@acme.test", store.RoleEditor)
	a := mobileSession(t, f.s, "ed@acme.test", "acme")
	b := mobileSession(t, f.s, "ed@acme.test", "")

	list := decodeArray(t, f.do(t, http.MethodGet, "/v1/account/sessions", a, "", "").raw)
	if len(list) != 2 {
		t.Fatalf("sessions %v", list)
	}
	if r := f.do(t, http.MethodPost, "/v1/account/password", a, "", `{"current_password":"wrong password!","new_password":"a whole new passphrase"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong current password: %d", r.code)
	}
	if r := f.do(t, http.MethodPost, "/v1/account/password", a, "", `{"current_password":"`+testPassword+`","new_password":"a whole new passphrase"}`); r.code != http.StatusNoContent {
		t.Fatalf("change: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/me", b, "", ""); r.code != http.StatusUnauthorized {
		t.Fatal("the other session survived a password change")
	}
	if r := f.do(t, http.MethodGet, "/v1/me", a, "", ""); r.code != http.StatusOK {
		t.Fatal("the changing session was ended")
	}
	c := mobileSession(t, f.s, "ed@acme.test", "")
	if r := f.do(t, http.MethodPost, "/v1/account/sessions/revoke-others", a, "", ""); r.code != http.StatusOK || r.body["revoked"] != float64(1) {
		t.Fatalf("revoke others: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/me", c, "", ""); r.code != http.StatusUnauthorized {
		t.Fatal("revoke-others left a session")
	}
}

func TestMFASettings(t *testing.T) {
	f := newFlows(t)
	acme, _ := f.s.OrgBySlug(context.Background(), "acme")
	addMember(t, f.s, acme.ID, "ed@acme.test", store.RoleEditor)
	tok := mobileSession(t, f.s, "ed@acme.test", "acme")

	setup := f.do(t, http.MethodPost, "/v1/account/mfa", tok, "", "")
	secret, _ := setup.body["secret"].(string)
	if setup.code != http.StatusOK || secret == "" {
		t.Fatalf("setup: %d %s", setup.code, setup.raw)
	}
	st := setup.body["setup_token"].(string)
	if r := f.do(t, http.MethodPost, "/v1/account/mfa/confirm", tok, "", `{"setup_token":"`+st+`","code":"000000"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("wrong code: %d", r.code)
	}
	// A setup token is bound to its account.
	other := mobileSession(t, f.s, "owner@acme.test", "acme")
	code, _ := auth.TOTPCode(secret, auth.TOTPStep(time.Now()))
	if r := f.do(t, http.MethodPost, "/v1/account/mfa/confirm", other, "", `{"setup_token":"`+st+`","code":"`+code+`"}`); r.code != http.StatusConflict {
		t.Fatalf("someone else's setup token: %d %s", r.code, r.raw)
	}
	on := f.do(t, http.MethodPost, "/v1/account/mfa/confirm", tok, "", `{"setup_token":"`+st+`","code":"`+code+`"}`)
	if codes, _ := on.body["recovery_codes"].([]any); on.code != http.StatusOK || len(codes) != 10 {
		t.Fatalf("confirm: %d %s", on.code, on.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/me", tok, "", ""); r.body["mfa_enabled"] != true {
		t.Fatalf("me: %s", r.raw)
	}
	// Turning it off needs the password and a fresh code.
	next, _ := auth.TOTPCode(secret, auth.TOTPStep(time.Now())+1)
	if r := f.do(t, http.MethodPost, "/v1/account/mfa/disable", tok, "", `{"password":"`+testPassword+`","code":"`+code+`"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("disable with a used code: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/account/mfa/disable", tok, "", `{"password":"`+testPassword+`","code":"`+next+`"}`); r.code != http.StatusNoContent {
		t.Fatalf("disable: %d %s", r.code, r.raw)
	}
	// Owners may not turn it off at all.
	owner, _ := f.s.UserByEmail(context.Background(), "owner@acme.test")
	sealed, _ := testBox().Seal(secret, "totp")
	if err := f.s.EnableMFA(context.Background(), owner.ID, sealed, nil); err != nil {
		t.Fatal(err)
	}
	if r := f.do(t, http.MethodPost, "/v1/account/mfa/disable", other, "", `{"password":"`+testPassword+`","code":"000000"}`); r.code != http.StatusConflict || r.problem(t) != "mfa_required" {
		t.Fatalf("owner disabling: %d %s", r.code, r.raw)
	}
}

func TestEmailVerificationAndFindWorkspaces(t *testing.T) {
	f := newFlows(t)
	ctx := context.Background()
	u, err := f.s.CreateAccount(ctx, store.NewAccount{Email: "new@acme.test", PasswordHash: hashOnce()})
	if err != nil {
		t.Fatal(err)
	}
	acme, _ := f.s.OrgBySlug(ctx, "acme")
	if _, err := f.s.AddMembership(ctx, acme.ID, u.ID, store.RoleViewer, nil); err != nil {
		t.Fatal(err)
	}
	tok := mobileSession(t, f.s, "new@acme.test", "")
	if r := f.do(t, http.MethodPost, "/v1/account/email/verify", tok, "", ""); r.code != http.StatusAccepted {
		t.Fatalf("resend: %d %s", r.code, r.raw)
	}
	link := f.srv.mail.last(t, "new@acme.test", mail.VerifyEmail).Data["action_url"]
	if r := f.do(t, http.MethodPost, "/v1/auth/email/verify", "", "", `{"token":"`+tokenIn(t, link)+`"}`); r.code != http.StatusNoContent {
		t.Fatalf("verify: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/me", tok, "", ""); r.body["email_verified"] != true {
		t.Fatalf("me: %s", r.raw)
	}

	for _, email := range []string{"new@acme.test", "nobody@x.test", "boss@nexiq.app"} {
		if r := f.do(t, http.MethodPost, "/v1/auth/find-workspaces", "", "", `{"email":"`+email+`"}`); r.code != http.StatusAccepted {
			t.Fatalf("find %s: %d", email, r.code)
		}
	}
	m := f.srv.mail.last(t, "new@acme.test", mail.Workspaces)
	if !strings.Contains(m.Data["orgs"], "https://acme."+base+"/") {
		t.Fatalf("workspaces mail %v", m.Data)
	}
	if f.srv.mail.count("nobody@x.test", mail.Workspaces)+f.srv.mail.count("boss@nexiq.app", mail.Workspaces) != 0 {
		t.Fatal("mailed an address with no workspaces")
	}
}

func TestInvitations(t *testing.T) {
	f := newFlows(t)
	ctx := context.Background()
	acme, _ := f.s.OrgBySlug(ctx, "acme")
	owner := mobileSession(t, f.s, "owner@acme.test", "acme")
	addMember(t, f.s, acme.ID, "admin@acme.test", store.RoleAdmin)
	admin := mobileSession(t, f.s, "admin@acme.test", "acme")

	// Admins invite, but only owners make owners.
	if r := f.do(t, http.MethodPost, "/v1/org/invites", admin, "", `{"email":"boss2@acme.test","role":"owner"}`); r.code != http.StatusForbidden {
		t.Fatalf("admin inviting an owner: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/org/invites", admin, "", `{"email":"boss@nexiq.app","role":"viewer"}`); r.code != http.StatusConflict || r.problem(t) != "staff_account" {
		t.Fatalf("inviting staff: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/org/invites", admin, "", `{"email":"owner@acme.test","role":"viewer"}`); r.code != http.StatusConflict || r.problem(t) != "already_member" {
		t.Fatalf("inviting a member: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/org/invites", admin, "", `{"email":"new@acme.test","role":"viewer","workspace_ids":["ws_nope"]}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("a foreign workspace: %d %s", r.code, r.raw)
	}
	inv := f.do(t, http.MethodPost, "/v1/org/invites", admin, "", `{"email":"New@Acme.test","role":"publisher"}`)
	if inv.code != http.StatusCreated || inv.body["email"] != "new@acme.test" {
		t.Fatalf("invite: %d %s", inv.code, inv.raw)
	}
	link := f.srv.mail.last(t, "new@acme.test", mail.Invite).Data["action_url"]
	token := tokenIn(t, link)
	info := f.do(t, http.MethodGet, "/v1/invites/"+token, "", "", "")
	if info.code != http.StatusOK || info.body["org_slug"] != "acme" || info.body["account_exists"] != false {
		t.Fatalf("invite info: %d %s", info.code, info.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/invites/"+token+"/accept", "", "", `{"name":"Nia","password":"short"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("weak password: %d %s", r.code, r.raw)
	}
	acc := f.do(t, http.MethodPost, "/v1/invites/"+token+"/accept", "", "", `{"name":"Nia","password":"`+testPassword+`"}`)
	if acc.code != http.StatusOK || acc.body["sign_in_url"] != "https://acme."+base+"/login" {
		t.Fatalf("accept: %d %s", acc.code, acc.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/invites/"+token+"/accept", "", "", `{"password":"`+testPassword+`"}`); r.code != http.StatusNotFound {
		t.Fatalf("accepted twice: %d", r.code)
	}
	s := session(t, f.do(t, http.MethodPost, "/v1/auth/login", "", "acme", `{"email":"new@acme.test","password":"`+testPassword+`"}`))
	if s["role"] != "publisher" {
		t.Fatalf("new member %v", s)
	}

	// An existing account accepts with its own password.
	if r := f.do(t, http.MethodPost, "/v1/org/invites", owner, "", `{"email":"owner@globex.test","role":"viewer"}`); r.code != http.StatusCreated {
		t.Fatalf("invite existing: %d %s", r.code, r.raw)
	}
	tok2 := tokenIn(t, f.srv.mail.last(t, "owner@globex.test", mail.Invite).Data["action_url"])
	if r := f.do(t, http.MethodPost, "/v1/invites/"+tok2+"/accept", "", "", `{"password":"wrong password!"}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("existing, wrong password: %d", r.code)
	}
	if r := f.do(t, http.MethodPost, "/v1/invites/"+tok2+"/accept", "", "", `{"password":"`+testPassword+`"}`); r.code != http.StatusOK {
		t.Fatalf("existing accepts: %d %s", r.code, r.raw)
	}
	globexOwner, _ := f.s.UserByEmail(ctx, "owner@globex.test")
	if orgs, _ := f.s.OrgsOfUser(ctx, globexOwner.ID); len(orgs) != 2 {
		t.Fatalf("orgs after accepting: %v", orgs)
	}

	// Revoke and resend.
	inv3 := f.do(t, http.MethodPost, "/v1/org/invites", owner, "", `{"email":"late@acme.test","role":"viewer"}`)
	id := inv3.body["id"].(string)
	if r := f.do(t, http.MethodPost, "/v1/org/invites/"+id+"/resend", owner, "", ""); r.code != http.StatusOK {
		t.Fatalf("resend: %d", r.code)
	}
	if f.srv.mail.count("late@acme.test", mail.Invite) != 2 {
		t.Fatal("resend sent nothing")
	}
	if r := f.do(t, http.MethodDelete, "/v1/org/invites/"+id, owner, "", ""); r.code != http.StatusNoContent {
		t.Fatalf("revoke: %d", r.code)
	}
	if list := decodeArray(t, f.do(t, http.MethodGet, "/v1/org/invites", owner, "", "").raw); len(list) != 0 {
		t.Fatalf("open invites %v", list)
	}
}

func TestMembersAndOwners(t *testing.T) {
	f := newFlows(t)
	ctx := context.Background()
	acme, _ := f.s.OrgBySlug(ctx, "acme")
	ownerUser, _ := f.s.UserByEmail(ctx, "owner@acme.test")
	owner := mobileSession(t, f.s, "owner@acme.test", "acme")
	adminUser := addMember(t, f.s, acme.ID, "admin@acme.test", store.RoleAdmin)
	admin := mobileSession(t, f.s, "admin@acme.test", "acme")
	ed := addMember(t, f.s, acme.ID, "ed@acme.test", store.RoleEditor)
	ws, _ := f.s.CreateWorkspace(ctx, acme.ID, "Lobby")

	if list := decodeArray(t, f.do(t, http.MethodGet, "/v1/org/members", admin, "", "").raw); len(list) != 3 {
		t.Fatalf("members %v", list)
	}
	if r := f.do(t, http.MethodPatch, "/v1/org/members/"+ed.ID, admin, "", `{"role":"publisher","workspace_ids":["`+ws.ID+`"]}`); r.code != http.StatusOK || r.body["role"] != "publisher" {
		t.Fatalf("admin changes editor: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPatch, "/v1/org/members/"+ownerUser.ID, admin, "", `{"role":"viewer"}`); r.code != http.StatusForbidden {
		t.Fatalf("admin demotes owner: %d", r.code)
	}
	if r := f.do(t, http.MethodPatch, "/v1/org/members/"+ownerUser.ID, owner, "", `{"role":"admin"}`); r.code != http.StatusConflict || r.problem(t) != "last_owner" {
		t.Fatalf("last owner steps down: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPatch, "/v1/org/members/"+adminUser.ID, owner, "", `{"role":"owner"}`); r.code != http.StatusOK {
		t.Fatalf("promote: %d", r.code)
	}
	if r := f.do(t, http.MethodPatch, "/v1/org/members/"+ownerUser.ID, owner, "", `{"role":"admin"}`); r.code != http.StatusOK {
		t.Fatalf("step down with another owner: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodDelete, "/v1/org/members/"+ed.ID, admin, "", ""); r.code != http.StatusNoContent {
		t.Fatalf("remove: %d", r.code)
	}
	audit := f.do(t, http.MethodGet, "/v1/org/audit?action=member.", admin, "", "")
	if items := audit.items(t); len(items) < 4 {
		t.Fatalf("audit %s", audit.raw)
	}
	// Another organization's audit is out of reach.
	globex := mobileSession(t, f.s, "owner@globex.test", "globex")
	if items := f.do(t, http.MethodGet, "/v1/org/audit", globex, "", "").items(t); len(items) != 0 {
		t.Fatalf("globex sees %v", items)
	}
}

func TestPlatformOrganizations(t *testing.T) {
	f := newFlows(t)
	ctx := context.Background()
	boss := mobilePlatform(t, f.s, "boss@nexiq.app")
	addAccount(t, f.s, "help@nexiq.app", store.PlatformSupport)
	help := mobilePlatform(t, f.s, "help@nexiq.app")

	if r := f.do(t, http.MethodGet, "/v1/platform/slugs/admin", boss, "", ""); r.body["available"] != false || r.body["reason"] != "invalid" {
		t.Fatalf("reserved slug: %s", r.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/platform/slugs/acme", boss, "", ""); r.body["available"] != false || r.body["reason"] != "taken" {
		t.Fatalf("taken slug: %s", r.raw)
	}
	body := `{"name":"Initech","slug":"initech","owner_email":"bill@initech.test"}`
	if r := f.do(t, http.MethodPost, "/v1/platform/orgs", help, "", body); r.code != http.StatusForbidden {
		t.Fatalf("support creating: %d", r.code)
	}
	created := f.do(t, http.MethodPost, "/v1/platform/orgs", boss, "", body)
	org, _ := created.body["org"].(map[string]any)
	if created.code != http.StatusCreated || org["slug"] != "initech" || org["url"] != "https://initech."+base+"/" {
		t.Fatalf("create: %d %s", created.code, created.raw)
	}
	id := org["id"].(string)
	inviteMail := f.srv.mail.last(t, "bill@initech.test", mail.Invite)
	if inviteMail.Data["role"] != "owner" || inviteMail.Data["org_name"] != "Initech" {
		t.Fatalf("owner invite %v", inviteMail.Data)
	}
	if r := f.do(t, http.MethodPost, "/v1/platform/orgs", boss, "", body); r.code != http.StatusConflict {
		t.Fatalf("duplicate slug: %d", r.code)
	}

	list := f.do(t, http.MethodGet, "/v1/platform/orgs?q=init", help, "", "")
	if items := list.items(t); len(items) != 1 {
		t.Fatalf("search: %s", list.raw)
	}
	got := f.do(t, http.MethodGet, "/v1/platform/orgs/"+id, help, "", "")
	if u, _ := got.body["usage"].(map[string]any); got.code != http.StatusOK || u == nil {
		t.Fatalf("get: %d %s", got.code, got.raw)
	}

	// The slug moves; the old one is kept for redirects and not reusable.
	if r := f.do(t, http.MethodPost, "/v1/platform/orgs/"+id+"/slug", boss, "", `{"slug":"initech-corp"}`); r.code != http.StatusOK || r.body["slug"] != "initech-corp" {
		t.Fatalf("slug: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/platform/slugs/initech", boss, "", ""); r.body["available"] != false {
		t.Fatalf("former slug available: %s", r.raw)
	}
	acme, _ := f.s.OrgBySlug(ctx, "acme")
	if r := f.do(t, http.MethodPost, "/v1/platform/orgs/"+acme.ID+"/slug", boss, "", `{"slug":"initech"}`); r.code != http.StatusConflict {
		t.Fatalf("taking a former slug: %d %s", r.code, r.raw)
	}

	// Suspend, reactivate, delete, restore.
	acmeTok := mobileSession(t, f.s, "owner@acme.test", "acme")
	if r := f.do(t, http.MethodPost, "/v1/platform/orgs/"+acme.ID+"/suspend", boss, "", `{"reason":"unpaid"}`); r.code != http.StatusOK || r.body["status"] != "suspended" {
		t.Fatalf("suspend: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/devices", acmeTok, "", ""); r.problem(t) != "organization_suspended" {
		t.Fatalf("suspended member: %s", r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/auth/login", "", "acme", `{"email":"owner@acme.test","password":"`+testPassword+`"}`); r.code != http.StatusForbidden {
		t.Fatalf("sign-in to a suspended org: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/platform/orgs/"+acme.ID+"/reactivate", boss, "", ""); r.body["status"] != "active" {
		t.Fatalf("reactivate: %s", r.raw)
	}
	if r := f.do(t, http.MethodDelete, "/v1/platform/orgs/"+acme.ID, boss, "", ""); r.code != http.StatusOK || r.body["deleted_at"] == nil {
		t.Fatalf("delete: %d %s", r.code, r.raw)
	}
	if items := f.do(t, http.MethodGet, "/v1/platform/orgs?status=deleted", boss, "", "").items(t); len(items) != 1 {
		t.Fatalf("deleted list %v", items)
	}
	if r := f.do(t, http.MethodPost, "/v1/platform/orgs/"+acme.ID+"/restore", boss, "", ""); r.code != http.StatusOK || r.body["deleted_at"] != nil {
		t.Fatalf("restore: %d %s", r.code, r.raw)
	}

	stats := f.do(t, http.MethodGet, "/v1/platform/stats", help, "", "")
	if stats.code != http.StatusOK || stats.body["organizations"] != float64(3) {
		t.Fatalf("stats: %s", stats.raw)
	}
	audit := f.do(t, http.MethodGet, "/v1/platform/audit?action=org.&org_id="+acme.ID, help, "", "")
	if items := audit.items(t); len(items) != 4 || items[0]["ip"] != nil {
		t.Fatalf("platform audit: %s", audit.raw)
	}
}

func TestStaffManagement(t *testing.T) {
	f := newFlows(t)
	ctx := context.Background()
	boss := mobilePlatform(t, f.s, "boss@nexiq.app")
	bossUser, _ := f.s.UserByEmail(ctx, "boss@nexiq.app")

	if r := f.do(t, http.MethodPost, "/v1/platform/staff/invites", boss, "", `{"email":"owner@acme.test","role":"platform_support"}`); r.code != http.StatusConflict {
		t.Fatalf("a member as staff: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodPost, "/v1/platform/staff/invites", boss, "", `{"email":"ops@nexiq.app","role":"platform_support"}`); r.code != http.StatusCreated {
		t.Fatalf("invite staff: %d %s", r.code, r.raw)
	}
	m := f.srv.mail.last(t, "ops@nexiq.app", mail.StaffInvite)
	if !strings.HasPrefix(m.Data["action_url"], "https://admin."+base+"/invite?token=") {
		t.Fatalf("staff invite link %s", m.Data["action_url"])
	}
	if r := f.do(t, http.MethodPost, "/v1/invites/"+tokenIn(t, m.Data["action_url"])+"/accept", "", "", `{"name":"Ops","password":"`+testPassword+`"}`); r.body["sign_in_url"] != "https://admin."+base+"/login" {
		t.Fatalf("accept staff: %s", r.raw)
	}
	ops, err := f.s.UserByEmail(ctx, "ops@nexiq.app")
	if err != nil || ops.PlatformRole != store.PlatformSupport {
		t.Fatalf("staff account %+v %v", ops, err)
	}
	if list := decodeArray(t, f.do(t, http.MethodGet, "/v1/platform/staff", boss, "", "").raw); len(list) != 2 {
		t.Fatalf("staff %v", list)
	}
	if r := f.do(t, http.MethodPatch, "/v1/platform/staff/"+bossUser.ID, boss, "", `{"status":"disabled"}`); r.code != http.StatusConflict {
		t.Fatalf("disabling oneself: %d", r.code)
	}
	opsTok := mobilePlatform(t, f.s, "ops@nexiq.app")
	if r := f.do(t, http.MethodPatch, "/v1/platform/staff/"+ops.ID, boss, "", `{"status":"disabled"}`); r.code != http.StatusOK {
		t.Fatalf("disable: %d %s", r.code, r.raw)
	}
	if r := f.do(t, http.MethodGet, "/v1/platform/stats", opsTok, "", ""); r.code != http.StatusUnauthorized {
		t.Fatalf("disabled staff session: %d", r.code)
	}
}

func TestInventoryImport(t *testing.T) {
	f := newFlows(t)
	boss := mobilePlatform(t, f.s, "boss@nexiq.app")
	csv := "serial,model,org_slug\\nSN-1,raspberry-pi-5,acme\\nSN-2,raspberry-pi-4\\nSN-1,raspberry-pi-5\\nSN-3,raspberry-pi-4,nope\\nbad-line\\n"
	r := f.do(t, http.MethodPost, "/v1/inventory/devices/import", boss, "", `{"csv":"`+csv+`"}`)
	errs, _ := r.body["errors"].([]any)
	if r.code != http.StatusOK || r.body["created"] != float64(2) || len(errs) != 3 {
		t.Fatalf("import: %d %s", r.code, r.raw)
	}
	shipped := f.do(t, http.MethodGet, "/v1/inventory/devices?status=shipped", boss, "", "")
	if items := shipped.items(t); len(items) != 1 {
		t.Fatalf("shipped: %s", shipped.raw)
	}
}

// mobilePlatform is a staff member's console session on the API host.
func mobilePlatform(t *testing.T, s *store.Store, email string) string {
	t.Helper()
	return mobileSession(t, s, email, "")
}
