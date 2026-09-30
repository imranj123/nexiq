package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

type idFixture struct {
	s          *store.Store
	acme, beta *store.Organization
	owner      *store.User
	staff      *store.User
}

func newIDFixture(t *testing.T) *idFixture {
	t.Helper()
	ctx := context.Background()
	f := &idFixture{s: store.New(testdb.NewPools(t))}
	var err error
	if f.acme, err = f.s.CreateOrg(ctx, "Acme", "acme"); err != nil {
		t.Fatal(err)
	}
	if f.beta, err = f.s.CreateOrg(ctx, "Beta", "beta"); err != nil {
		t.Fatal(err)
	}
	f.owner = f.account(t, "owner@acme.test", "")
	f.join(t, f.acme, f.owner, store.RoleOwner)
	f.staff = f.account(t, "staff@nexiq.app", store.PlatformSupport)
	return f
}

func (f *idFixture) account(t *testing.T, email, platformRole string) *store.User {
	t.Helper()
	u, err := f.s.CreateAccount(context.Background(), store.NewAccount{
		Email: email, PasswordHash: "hash", Name: email, PlatformRole: platformRole, EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("CreateAccount %s: %v", email, err)
	}
	return u
}

func (f *idFixture) join(t *testing.T, org *store.Organization, u *store.User, role string) {
	t.Helper()
	if _, err := f.s.AddMembership(context.Background(), org.ID, u.ID, role, nil); err != nil {
		t.Fatalf("AddMembership: %v", err)
	}
}

func (f *idFixture) orgSession(t *testing.T, u *store.User, org *store.Organization) string {
	t.Helper()
	tok, _, err := f.s.CreateSession(context.Background(), store.NewSession{
		UserID: u.ID, Scope: store.ScopeOrg, Kind: store.KindWeb, OrgID: org.ID, Host: org.Slug + ".nexiq.test",
		Idle: time.Hour, TTL: 24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	return tok
}

func TestAccounts(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()

	if _, err := f.s.CreateAccount(ctx, store.NewAccount{Email: "OWNER@acme.test", PasswordHash: "h"}); !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("duplicate email in another case: %v", err)
	}
	got, err := f.s.UserByEmail(ctx, " Owner@ACME.test ")
	if err != nil || got.ID != f.owner.ID || got.IsStaff() || got.EmailVerifiedAt == nil {
		t.Fatalf("UserByEmail: %+v %v", got, err)
	}
	if staff, _ := f.s.UserByID(ctx, f.staff.ID); !staff.IsStaff() || staff.PlatformRole != store.PlatformSupport {
		t.Fatalf("staff account: %+v", staff)
	}
	if list, err := f.s.ListStaff(ctx); err != nil || len(list) != 1 || list[0].ID != f.staff.ID {
		t.Fatalf("ListStaff: %v %v", list, err)
	}

	// Staff and members stay separate accounts.
	if _, err := f.s.AddMembership(ctx, f.acme.ID, f.staff.ID, store.RoleViewer, nil); !errors.Is(err, store.ErrStaffMember) {
		t.Fatalf("staff joining an org: %v", err)
	}
	if err := f.s.SetPlatformRole(ctx, f.owner.ID, store.PlatformAdmin); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("making a member staff: %v", err)
	}
	if err := f.s.SetPlatformRole(ctx, f.staff.ID, store.PlatformAdmin); err != nil {
		t.Fatalf("promoting staff: %v", err)
	}

	before := got.PasswordChangedAt
	time.Sleep(10 * time.Millisecond)
	if err := f.s.SetPassword(ctx, f.owner.ID, "new-hash"); err != nil {
		t.Fatal(err)
	}
	if u, _ := f.s.UserByID(ctx, f.owner.ID); u.PasswordHash != "new-hash" || !u.PasswordChangedAt.After(before) {
		t.Fatalf("SetPassword: %+v", u)
	}

	// MFA and recovery codes.
	if err := f.s.EnableMFA(ctx, f.owner.ID, "sealed", []string{"c1", "c2"}); err != nil {
		t.Fatal(err)
	}
	if u, _ := f.s.UserByID(ctx, f.owner.ID); !u.MFAEnabled() || u.MFASecret != "sealed" {
		t.Fatalf("EnableMFA: %+v", u)
	}
	if ok, _ := f.s.UseRecoveryCode(ctx, f.owner.ID, "c1"); !ok {
		t.Fatal("recovery code refused")
	}
	if ok, _ := f.s.UseRecoveryCode(ctx, f.owner.ID, "c1"); ok {
		t.Fatal("recovery code accepted twice")
	}
	if n, _ := f.s.RecoveryCodesLeft(ctx, f.owner.ID); n != 1 {
		t.Fatalf("codes left %d", n)
	}
	if err := f.s.DisableMFA(ctx, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	if u, _ := f.s.UserByID(ctx, f.owner.ID); u.MFAEnabled() || u.MFASecret != "" {
		t.Fatalf("DisableMFA: %+v", u)
	}
	if n, _ := f.s.RecoveryCodesLeft(ctx, f.owner.ID); n != 0 {
		t.Fatalf("codes left after disabling: %d", n)
	}
}

func TestMemberships(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()
	ed := f.account(t, "ed@acme.test", "")
	f.join(t, f.acme, ed, store.RoleEditor)
	f.join(t, f.beta, ed, store.RoleViewer)

	if _, err := f.s.AddMembership(ctx, f.acme.ID, ed.ID, store.RoleViewer, nil); !errors.Is(err, store.ErrAlreadyMember) {
		t.Fatalf("duplicate membership: %v", err)
	}
	orgs, err := f.s.OrgsOfUser(ctx, ed.ID)
	if err != nil || len(orgs) != 2 || orgs[0].Org.Slug != "acme" || orgs[0].Role != store.RoleEditor || orgs[1].Role != store.RoleViewer {
		t.Fatalf("OrgsOfUser: %+v %v", orgs, err)
	}
	members, err := f.s.ListMembers(ctx, f.acme.ID)
	if err != nil || len(members) != 2 || members[0].Role != store.RoleOwner || members[1].Email != "ed@acme.test" {
		t.Fatalf("ListMembers: %+v %v", members, err)
	}

	// The last owner stays.
	if _, err := f.s.UpdateMembership(ctx, f.acme.ID, f.owner.ID, store.RoleAdmin, nil); !errors.Is(err, store.ErrLastOwner) {
		t.Fatalf("demoting the last owner: %v", err)
	}
	if err := f.s.RemoveMembership(ctx, f.acme.ID, f.owner.ID); !errors.Is(err, store.ErrLastOwner) {
		t.Fatalf("removing the last owner: %v", err)
	}
	if _, err := f.s.UpdateMembership(ctx, f.acme.ID, ed.ID, store.RoleOwner, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateMembership(ctx, f.acme.ID, f.owner.ID, store.RoleAdmin, []string{"ws_1"}); err != nil {
		t.Fatalf("demoting an owner while another remains: %v", err)
	}
	if m, _ := f.s.MembershipOf(ctx, f.acme.ID, f.owner.ID); m.Role != store.RoleAdmin || len(m.WorkspaceIDs) != 1 {
		t.Fatalf("updated membership: %+v", m)
	}

	// Removal ends the member's sessions in that organization only.
	acmeTok := f.orgSession(t, ed, f.acme)
	betaTok := f.orgSession(t, ed, f.beta)
	if _, err := f.s.UpdateMembership(ctx, f.acme.ID, f.owner.ID, store.RoleOwner, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RemoveMembership(ctx, f.acme.ID, ed.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ResolveSession(ctx, acmeTok); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("session in the org left behind: %v", err)
	}
	if _, err := f.s.ResolveSession(ctx, betaTok); err != nil {
		t.Fatalf("session in another org: %v", err)
	}
}

func TestSessions(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()
	tok := f.orgSession(t, f.owner, f.acme)

	r, err := f.s.ResolveSession(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if r.User.ID != f.owner.ID || r.Org == nil || r.Org.Slug != "acme" || r.Role() != store.RoleOwner ||
		r.Session.Host != "acme.nexiq.test" || r.Session.IdleTimeout != time.Hour {
		t.Fatalf("resolved %+v %+v", r.Session, r)
	}
	if _, err := f.s.ResolveSession(ctx, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown token: %v", err)
	}

	// Idle expiry: a session unused past its idle timeout is dead even
	// though its absolute expiry is far off.
	idle, _, err := f.s.CreateSession(ctx, store.NewSession{
		UserID: f.owner.ID, Scope: store.ScopeAccount,
		Kind: store.KindMobile, Idle: time.Millisecond, TTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := f.s.ResolveSession(ctx, idle); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("idle session: %v", err)
	}

	list, err := f.s.ListUserSessions(ctx, f.owner.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListUserSessions: %v %v", list, err)
	}
	other := f.orgSession(t, f.owner, f.acme)
	if n, err := f.s.DeleteUserSessions(ctx, f.owner.ID, r.Session.ID); err != nil || n < 1 {
		t.Fatalf("DeleteUserSessions: %d %v", n, err)
	}
	if _, err := f.s.ResolveSession(ctx, other); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("revoked session still works")
	}
	if _, err := f.s.ResolveSession(ctx, tok); err != nil {
		t.Fatal("the kept session was revoked")
	}
	if err := f.s.DeleteUserSession(ctx, f.staff.ID, r.Session.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revoking someone else's session: %v", err)
	}

	// A support session grants its access until it ends.
	sup, err := f.s.StartSupportSession(ctx, f.acme.ID, f.staff.ID, "ticket 42", store.RoleViewer, time.Hour)
	if err != nil || sup.StaffEmail != "staff@nexiq.app" {
		t.Fatalf("StartSupportSession: %+v %v", sup, err)
	}
	supTok, _, err := f.s.CreateSession(ctx, store.NewSession{
		UserID: f.staff.ID, Scope: store.ScopeOrg,
		Kind: store.KindWeb, OrgID: f.acme.ID, Host: "acme.nexiq.test", SupportSessionID: sup.ID,
		Idle: time.Hour, TTL: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r, err := f.s.ResolveSession(ctx, supTok); err != nil || r.Support == nil || r.Role() != store.RoleViewer {
		t.Fatalf("support session: %+v %v", r, err)
	}
	if list, _ := f.s.ListSupportSessions(ctx, f.acme.ID, true, 10); len(list) != 1 {
		t.Fatalf("active support sessions: %d", len(list))
	}
	if ended, err := f.s.EndSupportSession(ctx, sup.ID); err != nil || ended.Active() {
		t.Fatalf("EndSupportSession: %+v %v", ended, err)
	}
	if _, err := f.s.ResolveSession(ctx, supTok); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("session after its support session ended: %v", err)
	}

	// Deleting the organization ends its sessions.
	if _, err := f.s.DeleteOrg(ctx, f.acme.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ResolveSession(ctx, tok); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("session in a deleted org: %v", err)
	}
}

func TestChallengesHandoffsAndEmailTokens(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()

	tok, err := f.s.CreateChallenge(ctx, store.Challenge{
		UserID: f.owner.ID, Purpose: store.ChallengeVerify,
		Scope: store.ScopeOrg, Kind: store.KindWeb, OrgID: f.acme.ID, Host: "acme.nexiq.test",
	}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.s.ChallengeByToken(ctx, tok)
	if err != nil || c.OrgID != f.acme.ID || c.Host != "acme.nexiq.test" {
		t.Fatalf("ChallengeByToken: %+v %v", c, err)
	}
	for range store.MaxChallengeAttempts {
		if err := f.s.ChallengeFailed(ctx, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.ChallengeByToken(ctx, tok); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("challenge after too many wrong codes: %v", err)
	}

	code, err := f.s.CreateHandoff(ctx, store.Handoff{UserID: f.owner.ID, OrgID: f.acme.ID, Host: "acme.nexiq.test"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.RedeemHandoff(ctx, code, "beta.nexiq.test"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("handoff on another host: %v", err)
	}
	if h, err := f.s.RedeemHandoff(ctx, code, "acme.nexiq.test"); err != nil || h.OrgID != f.acme.ID {
		t.Fatalf("RedeemHandoff: %+v %v", h, err)
	}
	if _, err := f.s.RedeemHandoff(ctx, code, "acme.nexiq.test"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("handoff redeemed twice: %v", err)
	}

	first, _ := f.s.CreateEmailToken(ctx, store.TokenResetPassword, f.owner.ID, f.owner.Email, time.Hour)
	second, err := f.s.CreateEmailToken(ctx, store.TokenResetPassword, f.owner.ID, f.owner.Email, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UseEmailToken(ctx, store.TokenResetPassword, first); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a replaced token still works: %v", err)
	}
	if _, err := f.s.UseEmailToken(ctx, store.TokenVerifyEmail, second); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a token used for another purpose: %v", err)
	}
	if e, err := f.s.UseEmailToken(ctx, store.TokenResetPassword, second); err != nil || e.UserID != f.owner.ID {
		t.Fatalf("UseEmailToken: %+v %v", e, err)
	}
	if _, err := f.s.UseEmailToken(ctx, store.TokenResetPassword, second); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("token used twice: %v", err)
	}
}

func TestInvites(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()

	tok1, inv, err := f.s.CreateInvite(ctx, store.Invite{
		Email: "New@Acme.test", OrgID: f.acme.ID,
		Role: store.RoleEditor, InvitedBy: f.owner.ID,
	}, time.Hour)
	if err != nil || inv.Email != "new@acme.test" || inv.OrgSlug != "acme" {
		t.Fatalf("CreateInvite: %+v %v", inv, err)
	}
	tok2, inv2, err := f.s.CreateInvite(ctx, store.Invite{
		Email: "new@acme.test", OrgID: f.acme.ID,
		Role: store.RoleViewer,
	}, time.Hour)
	if err != nil {
		t.Fatalf("replacing an open invite: %v", err)
	}
	if _, err := f.s.InviteByToken(ctx, tok1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the replaced invite still works: %v", err)
	}
	if list, _ := f.s.ListInvites(ctx, f.acme.ID); len(list) != 1 || list[0].Role != store.RoleViewer {
		t.Fatalf("ListInvites: %+v", list)
	}
	if list, _ := f.s.ListInvites(ctx, f.beta.ID); len(list) != 0 {
		t.Fatalf("another org's invites: %+v", list)
	}
	if err := f.s.RevokeInvite(ctx, f.beta.ID, inv2.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("revoking through another org: %v", err)
	}
	tok3, _, err := f.s.RenewInvite(ctx, f.acme.ID, inv2.ID, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.InviteByToken(ctx, tok2); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("renewing kept the old token")
	}
	if got, err := f.s.AcceptInvite(ctx, tok3); err != nil || got.ID != inv2.ID || got.AcceptedAt == nil {
		t.Fatalf("AcceptInvite: %+v %v", got, err)
	}
	if _, err := f.s.AcceptInvite(ctx, tok3); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("accepted twice: %v", err)
	}

	// Staff invitations have no organization.
	_, staffInv, err := f.s.CreateInvite(ctx, store.Invite{Email: "ops@nexiq.app", PlatformRole: store.PlatformAdmin}, time.Hour)
	if err != nil || staffInv.OrgID != "" {
		t.Fatalf("staff invite: %+v %v", staffInv, err)
	}
	if list, _ := f.s.ListInvites(ctx, ""); len(list) != 1 || list[0].PlatformRole != store.PlatformAdmin {
		t.Fatalf("staff invites: %+v", list)
	}
}

func TestOrgLifecycle(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()

	if ok, _ := f.s.SlugAvailable(ctx, "acme"); ok {
		t.Fatal("a used slug is available")
	}
	org, err := f.s.ChangeSlug(ctx, f.acme.ID, "acme-co")
	if err != nil || org.Slug != "acme-co" {
		t.Fatalf("ChangeSlug: %+v %v", org, err)
	}
	if prev, err := f.s.OrgByFormerSlug(ctx, "acme"); err != nil || prev.ID != f.acme.ID {
		t.Fatalf("OrgByFormerSlug: %+v %v", prev, err)
	}
	if ok, _ := f.s.SlugAvailable(ctx, "acme"); ok {
		t.Fatal("a former slug is available")
	}
	if _, err := f.s.ChangeSlug(ctx, f.beta.ID, "acme"); !errors.Is(err, store.ErrSlugTaken) {
		t.Fatalf("taking another org's former slug: %v", err)
	}
	if _, err := f.s.CreateOrg(ctx, "Copycat", "acme"); !errors.Is(err, store.ErrSlugTaken) {
		t.Fatalf("creating with a former slug: %v", err)
	}
	if org, err := f.s.ChangeSlug(ctx, f.acme.ID, "acme"); err != nil || org.Slug != "acme" {
		t.Fatalf("taking back its own slug: %+v %v", org, err)
	}

	if org, err := f.s.SuspendOrg(ctx, f.acme.ID, "unpaid"); err != nil || org.Usable() || org.SuspensionReason != "unpaid" {
		t.Fatalf("SuspendOrg: %+v %v", org, err)
	}
	if org, err := f.s.ReactivateOrg(ctx, f.acme.ID); err != nil || !org.Usable() || org.SuspensionReason != "" {
		t.Fatalf("ReactivateOrg: %+v %v", org, err)
	}
	if org, err := f.s.SetOrgMFARequired(ctx, f.acme.ID, true); err != nil || !org.MFARequired {
		t.Fatalf("SetOrgMFARequired: %+v %v", org, err)
	}

	if u, err := f.s.OrgUsage(ctx, f.acme.ID); err != nil || u.Members != 1 {
		t.Fatalf("OrgUsage: %+v %v", u, err)
	}
	if st, err := f.s.PlatformStats(ctx); err != nil || st.Organizations != 2 || st.Accounts != 1 {
		t.Fatalf("PlatformStats: %+v %v", st, err)
	}

	// Paging and filters.
	for i := range 3 {
		if _, err := f.s.CreateOrg(ctx, "Gamma "+string(rune('a'+i)), "gamma-"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	page1, next, err := f.s.OrgPage(ctx, store.OrgFilter{Query: "GAMMA"}, nil, 2)
	if err != nil || len(page1) != 2 || next == nil {
		t.Fatalf("OrgPage 1: %d %v %v", len(page1), next, err)
	}
	page2, next, err := f.s.OrgPage(ctx, store.OrgFilter{Query: "gamma"}, next, 2)
	if err != nil || len(page2) != 1 || next != nil || page2[0].ID == page1[1].ID {
		t.Fatalf("OrgPage 2: %d %v %v", len(page2), next, err)
	}

	if org, err := f.s.DeleteOrg(ctx, f.beta.ID); err != nil || org.Usable() {
		t.Fatalf("DeleteOrg: %+v %v", org, err)
	}
	if list, _, _ := f.s.OrgPage(ctx, store.OrgFilter{Status: "deleted"}, nil, 10); len(list) != 1 || list[0].ID != f.beta.ID {
		t.Fatalf("deleted orgs: %+v", list)
	}
	if list, _, _ := f.s.OrgPage(ctx, store.OrgFilter{}, nil, 10); len(list) != 4 {
		t.Fatalf("live orgs: %d", len(list))
	}
	if ids, err := f.s.PurgeDeletedOrgs(ctx, time.Hour); err != nil || len(ids) != 0 {
		t.Fatalf("purge within the grace period: %v %v", ids, err)
	}
	if _, err := f.s.RestoreOrg(ctx, f.beta.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DeleteOrg(ctx, f.beta.ID); err != nil {
		t.Fatal(err)
	}
	// A screen of the org, in one of its workspaces, goes back to inventory.
	ws, err := f.s.CreateWorkspace(ctx, f.beta.ID, "Lobby")
	if err != nil {
		t.Fatal(err)
	}
	unit, err := f.s.RegisterDevice(ctx, "SN-PURGE", "pi", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.AssignDevice(ctx, unit.ID, f.beta.ID, ws.ID, false); err != nil {
		t.Fatal(err)
	}
	if ids, err := f.s.PurgeDeletedOrgs(ctx, 0); err != nil || len(ids) != 1 || ids[0] != f.beta.ID {
		t.Fatalf("purge after the grace period: %v %v", ids, err)
	}
	if _, err := f.s.OrgByID(ctx, f.beta.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("purged org: %v", err)
	}
	back, err := f.s.InventoryDevice(ctx, unit.ID)
	if err != nil || back.OrgID != "" || back.WorkspaceID != "" || back.Status != store.DeviceUnassigned {
		t.Fatalf("the purged org's screen: %+v %v", back, err)
	}
}

func TestAudit(t *testing.T) {
	f := newIDFixture(t)
	ctx := context.Background()
	for _, e := range []store.AuditEntry{
		{OrgID: f.acme.ID, ActorType: store.ActorUser, ActorID: f.owner.ID, Action: "member.invited", Details: map[string]any{"email": "x@y"}},
		{OrgID: f.acme.ID, ActorType: store.ActorUser, ActorID: f.owner.ID, Action: "member.removed"},
		{OrgID: f.beta.ID, ActorType: store.ActorStaff, ActorID: f.staff.ID, Action: "org.suspended"},
		{ActorType: store.ActorAnonymous, Action: "auth.login_failed"},
	} {
		if err := f.s.Audit(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	acme, next, err := f.s.AuditPage(ctx, store.AuditFilter{OrgID: f.acme.ID}, nil, 1)
	if err != nil || len(acme) != 1 || acme[0].Action != "member.removed" || next == nil {
		t.Fatalf("AuditPage: %+v %v %v", acme, next, err)
	}
	more, next, err := f.s.AuditPage(ctx, store.AuditFilter{OrgID: f.acme.ID}, next, 1)
	if err != nil || len(more) != 1 || more[0].Details["email"] != "x@y" || next != nil {
		t.Fatalf("AuditPage 2: %+v %v %v", more, next, err)
	}
	if byPrefix, _, _ := f.s.AuditPage(ctx, store.AuditFilter{Action: "member."}, nil, 10); len(byPrefix) != 2 {
		t.Fatalf("prefix filter: %d", len(byPrefix))
	}
	if byActor, _, _ := f.s.AuditPage(ctx, store.AuditFilter{ActorID: f.staff.ID}, nil, 10); len(byActor) != 1 {
		t.Fatalf("actor filter: %d", len(byActor))
	}
	if future, _, _ := f.s.AuditPage(ctx, store.AuditFilter{From: time.Now().Add(time.Hour)}, nil, 10); len(future) != 0 {
		t.Fatalf("time filter: %d", len(future))
	}
	if n, err := f.s.PurgeAudit(ctx, 0); err != nil || n != 4 {
		t.Fatalf("PurgeAudit: %d %v", n, err)
	}
}
