// Package api is the cloud's public HTTP API: typed operations (Huma v2) with
// RFC 9457 errors, described by the OpenAPI 3.1 document committed to
// protocol/cloud-openapi.yaml and generated from this package.
package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/nexiq/signage/cloud/internal/blegrant"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/authn"
	"github.com/nexiq/signage/cloud/internal/authz"
	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/mail"
	"github.com/nexiq/signage/cloud/internal/obs"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/tenancy"
)

// Version is the API contract's version, independent of the release.
const Version = "1.0.0"

// requestTimeout bounds every operation; the database calls inside inherit it.
const requestTimeout = 30 * time.Second

// Deps are what the API is built from.
type Deps struct {
	Store *store.Store
	// Link reaches devices (the device bus). Nil means no device can be
	// reached: claims and commands answer 409.
	Link DeviceLink
	Log  *slog.Logger
	// Hosts resolves request hosts; the zero value serves every host as the
	// API host (bearer tokens only).
	Hosts tenancy.Resolver
	// Box seals TOTP secrets. Nil uses a random key, for tests.
	Box *auth.SecretBox
	// Mail enqueues email. Nil drops it, for tests that do not look.
	Mail Mailer
	// Objects is the media bucket. Nil answers media uploads 503.
	Objects *storage.Store
	// Media enqueues work for the media worker. Nil drops it, for tests
	// that do not look.
	Media MediaJobs
	// Payments bills self-serve organizations: Stripe or payments.lk. Nil
	// turns checkout and the portal off (503); manual plans work without it.
	Payments billing.Provider
	// BillingJobs schedules subscription syncs. Nil drops them.
	BillingJobs BillingJobs
	// OTA schedules reading uploaded OS bundles back. Nil drops it.
	OTA OTAJobs
	// Billing configures billing and signup.
	Billing BillingConfig
	// Meta is what GET /v1/meta tells the phone app about its versions.
	Meta MetaConfig
	// BLEGrants signs Bluetooth grants; nil answers them 503 (screens then
	// need the code on the TV).
	BLEGrants *blegrant.Signer
}

// BillingConfig configures billing and signup.
type BillingConfig struct {
	// Currency is the billing currency, for new plans (ISO 4217, lower
	// case). Default usd.
	Currency string
	// Tax turns on Stripe Tax in checkout.
	Tax bool
	// WebhookSecret checks the provider's webhook signatures. Empty
	// refuses every webhook.
	WebhookSecret string
	// AppScheme is the mobile app's URL scheme (nexiq, or nexiq-dev in
	// development builds): checkouts started in the app return to
	// <scheme>://billing/return.
	AppScheme string
	// TermsVersion is the version of the terms signup accepts.
	TermsVersion string
	// Captcha checks signup's Turnstile token. Nil accepts any.
	Captcha Captcha
	// SignupClosed turns self-serve signup off.
	SignupClosed bool
}

// MediaJobs enqueues media for the media worker, inside tx's transaction
// when it has one.
type MediaJobs interface {
	ProcessMedia(ctx context.Context, tx *store.Store, orgID, mediaID, sourceKey string) error
	ImportMedia(ctx context.Context, tx *store.Store, orgID, mediaID string) error
}

type dropMedia struct{}

func (dropMedia) ProcessMedia(context.Context, *store.Store, string, string, string) error {
	return nil
}
func (dropMedia) ImportMedia(context.Context, *store.Store, string, string) error { return nil }

// Mailer enqueues an email, inside tx's transaction when it has one.
type Mailer interface {
	Enqueue(ctx context.Context, tx *store.Store, m mail.Message) error
}

type dropMail struct{}

func (dropMail) Enqueue(context.Context, *store.Store, mail.Message) error { return nil }

// server holds the dependencies every handler uses.
type server struct {
	store *store.Store
	authn *authn.Authenticator
	hosts tenancy.Resolver
	box   *auth.SecretBox
	mail  Mailer
	link  DeviceLink
	push  *Pusher
	log   *slog.Logger
	// objects is the media bucket; nil without one.
	objects *storage.Store
	media   MediaJobs
	// payments is nil without a payment provider.
	payments    billing.Provider
	billingJobs BillingJobs
	meta        MetaConfig
	bleGrants   *blegrant.Signer
	otaJobs     OTAJobs
	currency    string
	billingCfg  BillingConfig
}

// New returns the handler serving /v1.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()
	register(newHuma(mux), d)
	mux.HandleFunc("/v1/", func(w http.ResponseWriter, r *http.Request) {
		httpx.SetRoute(r.Context(), "unmatched")
		httpx.WriteProblem(w, r, http.StatusNotFound, CodeNotFound, "There is no such endpoint.")
	})
	if d.Store == nil {
		return mux
	}
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	return idempotent(d.Store, log, mux)
}

// Spec returns the OpenAPI document. It needs no dependencies: handlers are
// registered but never run.
func Spec() *huma.OpenAPI {
	api := newHuma(http.NewServeMux())
	register(api, Deps{})
	return api.OpenAPI()
}

// specHeader marks the committed document as generated.
const specHeader = "# Generated from cloud/internal/api by `nexiq-cloud openapi`. Do not edit:\n" +
	"# change the Go types and operations, then regenerate (see cloud/README.md).\n"

// SpecYAML is the document as committed to protocol/cloud-openapi.yaml.
func SpecYAML() ([]byte, error) {
	b, err := Spec().YAML()
	if err != nil {
		return nil, err
	}
	return append([]byte(specHeader), b...), nil
}

func newHuma(mux *http.ServeMux) huma.API {
	cfg := huma.DefaultConfig("NEXIQ Cloud API", Version)
	cfg.Info.Description = "The NEXIQ digital-signage control plane: screens, content and the organizations that own them.\n\n" +
		"Browsers sign in on the host they use (admin., app. or <slug>.) and get a host-only session " +
		"cookie; the mobile app signs in on api. and gets a bearer token bound to one organization. " +
		"Errors are RFC 9457 problem documents with a stable `code`. Collections are paginated with " +
		"`limit` and an opaque `cursor`."
	cfg.CreateHooks = nil // no $schema members or Link headers in responses
	cfg.DocsPath = ""     // the docs UI loads scripts from a CDN, which the CSP forbids
	cfg.SchemasPath = ""
	cfg.OpenAPIPath = "/v1/openapi"
	cfg.Transformers = append(cfg.Transformers, completeProblem)
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {
			Type:   "http",
			Scheme: "bearer",
			Description: "A mobile session token from POST /v1/auth/login on the API host (api.<domain>). " +
				"X-Org-Slug, when sent, must name the token's organization.",
		},
		"cookie": {
			Type: "apiKey",
			In:   "cookie",
			Name: authn.CookieName,
			Description: "A web session, set by signing in on the host it is valid for. Unsafe requests " +
				"also need the header X-Requested-With: nexiq.",
		},
	}
	return humago.New(mux, cfg)
}

type opOption func(*huma.Operation)

func withStatus(code int) opOption {
	return func(o *huma.Operation) { o.DefaultStatus = code }
}

func withMaxBody(n int64) opOption {
	return func(o *huma.Operation) { o.MaxBodyBytes = n }
}

func withErrors(codes ...int) opOption {
	return func(o *huma.Operation) { o.Errors = append(o.Errors, codes...) }
}

// operation describes an API operation. Who may call it comes from the
// authorization policy (internal/authz); an operation missing from it stops
// the API from starting.
func operation(id, method, path, summary, tag string, opts ...opOption) huma.Operation {
	rule, ok := authz.Policy[id]
	if !ok {
		panic("api: no authorization policy for operation " + id)
	}
	o := huma.Operation{
		OperationID: id,
		Method:      method,
		Path:        path,
		Summary:     summary,
		Tags:        []string{tag},
		Metadata:    map[string]any{},
	}
	if rule.Scope != authz.Public && method == http.MethodPost {
		o.Parameters = append(o.Parameters, &huma.Param{
			Name: IdempotencyHeader, In: "header",
			Description: "Any unique string, such as a UUID. Retrying the request with the same key " +
				"(within a day, from the same session) returns the first response instead of doing it again.",
			Schema: &huma.Schema{Type: "string", MaxLength: ptrInt(255)},
		})
	}
	if rule.Scope != authz.Public {
		o.Security = []map[string][]string{{"session": {}}, {"cookie": {}}}
		o.Errors = []int{http.StatusUnauthorized, http.StatusForbidden}
		if rule.Scope == authz.Org {
			o.Description = "Needs the " + rule.MinRole + " role or higher in the organization."
		}
	}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

func register(api huma.API, d Deps) {
	log := d.Log
	if log == nil {
		log = slog.Default()
	}
	box := d.Box
	if box == nil {
		key := make([]byte, 32)
		_, _ = rand.Read(key)
		box, _ = auth.NewSecretBox(key)
	}
	var mailer Mailer = dropMail{}
	if d.Mail != nil {
		mailer = d.Mail
	}
	var media MediaJobs = dropMedia{}
	if d.Media != nil {
		media = d.Media
	}
	var billingJobs BillingJobs = dropBilling{}
	if d.BillingJobs != nil {
		billingJobs = d.BillingJobs
	}
	var otaJobs OTAJobs = dropOTA{}
	if d.OTA != nil {
		otaJobs = d.OTA
	}
	currency := d.Billing.Currency
	if currency == "" {
		currency = "usd"
	}
	s := &server{
		objects: d.Objects,
		media:   media,
		store:   d.Store,
		authn:   &authn.Authenticator{Store: d.Store, Hosts: d.Hosts},
		hosts:   d.Hosts,
		box:     box,
		mail:    mailer,
		link:    d.Link,
		push:    NewPusher(d.Store, d.Link),
		log:     log,

		payments:    d.Payments,
		billingJobs: billingJobs,
		otaJobs:     otaJobs,
		currency:    currency,
		billingCfg:  withAppScheme(d.Billing),
		meta:        d.Meta,
		bleGrants:   d.BLEGrants,
	}

	api.UseMiddleware(s.observe, s.authenticate)
	s.registerMeta(api)
	s.registerIdentity(api)
	s.registerAccount(api)
	s.registerAccountExport(api)
	s.registerTeam(api)
	s.registerPlatform(api)
	s.registerPlans(api)
	s.registerBilling(api)
	s.registerBillingExtras(api)
	s.registerSignup(api)
	s.registerOTA(api)
	s.registerDevices(api)
	s.registerBLE(api)
	s.registerManagement(api)
	s.registerClaimIntents(api)
	s.registerInventory(api)
	s.registerCatalog(api)
	s.registerWorkspaces(api)
	s.registerReports(api)
}

// observe names the route for logs, metrics and traces, and bounds the
// operation's run time.
func (s *server) observe(ctx huma.Context, next func(huma.Context)) {
	op := ctx.Operation()
	httpx.SetRoute(ctx.Context(), op.Method+" "+op.Path)
	c, cancel := context.WithTimeout(ctx.Context(), requestTimeout)
	defer cancel()
	next(huma.WithContext(ctx, c))
}

type callerKey struct{}

// caller returns who is calling, as resolved by authenticate. Public
// operations get an anonymous caller when there is no valid session.
func caller(ctx context.Context) *authn.Caller {
	c, _ := ctx.Value(callerKey{}).(*authn.Caller)
	if c == nil {
		return &authn.Caller{}
	}
	return c
}

// orgID returns the caller's organization. authenticate guarantees one on
// organization operations.
func orgID(ctx context.Context) string { return caller(ctx).OrgID() }

// authenticate resolves the caller, refuses cross-site browser requests,
// and enforces the operation's authorization policy before its handler runs.
func (s *server) authenticate(ctx huma.Context, next func(huma.Context)) {
	op := ctx.Operation()
	rule := authz.Policy[op.OperationID]
	fail := func(status int, code, detail string) {
		p := problem(status, code, detail)
		_, _ = completeProblem(ctx, "", p)
		ctx.SetHeader("Content-Type", httpx.ProblemContentType)
		ctx.SetHeader("Cache-Control", "no-store")
		ctx.SetStatus(status)
		_ = json.NewEncoder(ctx.BodyWriter()).Encode(p)
	}
	r, _ := humago.Unwrap(ctx)

	c, err := s.authn.Authenticate(ctx.Context(), authn.FromHTTP(r))
	if errors.Is(err, authn.ErrUnknownHost) {
		fail(http.StatusNotFound, CodeUnknownHost, "Nothing is served on this host.")
		return
	}
	if err := authn.CheckCSRF(r, s.hosts); err != nil {
		fail(http.StatusForbidden, CodeCSRF, "This request did not come from the NEXIQ app; reload the page and try again.")
		return
	}
	if err != nil && rule.Scope != authz.Public {
		switch {
		case errors.Is(err, authn.ErrUnauthenticated):
			fail(http.StatusUnauthorized, CodeUnauthorized, "Sign in again: the session is missing or has expired.")
		case errors.Is(err, authn.ErrWrongHost):
			fail(http.StatusUnauthorized, CodeWrongHost, "This session is not valid on this host. Sign in here.")
		case errors.Is(err, authn.ErrOrgMismatch):
			fail(http.StatusForbidden, CodeOrgMismatch, "X-Org-Slug names another organization than the session's.")
		case errors.Is(err, authn.ErrOrgDeleted):
			fail(http.StatusForbidden, CodeOrgDeleted, "This organization was deleted.")
		case errors.Is(err, authn.ErrOrgSuspended):
			fail(http.StatusForbidden, CodeOrgSuspended, "This organization is suspended. Contact support.")
		case errors.Is(err, authn.ErrAccountDisabled):
			fail(http.StatusForbidden, CodeForbidden, "This account is disabled.")
		case errors.Is(err, authn.ErrMFARequired):
			fail(http.StatusForbidden, CodeMFARequired, "Sign in again with a second factor: it is now required here.")
		default:
			s.log.ErrorContext(ctx.Context(), "resolve session", "err", err)
			fail(http.StatusInternalServerError, CodeInternal, internalDetail)
		}
		return
	}
	if err != nil {
		// Public operations run anonymously when the session is not usable.
		c.Resolved = nil
	}

	denial, perr := authz.Check(op.OperationID, c.Authz())
	switch {
	case perr != nil:
		s.log.ErrorContext(ctx.Context(), "authorization", "err", perr)
		fail(http.StatusInternalServerError, CodeInternal, internalDetail)
		return
	case denial == authz.NeedSession:
		fail(http.StatusUnauthorized, CodeUnauthorized, "Sign in first.")
		return
	case denial == authz.NeedOrg:
		fail(http.StatusForbidden, CodeOrgRequired, "Choose an organization first.")
		return
	case denial == authz.NeedPlatform:
		fail(http.StatusForbidden, CodePlatformOnly, "Platform staff act in an organization only through a support session.")
		return
	case denial == authz.Forbidden:
		fail(http.StatusForbidden, CodeInsufficientRole, "Your role does not allow this.")
		return
	case denial == authz.FeatureOff:
		fail(http.StatusForbidden, CodeFeatureDisabled, "This feature is not available to your organization.")
		return
	case denial == authz.PaymentRequired:
		fail(http.StatusPaymentRequired, CodePaymentRequired, unpaidDetail(c.Dunning()))
		return
	}

	if c.Signed() {
		attrs := []slog.Attr{slog.String("user_id", c.User().ID)}
		if o := c.Org(); o != nil {
			attrs = append(attrs, slog.String("org_id", o.ID))
		}
		if c.Support != nil {
			attrs = append(attrs, slog.String("support_session_id", c.Support.ID))
		}
		obs.Annotate(ctx.Context(), attrs...)
	}
	ctx = huma.WithValue(ctx, metaKey{}, reqMeta{userAgent: r.UserAgent()})
	next(huma.WithValue(ctx, callerKey{}, c))
}

func ptrInt(n int) *int { return &n }

// withAppScheme fills in the mobile app's default URL scheme.
func withAppScheme(b BillingConfig) BillingConfig {
	if b.AppScheme == "" {
		b.AppScheme = "nexiq"
	}
	return b
}
