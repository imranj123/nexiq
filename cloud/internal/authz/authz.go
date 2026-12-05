// Package authz is the authorization policy: for every API operation, who
// may call it. The API refuses to start with an operation missing from the
// table, and a test walks every operation against every kind of caller.
package authz

import (
	"fmt"
	"slices"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/features"
	"github.com/nexiq/signage/cloud/internal/store"
)

// Scope is the kind of session an operation needs.
type Scope int

// Scopes.
const (
	// Public needs no session.
	Public Scope = iota
	// Signed takes any live session, support sessions included: who am I.
	Signed
	// Session takes any live session: a member's (with or without an
	// organization chosen) or staff's. Not inside a support session.
	Session
	// Account takes a member's session, with or without an organization
	// chosen: signing in and switching organizations.
	Account
	// Org acts in the session's organization with at least MinRole.
	Org
	// Platform is the platform console, for the listed staff roles.
	Platform
)

// Rule is the policy of one operation.
type Rule struct {
	Scope Scope
	// MinRole is the least organization role an Org operation needs.
	MinRole string
	// Staff are the platform roles a Platform operation admits.
	Staff []string
	// Feature, when set, must be on for the organization
	// (internal/features).
	Feature string
	// UnpaidFrom is the dunning stage from which an organization that has
	// not paid may no longer call it: billing.Locked for editing,
	// billing.Frozen for changing anything else. Zero (billing.Good): never
	// refused, which is right for reading, billing, the account and
	// anything that removes (releasing a screen lowers the bill).
	UnpaidFrom billing.Stage
}

var rank = map[string]int{
	store.RoleViewer: 1, store.RoleEditor: 2, store.RolePublisher: 3, store.RoleAdmin: 4, store.RoleOwner: 5,
}

// AtLeast reports whether role is least or more privileged.
func AtLeast(role, least string) bool { return role != "" && rank[role] >= rank[least] }

// Rule constructors.
func public() Rule          { return Rule{Scope: Public} }
func signed() Rule          { return Rule{Scope: Signed} }
func session() Rule         { return Rule{Scope: Session} }
func account() Rule         { return Rule{Scope: Account} }
func org(least string) Rule { return Rule{Scope: Org, MinRole: least} }
func staff(roles ...string) Rule {
	if len(roles) == 0 {
		roles = []string{store.PlatformAdmin, store.PlatformSupport}
	}
	return Rule{Scope: Platform, Staff: roles}
}

const (
	viewer    = store.RoleViewer
	editor    = store.RoleEditor
	publisher = store.RolePublisher
	admin     = store.RoleAdmin
	owner     = store.RoleOwner
	pAdmin    = store.PlatformAdmin
)

// Policy maps operation IDs to rules.
var Policy = map[string]Rule{}

func init() {
	add := func(r Rule, ids ...string) {
		for _, id := range ids {
			if _, dup := Policy[id]; dup {
				panic("authz: duplicate policy for " + id)
			}
			Policy[id] = r
		}
	}

	// What the API is, for clients before they sign in.
	add(public(), "get-meta")
	// Bluetooth: admins set pre-assigned screens up; members who publish
	// reach screens the organization owns.
	add(org(store.RoleAdmin), "create-ble-setup-grant", "approve-device-management", "create-device-management-grant")
	add(org(store.RolePublisher), "create-ble-owner-grant", "get-org-ble")
	// Signing in and the flows around it.
	add(public(), "login", "logout", "verify-mfa", "enroll-mfa-start", "enroll-mfa-confirm",
		"forgot-password", "reset-password", "verify-email", "find-workspaces",
		"get-invite", "accept-invite", "redeem-handoff")
	// The account behind any session.
	add(signed(), "get-me")
	add(session(), "list-sessions", "revoke-session", "revoke-other-sessions",
		"change-password", "update-profile", "start-mfa-setup", "confirm-mfa-setup", "disable-mfa",
		"regenerate-recovery-codes", "resend-verification")
	// Members choosing where to work.
	add(account(), "list-my-orgs", "create-org-session", "create-handoff", "delete-account", "export-account")

	// Content: everyone reads, editors write, publishers decide what plays.
	for _, k := range [][2]string{
		{"playlist", "playlists"},
		{"media-asset", "media-assets"},
		{"folder", "folders"},
		{"layout", "layouts"},
		{"widget", "widgets"},
		{"product", "products"},
		{"menu", "menus"},
		{"wall", "walls"},
	} {
		add(org(viewer), "list-"+k[1], "get-"+k[0])
		add(org(editor), "create-"+k[0], "update-"+k[0], "delete-"+k[0])
	}
	add(org(editor), "create-media-upload", "sign-media-upload-parts", "complete-media-upload", "abort-media-upload")
	add(org(viewer), "list-schedules", "list-groups")
	add(org(editor), "create-schedule", "update-schedule", "delete-schedule",
		"create-group", "update-group", "delete-group")
	add(org(editor), "duplicate-layout", "create-approval")
	add(org(editor), "set-product-offer", "clear-product-offer", "set-product-upsell",
		"put-shopify", "sync-shopify", "import-menu-csv")
	add(org(viewer), "get-shopify")
	add(org(publisher), "publish-playlist", "publish-layout", "publish-menu", "approve-approval")
	// Rejecting is a publisher's call, or a requester withdrawing their own
	// (the handler checks which).
	add(org(editor), "reject-approval")
	add(org(viewer), "list-approvals", "list-activity", "list-workspaces", "list-mesh-servers",
		"get-plays-report", "get-uptime-report", "get-fleet-report", "list-devices", "get-device",
		"list-device-commands")
	add(org(admin), "create-mesh-server", "delete-mesh-server", "set-mesh-consent")
	// Features still being built reach only the organizations they are
	// turned on for.
	for f, ids := range map[string][]string{
		features.Walls: {"list-walls", "get-wall", "create-wall", "update-wall", "delete-wall"},
		features.Mesh:  {"list-mesh-servers", "create-mesh-server", "delete-mesh-server", "set-mesh-consent"},
	} {
		for _, id := range ids {
			r := Policy[id]
			r.Feature = f
			Policy[id] = r
		}
	}

	// Screens: publishers point them at content and operate them; admins
	// bring them in and let them go.
	add(org(publisher), "update-device", "reboot-device", "command-device")
	add(org(admin), "claim-device", "delete-device", "create-claim-intent", "get-claim-intent",
		"clear-device-clone-suspicion", "change-device-wifi")

	// The team.
	add(org(viewer), "get-org")
	add(org(admin), "list-members", "update-member", "remove-member",
		"list-invites", "create-invite", "revoke-invite", "resend-invite", "list-org-audit")
	add(org(owner), "update-org")
	// OS updates: everyone sees them, publishers start one on a screen (as
	// they reboot it), admins set the policy. Never refused for money: an
	// update can be a security fix.
	add(org(viewer), "get-update-policy", "get-device-update", "list-device-updates")
	add(org(publisher), "update-device-os")
	add(org(admin), "update-update-policy")
	// Billing: admins see it, owners pay. Each provider signs its webhook.
	add(org(admin), "get-billing", "list-billing-invoices")
	add(org(owner), "create-checkout-session", "create-portal-session")
	add(public(), "stripe-webhook", "paymentslk-webhook")
	// Self-serve signup on app.
	add(public(), "list-signup-plans", "check-signup-slug", "signup", "verify-signup")
	add(org(admin), "create-workspace", "update-workspace", "delete-workspace")

	// The platform console.
	add(staff(), "list-inventory", "get-inventory-device", "get-platform-stats", "get-platform-series",
		"list-orgs", "get-platform-org", "list-platform-org-members", "list-platform-org-workspaces",
		"list-staff", "list-support-sessions", "search-audit", "list-staff-invites",
		"list-plans", "get-platform-org-billing", "get-billing-settings",
		"list-os-releases", "list-rollouts", "get-rollout", "list-platform-device-updates", "get-ota-freeze")
	add(staff(), "start-support-session", "end-support-session")
	// Signage-aware dunning: an organization that has not paid keeps its
	// screens playing, but after 14 days can no longer edit, and after 30
	// can no longer change anything (billing.Locked, billing.Frozen).
	// Operations not named are never refused for money.
	unpaid := func(from billing.Stage, ids ...string) {
		for _, id := range ids {
			r, ok := Policy[id]
			if !ok {
				panic("authz: dunning names unknown operation " + id)
			}
			r.UnpaidFrom = from
			Policy[id] = r
		}
	}
	for _, k := range []string{"playlist", "media-asset", "folder", "layout", "widget", "product", "menu", "wall"} {
		unpaid(billing.Locked, "create-"+k, "update-"+k, "delete-"+k)
	}
	unpaid(billing.Locked, "create-media-upload", "sign-media-upload-parts", "complete-media-upload",
		"create-schedule", "update-schedule", "delete-schedule", "create-group", "update-group", "delete-group",
		"duplicate-layout", "create-approval", "publish-playlist", "publish-layout", "publish-menu", "approve-approval",
		"set-product-offer", "clear-product-offer", "set-product-upsell", "put-shopify", "sync-shopify",
		"import-menu-csv",
		"claim-device", "create-claim-intent", "create-mesh-server", "set-mesh-consent")
	// Commands are checked by name in the handler: rebooting and
	// identifying a screen stay allowed.
	unpaid(billing.Frozen, "update-device", "update-org", "update-member", "create-invite", "resend-invite",
		"create-workspace", "update-workspace", "delete-workspace")

	add(staff(pAdmin), "register-inventory-device", "assign-inventory-device", "import-inventory",
		"unassign-inventory-device", "retire-inventory-device",
		"create-platform-org", "update-platform-org", "change-org-slug", "suspend-org", "reactivate-org",
		"delete-org", "restore-org", "invite-staff", "update-staff", "revoke-staff-invite", "check-slug",
		"create-plan", "update-plan", "update-platform-org-billing", "move-plan-subscribers", "update-billing-settings",
		"approve-rescue-release", "create-os-release", "sign-os-release-parts", "complete-os-release-upload", "yank-os-release",
		"create-rollout", "pause-rollout", "resume-rollout", "cancel-rollout", "freeze-ota", "thaw-ota")
}

// Caller is who is asking, as far as authorization cares.
type Caller struct {
	// Signed is false for an anonymous request.
	Signed bool
	// SessionScope is store.ScopePlatform, ScopeAccount or ScopeOrg.
	SessionScope string
	// OrgRole is the role in the session's organization (support
	// sessions: their access level).
	OrgRole string
	// PlatformRole is set for staff.
	PlatformRole string
	// Support: the session is a staff member's support session.
	Support bool
	// Features are those the session's organization may use.
	Features []string
	// Dunning is how far the organization is into dunning.
	Dunning billing.Stage
}

// Denial says why a call is refused.
type Denial int

// Denials, from "sign in" to "not allowed".
const (
	Allowed Denial = iota
	NeedSession
	NeedOrg      // an org session is needed (pick an organization)
	NeedPlatform // only on the platform console
	Forbidden
	FeatureOff // the organization does not have the feature
	// PaymentRequired: the organization is too far behind on payment.
	PaymentRequired
)

// Check decides whether c may call the operation.
func Check(opID string, c Caller) (Denial, error) {
	r, ok := Policy[opID]
	if !ok {
		return Forbidden, fmt.Errorf("authz: no policy for operation %q", opID)
	}
	if r.Scope == Public {
		return Allowed, nil
	}
	if !c.Signed {
		return NeedSession, nil
	}
	switch r.Scope {
	case Signed:
		return Allowed, nil
	case Session:
		if c.Support {
			return Forbidden, nil
		}
		return Allowed, nil
	case Account:
		if c.PlatformRole != "" || c.Support || c.SessionScope == store.ScopePlatform {
			return Forbidden, nil
		}
		return Allowed, nil
	case Org:
		if c.SessionScope != store.ScopeOrg {
			if c.SessionScope == store.ScopePlatform {
				return NeedPlatform, nil
			}
			return NeedOrg, nil
		}
		if !AtLeast(c.OrgRole, r.MinRole) {
			return Forbidden, nil
		}
		if r.Feature != "" && !slices.Contains(c.Features, r.Feature) {
			return FeatureOff, nil
		}
		if r.UnpaidFrom != billing.Good && c.Dunning >= r.UnpaidFrom {
			return PaymentRequired, nil
		}
		return Allowed, nil
	case Platform:
		if c.SessionScope != store.ScopePlatform || !slices.Contains(r.Staff, c.PlatformRole) {
			return Forbidden, nil
		}
		return Allowed, nil
	}
	return Forbidden, nil
}
