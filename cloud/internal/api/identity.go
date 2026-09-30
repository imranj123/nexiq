package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/authn"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// dummyHash is verified against when there is no real account to check, so a
// sign-in takes the same argon2 time whether or not the account exists.
var dummyHash = sync.OnceValue(func() string {
	h, err := auth.HashPassword("nexiq-login-timing-equaliser")
	if err != nil {
		panic("auth: hashing the dummy password failed: " + err.Error())
	}
	return h
})

// Session lifetimes: how long unused, and how long at most.
type lifetime struct{ idle, max time.Duration }

var lifetimes = map[string]lifetime{
	store.KindWeb + "/" + store.ScopePlatform:    {30 * time.Minute, 12 * time.Hour},
	store.KindWeb + "/" + store.ScopeAccount:     {30 * time.Minute, time.Hour},
	store.KindWeb + "/" + store.ScopeOrg:         {7 * 24 * time.Hour, 30 * 24 * time.Hour},
	store.KindMobile + "/" + store.ScopePlatform: {30 * time.Minute, 12 * time.Hour},
	store.KindMobile + "/" + store.ScopeAccount:  {30 * 24 * time.Hour, 90 * 24 * time.Hour},
	store.KindMobile + "/" + store.ScopeOrg:      {30 * 24 * time.Hour, 90 * 24 * time.Hour},
}

const (
	challengeTTL = 10 * time.Minute
	handoffTTL   = 2 * time.Minute
	// secretPurpose binds sealed TOTP secrets to their use.
	secretPurpose = "totp"
)

type loginInput struct {
	OrgSlug string `header:"X-Org-Slug" maxLength:"63" doc:"On the API host: sign straight in to this organization instead of to the account."`
	Body    LoginRequest
}

type loginOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      LoginResult
}

type verifyMFAInput struct{ Body MFAVerifyRequest }

type challengeInput struct{ Body ChallengeRequest }

type enrollmentOutput struct{ Body MFAEnrollment }

type enrollConfirmInput struct{ Body MFAEnrollConfirm }

type redeemInput struct{ Body HandoffRedeem }

type logoutOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type meOutput struct{ Body Me }

func (s *server) registerIdentity(api huma.API) {
	huma.Register(api, operation("login", http.MethodPost, "/v1/auth/login", "Sign in", "auth",
		withErrors(http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable),
		withDescription("Where you sign in decides what the session is for: the platform console "+
			"(admin.), an organization (<slug>., or X-Org-Slug on api.), or just your account (app., or "+
			"api. without X-Org-Slug) to pick an organization next. When a second factor is due, the "+
			"result is a challenge instead of a session.")), s.login)
	huma.Register(api, operation("verify-mfa", http.MethodPost, "/v1/auth/mfa", "Complete a sign-in with a second factor", "auth",
		withErrors(http.StatusUnauthorized, http.StatusConflict)), s.verifyMFA)
	huma.Register(api, operation("enroll-mfa-start", http.MethodPost, "/v1/auth/mfa/enroll",
		"Set up an authenticator during sign-in", "auth", withErrors(http.StatusUnauthorized, http.StatusConflict)), s.enrollStart)
	huma.Register(api, operation("enroll-mfa-confirm", http.MethodPost, "/v1/auth/mfa/enroll/confirm",
		"Confirm the authenticator and finish signing in", "auth", withErrors(http.StatusUnauthorized, http.StatusConflict)), s.enrollConfirm)
	huma.Register(api, operation("redeem-handoff", http.MethodPost, "/v1/auth/handoff",
		"Continue a sign-in on this host", "auth", withErrors(http.StatusUnauthorized)), s.redeemHandoff)
	// Signing out needs only the session being ended.
	huma.Register(api, operation("logout", http.MethodPost, "/v1/auth/logout", "Sign out", "auth",
		withStatus(http.StatusNoContent)), s.logout)
	huma.Register(api, operation("get-me", http.MethodGet, "/v1/me", "The signed-in account and where it acts", "auth"), s.me)
}

func withDescription(d string) opOption {
	return func(o *huma.Operation) { o.Description = d }
}

// Sign-in limits, per window. Failures count per account and address (a
// password guesser); every attempt counts per address (a sprayer). Keeping
// the address in the account key means nobody can lock a victim out from
// elsewhere; the second factor covers distributed guessing.
const (
	loginWindow          = 15 * time.Minute
	loginFailuresPerUser = 10
	loginAttemptsPerAddr = 100
)

// target is what a sign-in on this host, for this request, is for.
type target struct {
	scope string
	kind  string
	host  string
	org   *store.Organization
}

// login checks a password and starts a session, or a second-factor
// challenge. Every refusal before the password is proven looks the same and
// costs the same: no account, a disabled one, one that does not belong on
// this host, and a wrong password all verify against a hash and answer 401.
func (s *server) login(ctx context.Context, in *loginInput) (*loginOutput, error) {
	c := caller(ctx)
	email := strings.ToLower(strings.TrimSpace(in.Body.Email))
	addr := httpx.ClientIP(ctx).String()
	accountKey := "login:" + email + ":" + addr
	tooMany := func(wait time.Duration) error {
		return retryAfter(problem(http.StatusTooManyRequests, CodeRateLimited,
			"Too many sign-in attempts. Wait a few minutes and try again."), wait)
	}
	if ok, wait, err := s.store.Hit(ctx, "login-addr:"+addr, loginAttemptsPerAddr, loginWindow); err != nil {
		return nil, err
	} else if !ok {
		return nil, tooMany(wait)
	}
	if blocked, wait, err := s.store.Blocked(ctx, accountKey, loginFailuresPerUser, loginWindow); err != nil {
		return nil, err
	} else if blocked {
		return nil, tooMany(wait)
	}

	user, err := s.store.UserByEmail(ctx, email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	t, role, ok := s.signInTarget(ctx, c.Host, in.OrgSlug, user)
	hash := dummyHash()
	if ok {
		hash = user.PasswordHash
	}
	valid, verr := auth.Verify(ctx, in.Body.Password, hash)
	if errors.Is(verr, auth.ErrBusy) {
		return nil, retryAfter(problem(http.StatusServiceUnavailable, CodeUnavailable,
			"Signing in is busy right now. Try again in a moment."), time.Second)
	}
	if !ok || verr != nil || !valid {
		if _, _, err := s.store.Hit(ctx, accountKey, loginFailuresPerUser, loginWindow); err != nil {
			return nil, err
		}
		if user != nil {
			s.auditAs(ctx, user, "", "auth.login_failed", "user", user.ID, nil)
		}
		return nil, problem(http.StatusUnauthorized, CodeInvalidCredentials, "The email or password is wrong.")
	}
	if err := s.store.ResetLimit(ctx, accountKey); err != nil {
		return nil, err
	}
	// The password is proven: now the account may learn why it cannot act.
	if t.org != nil && !t.org.Usable() {
		return nil, problem(http.StatusForbidden, CodeOrgSuspended, "This organization is suspended. Contact support.")
	}
	if auth.NeedsRehash(user.PasswordHash) {
		if h, err := auth.Hash(ctx, in.Body.Password); err == nil {
			_ = s.store.RehashPassword(ctx, user.ID, h)
		}
	}
	return s.afterPassword(ctx, user, t, role)
}

// signInTarget decides what a sign-in by user on host h is for, and whether
// the account may sign in there at all.
func (s *server) signInTarget(ctx context.Context, h tenancy.Host, orgSlug string, user *store.User) (target, string, bool) {
	t := target{kind: store.KindWeb, host: h.Name}
	if h.Kind == tenancy.API {
		t.kind, t.host = store.KindMobile, ""
	}
	if user == nil || user.Status != "active" {
		return t, "", false
	}
	slug := orgSlug
	switch h.Kind {
	case tenancy.Platform:
		t.scope = store.ScopePlatform
		return t, "", user.IsStaff()
	case tenancy.Public:
		t.scope = store.ScopeAccount
		return t, "", !user.IsStaff()
	case tenancy.Tenant:
		slug = h.Slug
	case tenancy.API:
		// Staff sign in to the console only; with no base domain (one host)
		// the API host is also the console.
		if user.IsStaff() {
			t.scope = store.ScopePlatform
			return t, "", s.hosts.Base == "" && orgSlug == ""
		}
		if slug == "" {
			t.scope = store.ScopeAccount
			return t, "", true
		}
	default:
		return t, "", false
	}
	if user.IsStaff() {
		return t, "", false
	}
	org, err := s.store.OrgBySlug(ctx, slug)
	if err != nil || org.DeletedAt != nil {
		return t, "", false
	}
	m, err := s.store.MembershipOf(ctx, org.ID, user.ID)
	if err != nil {
		return t, "", false
	}
	t.scope, t.org = store.ScopeOrg, org
	return t, m.Role, true
}

// afterPassword starts the session, or the second-factor step it needs.
func (s *server) afterPassword(ctx context.Context, user *store.User, t target, role string) (*loginOutput, error) {
	var purpose string
	switch {
	case user.MFAEnabled():
		purpose = store.ChallengeVerify
	case authn.MFARequired(user, role, t.org):
		purpose = store.ChallengeEnroll
	default:
		return s.signIn(ctx, user, t, nil, "")
	}
	ch := store.Challenge{UserID: user.ID, Purpose: purpose, Scope: t.scope, Kind: t.kind, Host: t.host}
	if t.org != nil {
		ch.OrgID = t.org.ID
	}
	token, err := s.store.CreateChallenge(ctx, ch, challengeTTL)
	if err != nil {
		return nil, err
	}
	status := "mfa_required"
	if purpose == store.ChallengeEnroll {
		status = "mfa_enrollment_required"
	}
	return &loginOutput{Body: LoginResult{Status: status, Challenge: token}}, nil
}

// signIn creates the session and its response: a cookie on the web hosts, a
// token in the body on the API host.
func (s *server) signIn(ctx context.Context, user *store.User, t target, mfaAt *time.Time, supportID string) (*loginOutput, error) {
	lt := lifetimes[t.kind+"/"+t.scope]
	n := store.NewSession{
		UserID: user.ID, Scope: t.scope, Kind: t.kind, Host: t.host, MFAAt: mfaAt,
		Idle: lt.idle, TTL: lt.max, UserAgent: requestMeta(ctx).userAgent, IP: clientIP(ctx),
		SupportSessionID: supportID,
	}
	if t.org != nil {
		n.OrgID = t.org.ID
	}
	var support *store.SupportSession
	if supportID != "" {
		sup, err := s.store.SupportSessionByID(ctx, supportID)
		if err != nil {
			return nil, err
		}
		support = sup
		n.Idle, n.TTL = 30*time.Minute, time.Until(sup.ExpiresAt)
	}
	token, sess, err := s.store.CreateSession(ctx, n)
	if err != nil {
		return nil, err
	}
	if err := s.store.TouchLogin(ctx, user.ID); err != nil {
		return nil, err
	}
	action := "auth.login"
	if support != nil {
		action = "support.entered"
	}
	s.auditAs(ctx, user, n.OrgID, action, "session", sess.ID, map[string]any{"scope": t.scope, "kind": t.kind})

	info := SessionInfo{
		Scope: t.scope, ExpiresAt: sess.ExpiresAt.UTC().Format(time.RFC3339),
		User: toAccountUser(user), PlatformRole: user.PlatformRole,
	}
	if t.org != nil {
		o := toOrganization(t.org)
		info.Org = &o
		if support != nil {
			info.Role = support.Access
		} else if m, err := s.store.MembershipOf(ctx, t.org.ID, user.ID); err == nil {
			info.Role = m.Role
		}
	}
	out := &loginOutput{Body: LoginResult{Status: "signed_in", Session: &info}}
	if t.kind == store.KindMobile {
		info.Token = token
	} else {
		maxAge := 0 // the browser session, for short-lived scopes
		if t.scope == store.ScopeOrg && support == nil {
			maxAge = int(lt.max.Seconds())
		}
		out.SetCookie = []http.Cookie{*authn.SessionCookie(token, maxAge)}
	}
	return out, nil
}

// challenge returns the live challenge a request continues, refusing one
// started on another host.
func (s *server) challenge(ctx context.Context, token string) (*store.Challenge, *store.User, error) {
	ch, err := s.store.ChallengeByToken(ctx, token)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, problem(http.StatusUnauthorized, CodeChallengeInvalid,
				"This sign-in expired or had too many wrong codes. Sign in again.")
		}
		return nil, nil, err
	}
	h := caller(ctx).Host
	if (ch.Kind == store.KindMobile) != (h.Kind == tenancy.API) || (ch.Kind == store.KindWeb && ch.Host != h.Name) {
		return nil, nil, problem(http.StatusUnauthorized, CodeChallengeInvalid, "Continue signing in where you started.")
	}
	user, err := s.store.UserByID(ctx, ch.UserID)
	if err != nil {
		return nil, nil, err
	}
	if user.Status != "active" {
		return nil, nil, problem(http.StatusUnauthorized, CodeChallengeInvalid, "Sign in again.")
	}
	return ch, user, nil
}

func (s *server) challengeTarget(ctx context.Context, ch *store.Challenge) (target, error) {
	t := target{scope: ch.Scope, kind: ch.Kind, host: ch.Host}
	if ch.OrgID != "" {
		org, err := s.store.OrgByID(ctx, ch.OrgID)
		if err != nil {
			return t, err
		}
		if !org.Usable() {
			return t, problem(http.StatusForbidden, CodeOrgSuspended, "This organization is suspended. Contact support.")
		}
		t.org = org
	}
	return t, nil
}

// wrongCode counts a failed code against the challenge.
func (s *server) wrongCode(ctx context.Context, ch *store.Challenge, user *store.User) error {
	if err := s.store.ChallengeFailed(ctx, ch.ID); err != nil {
		return err
	}
	s.auditAs(ctx, user, ch.OrgID, "auth.mfa_failed", "user", user.ID, nil)
	return problem(http.StatusUnauthorized, CodeInvalidCode, "That code is not right. Check your authenticator and try again.")
}

// checkTOTP verifies a code against the account's secret and spends its
// time step, so it cannot be replayed.
func (s *server) checkTOTP(ctx context.Context, user *store.User, sealed, code string) (bool, error) {
	secret, err := s.box.Open(sealed, secretPurpose)
	if err != nil {
		return false, err
	}
	step, ok := auth.VerifyTOTP(secret, code, time.Now())
	if !ok {
		return false, nil
	}
	return s.store.UseTOTPStep(ctx, user.ID, step)
}

func (s *server) verifyMFA(ctx context.Context, in *verifyMFAInput) (*loginOutput, error) {
	ch, user, err := s.challenge(ctx, in.Body.Challenge)
	if err != nil {
		return nil, err
	}
	if ch.Purpose != store.ChallengeVerify || !user.MFAEnabled() {
		return nil, problem(http.StatusConflict, CodeChallengeInvalid, "Set up an authenticator to continue.")
	}
	ok := false
	switch {
	case in.Body.Code != "":
		ok, err = s.checkTOTP(ctx, user, user.MFASecret, in.Body.Code)
	case in.Body.RecoveryCode != "":
		ok, err = s.store.UseRecoveryCode(ctx, user.ID, auth.HashRecoveryCode(in.Body.RecoveryCode))
		if ok {
			s.auditAs(ctx, user, ch.OrgID, "auth.recovery_code_used", "user", user.ID, nil)
		}
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, s.wrongCode(ctx, ch, user)
	}
	return s.finishChallenge(ctx, ch, user, nil)
}

func (s *server) finishChallenge(ctx context.Context, ch *store.Challenge, user *store.User, codes []string) (*loginOutput, error) {
	if done, err := s.store.DeleteChallenge(ctx, ch.ID); err != nil {
		return nil, err
	} else if !done {
		return nil, problem(http.StatusUnauthorized, CodeChallengeInvalid, "This sign-in was already completed.")
	}
	t, err := s.challengeTarget(ctx, ch)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out, err := s.signIn(ctx, user, t, &now, "")
	if err != nil {
		return nil, err
	}
	out.Body.RecoveryCodes = codes
	return out, nil
}

// enrollStart gives an account a new authenticator secret during a sign-in
// that needs one. Calling it again replaces the secret.
func (s *server) enrollStart(ctx context.Context, in *challengeInput) (*enrollmentOutput, error) {
	ch, user, err := s.challenge(ctx, in.Body.Challenge)
	if err != nil {
		return nil, err
	}
	if ch.Purpose != store.ChallengeEnroll || user.MFAEnabled() {
		return nil, problem(http.StatusConflict, CodeChallengeInvalid, "This account already has an authenticator.")
	}
	secret, err := auth.NewTOTPSecret()
	if err != nil {
		return nil, err
	}
	sealed, err := s.box.Seal(secret, secretPurpose)
	if err != nil {
		return nil, err
	}
	if err := s.store.SetChallengeSecret(ctx, ch.ID, sealed); err != nil {
		return nil, err
	}
	return &enrollmentOutput{Body: MFAEnrollment{Secret: secret, OTPAuthURI: auth.TOTPURI("NEXIQ", user.Email, secret)}}, nil
}

func (s *server) enrollConfirm(ctx context.Context, in *enrollConfirmInput) (*loginOutput, error) {
	ch, user, err := s.challenge(ctx, in.Body.Challenge)
	if err != nil {
		return nil, err
	}
	if ch.Purpose != store.ChallengeEnroll || ch.PendingSecret == "" || user.MFAEnabled() {
		return nil, problem(http.StatusConflict, CodeChallengeInvalid, "Start setting up the authenticator first.")
	}
	ok, err := s.checkTOTP(ctx, user, ch.PendingSecret, in.Body.Code)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, s.wrongCode(ctx, ch, user)
	}
	codes, err := s.enableMFA(ctx, user, ch.PendingSecret)
	if err != nil {
		return nil, err
	}
	return s.finishChallenge(ctx, ch, user, codes)
}

// enableMFA stores a confirmed secret with fresh recovery codes and returns
// the codes, shown once.
func (s *server) enableMFA(ctx context.Context, user *store.User, sealed string) ([]string, error) {
	codes, err := auth.NewRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, len(codes))
	for i, c := range codes {
		hashes[i] = auth.HashRecoveryCode(c)
	}
	if err := s.store.EnableMFA(ctx, user.ID, sealed, hashes); err != nil {
		return nil, err
	}
	s.auditAs(ctx, user, "", "auth.mfa_enabled", "user", user.ID, nil)
	s.securityNotice(ctx, user, "An authenticator app was added")
	return codes, nil
}

// redeemHandoff turns a one-time code issued elsewhere (app., or the
// platform console for a support session) into a session on this host.
func (s *server) redeemHandoff(ctx context.Context, in *redeemInput) (*loginOutput, error) {
	h := caller(ctx).Host
	invalid := problem(http.StatusUnauthorized, CodeTokenInvalid, "This link expired or was already used. Sign in again.")
	if h.Kind != tenancy.Tenant {
		return nil, invalid
	}
	ho, err := s.store.RedeemHandoff(ctx, in.Body.Code, h.Name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, invalid
	}
	if err != nil {
		return nil, err
	}
	user, err := s.store.UserByID(ctx, ho.UserID)
	if err != nil {
		return nil, err
	}
	org, err := s.store.OrgByID(ctx, ho.OrgID)
	if err != nil {
		return nil, err
	}
	if user.Status != "active" || org.DeletedAt != nil || org.Slug != h.Slug ||
		(ho.SupportSessionID == "" && !org.Usable()) {
		return nil, invalid
	}
	t := target{scope: store.ScopeOrg, kind: store.KindWeb, host: h.Name, org: org}
	if ho.SupportSessionID == "" && ho.MFAAt == nil {
		// No second factor was proven on the way here (a new owner from
		// signup): the code stands in for the password, and the second
		// factor is asked for, or set up, as at any sign-in.
		m, err := s.store.MembershipOf(ctx, org.ID, user.ID)
		if errors.Is(err, store.ErrNotFound) {
			return nil, invalid
		}
		if err != nil {
			return nil, err
		}
		return s.afterPassword(ctx, user, t, m.Role)
	}
	return s.signIn(ctx, user, t, ho.MFAAt, ho.SupportSessionID)
}

func (s *server) logout(ctx context.Context, _ *struct{}) (*logoutOutput, error) {
	c := caller(ctx)
	if c.Token != "" {
		if err := s.store.DeleteSession(ctx, c.Token); err != nil {
			return nil, err
		}
	}
	out := &logoutOutput{}
	if c.Host.Kind.Web() {
		out.SetCookie = []http.Cookie{*authn.SessionCookie("", -1)}
	}
	return out, nil
}

func (s *server) me(ctx context.Context, _ *struct{}) (*meOutput, error) {
	c := caller(ctx)
	u := c.User()
	out := Me{
		ID: u.ID, Email: u.Email, Name: u.Name, Scope: c.Session.Scope, PlatformRole: u.PlatformRole,
		Role: c.Role(), MFAEnabled: u.MFAEnabled(), EmailVerified: u.EmailVerifiedAt != nil, Workspaces: []Workspace{},
		Features: nonNil(c.Features()),
	}
	if out.Role == "" {
		out.Role = u.PlatformRole
	}
	if c.Support != nil {
		out.Support = &SupportInfo{
			ID: c.Support.ID, Reason: c.Support.Reason,
			ExpiresAt: c.Support.ExpiresAt.UTC().Format(time.RFC3339),
		}
	}
	if o := c.Org(); o != nil {
		org := toOrganization(o)
		out.Org = &org
		list, err := s.store.ListWorkspaces(ctx, o.ID)
		if err != nil {
			return nil, err
		}
		scope := map[string]bool{}
		if c.Membership != nil {
			for _, id := range c.Membership.WorkspaceIDs {
				scope[id] = true
			}
		}
		for _, w := range list {
			if len(scope) == 0 || scope[w.ID] {
				out.Workspaces = append(out.Workspaces, toWorkspace(w))
			}
		}
		if c.Membership != nil {
			out.WorkspaceIDs = c.Membership.WorkspaceIDs
		}
	}
	return &meOutput{Body: out}, nil
}

func toWorkspace(w *store.Workspace) Workspace {
	return Workspace{ID: w.ID, OrgID: w.OrgID, Name: w.Name, CreatedAt: w.CreatedAt.UTC().Format(time.RFC3339)}
}

func toOrganization(o *store.Organization) Organization {
	return Organization{
		ID: o.ID, Name: o.Name, Slug: o.Slug, Status: o.Status, MFARequired: o.MFARequired,
		Billing: toBillingSummary(o, time.Now()),
	}
}

func toAccountUser(u *store.User) AccountUser {
	return AccountUser{
		ID: u.ID, Email: u.Email, Name: u.Name, MFAEnabled: u.MFAEnabled(),
		EmailVerified: u.EmailVerifiedAt != nil,
	}
}
