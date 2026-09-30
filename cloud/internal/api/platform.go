package api

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/features"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// ── Platform DTOs ────────────────────────────────────────────────────

// PlatformStats are the numbers on the platform dashboard.
type PlatformStats struct {
	store.PlatformStats
	Billing PlatformRevenue `json:"billing"`
}

// PlatformRevenue is revenue across the platform.
type PlatformRevenue struct {
	store.BillingStats
	ARRCents int64  `json:"arr_cents"`
	Currency string `json:"currency"`
}

// PlatformOrg is an organization as the platform console sees it.
type PlatformOrg struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Slug             string          `json:"slug"`
	Status           string          `json:"status" enum:"active,suspended"`
	Plan             string          `json:"plan"`
	MFARequired      bool            `json:"mfa_required"`
	SuspensionReason string          `json:"suspension_reason,omitempty"`
	DeletedAt        string          `json:"deleted_at,omitempty" format:"date-time" doc:"Set while in the 30-day grace period before it is purged."`
	CreatedAt        string          `json:"created_at" format:"date-time"`
	URL              string          `json:"url,omitempty"`
	Usage            *store.OrgUsage `json:"usage,omitempty"`
	Features         []string        `json:"features" doc:"Turned on for this organization beyond its plan's (pilots of features still being built)."`
	FeaturesInEffect []string        `json:"features_in_effect" doc:"Everything it may use: its plan's features and those turned on."`
	BillingStatus    string          `json:"billing_status" enum:"none,trialing,active,past_due,canceled"`
	Dunning          string          `json:"dunning" enum:"good,overdue,locked,frozen"`
	MRRCents         int64           `json:"mrr_cents" doc:"Monthly recurring revenue, in the billing currency's minor unit."`
}

// OrgCreate creates an organization and invites its first owner.
type OrgCreate struct {
	Name       string `json:"name" minLength:"1" maxLength:"120"`
	Slug       string `json:"slug" minLength:"3" maxLength:"40" doc:"Its host: <slug>.<domain>."`
	Plan       string `json:"plan,omitempty" maxLength:"40" doc:"Defaults to standard."`
	OwnerEmail string `json:"owner_email" format:"email" maxLength:"254"`
}

// OrgCreated is the new organization and its owner's invitation.
type OrgCreated struct {
	Org    PlatformOrg `json:"org"`
	Invite InviteView  `json:"invite"`
}

// PlatformOrgUpdate changes an organization from the console.
type PlatformOrgUpdate struct {
	Name        *string   `json:"name,omitempty" minLength:"1" maxLength:"120"`
	Plan        *string   `json:"plan,omitempty" minLength:"1" maxLength:"40"`
	MFARequired *bool     `json:"mfa_required,omitempty"`
	Features    *[]string `json:"features,omitempty" maxItems:"16" doc:"Features to turn on beyond the plan's: walls, mesh."`
}

// SlugChange moves an organization to a new host.
type SlugChange struct {
	Slug string `json:"slug" minLength:"3" maxLength:"40"`
}

// Suspension stops an organization's members from acting.
type Suspension struct {
	Reason string `json:"reason" minLength:"1" maxLength:"500" doc:"Shown to the organization's members."`
}

// SlugCheck says whether a slug is free.
type SlugCheck struct {
	Slug      string `json:"slug"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// StaffMember is a platform staff account.
type StaffMember struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	Name        string `json:"name"`
	Role        string `json:"role" enum:"platform_admin,platform_support"`
	Status      string `json:"status" enum:"active,disabled"`
	MFAEnabled  bool   `json:"mfa_enabled"`
	LastLoginAt string `json:"last_login_at,omitempty" format:"date-time"`
}

// StaffInviteCreate invites someone onto the platform staff.
type StaffInviteCreate struct {
	Email string `json:"email" format:"email" maxLength:"254"`
	Role  string `json:"role" enum:"platform_admin,platform_support"`
}

// StaffUpdate changes a staff member.
type StaffUpdate struct {
	Role   *string `json:"role,omitempty" enum:"platform_admin,platform_support"`
	Status *string `json:"status,omitempty" enum:"active,disabled"`
}

// SupportStart opens a support session.
type SupportStart struct {
	Reason  string `json:"reason" minLength:"3" maxLength:"500" doc:"Why, for the audit trail (a ticket number)."`
	Minutes int    `json:"minutes,omitempty" minimum:"5" maximum:"60" doc:"How long; 30 by default, 60 at most."`
}

// SupportSessionView is a support session.
type SupportSessionView struct {
	ID         string `json:"id"`
	OrgID      string `json:"org_id"`
	StaffID    string `json:"staff_id"`
	StaffEmail string `json:"staff_email"`
	Reason     string `json:"reason"`
	Access     string `json:"access" enum:"admin,viewer"`
	StartedAt  string `json:"started_at" format:"date-time"`
	ExpiresAt  string `json:"expires_at" format:"date-time"`
	EndedAt    string `json:"ended_at,omitempty" format:"date-time"`
	Active     bool   `json:"active"`
}

// SupportStarted is a new support session and the link that enters it.
type SupportStarted struct {
	Session SupportSessionView `json:"session"`
	URL     string             `json:"url" doc:"Open within two minutes to enter the organization's console."`
}

// InventoryImport is a CSV of units: serial,model[,org_slug].
type InventoryImport struct {
	CSV string `json:"csv" maxLength:"1048576" doc:"One unit per line: serial,model[,org_slug]. A header row is skipped. With org_slug the unit is shipped to that organization."`
}

// InventoryImportResult reports an import.
type InventoryImportResult struct {
	Created int           `json:"created"`
	Errors  []ImportError `json:"errors"`
}

// ImportError is a line that was not imported.
type ImportError struct {
	Line  int    `json:"line"`
	Error string `json:"error"`
}

// ── Operations ───────────────────────────────────────────────────────

type OrgIDPath struct {
	ID string `path:"id" maxLength:"64"`
}

type orgListInput struct {
	PageParams
	Q      string `query:"q" maxLength:"100" doc:"Match the name or slug."`
	Status string `query:"status" enum:"active,suspended,deleted" doc:"Default: every organization not deleted."`
}

type supportListInput struct {
	OrgID  string `query:"org_id" maxLength:"64"`
	Active bool   `query:"active" doc:"Only sessions still running."`
}

func (s *server) registerPlatform(api huma.API) {
	none := withStatus(http.StatusNoContent)
	nf := withErrors(http.StatusNotFound)
	huma.Register(api, operation("get-platform-stats", http.MethodGet, "/v1/platform/stats", "Platform totals", "platform"),
		s.platformStats)
	huma.Register(api, operation("list-orgs", http.MethodGet, "/v1/platform/orgs", "Organizations", "platform"), s.listOrgs)
	huma.Register(api, operation("create-platform-org", http.MethodPost, "/v1/platform/orgs",
		"Create an organization and invite its owner", "platform", withStatus(http.StatusCreated),
		withErrors(http.StatusConflict)), s.createOrg)
	huma.Register(api, operation("get-platform-org", http.MethodGet, "/v1/platform/orgs/{id}", "One organization", "platform", nf),
		s.getPlatformOrg)
	huma.Register(api, operation("list-platform-org-members", http.MethodGet, "/v1/platform/orgs/{id}/members",
		"An organization's members", "platform", nf), s.platformOrgMembers)
	huma.Register(api, operation("list-platform-org-workspaces", http.MethodGet, "/v1/platform/orgs/{id}/workspaces",
		"An organization's workspaces", "platform", nf), s.platformOrgWorkspaces)
	huma.Register(api, operation("get-platform-series", http.MethodGet, "/v1/platform/stats/series",
		"Platform trends: new organizations, activations and the fleet over time", "platform"), s.platformSeries)
	huma.Register(api, operation("update-platform-org", http.MethodPatch, "/v1/platform/orgs/{id}", "Change an organization", "platform", nf),
		s.updatePlatformOrg)
	huma.Register(api, operation("change-org-slug", http.MethodPost, "/v1/platform/orgs/{id}/slug",
		"Move an organization to a new host", "platform", withErrors(http.StatusNotFound, http.StatusConflict),
		withDescription("The old host keeps redirecting to the new one; members sign in again there.")), s.changeSlug)
	huma.Register(api, operation("suspend-org", http.MethodPost, "/v1/platform/orgs/{id}/suspend", "Suspend an organization", "platform", nf,
		withDescription("Members can no longer sign in or act; screens keep playing.")), s.suspendOrg)
	huma.Register(api, operation("reactivate-org", http.MethodPost, "/v1/platform/orgs/{id}/reactivate", "Lift a suspension", "platform", nf),
		s.reactivateOrg)
	huma.Register(api, operation("delete-org", http.MethodDelete, "/v1/platform/orgs/{id}", "Delete an organization", "platform", nf,
		withDescription("It disappears at once and is purged with its content after 30 days, unless restored.")), s.deleteOrg)
	huma.Register(api, operation("restore-org", http.MethodPost, "/v1/platform/orgs/{id}/restore",
		"Restore a deleted organization", "platform", nf), s.restoreOrg)
	huma.Register(api, operation("check-slug", http.MethodGet, "/v1/platform/slugs/{slug}", "Is a slug free", "platform"), s.checkSlug)

	huma.Register(api, operation("list-staff", http.MethodGet, "/v1/platform/staff", "Platform staff", "platform"), s.listStaff)
	huma.Register(api, operation("update-staff", http.MethodPatch, "/v1/platform/staff/{id}", "Change a staff member", "platform",
		withErrors(http.StatusNotFound, http.StatusConflict)), s.updateStaff)
	huma.Register(api, operation("list-staff-invites", http.MethodGet, "/v1/platform/staff/invites", "Open staff invitations", "platform"),
		s.listStaffInvites)
	huma.Register(api, operation("invite-staff", http.MethodPost, "/v1/platform/staff/invites", "Invite a staff member", "platform",
		withStatus(http.StatusCreated), withErrors(http.StatusConflict)), s.inviteStaff)
	huma.Register(api, operation("revoke-staff-invite", http.MethodDelete, "/v1/platform/staff/invites/{id}",
		"Withdraw a staff invitation", "platform", none, nf), s.revokeStaffInvite)

	huma.Register(api, operation("start-support-session", http.MethodPost, "/v1/platform/orgs/{id}/support-sessions",
		"Enter an organization to help it", "platform", withStatus(http.StatusCreated), nf,
		withDescription("Time-boxed and audited. platform_admin acts as an admin, platform_support can only look.")), s.startSupport)
	huma.Register(api, operation("list-support-sessions", http.MethodGet, "/v1/platform/support-sessions", "Support sessions", "platform"),
		s.listSupport)
	huma.Register(api, operation("end-support-session", http.MethodPost, "/v1/platform/support-sessions/{id}/end",
		"End a support session", "platform", nf), s.endSupport)
	huma.Register(api, operation("search-audit", http.MethodGet, "/v1/platform/audit", "Search the audit trail", "platform"), s.searchAudit)
	huma.Register(api, operation("import-inventory", http.MethodPost, "/v1/inventory/devices/import", "Register units from a CSV", "inventory",
		withMaxBody(1<<20+4096)), s.importInventory)
}

func (s *server) platformStats(ctx context.Context, _ *struct{}) (*bodyOut[PlatformStats], error) {
	st, err := s.store.PlatformStats(ctx)
	if err != nil {
		return nil, err
	}
	b, err := s.store.BillingStats(ctx)
	if err != nil {
		return nil, err
	}
	return &bodyOut[PlatformStats]{Body: PlatformStats{PlatformStats: st, Billing: PlatformRevenue{
		BillingStats: b, ARRCents: b.MRRCents * 12, Currency: s.currency,
	}}}, nil
}

// SeriesQuery picks how many days of history to return.
type SeriesQuery struct {
	Days int `query:"days" minimum:"1" maximum:"90" default:"30" doc:"Days of history, today included."`
}

// PlatformSeries is the platform's trends.
type PlatformSeries struct {
	NewOrganizations []store.DayCount   `json:"new_organizations" doc:"Organizations created per UTC day."`
	Activations      []store.DayCount   `json:"activations" doc:"Screens that went into service per UTC day."`
	Fleet            []store.FleetPoint `json:"fleet" doc:"Claimed and online screens, hourly."`
}

func seriesStart(days int) time.Time {
	if days < 1 {
		days = 30
	}
	return time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 1-days)
}

func (s *server) platformSeries(ctx context.Context, in *SeriesQuery) (*bodyOut[PlatformSeries], error) {
	since := seriesStart(in.Days)
	var out PlatformSeries
	var err error
	if out.NewOrganizations, err = s.store.NewOrgsPerDay(ctx, since); err != nil {
		return nil, err
	}
	if out.Activations, err = s.store.ActivationsPerDay(ctx, since); err != nil {
		return nil, err
	}
	if out.Fleet, err = s.store.FleetHistory(ctx, "", since); err != nil {
		return nil, err
	}
	return &bodyOut[PlatformSeries]{Body: out}, nil
}

func (s *server) platformOrgMembers(ctx context.Context, in *OrgIDPath) (*bodyOut[[]Member], error) {
	org, err := s.platformOrg(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListMembers(ctx, org.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Member, 0, len(list))
	for _, m := range list {
		out = append(out, toMember(m))
	}
	return &bodyOut[[]Member]{Body: out}, nil
}

func (s *server) platformOrgWorkspaces(ctx context.Context, in *OrgIDPath) (*bodyOut[[]Workspace], error) {
	org, err := s.platformOrg(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListWorkspaces(ctx, org.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Workspace, 0, len(list))
	for _, w := range list {
		out = append(out, toWorkspace(w))
	}
	return &bodyOut[[]Workspace]{Body: out}, nil
}

func (s *server) toPlatformOrg(o *store.Organization) PlatformOrg {
	out := PlatformOrg{
		ID: o.ID, Name: o.Name, Slug: o.Slug, Status: o.Status, Plan: o.Plan, MFARequired: o.MFARequired,
		SuspensionReason: o.SuspensionReason, CreatedAt: o.CreatedAt.UTC().Format(time.RFC3339), URL: s.hosts.URL(o.Slug, "/"),
		Features: nonNil(o.Features), FeaturesInEffect: features.Of(o.Entitlements.Features, o.Features),
		BillingStatus: o.Billing.Status, Dunning: o.Dunning(time.Now()).Stage.String(), MRRCents: o.Billing.MRRCents,
	}
	if o.DeletedAt != nil {
		out.DeletedAt = o.DeletedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (s *server) listOrgs(ctx context.Context, in *orgListInput) (*PageOutput[PlatformOrg], error) {
	after, err := in.after()
	if err != nil {
		return nil, err
	}
	list, next, err := s.store.OrgPage(ctx, store.OrgFilter{Query: in.Q, Status: in.Status}, after, in.limit())
	if errors.Is(err, store.ErrBadCursor) {
		return nil, badCursor()
	}
	if err != nil {
		return nil, err
	}
	out := make([]PlatformOrg, len(list))
	for i, o := range list {
		out[i] = s.toPlatformOrg(o)
	}
	return pageOf(out, next), nil
}

// slugProblem explains why a new organization cannot have slug: a problem
// (invalid, taken), or a failure checking.
func (s *server) slugProblem(ctx context.Context, slug string) error {
	if !tenancy.ValidSlug(slug) {
		return problem(http.StatusUnprocessableEntity, CodeSlugInvalid,
			"A slug is 3–40 lower-case letters, digits and single hyphens, and not a reserved name.")
	}
	ok, err := s.store.SlugAvailable(ctx, slug)
	if err != nil {
		return err
	}
	if !ok {
		return problem(http.StatusConflict, CodeSlugTaken, "That slug is taken, or was used by an organization before.")
	}
	return nil
}

func (s *server) createOrg(ctx context.Context, in *struct{ Body OrgCreate }) (*bodyOut[OrgCreated], error) {
	slug := strings.ToLower(strings.TrimSpace(in.Body.Slug))
	if err := s.slugProblem(ctx, slug); err != nil {
		return nil, err
	}
	plan := in.Body.Plan
	if plan == "" {
		plan = "standard"
	}
	org, err := s.store.CreateOrgWithPlan(ctx, strings.TrimSpace(in.Body.Name), slug, plan)
	if errors.Is(err, store.ErrSlugTaken) {
		return nil, problem(http.StatusConflict, CodeSlugTaken, "That slug is taken.")
	}
	if errors.Is(err, store.ErrUnknownPlan) {
		return nil, unknownPlan()
	}
	if err != nil {
		return nil, err
	}
	if err := s.auditIn(ctx, s.store, org.ID, "org.created", "org", org.ID, map[string]any{"slug": slug, "plan": plan}); err != nil {
		return nil, err
	}
	inv, err := s.invite(ctx, store.Invite{Email: in.Body.OwnerEmail, OrgID: org.ID, Role: store.RoleOwner})
	if err != nil {
		return nil, err
	}
	return &bodyOut[OrgCreated]{Body: OrgCreated{Org: s.toPlatformOrg(org), Invite: toInviteView(inv)}}, nil
}

func (s *server) platformOrg(ctx context.Context, id string) (*store.Organization, error) {
	org, err := s.store.OrgByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("organization")
	}
	return org, err
}

func (s *server) getPlatformOrg(ctx context.Context, in *OrgIDPath) (*bodyOut[PlatformOrg], error) {
	org, err := s.platformOrg(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	usage, err := s.store.OrgUsage(ctx, org.ID)
	if err != nil {
		return nil, err
	}
	out := s.toPlatformOrg(org)
	out.Usage = &usage
	return &bodyOut[PlatformOrg]{Body: out}, nil
}

// orgChange runs a lifecycle change and records it.
func (s *server) orgChange(ctx context.Context, id, action string, details map[string]any,
	change func() (*store.Organization, error),
) (*bodyOut[PlatformOrg], error) {
	if _, err := s.platformOrg(ctx, id); err != nil {
		return nil, err
	}
	org, err := change()
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("organization")
	}
	if err != nil {
		return nil, err
	}
	if err := s.auditIn(ctx, s.store, id, action, "org", id, details); err != nil {
		return nil, err
	}
	return &bodyOut[PlatformOrg]{Body: s.toPlatformOrg(org)}, nil
}

func (s *server) updatePlatformOrg(ctx context.Context, in *struct {
	OrgIDPath
	Body PlatformOrgUpdate
},
) (*bodyOut[PlatformOrg], error) {
	return s.orgChange(ctx, in.ID, "org.updated", map[string]any{
		"name": in.Body.Name, "plan": in.Body.Plan,
		"mfa_required": in.Body.MFARequired, "features": in.Body.Features,
	}, func() (*store.Organization, error) {
		if in.Body.Features != nil {
			for _, f := range *in.Body.Features {
				if !features.Known(f) {
					return nil, problem(http.StatusBadRequest, CodeBadRequest, "There is no feature called “"+f+"”.")
				}
			}
		}
		var org *store.Organization
		err := s.store.InTx(ctx, func(tx *store.Store) error {
			var err error
			if org, err = tx.OrgByID(ctx, in.ID); err != nil {
				return err
			}
			if in.Body.Name != nil {
				if org, err = tx.RenameOrg(ctx, in.ID, strings.TrimSpace(*in.Body.Name)); err != nil {
					return err
				}
			}
			if in.Body.MFARequired != nil {
				if org, err = tx.SetOrgMFARequired(ctx, in.ID, *in.Body.MFARequired); err != nil {
					return err
				}
			}
			if in.Body.Plan != nil {
				if org, err = tx.SetOrgPlan(ctx, in.ID, *in.Body.Plan); err != nil {
					return err
				}
			}
			if in.Body.Features != nil {
				if org, err = tx.SetOrgFeatures(ctx, in.ID, *in.Body.Features); err != nil {
					return err
				}
			}
			return nil
		})
		if errors.Is(err, store.ErrUnknownPlan) {
			return nil, unknownPlan()
		}
		return org, err
	})
}

func (s *server) changeSlug(ctx context.Context, in *struct {
	OrgIDPath
	Body SlugChange
},
) (*bodyOut[PlatformOrg], error) {
	slug := strings.ToLower(strings.TrimSpace(in.Body.Slug))
	org, err := s.platformOrg(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if slug != org.Slug {
		if !tenancy.ValidSlug(slug) {
			return nil, problem(http.StatusUnprocessableEntity, CodeSlugInvalid,
				"A slug is 3–40 lower-case letters, digits and single hyphens, and not a reserved name.")
		}
		if prev, err := s.store.OrgByFormerSlug(ctx, slug); err == nil && prev.ID != org.ID {
			return nil, problem(http.StatusConflict, CodeSlugTaken, "Another organization used that slug before.")
		}
	}
	return s.orgChange(ctx, in.ID, "org.slug_changed", map[string]any{"from": org.Slug, "to": slug},
		func() (*store.Organization, error) {
			o, err := s.store.ChangeSlug(ctx, in.ID, slug)
			if errors.Is(err, store.ErrSlugTaken) {
				return nil, problem(http.StatusConflict, CodeSlugTaken, "That slug is taken.")
			}
			return o, err
		})
}

func (s *server) suspendOrg(ctx context.Context, in *struct {
	OrgIDPath
	Body Suspension
},
) (*bodyOut[PlatformOrg], error) {
	return s.orgChange(ctx, in.ID, "org.suspended", map[string]any{"reason": in.Body.Reason},
		func() (*store.Organization, error) { return s.store.SuspendOrg(ctx, in.ID, in.Body.Reason) })
}

func (s *server) reactivateOrg(ctx context.Context, in *OrgIDPath) (*bodyOut[PlatformOrg], error) {
	return s.orgChange(ctx, in.ID, "org.reactivated", nil,
		func() (*store.Organization, error) { return s.store.ReactivateOrg(ctx, in.ID) })
}

func (s *server) deleteOrg(ctx context.Context, in *OrgIDPath) (*bodyOut[PlatformOrg], error) {
	return s.orgChange(ctx, in.ID, "org.deleted", nil,
		func() (*store.Organization, error) { return s.store.DeleteOrg(ctx, in.ID) })
}

func (s *server) restoreOrg(ctx context.Context, in *OrgIDPath) (*bodyOut[PlatformOrg], error) {
	return s.orgChange(ctx, in.ID, "org.restored", nil,
		func() (*store.Organization, error) { return s.store.RestoreOrg(ctx, in.ID) })
}

func (s *server) checkSlug(ctx context.Context, in *struct {
	Slug string `path:"slug" maxLength:"63"`
},
) (*bodyOut[SlugCheck], error) {
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	out := SlugCheck{Slug: slug, Available: true}
	if err := s.slugProblem(ctx, slug); err != nil {
		var p *httpx.Problem
		if !errors.As(err, &p) {
			return nil, err
		}
		out.Available = false
		out.Reason = map[bool]string{true: "taken", false: "invalid"}[p.Status == http.StatusConflict]
	}
	return &bodyOut[SlugCheck]{Body: out}, nil
}

func toStaffMember(u *store.User) StaffMember {
	out := StaffMember{ID: u.ID, Email: u.Email, Name: u.Name, Role: u.PlatformRole, Status: u.Status, MFAEnabled: u.MFAEnabled()}
	if u.LastLoginAt != nil {
		out.LastLoginAt = u.LastLoginAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (s *server) listStaff(ctx context.Context, _ *struct{}) (*bodyOut[[]StaffMember], error) {
	list, err := s.store.ListStaff(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]StaffMember, len(list))
	for i, u := range list {
		out[i] = toStaffMember(u)
	}
	return &bodyOut[[]StaffMember]{Body: out}, nil
}

// updateStaff changes a staff member's role or status. Nobody changes their
// own, and the platform keeps an active administrator.
func (s *server) updateStaff(ctx context.Context, in *struct {
	OrgIDPath
	Body StaffUpdate
},
) (*bodyOut[StaffMember], error) {
	if in.ID == caller(ctx).User().ID {
		return nil, problem(http.StatusConflict, CodeConflict, "Ask another administrator to change your own account.")
	}
	u, err := s.store.UserByID(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !u.IsStaff()) {
		return nil, notFound("staff member")
	}
	if err != nil {
		return nil, err
	}
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		if in.Body.Role != nil {
			if err := tx.SetPlatformRole(ctx, u.ID, *in.Body.Role); err != nil {
				return err
			}
			u.PlatformRole = *in.Body.Role
		}
		if in.Body.Status != nil {
			if err := tx.SetUserStatus(ctx, u.ID, *in.Body.Status); err != nil {
				return err
			}
			u.Status = *in.Body.Status
			if u.Status == "disabled" {
				if _, err := tx.DeleteUserSessions(ctx, u.ID, ""); err != nil {
					return err
				}
			}
		}
		admins, err := tx.ListStaff(ctx)
		if err != nil {
			return err
		}
		n := 0
		for _, a := range admins {
			if a.PlatformRole == store.PlatformAdmin && a.Status == "active" {
				n++
			}
		}
		if n == 0 {
			return problem(http.StatusConflict, CodeLastOwner, "The platform needs at least one active administrator.")
		}
		return s.auditIn(ctx, tx, "", "staff.updated", "user", u.ID, map[string]any{"role": in.Body.Role, "status": in.Body.Status})
	})
	if err != nil {
		return nil, err
	}
	return &bodyOut[StaffMember]{Body: toStaffMember(u)}, nil
}

func (s *server) listStaffInvites(ctx context.Context, _ *struct{}) (*bodyOut[[]InviteView], error) {
	list, err := s.store.ListInvites(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]InviteView, len(list))
	for i, inv := range list {
		out[i] = toInviteView(inv)
	}
	return &bodyOut[[]InviteView]{Body: out}, nil
}

func (s *server) inviteStaff(ctx context.Context, in *struct{ Body StaffInviteCreate }) (*bodyOut[InviteView], error) {
	inv, err := s.invite(ctx, store.Invite{Email: in.Body.Email, PlatformRole: in.Body.Role})
	if err != nil {
		return nil, err
	}
	return &bodyOut[InviteView]{Body: toInviteView(inv)}, nil
}

func (s *server) revokeStaffInvite(ctx context.Context, in *InviteIDPath) (*struct{}, error) {
	if err := s.store.RevokeInvite(ctx, "", in.ID); errors.Is(err, store.ErrNotFound) {
		return nil, notFound("invitation")
	} else if err != nil {
		return nil, err
	}
	return nil, s.auditIn(ctx, s.store, "", "invite.revoked", "invite", in.ID, nil)
}

func toSupportView(x *store.SupportSession) SupportSessionView {
	out := SupportSessionView{
		ID: x.ID, OrgID: x.OrgID, StaffID: x.StaffID, StaffEmail: x.StaffEmail, Reason: x.Reason,
		Access: x.Access, StartedAt: x.StartedAt.UTC().Format(time.RFC3339), ExpiresAt: x.ExpiresAt.UTC().Format(time.RFC3339),
		Active: x.Active(),
	}
	if x.EndedAt != nil {
		out.EndedAt = x.EndedAt.UTC().Format(time.RFC3339)
	}
	return out
}

// startSupport opens a support session into an organization and returns a
// one-time link that signs the staff member's browser in to its console.
func (s *server) startSupport(ctx context.Context, in *struct {
	OrgIDPath
	Body SupportStart
},
) (*bodyOut[SupportStarted], error) {
	c := caller(ctx)
	org, err := s.platformOrg(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if org.DeletedAt != nil {
		return nil, problem(http.StatusConflict, CodeOrgDeleted, "Restore the organization first.")
	}
	minutes := in.Body.Minutes
	if minutes == 0 {
		minutes = 30
	}
	access := store.RoleViewer
	if c.User().PlatformRole == store.PlatformAdmin {
		access = store.RoleAdmin
	}
	var out SupportStarted
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		sup, err := tx.StartSupportSession(ctx, org.ID, c.User().ID, in.Body.Reason, access, time.Duration(minutes)*time.Minute)
		if err != nil {
			return err
		}
		code, err := tx.CreateHandoff(ctx, store.Handoff{
			UserID: c.User().ID, OrgID: org.ID, Host: s.hosts.HostFor(org.Slug),
			SupportSessionID: sup.ID, MFAAt: c.Session.MFAAt,
		}, handoffTTL)
		if err != nil {
			return err
		}
		out = SupportStarted{Session: toSupportView(sup), URL: s.hosts.URL(org.Slug, "/auth/handoff?code="+url.QueryEscape(code))}
		return s.auditIn(ctx, tx, org.ID, "support.started", "support_session", sup.ID,
			map[string]any{"reason": in.Body.Reason, "minutes": minutes, "access": access})
	})
	if err != nil {
		return nil, err
	}
	return &bodyOut[SupportStarted]{Body: out}, nil
}

func (s *server) listSupport(ctx context.Context, in *supportListInput) (*bodyOut[[]SupportSessionView], error) {
	list, err := s.store.ListSupportSessions(ctx, in.OrgID, in.Active, 200)
	if err != nil {
		return nil, err
	}
	out := make([]SupportSessionView, len(list))
	for i, x := range list {
		out[i] = toSupportView(x)
	}
	return &bodyOut[[]SupportSessionView]{Body: out}, nil
}

func (s *server) endSupport(ctx context.Context, in *OrgIDPath) (*bodyOut[SupportSessionView], error) {
	x, err := s.store.EndSupportSession(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("support session")
	}
	if err != nil {
		return nil, err
	}
	return &bodyOut[SupportSessionView]{Body: toSupportView(x)},
		s.auditIn(ctx, s.store, x.OrgID, "support.ended", "support_session", x.ID, nil)
}

func (s *server) searchAudit(ctx context.Context, in *struct {
	AuditQuery
	OrgID string `query:"org_id" maxLength:"64"`
},
) (*PageOutput[AuditEvent], error) {
	return s.auditPage(ctx, store.AuditFilter{OrgID: in.OrgID}, &in.AuditQuery)
}

// importInventory registers units from CSV, shipping those with an
// organization to it. Every line is tried; failures are reported by line.
func (s *server) importInventory(ctx context.Context, in *struct{ Body InventoryImport }) (*bodyOut[InventoryImportResult], error) {
	r := csv.NewReader(strings.NewReader(in.Body.CSV))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	out := InventoryImportResult{Errors: []ImportError{}}
	orgs := map[string]*store.Organization{}
	for line := 1; ; line++ {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			out.Errors = append(out.Errors, ImportError{Line: line, Error: err.Error()})
			continue
		}
		if line == 1 && len(rec) > 0 && strings.EqualFold(strings.TrimSpace(rec[0]), "serial") {
			continue
		}
		if len(rec) < 2 || len(rec) > 3 || strings.TrimSpace(rec[0]) == "" || strings.TrimSpace(rec[1]) == "" {
			out.Errors = append(out.Errors, ImportError{Line: line, Error: "want serial,model[,org_slug]"})
			continue
		}
		var org *store.Organization
		if len(rec) == 3 && strings.TrimSpace(rec[2]) != "" {
			slug := strings.ToLower(strings.TrimSpace(rec[2]))
			if org = orgs[slug]; org == nil {
				if org, err = s.store.OrgBySlug(ctx, slug); err != nil || org.DeletedAt != nil {
					out.Errors = append(out.Errors, ImportError{Line: line, Error: fmt.Sprintf("no organization %q", slug)})
					continue
				}
				orgs[slug] = org
			}
		}
		err = s.store.InTx(ctx, func(tx *store.Store) error {
			dev, err := tx.RegisterDevice(ctx, strings.TrimSpace(rec[0]), strings.TrimSpace(rec[1]), caller(ctx).User().ID)
			if err != nil {
				return err
			}
			if org != nil {
				_, err = tx.AssignDevice(ctx, dev.ID, org.ID, "", true)
			}
			return err
		})
		if err != nil {
			if !errors.Is(err, store.ErrSerialTaken) {
				return nil, err
			}
			out.Errors = append(out.Errors, ImportError{Line: line, Error: "a unit with this serial exists"})
			continue
		}
		out.Created++
	}
	return &bodyOut[InventoryImportResult]{Body: out}, s.auditIn(ctx, s.store, "", "inventory.imported", "", "",
		map[string]any{"created": out.Created, "failed": len(out.Errors)})
}
