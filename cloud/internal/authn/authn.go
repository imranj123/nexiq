// Package authn works out who is calling: the session a request carries,
// checked against the host it arrived on (ADR 0001). Browsers present a
// host-only cookie on the web hosts; the mobile app a bearer token on the
// API host. A session is valid only on the host kind, and for web sessions
// the exact host, it was issued for.
package authn

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/authz"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/features"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// CookieName is the web session cookie. The __Host- prefix makes browsers
// refuse it unless it is Secure, host-only and for Path=/.
const CookieName = "__Host-nexiq_session"

// CSRFHeader must accompany every unsafe request from a browser. A cross-site
// form cannot set it, and a cross-site script cannot send it without a CORS
// preflight the server never approves.
const (
	CSRFHeader = "X-Requested-With"
	CSRFValue  = "nexiq"
)

// OrgSlugHeader names the organization on the API host. It must agree with
// the organization the token is bound to.
const OrgSlugHeader = "X-Org-Slug"

// Failures, in the order Authenticate checks them.
var (
	ErrUnknownHost     = errors.New("authn: unknown host")
	ErrUnauthenticated = errors.New("authn: no valid session")
	ErrAccountDisabled = errors.New("authn: account disabled")
	ErrWrongHost       = errors.New("authn: session not valid on this host")
	ErrOrgMismatch     = errors.New("authn: X-Org-Slug does not match the session")
	ErrOrgDeleted      = errors.New("authn: organization deleted")
	ErrOrgSuspended    = errors.New("authn: organization suspended")
	ErrMFARequired     = errors.New("authn: a second factor is required")
)

// Caller is who a request comes from, and where.
type Caller struct {
	Host tenancy.Host
	// Token is the raw session token presented, if any.
	Token string
	// Resolved is the live session; nil for an anonymous request.
	*store.Resolved
}

// Signed reports whether the request carries a live session.
func (c *Caller) Signed() bool { return c != nil && c.Resolved != nil }

// User is the signed-in account, or nil.
func (c *Caller) User() *store.User {
	if !c.Signed() {
		return nil
	}
	return c.Resolved.User
}

// Org is the session's organization, or nil.
func (c *Caller) Org() *store.Organization {
	if !c.Signed() {
		return nil
	}
	return c.Resolved.Org
}

// OrgID is the session's organization id, or "".
func (c *Caller) OrgID() string {
	if o := c.Org(); o != nil {
		return o.ID
	}
	return ""
}

// Features are those the caller's organization may use.
func (c *Caller) Features() []string {
	if o := c.Org(); o != nil {
		return features.Of(o.Entitlements.Features, o.Features)
	}
	return nil
}

// Workspaces are the workspaces the caller's screens are limited to, or nil
// for every screen: a member without a workspace scope, and a support
// session, see them all.
func (c *Caller) Workspaces() []string {
	if !c.Signed() || c.Membership == nil || len(c.Membership.WorkspaceIDs) == 0 {
		return nil
	}
	return c.Membership.WorkspaceIDs
}

// Authz is the caller as the policy sees it.
func (c *Caller) Authz() authz.Caller {
	if !c.Signed() {
		return authz.Caller{}
	}
	return authz.Caller{
		Signed:       true,
		SessionScope: c.Session.Scope,
		OrgRole:      c.Role(),
		PlatformRole: c.Resolved.User.PlatformRole,
		Support:      c.Support != nil,
		Features:     c.Features(),
		Dunning:      c.Dunning(),
	}
}

// Dunning is how far the caller's organization is into dunning now.
func (c *Caller) Dunning() billing.Stage {
	if o := c.Org(); o != nil {
		return o.Dunning(time.Now()).Stage
	}
	return billing.Good
}

// Request is what Authenticate reads from an HTTP request.
type Request struct {
	Host          string // the Host header
	Authorization string
	Cookie        string // the session cookie's value
	OrgSlug       string
}

// FromHTTP extracts a Request.
func FromHTTP(r *http.Request) Request {
	req := Request{Host: r.Host, Authorization: r.Header.Get("Authorization"), OrgSlug: r.Header.Get(OrgSlugHeader)}
	if c, err := r.Cookie(CookieName); err == nil {
		req.Cookie = c.Value
	}
	return req
}

// Authenticator resolves callers.
type Authenticator struct {
	Store *store.Store
	Hosts tenancy.Resolver
}

// Authenticate resolves the caller. It always returns a Caller with the
// host; with no credential it is anonymous and err is nil.
func (a *Authenticator) Authenticate(ctx context.Context, req Request) (*Caller, error) {
	c := &Caller{Host: a.Hosts.Resolve(req.Host)}
	switch c.Host.Kind {
	case tenancy.Unknown, tenancy.Devices:
		return c, ErrUnknownHost
	case tenancy.API:
		c.Token = BearerToken(req.Authorization)
	default:
		c.Token = req.Cookie
	}
	if c.Token == "" {
		return c, nil
	}
	r, err := a.Store.ResolveSession(ctx, c.Token)
	if errors.Is(err, store.ErrNotFound) {
		return c, ErrUnauthenticated
	}
	if err != nil {
		return c, err
	}
	if err := check(c.Host, r, req.OrgSlug); err != nil {
		return c, err
	}
	c.Resolved = r
	return c, nil
}

func check(h tenancy.Host, r *store.Resolved, orgSlug string) error {
	s := r.Session
	if r.User.Status != "active" {
		return ErrAccountDisabled
	}
	// Where the session may be used.
	if h.Kind == tenancy.API {
		if s.Kind != store.KindMobile {
			return ErrWrongHost
		}
		if orgSlug != "" && (r.Org == nil || r.Org.Slug != orgSlug) {
			return ErrOrgMismatch
		}
	} else {
		if s.Kind != store.KindWeb || s.Host != h.Name {
			return ErrWrongHost
		}
		want := map[tenancy.Kind]string{
			tenancy.Platform: store.ScopePlatform, tenancy.Public: store.ScopeAccount, tenancy.Tenant: store.ScopeOrg,
		}[h.Kind]
		if s.Scope != want || (h.Kind == tenancy.Tenant && (r.Org == nil || r.Org.Slug != h.Slug)) {
			return ErrWrongHost
		}
	}
	// The organization must still be open to it.
	if s.Scope == store.ScopeOrg {
		switch {
		case r.Org == nil || r.Org.DeletedAt != nil:
			return ErrOrgDeleted
		case r.Org.Status != "active" && r.Support == nil:
			return ErrOrgSuspended
		}
	}
	if MFARequired(r.User, r.Role(), r.Org) && r.Support == nil && s.MFAAt == nil {
		return ErrMFARequired
	}
	return nil
}

// MFARequired reports whether an account needs a second factor to act with
// role in org: staff always, owners always, everyone in an organization that
// requires it.
func MFARequired(u *store.User, role string, org *store.Organization) bool {
	return u.IsStaff() || role == store.RoleOwner || (org != nil && org.MFARequired)
}

// BearerToken returns the token of an "Authorization: Bearer" header, or "".
func BearerToken(header string) string {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// ErrCSRF means a browser request could have been forged by another site.
var ErrCSRF = errors.New("authn: cross-site request refused")

// CheckCSRF guards unsafe requests on the web hosts: they need the CSRF
// header, and when the browser says where the request comes from, it must
// come from the host itself.
func CheckCSRF(r *http.Request, hosts tenancy.Resolver) error {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}
	if !hosts.Resolve(r.Host).Kind.Web() {
		return nil
	}
	if r.Header.Get(CSRFHeader) != CSRFValue {
		return ErrCSRF
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return ErrCSRF
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return ErrCSRF
		}
	}
	return nil
}

// SessionCookie is the cookie carrying a web session. maxAge 0 keeps it
// for the browser session; negative deletes it.
func SessionCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}
