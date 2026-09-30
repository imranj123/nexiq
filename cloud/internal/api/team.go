package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/authz"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
)

// ── Team DTOs ────────────────────────────────────────────────────────

// OrgSettings are what an organization's owners may change.
type OrgSettings struct {
	Name        *string `json:"name,omitempty" minLength:"1" maxLength:"120"`
	MFARequired *bool   `json:"mfa_required,omitempty" doc:"Require a second factor of every member. Members without one are asked to set it up at their next request."`
}

// Member is someone in the organization.
type Member struct {
	UserID       string   `json:"user_id"`
	Email        string   `json:"email"`
	Name         string   `json:"name"`
	Role         string   `json:"role" enum:"owner,admin,publisher,editor,viewer"`
	WorkspaceIDs []string `json:"workspace_ids,omitempty" doc:"Absent: every workspace."`
	Status       string   `json:"status" enum:"active,disabled"`
	MFAEnabled   bool     `json:"mfa_enabled"`
	LastLoginAt  string   `json:"last_login_at,omitempty" format:"date-time"`
	JoinedAt     string   `json:"joined_at" format:"date-time"`
}

// MemberUpdate changes a member's role and workspace scope.
type MemberUpdate struct {
	Role         string   `json:"role" enum:"owner,admin,publisher,editor,viewer"`
	WorkspaceIDs []string `json:"workspace_ids,omitempty" maxItems:"100" doc:"Limit the member to these workspaces; empty or absent: all of them."`
}

// InviteCreate invites someone into the organization.
type InviteCreate struct {
	Email        string   `json:"email" format:"email" maxLength:"254"`
	Role         string   `json:"role" enum:"owner,admin,publisher,editor,viewer"`
	WorkspaceIDs []string `json:"workspace_ids,omitempty" maxItems:"100"`
}

// InviteView is an open invitation.
type InviteView struct {
	ID           string   `json:"id"`
	Email        string   `json:"email"`
	Role         string   `json:"role,omitempty" enum:"owner,admin,publisher,editor,viewer"`
	WorkspaceIDs []string `json:"workspace_ids,omitempty"`
	PlatformRole string   `json:"platform_role,omitempty" enum:"platform_admin,platform_support"`
	CreatedAt    string   `json:"created_at" format:"date-time"`
	ExpiresAt    string   `json:"expires_at" format:"date-time"`
	Expired      bool     `json:"expired"`
}

// InviteInfo is what the invitation link shows before accepting.
type InviteInfo struct {
	Email         string `json:"email"`
	OrgName       string `json:"org_name,omitempty"`
	OrgSlug       string `json:"org_slug,omitempty"`
	Role          string `json:"role,omitempty" enum:"owner,admin,publisher,editor,viewer"`
	PlatformRole  string `json:"platform_role,omitempty" enum:"platform_admin,platform_support"`
	AccountExists bool   `json:"account_exists" doc:"Existing accounts accept with their password; new ones choose a name and password."`
	ExpiresAt     string `json:"expires_at" format:"date-time"`
}

// InviteAccept accepts an invitation.
type InviteAccept struct {
	Name     string `json:"name,omitempty" maxLength:"120" doc:"New accounts: how to show you."`
	Password string `json:"password" maxLength:"1024" doc:"New accounts: the password to set. Existing accounts: the current password."`
}

// InviteAccepted says where to sign in now.
type InviteAccepted struct {
	SignInURL string `json:"sign_in_url"`
}

// AuditEvent is one entry of the audit trail.
type AuditEvent struct {
	ID               int64          `json:"id"`
	At               string         `json:"at" format:"date-time"`
	OrgID            string         `json:"org_id,omitempty"`
	ActorType        string         `json:"actor_type" enum:"user,staff,system,anonymous"`
	ActorID          string         `json:"actor_id,omitempty"`
	ActorEmail       string         `json:"actor_email,omitempty"`
	SupportSessionID string         `json:"support_session_id,omitempty"`
	Action           string         `json:"action"`
	TargetType       string         `json:"target_type,omitempty"`
	TargetID         string         `json:"target_id,omitempty"`
	IP               string         `json:"ip,omitempty"`
	Details          map[string]any `json:"details,omitempty"`
}

const inviteTTL = 7 * 24 * time.Hour

// ── Operations ───────────────────────────────────────────────────────

type UserIDPath struct {
	UserID string `path:"user_id" maxLength:"64"`
}

type InviteIDPath struct {
	ID string `path:"id" maxLength:"64"`
}

type InviteTokenPath struct {
	Token string `path:"token" maxLength:"128"`
}

type AuditQuery struct {
	PageParams
	Action  string    `query:"action" maxLength:"64" doc:"An action, or a prefix ending in '.' (member.)"`
	ActorID string    `query:"actor_id" maxLength:"64"`
	From    time.Time `query:"from" doc:"From this time (RFC 3339)."`
	To      time.Time `query:"to" doc:"Before this time (RFC 3339)."`
}

func (s *server) registerTeam(api huma.API) {
	none := withStatus(http.StatusNoContent)
	huma.Register(api, operation("get-org", http.MethodGet, "/v1/org", "The organization", "team"), s.getOrg)
	huma.Register(api, operation("update-org", http.MethodPatch, "/v1/org", "Change the organization's settings", "team"), s.updateOrg)
	huma.Register(api, operation("list-members", http.MethodGet, "/v1/org/members", "The members", "team"), s.listMembers)
	huma.Register(api, operation("update-member", http.MethodPatch, "/v1/org/members/{user_id}", "Change a member's role", "team",
		withErrors(http.StatusNotFound, http.StatusConflict)), s.updateMember)
	huma.Register(api, operation("remove-member", http.MethodDelete, "/v1/org/members/{user_id}", "Remove a member", "team",
		none, withErrors(http.StatusNotFound, http.StatusConflict)), s.removeMember)
	huma.Register(api, operation("list-invites", http.MethodGet, "/v1/org/invites", "Open invitations", "team"), s.listInvites)
	huma.Register(api, operation("create-invite", http.MethodPost, "/v1/org/invites", "Invite someone", "team",
		withStatus(http.StatusCreated), withErrors(http.StatusConflict)), s.createInvite)
	huma.Register(api, operation("revoke-invite", http.MethodDelete, "/v1/org/invites/{id}", "Withdraw an invitation", "team",
		none, withErrors(http.StatusNotFound)), s.revokeInvite)
	huma.Register(api, operation("resend-invite", http.MethodPost, "/v1/org/invites/{id}/resend", "Send an invitation again", "team",
		withErrors(http.StatusNotFound)), s.resendInvite)
	huma.Register(api, operation("list-org-audit", http.MethodGet, "/v1/org/audit", "The organization's audit trail", "team"),
		s.listOrgAudit)

	huma.Register(api, operation("get-invite", http.MethodGet, "/v1/invites/{token}", "What an invitation is for", "auth",
		withErrors(http.StatusNotFound)), s.getInvite)
	huma.Register(api, operation("accept-invite", http.MethodPost, "/v1/invites/{token}/accept", "Accept an invitation", "auth",
		withErrors(http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity)), s.acceptInvite)
}

func (s *server) getOrg(ctx context.Context, _ *struct{}) (*bodyOut[Organization], error) {
	return &bodyOut[Organization]{Body: toOrganization(caller(ctx).Org())}, nil
}

func (s *server) updateOrg(ctx context.Context, in *struct{ Body OrgSettings }) (*bodyOut[Organization], error) {
	org := caller(ctx).Org()
	var err error
	if in.Body.Name != nil {
		if org, err = s.store.RenameOrg(ctx, org.ID, strings.TrimSpace(*in.Body.Name)); err != nil {
			return nil, err
		}
		if err := s.audit(ctx, "org.renamed", "org", org.ID, map[string]any{"name": org.Name}); err != nil {
			return nil, err
		}
	}
	if in.Body.MFARequired != nil && *in.Body.MFARequired != org.MFARequired {
		if org, err = s.store.SetOrgMFARequired(ctx, org.ID, *in.Body.MFARequired); err != nil {
			return nil, err
		}
		if err := s.audit(ctx, "org.mfa_policy_changed", "org", org.ID, map[string]any{"mfa_required": org.MFARequired}); err != nil {
			return nil, err
		}
	}
	return &bodyOut[Organization]{Body: toOrganization(org)}, nil
}

func toMember(m *store.Member) Member {
	out := Member{
		UserID: m.UserID, Email: m.Email, Name: m.Name, Role: m.Role, WorkspaceIDs: m.WorkspaceIDs,
		Status: m.Status, MFAEnabled: m.MFAEnabled, JoinedAt: m.CreatedAt.UTC().Format(time.RFC3339),
	}
	if m.LastLoginAt != nil {
		out.LastLoginAt = m.LastLoginAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (s *server) listMembers(ctx context.Context, _ *struct{}) (*bodyOut[[]Member], error) {
	list, err := s.store.ListMembers(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]Member, 0, len(list))
	for _, m := range list {
		out = append(out, toMember(m))
	}
	return &bodyOut[[]Member]{Body: out}, nil
}

// checkGrant refuses roles and workspaces the caller cannot give: only
// owners make or change owners, and workspaces must be the organization's.
func (s *server) checkGrant(ctx context.Context, role string, current string, workspaces []string) error {
	c := caller(ctx)
	if (role == store.RoleOwner || current == store.RoleOwner) && !authz.AtLeast(c.Role(), store.RoleOwner) {
		return problem(http.StatusForbidden, CodeForbidden, "Only owners can make or change owners.")
	}
	if len(workspaces) > 0 {
		ok, err := s.store.WorkspacesExist(ctx, c.OrgID(), workspaces)
		if err != nil {
			return err
		}
		if !ok {
			return problem(http.StatusUnprocessableEntity, CodeInvalidReference, "A workspace in workspace_ids is not in this organization.")
		}
	}
	return nil
}

func memberError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return notFound("member")
	case errors.Is(err, store.ErrLastOwner):
		return problem(http.StatusConflict, CodeLastOwner, "An organization needs at least one owner. Make someone else owner first.")
	}
	return err
}

func (s *server) updateMember(ctx context.Context, in *struct {
	UserIDPath
	Body MemberUpdate
},
) (*bodyOut[Member], error) {
	org := orgID(ctx)
	cur, err := s.store.MembershipOf(ctx, org, in.UserID)
	if err != nil {
		return nil, memberError(err)
	}
	ws := in.Body.WorkspaceIDs
	if len(ws) == 0 {
		ws = nil
	}
	if err := s.checkGrant(ctx, in.Body.Role, cur.Role, ws); err != nil {
		return nil, err
	}
	if _, err := s.store.UpdateMembership(ctx, org, in.UserID, in.Body.Role, ws); err != nil {
		return nil, memberError(err)
	}
	if err := s.audit(ctx, "member.updated", "user", in.UserID,
		map[string]any{"from": cur.Role, "role": in.Body.Role, "workspace_ids": ws}); err != nil {
		return nil, err
	}
	list, err := s.store.ListMembers(ctx, org)
	if err != nil {
		return nil, err
	}
	for _, m := range list {
		if m.UserID == in.UserID {
			return &bodyOut[Member]{Body: toMember(m)}, nil
		}
	}
	return nil, notFound("member")
}

func (s *server) removeMember(ctx context.Context, in *UserIDPath) (*struct{}, error) {
	org := orgID(ctx)
	cur, err := s.store.MembershipOf(ctx, org, in.UserID)
	if err != nil {
		return nil, memberError(err)
	}
	if err := s.checkGrant(ctx, "", cur.Role, nil); err != nil {
		return nil, err
	}
	if err := s.store.RemoveMembership(ctx, org, in.UserID); err != nil {
		return nil, memberError(err)
	}
	return nil, s.audit(ctx, "member.removed", "user", in.UserID, map[string]any{"role": cur.Role})
}

func toInviteView(i *store.Invite) InviteView {
	return InviteView{
		ID: i.ID, Email: i.Email, Role: i.Role, WorkspaceIDs: i.WorkspaceIDs, PlatformRole: i.PlatformRole,
		CreatedAt: i.CreatedAt.UTC().Format(time.RFC3339), ExpiresAt: i.ExpiresAt.UTC().Format(time.RFC3339),
		Expired: time.Now().After(i.ExpiresAt),
	}
}

func (s *server) listInvites(ctx context.Context, _ *struct{}) (*bodyOut[[]InviteView], error) {
	list, err := s.store.ListInvites(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	out := make([]InviteView, 0, len(list))
	for _, i := range list {
		out = append(out, toInviteView(i))
	}
	return &bodyOut[[]InviteView]{Body: out}, nil
}

// sendInvite mails an invitation through tx.
func (s *server) sendInvite(ctx context.Context, tx *store.Store, token string, inv *store.Invite) error {
	c := caller(ctx)
	inviter := "NEXIQ"
	if u := c.User(); u != nil {
		inviter = displayName(u)
	}
	link := s.hosts.URL("app", "/invite?token="+url.QueryEscape(token))
	data := map[string]string{
		"inviter": inviter, "org_name": inv.OrgName, "role": inv.Role,
		"action_url": link, "expires": inv.ExpiresAt.UTC().Format("2 Jan 2006"),
	}
	tpl := mail.Invite
	if inv.PlatformRole != "" {
		tpl, data["role"] = mail.StaffInvite, strings.ReplaceAll(inv.PlatformRole, "_", " ")
		data["action_url"] = s.hosts.URL("admin", "/invite?token="+url.QueryEscape(token))
	}
	return s.mail.Enqueue(ctx, tx, mail.Message{To: inv.Email, Template: tpl, Data: data})
}

// invite records and mails an invitation into orgID (or onto the staff).
func (s *server) invite(ctx context.Context, in store.Invite) (*store.Invite, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if u, err := s.store.UserByEmail(ctx, in.Email); err == nil {
		switch {
		case in.OrgID != "" && u.IsStaff():
			return nil, problem(http.StatusConflict, CodeStaffAccount, "That address belongs to platform staff, who cannot join organizations.")
		case in.OrgID == "" && !u.IsStaff():
			return nil, problem(http.StatusConflict, CodeEmailTaken, "That address already has a customer account; staff need their own.")
		case in.OrgID == "":
			return nil, problem(http.StatusConflict, CodeAlreadyMember, "That address is already on the staff.")
		}
		if _, err := s.store.MembershipOf(ctx, in.OrgID, u.ID); err == nil {
			return nil, problem(http.StatusConflict, CodeAlreadyMember, "That person is already a member.")
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	if u := caller(ctx).User(); u != nil {
		in.InvitedBy = u.ID
	}
	var out *store.Invite
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		token, inv, err := tx.CreateInvite(ctx, in, inviteTTL)
		if err != nil {
			return err
		}
		out = inv
		details := map[string]any{"email": inv.Email, "role": inv.Role, "platform_role": inv.PlatformRole}
		if err := s.auditIn(ctx, tx, in.OrgID, "member.invited", "invite", inv.ID, details); err != nil {
			return err
		}
		return s.sendInvite(ctx, tx, token, inv)
	})
	if p := limitProblem(err); p != nil {
		return nil, p
	}
	return out, err
}

func (s *server) createInvite(ctx context.Context, in *struct{ Body InviteCreate }) (*bodyOut[InviteView], error) {
	ws := in.Body.WorkspaceIDs
	if len(ws) == 0 {
		ws = nil
	}
	if err := s.checkGrant(ctx, in.Body.Role, "", ws); err != nil {
		return nil, err
	}
	if ok, wait, err := s.store.Hit(ctx, "invites:"+orgID(ctx), 50, time.Hour); err != nil {
		return nil, err
	} else if !ok {
		return nil, retryAfter(problem(http.StatusTooManyRequests, CodeRateLimited, "Too many invitations; try again later."), wait)
	}
	inv, err := s.invite(ctx, store.Invite{Email: in.Body.Email, OrgID: orgID(ctx), Role: in.Body.Role, WorkspaceIDs: ws})
	if err != nil {
		return nil, err
	}
	return &bodyOut[InviteView]{Body: toInviteView(inv)}, nil
}

func (s *server) revokeInvite(ctx context.Context, in *InviteIDPath) (*struct{}, error) {
	if err := s.store.RevokeInvite(ctx, orgID(ctx), in.ID); errors.Is(err, store.ErrNotFound) {
		return nil, notFound("invitation")
	} else if err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, "invite.revoked", "invite", in.ID, nil)
}

func (s *server) resend(ctx context.Context, org, id string) (*bodyOut[InviteView], error) {
	var out *store.Invite
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		token, inv, err := tx.RenewInvite(ctx, org, id, inviteTTL)
		if err != nil {
			return err
		}
		out = inv
		return s.sendInvite(ctx, tx, token, inv)
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("invitation")
	}
	if p := limitProblem(err); p != nil {
		return nil, p
	}
	if err != nil {
		return nil, err
	}
	return &bodyOut[InviteView]{Body: toInviteView(out)}, nil
}

func (s *server) resendInvite(ctx context.Context, in *InviteIDPath) (*bodyOut[InviteView], error) {
	return s.resend(ctx, orgID(ctx), in.ID)
}

func toAuditEvent(e *store.AuditEntry) AuditEvent {
	return AuditEvent{
		ID: e.ID, At: e.At.UTC().Format(time.RFC3339), OrgID: e.OrgID, ActorType: e.ActorType,
		ActorID: e.ActorID, ActorEmail: e.ActorEmail, SupportSessionID: e.SupportSessionID, Action: e.Action,
		TargetType: e.TargetType, TargetID: e.TargetID, IP: e.IP, Details: e.Details,
	}
}

func (s *server) auditPage(ctx context.Context, f store.AuditFilter, in *AuditQuery) (*PageOutput[AuditEvent], error) {
	after, err := in.after()
	if err != nil {
		return nil, err
	}
	f.Action, f.ActorID, f.From, f.To = in.Action, in.ActorID, in.From, in.To
	list, next, err := s.store.AuditPage(ctx, f, after, in.limit())
	if errors.Is(err, store.ErrBadCursor) {
		return nil, badCursor()
	}
	if err != nil {
		return nil, err
	}
	items := make([]AuditEvent, len(list))
	for i, e := range list {
		items[i] = toAuditEvent(e)
	}
	return pageOf(items, next), nil
}

func (s *server) listOrgAudit(ctx context.Context, in *AuditQuery) (*PageOutput[AuditEvent], error) {
	return s.auditPage(ctx, store.AuditFilter{OrgID: orgID(ctx)}, in)
}

func (s *server) getInvite(ctx context.Context, in *InviteTokenPath) (*bodyOut[InviteInfo], error) {
	inv, err := s.store.InviteByToken(ctx, in.Token)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("invitation")
	}
	if err != nil {
		return nil, err
	}
	_, uerr := s.store.UserByEmail(ctx, inv.Email)
	return &bodyOut[InviteInfo]{Body: InviteInfo{
		Email: inv.Email, OrgName: inv.OrgName, OrgSlug: inv.OrgSlug,
		Role: inv.Role, PlatformRole: inv.PlatformRole, AccountExists: uerr == nil,
		ExpiresAt: inv.ExpiresAt.UTC().Format(time.RFC3339),
	}}, nil
}

// acceptInvite joins the invitation's organization (or the staff). A new
// address gets an account with the chosen password; an existing account
// proves itself with its password. Either way the address is now verified:
// the invitation reached it.
func (s *server) acceptInvite(ctx context.Context, in *struct {
	InviteTokenPath
	Body InviteAccept
},
) (*bodyOut[InviteAccepted], error) {
	inv, err := s.store.InviteByToken(ctx, in.Token)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("invitation")
	}
	if err != nil {
		return nil, err
	}
	existing, err := s.store.UserByEmail(ctx, inv.Email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	var hash string
	if existing != nil {
		ok, verr := auth.Verify(ctx, in.Body.Password, existing.PasswordHash)
		if verr != nil || !ok || existing.Status != "active" {
			return nil, problem(http.StatusUnprocessableEntity, CodeInvalidCredentials, "Enter the password of "+inv.Email+".")
		}
	} else {
		if err := auth.CheckPassword(in.Body.Password, inv.Email); err != nil {
			return nil, weakPassword(err)
		}
		if hash, err = auth.Hash(ctx, in.Body.Password); err != nil {
			return nil, err
		}
	}

	var user *store.User
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		if _, err := tx.AcceptInvite(ctx, in.Token); err != nil {
			return err
		}
		user = existing
		if user == nil {
			name := strings.TrimSpace(in.Body.Name)
			var err error
			user, err = tx.CreateAccount(ctx, store.NewAccount{
				Email: inv.Email, PasswordHash: hash, Name: name,
				PlatformRole: inv.PlatformRole, EmailVerified: true,
			})
			if err != nil {
				return err
			}
		} else if err := tx.MarkEmailVerified(ctx, user.ID); err != nil {
			return err
		}
		if inv.OrgID != "" {
			if _, err := tx.AddMembership(ctx, inv.OrgID, user.ID, inv.Role, inv.WorkspaceIDs); err != nil {
				return err
			}
		} else if existing != nil {
			return store.ErrStaffMember
		}
		e := entry(ctx, inv.OrgID, "member.joined", "user", user.ID, map[string]any{
			"invite": inv.ID, "role": inv.Role,
			"platform_role": inv.PlatformRole,
		})
		e.ActorType, e.ActorID, e.ActorEmail = store.ActorUser, user.ID, user.Email
		if user.IsStaff() {
			e.ActorType = store.ActorStaff
		}
		return tx.Audit(ctx, e)
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, notFound("invitation")
	case errors.Is(err, store.ErrAlreadyMember):
		return nil, problem(http.StatusConflict, CodeAlreadyMember, "You are already a member.")
	case errors.Is(err, store.ErrStaffMember), errors.Is(err, store.ErrEmailTaken):
		return nil, problem(http.StatusConflict, CodeStaffAccount, "This invitation cannot be accepted with that account.")
	case err != nil:
		return nil, err
	}
	label := inv.OrgSlug
	if inv.PlatformRole != "" {
		label = "admin"
	}
	return &bodyOut[InviteAccepted]{Body: InviteAccepted{SignInURL: s.hosts.URL(label, "/login")}}, nil
}
