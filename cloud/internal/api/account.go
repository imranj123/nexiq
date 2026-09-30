package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/authn"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// ── Account DTOs ─────────────────────────────────────────────────────

// AccountSession is one of the account's live sessions.
type AccountSession struct {
	ID         string `json:"id"`
	Kind       string `json:"kind" enum:"web,mobile"`
	Scope      string `json:"scope" enum:"platform,account,org"`
	OrgID      string `json:"org_id,omitempty"`
	Host       string `json:"host,omitempty"`
	UserAgent  string `json:"user_agent"`
	IP         string `json:"ip"`
	CreatedAt  string `json:"created_at" format:"date-time"`
	LastSeenAt string `json:"last_seen_at" format:"date-time"`
	Current    bool   `json:"current" doc:"The session making this request."`
}

// PasswordChange replaces the account's password.
type PasswordChange struct {
	CurrentPassword string `json:"current_password" maxLength:"1024"`
	NewPassword     string `json:"new_password" maxLength:"1024" doc:"At least 12 characters."`
}

// ProfileUpdate changes how the account is shown.
type ProfileUpdate struct {
	Name string `json:"name" minLength:"1" maxLength:"120"`
}

// MFASetup is a new authenticator secret for a signed-in account.
type MFASetup struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
	SetupToken string `json:"setup_token" doc:"Send back with the first code to POST /v1/account/mfa/confirm; valid for 10 minutes."`
}

// MFASetupConfirm proves the new authenticator works.
type MFASetupConfirm struct {
	SetupToken string `json:"setup_token" maxLength:"512"`
	Code       string `json:"code" maxLength:"16"`
}

// MFADisable turns the second factor off; it needs both factors.
type MFADisable struct {
	Password string `json:"password" maxLength:"1024"`
	Code     string `json:"code" maxLength:"16"`
}

// AccountDeletion confirms deleting the account.
type AccountDeletion struct {
	Password string `json:"password" maxLength:"1024"`
	Code     string `json:"code,omitempty" maxLength:"16" doc:"An authenticator code, when the account has a second factor."`
}

// AccountDeleted says what went with the account.
type AccountDeleted struct {
	ClosedOrgs []string `json:"closed_orgs" doc:"Organizations deleted with the account, because it was their only member. They are purged after 30 days."`
}

// MFACode is one authenticator code.
type MFACode struct {
	Code string `json:"code" maxLength:"16"`
}

// RecoveryCodes are new single-use recovery codes, shown once.
type RecoveryCodes struct {
	RecoveryCodes []string `json:"recovery_codes"`
}

// AccountOrg is an organization the account belongs to.
type AccountOrg struct {
	Org  Organization `json:"org"`
	Role string       `json:"role" enum:"owner,admin,publisher,editor,viewer"`
	URL  string       `json:"url,omitempty" doc:"Where its console is, on the web."`
}

// OrgChoice names one of the account's organizations.
type OrgChoice struct {
	OrgSlug string `json:"org_slug" maxLength:"63"`
}

// Handoff continues the sign-in on the organization's own host.
type Handoff struct {
	URL string `json:"url" doc:"Open this; it signs the browser in to the organization's host once."`
}

// EmailRequest names an email address.
type EmailRequest struct {
	Email string `json:"email" format:"email" maxLength:"254"`
}

// PasswordReset sets a new password with a token from the reset email.
type PasswordReset struct {
	Token       string `json:"token" maxLength:"128"`
	NewPassword string `json:"new_password" maxLength:"1024"`
}

// TokenRequest carries a token from an email.
type TokenRequest struct {
	Token string `json:"token" maxLength:"128"`
}

// Revoked counts ended sessions.
type Revoked struct {
	Revoked int64 `json:"revoked"`
}

// ── Operations ───────────────────────────────────────────────────────

type SessionIDPath struct {
	ID string `path:"id" maxLength:"64"`
}

func (s *server) registerAccount(api huma.API) {
	accepted := withStatus(http.StatusAccepted)
	none := withStatus(http.StatusNoContent)
	huma.Register(api, operation("list-sessions", http.MethodGet, "/v1/account/sessions", "The account's sessions", "account"),
		s.listSessions)
	huma.Register(api, operation("revoke-session", http.MethodDelete, "/v1/account/sessions/{id}", "End one session", "account",
		none, withErrors(http.StatusNotFound)), s.revokeSession)
	huma.Register(api, operation("revoke-other-sessions", http.MethodPost, "/v1/account/sessions/revoke-others",
		"End every other session", "account"), s.revokeOthers)
	huma.Register(api, operation("change-password", http.MethodPost, "/v1/account/password", "Change the password", "account",
		none, withErrors(http.StatusUnprocessableEntity)), s.changePassword)
	huma.Register(api, operation("update-profile", http.MethodPatch, "/v1/account", "Change the display name", "account"),
		s.updateProfile)
	huma.Register(api, operation("start-mfa-setup", http.MethodPost, "/v1/account/mfa", "Start setting up an authenticator", "account",
		withErrors(http.StatusConflict)), s.startMFASetup)
	huma.Register(api, operation("confirm-mfa-setup", http.MethodPost, "/v1/account/mfa/confirm", "Turn the authenticator on", "account",
		withErrors(http.StatusConflict)), s.confirmMFASetup)
	huma.Register(api, operation("disable-mfa", http.MethodPost, "/v1/account/mfa/disable", "Turn the authenticator off", "account",
		none, withErrors(http.StatusConflict)), s.disableMFA)
	huma.Register(api, operation("regenerate-recovery-codes", http.MethodPost, "/v1/account/mfa/recovery-codes",
		"Replace the recovery codes", "account", withErrors(http.StatusConflict)), s.regenerateCodes)
	huma.Register(api, operation("delete-account", http.MethodPost, "/v1/account/delete", "Delete the account", "account",
		withErrors(http.StatusConflict, http.StatusUnprocessableEntity),
		withDescription("Deletes the account for good, with its sessions, second factor and memberships. "+
			"Refused (last_owner) while it is the only owner of an organization that has other members. "+
			"An organization it is the only member of is deleted with it, and its subscription ends with the paid period.")),
		s.deleteAccount)
	huma.Register(api, operation("resend-verification", http.MethodPost, "/v1/account/email/verify",
		"Send the email confirmation again", "account", accepted), s.resendVerification)

	huma.Register(api, operation("list-my-orgs", http.MethodGet, "/v1/account/orgs", "The organizations the account belongs to", "account"),
		s.listMyOrgs)
	huma.Register(api, operation("create-org-session", http.MethodPost, "/v1/account/org-session",
		"Act in one organization (mobile)", "account", withErrors(http.StatusNotFound)), s.createOrgSession)
	huma.Register(api, operation("create-handoff", http.MethodPost, "/v1/account/handoff",
		"Continue in one organization's console (web)", "account", withErrors(http.StatusNotFound)), s.createHandoff)

	huma.Register(api, operation("forgot-password", http.MethodPost, "/v1/auth/password/forgot", "Email a password reset link", "auth",
		accepted, withErrors(http.StatusTooManyRequests)), s.forgotPassword)
	huma.Register(api, operation("reset-password", http.MethodPost, "/v1/auth/password/reset", "Set a new password from the email link", "auth",
		none, withErrors(http.StatusUnprocessableEntity)), s.resetPassword)
	huma.Register(api, operation("verify-email", http.MethodPost, "/v1/auth/email/verify", "Confirm an email address", "auth",
		none), s.verifyEmail)
	huma.Register(api, operation("find-workspaces", http.MethodPost, "/v1/auth/find-workspaces",
		"Email the organizations an address belongs to", "auth", accepted, withErrors(http.StatusTooManyRequests),
		withDescription("Always answers 202, so it reveals nothing about which addresses have accounts.")), s.findWorkspaces)
}

func (s *server) listSessions(ctx context.Context, _ *struct{}) (*bodyOut[[]AccountSession], error) {
	c := caller(ctx)
	list, err := s.store.ListUserSessions(ctx, c.User().ID)
	if err != nil {
		return nil, err
	}
	out := make([]AccountSession, 0, len(list))
	for _, x := range list {
		out = append(out, AccountSession{
			ID: x.ID, Kind: x.Kind, Scope: x.Scope, OrgID: x.OrgID, Host: x.Host,
			UserAgent: x.UserAgent, IP: x.IP, CreatedAt: x.CreatedAt.UTC().Format(time.RFC3339),
			LastSeenAt: x.LastSeenAt.UTC().Format(time.RFC3339), Current: x.ID == c.Session.ID,
		})
	}
	return &bodyOut[[]AccountSession]{Body: out}, nil
}

func (s *server) revokeSession(ctx context.Context, in *SessionIDPath) (*struct{}, error) {
	c := caller(ctx)
	if err := s.store.DeleteUserSession(ctx, c.User().ID, in.ID); errors.Is(err, store.ErrNotFound) {
		return nil, notFound("session")
	} else if err != nil {
		return nil, err
	}
	return nil, s.audit(ctx, "auth.session_revoked", "session", in.ID, nil)
}

func (s *server) revokeOthers(ctx context.Context, _ *struct{}) (*bodyOut[Revoked], error) {
	c := caller(ctx)
	n, err := s.store.DeleteUserSessions(ctx, c.User().ID, c.Session.ID)
	if err != nil {
		return nil, err
	}
	return &bodyOut[Revoked]{Body: Revoked{Revoked: n}}, s.audit(ctx, "auth.sessions_revoked", "user", c.User().ID,
		map[string]any{"count": n})
}

// weakPassword turns a policy refusal into a 422.
func weakPassword(err error) error {
	return problem(http.StatusUnprocessableEntity, CodeWeakPassword,
		strings.TrimPrefix(err.Error(), auth.ErrWeakPassword.Error()+": "))
}

func (s *server) changePassword(ctx context.Context, in *struct{ Body PasswordChange }) (*struct{}, error) {
	c := caller(ctx)
	u := c.User()
	ok, err := auth.Verify(ctx, in.Body.CurrentPassword, u.PasswordHash)
	if errors.Is(err, auth.ErrBusy) {
		return nil, retryAfter(problem(http.StatusServiceUnavailable, CodeUnavailable, "Busy; try again in a moment."), time.Second)
	}
	if err != nil || !ok {
		return nil, problem(http.StatusUnprocessableEntity, CodeInvalidCredentials, "The current password is wrong.")
	}
	if err := auth.CheckPassword(in.Body.NewPassword, u.Email); err != nil {
		return nil, weakPassword(err)
	}
	hash, err := auth.Hash(ctx, in.Body.NewPassword)
	if err != nil {
		return nil, err
	}
	if err := s.store.SetPassword(ctx, u.ID, hash); err != nil {
		return nil, err
	}
	// Whoever knew the old password is signed out everywhere else.
	if _, err := s.store.DeleteUserSessions(ctx, u.ID, c.Session.ID); err != nil {
		return nil, err
	}
	s.securityNotice(ctx, u, "Your password was changed")
	return nil, s.audit(ctx, "auth.password_changed", "user", u.ID, nil)
}

func (s *server) updateProfile(ctx context.Context, in *struct{ Body ProfileUpdate }) (*bodyOut[AccountUser], error) {
	u := caller(ctx).User()
	name := strings.TrimSpace(in.Body.Name)
	if err := s.store.SetUserName(ctx, u.ID, name); err != nil {
		return nil, err
	}
	u.Name = name
	return &bodyOut[AccountUser]{Body: toAccountUser(u)}, nil
}

const setupTTL = 10 * time.Minute

func setupPurpose(userID string) string { return "mfa-setup:" + userID }

func (s *server) startMFASetup(ctx context.Context, _ *struct{}) (*bodyOut[MFASetup], error) {
	u := caller(ctx).User()
	if u.MFAEnabled() {
		return nil, problem(http.StatusConflict, CodeMFAEnabled, "An authenticator is already set up; turn it off first to replace it.")
	}
	secret, err := auth.NewTOTPSecret()
	if err != nil {
		return nil, err
	}
	// The pending secret travels sealed, with its expiry, in the setup
	// token: nothing is stored until it is confirmed.
	token, err := s.box.Seal(secret+"|"+strconv.FormatInt(time.Now().Add(setupTTL).Unix(), 10), setupPurpose(u.ID))
	if err != nil {
		return nil, err
	}
	return &bodyOut[MFASetup]{Body: MFASetup{Secret: secret, OTPAuthURI: auth.TOTPURI("NEXIQ", u.Email, secret), SetupToken: token}}, nil
}

func (s *server) confirmMFASetup(ctx context.Context, in *struct{ Body MFASetupConfirm }) (*bodyOut[RecoveryCodes], error) {
	u := caller(ctx).User()
	if u.MFAEnabled() {
		return nil, problem(http.StatusConflict, CodeMFAEnabled, "An authenticator is already set up.")
	}
	invalid := problem(http.StatusConflict, CodeTokenInvalid, "The setup expired. Start again.")
	plain, err := s.box.Open(in.Body.SetupToken, setupPurpose(u.ID))
	if err != nil {
		return nil, invalid
	}
	secret, expStr, _ := strings.Cut(plain, "|")
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return nil, invalid
	}
	step, ok := auth.VerifyTOTP(secret, in.Body.Code, time.Now())
	if !ok {
		return nil, problem(http.StatusUnprocessableEntity, CodeInvalidCode, "That code is not right. Check the app and try again.")
	}
	sealed, err := s.box.Seal(secret, secretPurpose)
	if err != nil {
		return nil, err
	}
	codes, err := s.enableMFA(ctx, u, sealed)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.UseTOTPStep(ctx, u.ID, step); err != nil {
		return nil, err
	}
	return &bodyOut[RecoveryCodes]{Body: RecoveryCodes{RecoveryCodes: codes}}, nil
}

// mfaMandatory reports whether the account may not turn its second factor
// off: staff, owners, and members of an organization that requires it.
func (s *server) mfaMandatory(ctx context.Context, u *store.User) (bool, error) {
	if u.IsStaff() {
		return true, nil
	}
	orgs, err := s.store.OrgsOfUser(ctx, u.ID)
	if err != nil {
		return false, err
	}
	for _, o := range orgs {
		if o.Role == store.RoleOwner || o.Org.MFARequired {
			return true, nil
		}
	}
	return false, nil
}

// proveBoth checks the password and a current authenticator code.
func (s *server) proveCode(ctx context.Context, u *store.User, code string) error {
	ok, err := s.checkTOTP(ctx, u, u.MFASecret, code)
	if err != nil {
		return err
	}
	if !ok {
		return problem(http.StatusUnprocessableEntity, CodeInvalidCode, "That code is not right.")
	}
	return nil
}

func (s *server) disableMFA(ctx context.Context, in *struct{ Body MFADisable }) (*struct{}, error) {
	u := caller(ctx).User()
	if !u.MFAEnabled() {
		return nil, nil
	}
	if must, err := s.mfaMandatory(ctx, u); err != nil {
		return nil, err
	} else if must {
		return nil, problem(http.StatusConflict, CodeMFARequired, "Your role requires an authenticator; it cannot be turned off.")
	}
	ok, err := auth.Verify(ctx, in.Body.Password, u.PasswordHash)
	if err != nil || !ok {
		return nil, problem(http.StatusUnprocessableEntity, CodeInvalidCredentials, "The password is wrong.")
	}
	if err := s.proveCode(ctx, u, in.Body.Code); err != nil {
		return nil, err
	}
	if err := s.store.DisableMFA(ctx, u.ID); err != nil {
		return nil, err
	}
	s.securityNotice(ctx, u, "Your authenticator app was removed")
	return nil, s.audit(ctx, "auth.mfa_disabled", "user", u.ID, nil)
}

func (s *server) regenerateCodes(ctx context.Context, in *struct{ Body MFACode }) (*bodyOut[RecoveryCodes], error) {
	u := caller(ctx).User()
	if !u.MFAEnabled() {
		return nil, problem(http.StatusConflict, CodeMFARequired, "Set up an authenticator first.")
	}
	if err := s.proveCode(ctx, u, in.Body.Code); err != nil {
		return nil, err
	}
	codes, err := auth.NewRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, len(codes))
	for i, c := range codes {
		hashes[i] = auth.HashRecoveryCode(c)
	}
	if err := s.store.ReplaceRecoveryCodes(ctx, u.ID, hashes); err != nil {
		return nil, err
	}
	return &bodyOut[RecoveryCodes]{Body: RecoveryCodes{RecoveryCodes: codes}}, s.audit(ctx, "auth.recovery_codes_replaced", "user", u.ID, nil)
}

const (
	verifyTTL = 24 * time.Hour
	resetTTL  = time.Hour
)

// sendVerification mails an address confirmation link, through tx.
func (s *server) sendVerification(ctx context.Context, tx *store.Store, u *store.User) error {
	token, err := tx.CreateEmailToken(ctx, store.TokenVerifyEmail, u.ID, u.Email, verifyTTL)
	if err != nil {
		return err
	}
	return s.mail.Enqueue(ctx, tx, mail.Message{To: u.Email, Template: mail.VerifyEmail, Data: map[string]string{
		"name": displayName(u), "email": u.Email, "action_url": s.hosts.URL("app", "/verify-email?token="+url.QueryEscape(token)),
	}})
}

func (s *server) resendVerification(ctx context.Context, _ *struct{}) (*struct{}, error) {
	u := caller(ctx).User()
	if u.EmailVerifiedAt != nil {
		return nil, nil
	}
	if ok, wait, err := s.store.Hit(ctx, "verify-mail:"+u.ID, 5, time.Hour); err != nil {
		return nil, err
	} else if !ok {
		return nil, retryAfter(problem(http.StatusTooManyRequests, CodeRateLimited, "Check your inbox: we sent it recently."), wait)
	}
	return nil, s.store.InTx(ctx, func(tx *store.Store) error { return s.sendVerification(ctx, tx, u) })
}

func (s *server) listMyOrgs(ctx context.Context, _ *struct{}) (*bodyOut[[]AccountOrg], error) {
	orgs, err := s.store.OrgsOfUser(ctx, caller(ctx).User().ID)
	if err != nil {
		return nil, err
	}
	out := make([]AccountOrg, 0, len(orgs))
	for _, o := range orgs {
		out = append(out, AccountOrg{Org: toOrganization(o.Org), Role: o.Role, URL: s.hosts.URL(o.Org.Slug, "/")})
	}
	return &bodyOut[[]AccountOrg]{Body: out}, nil
}

// chosenOrg returns one of the caller's usable organizations.
func (s *server) chosenOrg(ctx context.Context, slug string) (*store.Organization, string, error) {
	c := caller(ctx)
	org, err := s.store.OrgBySlug(ctx, slug)
	if errors.Is(err, store.ErrNotFound) {
		return nil, "", notFound("organization")
	}
	if err != nil {
		return nil, "", err
	}
	m, err := s.store.MembershipOf(ctx, org.ID, c.User().ID)
	if errors.Is(err, store.ErrNotFound) || org.DeletedAt != nil {
		return nil, "", notFound("organization")
	}
	if err != nil {
		return nil, "", err
	}
	if !org.Usable() {
		return nil, "", problem(http.StatusForbidden, CodeOrgSuspended, "This organization is suspended. Contact support.")
	}
	return org, m.Role, nil
}

// createOrgSession trades a mobile account session for one bound to an
// organization. A second factor proven at sign-in carries over; one the
// organization newly requires starts a challenge.
func (s *server) createOrgSession(ctx context.Context, in *struct{ Body OrgChoice }) (*loginOutput, error) {
	c := caller(ctx)
	if c.Host.Kind != tenancy.API {
		return nil, problem(http.StatusForbidden, CodeForbidden, "In a browser, continue with POST /v1/account/handoff.")
	}
	org, role, err := s.chosenOrg(ctx, in.Body.OrgSlug)
	if err != nil {
		return nil, err
	}
	t := target{scope: store.ScopeOrg, kind: store.KindMobile, org: org}
	if c.Session.MFAAt == nil && authn.MFARequired(c.User(), role, org) {
		return s.afterPassword(ctx, c.User(), t, role)
	}
	return s.signIn(ctx, c.User(), t, c.Session.MFAAt, "")
}

// createHandoff gives the browser a one-time link into an organization's
// console, where it gets its own host-bound session.
func (s *server) createHandoff(ctx context.Context, in *struct{ Body OrgChoice }) (*bodyOut[Handoff], error) {
	c := caller(ctx)
	if c.Host.Kind != tenancy.Public {
		return nil, problem(http.StatusForbidden, CodeForbidden, "Hand-offs start from the app host.")
	}
	org, role, err := s.chosenOrg(ctx, in.Body.OrgSlug)
	if err != nil {
		return nil, err
	}
	if c.Session.MFAAt == nil && authn.MFARequired(c.User(), role, org) {
		// The organization needs a second factor this sign-in did not
		// prove: sign in there directly, which asks for (or sets up) one.
		return &bodyOut[Handoff]{Body: Handoff{URL: s.hosts.URL(org.Slug, "/login")}}, nil
	}
	code, err := s.store.CreateHandoff(ctx, store.Handoff{
		UserID: c.User().ID, OrgID: org.ID,
		Host: s.hosts.HostFor(org.Slug), MFAAt: c.Session.MFAAt,
	}, handoffTTL)
	if err != nil {
		return nil, err
	}
	return &bodyOut[Handoff]{Body: Handoff{URL: s.hosts.URL(org.Slug, "/auth/handoff?code="+url.QueryEscape(code))}}, nil
}

// emailLimited applies the limits every unauthenticated email flow shares:
// per address typed and per client address.
func (s *server) emailLimited(ctx context.Context, flow, email string) error {
	addr := httpx.ClientIP(ctx).String()
	for _, l := range []struct {
		key string
		max int
	}{{flow + "-email:" + email, 3}, {flow + "-addr:" + addr, 20}} {
		ok, wait, err := s.store.Hit(ctx, l.key, l.max, time.Hour)
		if err != nil {
			return err
		}
		if !ok {
			return retryAfter(problem(http.StatusTooManyRequests, CodeRateLimited, "Too many requests. Try again later."), wait)
		}
	}
	return nil
}

func (s *server) forgotPassword(ctx context.Context, in *struct{ Body EmailRequest }) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if err := s.emailLimited(ctx, "reset", email); err != nil {
		return nil, err
	}
	u, err := s.store.UserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) || (err == nil && u.Status != "active") {
		return nil, nil // the same answer: nothing is revealed
	}
	if err != nil {
		return nil, err
	}
	return nil, s.store.InTx(ctx, func(tx *store.Store) error {
		token, err := tx.CreateEmailToken(ctx, store.TokenResetPassword, u.ID, u.Email, resetTTL)
		if err != nil {
			return err
		}
		host := "app"
		if u.IsStaff() {
			host = "admin"
		}
		return s.mail.Enqueue(ctx, tx, mail.Message{To: u.Email, Template: mail.ResetPassword, Data: map[string]string{
			"name": displayName(u), "action_url": s.hosts.URL(host, "/reset-password?token="+url.QueryEscape(token)),
		}})
	})
}

func (s *server) resetPassword(ctx context.Context, in *struct{ Body PasswordReset }) (*struct{}, error) {
	invalid := problem(http.StatusUnprocessableEntity, CodeTokenInvalid, "This link expired or was already used. Ask for a new one.")
	var user *store.User
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		t, err := tx.UseEmailToken(ctx, store.TokenResetPassword, in.Body.Token)
		if errors.Is(err, store.ErrNotFound) {
			return invalid
		}
		if err != nil {
			return err
		}
		if user, err = tx.UserByID(ctx, t.UserID); err != nil {
			return err
		}
		if err := auth.CheckPassword(in.Body.NewPassword, user.Email); err != nil {
			return weakPassword(err)
		}
		hash, err := auth.Hash(ctx, in.Body.NewPassword)
		if err != nil {
			return err
		}
		if err := tx.SetPassword(ctx, user.ID, hash); err != nil {
			return err
		}
		// The email proved the address; everyone signed in is signed out.
		if err := tx.MarkEmailVerified(ctx, user.ID); err != nil {
			return err
		}
		_, err = tx.DeleteUserSessions(ctx, user.ID, "")
		return err
	})
	if err != nil {
		return nil, err
	}
	s.auditAs(ctx, user, "", "auth.password_reset", "user", user.ID, nil)
	s.securityNotice(ctx, user, "Your password was reset")
	return nil, nil
}

func (s *server) verifyEmail(ctx context.Context, in *struct{ Body TokenRequest }) (*struct{}, error) {
	t, err := s.store.UseEmailToken(ctx, store.TokenVerifyEmail, in.Body.Token)
	if errors.Is(err, store.ErrNotFound) {
		return nil, problem(http.StatusUnprocessableEntity, CodeTokenInvalid, "This link expired or was already used.")
	}
	if err != nil {
		return nil, err
	}
	return nil, s.store.MarkEmailVerified(ctx, t.UserID)
}

func (s *server) findWorkspaces(ctx context.Context, in *struct{ Body EmailRequest }) (*struct{}, error) {
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	if err := s.emailLimited(ctx, "workspaces", email); err != nil {
		return nil, err
	}
	u, err := s.store.UserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) || (err == nil && (u.Status != "active" || u.IsStaff())) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	orgs, err := s.store.OrgsOfUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	var list strings.Builder
	for _, o := range orgs {
		if o.Org.Usable() {
			fmt.Fprintf(&list, "- %s: %s\n", o.Org.Name, s.hosts.URL(o.Org.Slug, "/"))
		}
	}
	return nil, s.mail.Enqueue(ctx, s.store, mail.Message{
		To: u.Email, Template: mail.Workspaces,
		Data: map[string]string{"email": u.Email, "orgs": list.String()},
	})
}

func (s *server) deleteAccount(ctx context.Context, in *struct{ Body AccountDeletion }) (*bodyOut[AccountDeleted], error) {
	u := caller(ctx).User()
	ok, err := auth.Verify(ctx, in.Body.Password, u.PasswordHash)
	if err != nil || !ok {
		return nil, problem(http.StatusUnprocessableEntity, CodeInvalidCredentials, "The password is wrong.")
	}
	if u.MFAEnabled() {
		if err := s.proveCode(ctx, u, in.Body.Code); err != nil {
			return nil, err
		}
	}
	closed, err := s.store.DeleteAccount(ctx, u.ID)
	var sole *store.SoleOwnerError
	if errors.As(err, &sole) {
		names := make([]string, len(sole.Orgs))
		for i, o := range sole.Orgs {
			names[i] = o.Name
		}
		return nil, problem(http.StatusConflict, CodeLastOwner, "You're the only owner of "+strings.Join(names, ", ")+
			". Make someone else an owner, or remove the other members, then delete your account.")
	}
	if err != nil {
		return nil, err
	}
	out := AccountDeleted{ClosedOrgs: []string{}}
	for _, o := range closed {
		out.ClosedOrgs = append(out.ClosedOrgs, o.Name)
		// The sync sees the organization deleted and ends its subscription.
		if err := s.billingJobs.SyncBilling(ctx, o.ID); err != nil {
			s.log.ErrorContext(ctx, "end a closed organization's subscription", "org_id", o.ID, "err", err)
		}
	}
	// Recorded without the address or where it came from: those are what
	// was just erased.
	if err := s.store.Audit(ctx, store.AuditEntry{
		ActorType: store.ActorUser, ActorID: u.ID, Action: "account.deleted", TargetType: "user", TargetID: u.ID,
		Details: map[string]any{"closed_orgs": len(closed)},
	}); err != nil {
		s.log.ErrorContext(ctx, "audit account deletion", "err", err)
	}
	return &bodyOut[AccountDeleted]{Body: out}, nil
}
