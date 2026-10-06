package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/features"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// BillingJobs schedules billing work: syncing an organization's
// subscription (its screen count) with the provider, and processing a
// stored webhook event (inside tx's transaction, so they commit together).
type BillingJobs interface {
	SyncBilling(ctx context.Context, orgID string) error
	BillingEvent(ctx context.Context, tx *store.Store, provider, eventID string) error
}

// Captcha checks a signup's challenge token (Cloudflare Turnstile).
type Captcha interface {
	Verify(ctx context.Context, token, remoteIP string) (bool, error)
}

type dropBilling struct{}

func (dropBilling) SyncBilling(context.Context, string) error { return nil }

func (dropBilling) BillingEvent(context.Context, *store.Store, string, string) error { return nil }

// billingChanged schedules a sync after screens came or went. A failure is
// logged, not returned: the hourly reconcile catches up.
func (s *server) billingChanged(ctx context.Context, orgID string) {
	if err := s.billingJobs.SyncBilling(ctx, orgID); err != nil {
		s.log.WarnContext(ctx, "schedule billing sync", "org_id", orgID, "err", err)
	}
}

// limitProblem is the problem for a plan limit, or nil when err is not one.
func limitProblem(err error) error {
	var l *store.LimitError
	if !errors.As(err, &l) {
		return nil
	}
	if l.CardRequired {
		return problem(http.StatusPaymentRequired, CodeCardRequired,
			"Add a card in Billing to start your free trial. You won't be charged until the trial ends.")
	}
	detail := fmt.Sprintf("Your plan allows %d %s, and all are in use. Upgrade the plan in Billing to add more.", l.Limit, l.What)
	if l.Trial {
		detail = fmt.Sprintf("The trial allows %d %s. Your plan's full allowance starts when the trial ends.", l.Limit, l.What)
	}
	return problem(http.StatusPaymentRequired, CodePlanLimit, detail)
}

func unknownPlan() error {
	return problem(http.StatusUnprocessableEntity, CodeUnknownPlan, "There is no such plan, or it is no longer offered.")
}

// unpaidDetail explains a refusal for money.
func unpaidDetail(stage billing.Stage) string {
	if stage >= billing.Frozen {
		return "Payment is more than 30 days overdue, so changes are paused. Your screens keep playing. " +
			"An owner can settle the bill in Billing."
	}
	return "Payment is more than 14 days overdue, so editing is paused. Your screens keep playing. " +
		"An owner can settle the bill in Billing."
}

// ── DTOs ─────────────────────────────────────────────────────────────

// PlanView is a plan.
type PlanView struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Billing         string   `json:"billing" enum:"stripe,paymentslk,manual" doc:"The provider it is sold through, or manual (sales-led)."`
	SelfServe       bool     `json:"self_serve" doc:"Offered at signup and on the billing page."`
	ProviderPriceID string   `json:"provider_price_id,omitempty" doc:"The provider's price (platform console only)."`
	Pricing         string   `json:"pricing" enum:"per_screen,flat" doc:"per_screen bills each claimed screen; flat bills the plan, and device_limit caps the screens."`
	UnitAmountCents int64    `json:"unit_amount_cents" doc:"Per interval (per screen for per_screen plans), in the currency's minor unit."`
	Currency        string   `json:"currency"`
	Interval        string   `json:"interval" enum:"month,year"`
	DeviceLimit     *int     `json:"device_limit" doc:"Screens; null is unlimited."`
	SeatLimit       *int     `json:"seat_limit" doc:"Members and open invitations; null is unlimited."`
	StorageBytes    *int64   `json:"storage_bytes" doc:"Media storage; null is unlimited."`
	Features        []string `json:"features"`
	TrialDays       int      `json:"trial_days"`
	Sort            int      `json:"sort"`
	Archived        bool     `json:"archived"`
	Organizations   *int     `json:"organizations,omitempty" doc:"How many organizations are on it (platform console)."`
}

func toPlanView(p *store.Plan, withPrice bool) PlanView {
	v := PlanView{
		ID: p.ID, Name: p.Name, Description: p.Description, Billing: p.Billing, SelfServe: p.SelfServe,
		Pricing: p.Pricing, UnitAmountCents: p.UnitAmountCents, Currency: p.Currency, Interval: p.Interval,
		DeviceLimit: p.DeviceLimit, SeatLimit: p.SeatLimit, StorageBytes: p.StorageBytes,
		Features: nonNil(p.Features), TrialDays: p.TrialDays, Sort: p.Sort, Archived: p.ArchivedAt != nil,
	}
	if withPrice {
		v.ProviderPriceID = p.ProviderPriceID
	}
	return v
}

// PlanCreate defines a plan.
type PlanCreate struct {
	ID              string   `json:"id" pattern:"^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$" doc:"Its permanent key, such as acme-2027."`
	Name            string   `json:"name" minLength:"1" maxLength:"80"`
	Description     string   `json:"description,omitempty" maxLength:"500"`
	Billing         string   `json:"billing" enum:"stripe,paymentslk,manual"`
	SelfServe       bool     `json:"self_serve,omitempty"`
	ProviderPriceID string   `json:"provider_price_id,omitempty" maxLength:"255" pattern:"^[A-Za-z0-9_]+$" doc:"Stripe: the price to sell it with. payments.lk prices are made by the cloud."`
	Pricing         string   `json:"pricing,omitempty" enum:"per_screen,flat" doc:"Defaults to flat for payments.lk plans, per_screen for Stripe ones."`
	UnitAmountCents int64    `json:"unit_amount_cents,omitempty" minimum:"0"`
	Currency        string   `json:"currency,omitempty" pattern:"^[a-z]{3}$" doc:"Defaults to the billing currency."`
	Interval        string   `json:"interval,omitempty" enum:"month,year"`
	DeviceLimit     *int     `json:"device_limit,omitempty" minimum:"0"`
	SeatLimit       *int     `json:"seat_limit,omitempty" minimum:"1"`
	StorageBytes    *int64   `json:"storage_bytes,omitempty" minimum:"0"`
	Features        []string `json:"features,omitempty" maxItems:"16"`
	TrialDays       int      `json:"trial_days,omitempty" minimum:"0" maximum:"90"`
	Sort            int      `json:"sort,omitempty"`
}

// PlanUpdate changes a plan. Organizations already on it keep what they
// were given until their plan is applied again.
type PlanUpdate struct {
	Name            *string          `json:"name,omitempty" minLength:"1" maxLength:"80"`
	Description     *string          `json:"description,omitempty" maxLength:"500"`
	SelfServe       *bool            `json:"self_serve,omitempty"`
	ProviderPriceID Nullable[string] `json:"provider_price_id,omitzero" maxLength:"255"`
	Pricing         *string          `json:"pricing,omitempty" enum:"per_screen,flat"`
	UnitAmountCents *int64           `json:"unit_amount_cents,omitempty" minimum:"0"`
	Currency        *string          `json:"currency,omitempty" pattern:"^[a-z]{3}$"`
	Interval        *string          `json:"interval,omitempty" enum:"month,year"`
	DeviceLimit     Nullable[int]    `json:"device_limit,omitzero" doc:"null: unlimited."`
	SeatLimit       Nullable[int]    `json:"seat_limit,omitzero" doc:"null: unlimited."`
	StorageBytes    Nullable[int64]  `json:"storage_bytes,omitzero" doc:"null: unlimited."`
	Features        *[]string        `json:"features,omitempty" maxItems:"16"`
	TrialDays       *int             `json:"trial_days,omitempty" minimum:"0" maximum:"90"`
	Sort            *int             `json:"sort,omitempty"`
	Archived        *bool            `json:"archived,omitempty" doc:"An archived plan cannot be chosen; organizations on it stay."`
}

// Entitlements are what an organization may use.
type Entitlements struct {
	DeviceLimit  *int     `json:"device_limit" doc:"Screens in effect now (a trial caps it); null is unlimited."`
	PlanDevices  *int     `json:"plan_device_limit" doc:"Screens the plan allows once subscribed; null is unlimited."`
	SeatLimit    *int     `json:"seat_limit"`
	StorageBytes *int64   `json:"storage_bytes"`
	Features     []string `json:"features"`
}

// Usage is what an organization uses of its entitlements.
type Usage struct {
	Devices      int   `json:"devices" doc:"Claimed screens."`
	Seats        int   `json:"seats" doc:"Members and open invitations."`
	StorageBytes int64 `json:"storage_bytes"`
}

// BillingSummary is an organization's billing state, as every member sees
// it (for the banner).
type BillingSummary struct {
	Plan         string `json:"plan"`
	Status       string `json:"status" enum:"none,pending,trialing,active,past_due,canceled" doc:"pending: a card is needed before the trial starts and any screen can be claimed."`
	Dunning      string `json:"dunning" enum:"good,overdue,locked,frozen" doc:"overdue: a banner; locked: editing refused; frozen: every change refused. Screens keep playing."`
	TrialEndsAt  string `json:"trial_ends_at,omitempty" format:"date-time"`
	PastDueSince string `json:"past_due_since,omitempty" format:"date-time"`
	LocksAt      string `json:"locks_at,omitempty" format:"date-time"`
	FreezesAt    string `json:"freezes_at,omitempty" format:"date-time"`
}

func toBillingSummary(o *store.Organization, now time.Time) BillingSummary {
	d := o.Dunning(now)
	b := BillingSummary{
		Plan: o.Plan, Status: o.Billing.Status, Dunning: d.Stage.String(),
		TrialEndsAt: timeString(o.Billing.TrialEndsAt),
	}
	if !d.Since.IsZero() {
		b.PastDueSince = d.Since.UTC().Format(time.RFC3339)
		b.LocksAt = d.LocksAt.UTC().Format(time.RFC3339)
		b.FreezesAt = d.FreezesAt.UTC().Format(time.RFC3339)
	}
	return b
}

func timeString(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// Subscription is the provider's subscription as last synced.
type Subscription struct {
	ID                string `json:"id,omitempty"`
	Quantity          *int   `json:"quantity,omitempty" doc:"Screens billed."`
	CurrentPeriodEnd  string `json:"current_period_end,omitempty" format:"date-time"`
	CancelAtPeriodEnd bool   `json:"cancel_at_period_end"`
	SyncedAt          string `json:"synced_at,omitempty" format:"date-time"`
}

// BillingView is an organization's plan, limits, usage and subscription.
type BillingView struct {
	BillingSummary
	PlanDetail   PlanView     `json:"plan_detail"`
	Entitlements Entitlements `json:"entitlements"`
	Usage        Usage        `json:"usage"`
	Subscription Subscription `json:"subscription"`
	MRRCents     int64        `json:"mrr_cents"`
	// The rest is for the org console.
	Plans     []PlanView `json:"plans" doc:"Self-serve plans it can move to."`
	CanManage bool       `json:"can_manage" doc:"There is a customer at the provider, so the billing portal opens."`
	Available bool       `json:"available" doc:"Online payment is set up on this installation."`
	Provider  string     `json:"provider,omitempty" enum:"stripe,paymentslk" doc:"Who takes the payments here."`
	// ConsoleURL is the org console's billing page, where plans are changed.
	ConsoleURL string `json:"console_url,omitempty" format:"uri" doc:"The org console's billing page: where owners change the plan, the card or cancel."`
	// MobileCheckout says where the mobile app may start a purchase.
	MobileCheckout MobileCheckout `json:"mobile_checkout" doc:"Where the mobile app may buy a plan; elsewhere it shows the plan and points to the web."`
	Note           string         `json:"note,omitempty" doc:"Staff's note (platform console)."`
}

func (s *server) billingView(ctx context.Context, o *store.Organization, forStaff bool) (*BillingView, error) {
	plan, err := s.store.PlanByID(ctx, o.Plan)
	if err != nil {
		return nil, err
	}
	devices, err := s.store.ClaimedDevices(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	seats, err := s.store.Seats(ctx, o.ID)
	if err != nil {
		return nil, err
	}
	var used int64
	if err := s.store.Content(ctx, o.ID, func(q *contentdb.Queries) (err error) {
		used, err = q.OrgStorageBytes(ctx, contentdb.OrgStorageBytesParams{OrgID: o.ID})
		return err
	}); err != nil {
		return nil, err
	}
	trialScreens, err := s.store.TrialScreens(ctx)
	if err != nil {
		return nil, err
	}
	b := o.Billing
	v := &BillingView{
		BillingSummary: toBillingSummary(o, time.Now()),
		PlanDetail:     toPlanView(plan, forStaff),
		Entitlements: Entitlements{
			DeviceLimit: o.EffectiveDeviceLimit(trialScreens), PlanDevices: o.Entitlements.DeviceLimit,
			SeatLimit: o.Entitlements.SeatLimit, StorageBytes: o.Entitlements.StorageBytes,
			Features: features.Of(o.Entitlements.Features, o.Features),
		},
		Usage: Usage{Devices: devices, Seats: seats, StorageBytes: used},
		Subscription: Subscription{
			ID: b.SubscriptionID, Quantity: b.BilledQuantity, CurrentPeriodEnd: timeString(b.CurrentPeriodEnd),
			CancelAtPeriodEnd: b.CancelAtPeriodEnd, SyncedAt: timeString(b.SyncedAt),
		},
		MRRCents:  b.MRRCents,
		Plans:     []PlanView{},
		CanManage: b.CustomerID != "" && s.payments != nil && b.Provider == s.payments.Name(),
		Available: s.payments != nil,
	}
	if s.payments != nil {
		v.Provider = s.payments.Name()
	}
	if m, err := s.store.MobileCheckout(ctx); err != nil {
		return nil, err
	} else if s.payments != nil {
		v.MobileCheckout = MobileCheckout{Android: m.Android, IOS: m.IOS}
	}
	if forStaff {
		v.Note = b.Note
		return v, nil
	}
	v.ConsoleURL = s.hosts.URL(o.Slug, "/billing")
	plans, err := s.store.Plans(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, p := range plans {
		if p.SelfServe && (s.payments == nil || p.Billing == s.payments.Name()) {
			v.Plans = append(v.Plans, toPlanView(p, false))
		}
	}
	return v, nil
}

// ── The organization's billing ───────────────────────────────────────

func (s *server) registerBilling(api huma.API) {
	unavailable := withErrors(http.StatusServiceUnavailable, http.StatusConflict)
	huma.Register(api, operation("get-billing", http.MethodGet, "/v1/billing",
		"The organization's plan, limits, usage and subscription", "billing"), s.getBilling)
	huma.Register(api, operation("create-checkout-session", http.MethodPost, "/v1/billing/checkout",
		"Subscribe: start the provider's checkout", "billing", unavailable, withErrors(http.StatusUnprocessableEntity),
		withDescription("Open the returned URL. The provider asks for payment details. A per-screen plan bills one unit per "+
			"claimed screen, a flat one the plan. An organization waiting for a card starts its trial there.")), s.createCheckout)
	huma.Register(api, operation("create-portal-session", http.MethodPost, "/v1/billing/portal",
		"Manage the subscription in the provider's portal", "billing", unavailable,
		withDescription("Payment methods, invoices, plan changes and cancellation.")), s.createPortal)
	huma.Register(api, operation("stripe-webhook", http.MethodPost, "/v1/billing/stripe/webhook",
		"Stripe's webhook", "billing", withMaxBody(1<<20), withErrors(http.StatusBadRequest, http.StatusServiceUnavailable),
		withDescription("For Stripe only: signed with the endpoint's secret. Each event is stored once and processed in the background.")),
		s.stripeWebhook)
	huma.Register(api, operation("paymentslk-webhook", http.MethodPost, "/v1/billing/paymentslk/webhook",
		"payments.lk's webhook", "billing", withMaxBody(1<<20), withErrors(http.StatusBadRequest, http.StatusServiceUnavailable),
		withDescription("For payments.lk only: signed with the endpoint's secret. Each event is stored once and processed in the background.")),
		s.paymentsLKWebhook)
}

// Where a checkout or the portal sends the customer back.
const (
	ReturnWeb = "web"
	ReturnApp = "app"
)

// returnURLs are where the provider sends the customer after a checkout or
// the portal: the org console's billing page, or the mobile app's scheme.
// They are never taken from the caller, so the endpoint cannot be used to
// send anyone elsewhere.
func (s *server) returnURLs(org *store.Organization, to string) (success, cancel string) {
	if to == ReturnApp {
		scheme := s.billingCfg.AppScheme
		return scheme + "://billing/return?checkout=done", scheme + "://billing/return?checkout=canceled"
	}
	return s.hosts.URL(org.Slug, "/billing?checkout=done"), s.hosts.URL(org.Slug, "/billing")
}

// CheckoutStart picks the plan to subscribe to.
type CheckoutStart struct {
	Plan   string `json:"plan" maxLength:"40" doc:"A self-serve plan."`
	Return string `json:"return,omitempty" enum:"web,app" doc:"Where the customer comes back to: the org console (default) or the mobile app."`
}

// PortalStart opens the provider's billing portal.
type PortalStart struct {
	Return string `json:"return,omitempty" enum:"web,app" doc:"Where the portal's back link goes: the org console (default) or the mobile app."`
}

// Redirect is where to send the browser.
type Redirect struct {
	URL string `json:"url" format:"uri"`
}

func (s *server) needPayments() error {
	if s.payments == nil {
		return problem(http.StatusServiceUnavailable, CodeBillingUnavailable, "Online payment is not set up here. Contact sales.")
	}
	return nil
}

// customer returns the organization's customer at the provider, making it
// the first time.
func (s *server) customer(ctx context.Context, org *store.Organization) (string, error) {
	provider := s.payments.Name()
	if id := org.Billing.CustomerID; id != "" && org.Billing.Provider == provider {
		return id, nil
	}
	id, err := s.payments.CreateCustomer(ctx, billing.Customer{OrgID: org.ID, Name: org.Name, Email: caller(ctx).User().Email})
	if err != nil {
		return "", err
	}
	o, err := s.store.SetBillingCustomer(ctx, org.ID, provider, id)
	if err != nil {
		return "", err
	}
	return o.Billing.CustomerID, nil
}

// trialCarryOver is the trial end to give a new subscription: the one still
// running, when Stripe accepts it (at least two days out).
func trialCarryOver(org *store.Organization, now time.Time) *time.Time {
	end := org.Billing.TrialEndsAt
	if org.Billing.Status != billing.StatusTrialing || end == nil || end.Before(now.Add(48*time.Hour)) {
		return nil
	}
	return end
}

func (s *server) createCheckout(ctx context.Context, in *struct{ Body CheckoutStart }) (*bodyOut[Redirect], error) {
	if err := s.needPayments(); err != nil {
		return nil, err
	}
	org, err := s.store.OrgByID(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	if b := org.Billing; b.SubscriptionID != "" && b.Status != billing.StatusCanceled && b.Status != billing.StatusPending {
		return nil, problem(http.StatusConflict, CodeAlreadySubscribed,
			"The organization already has a subscription. Change the plan in the billing portal.")
	}
	plan, err := s.store.PlanByID(ctx, in.Body.Plan)
	if errors.Is(err, store.ErrNotFound) || (err == nil && (!plan.SelfServe || plan.ArchivedAt != nil)) {
		return nil, unknownPlan()
	}
	if err != nil {
		return nil, err
	}
	if plan.ProviderPriceID == "" || plan.Billing != s.payments.Name() {
		return nil, problem(http.StatusServiceUnavailable, CodeBillingUnavailable,
			"That plan cannot be bought online yet. Contact sales.")
	}
	cus, err := s.customer(ctx, org)
	if err != nil {
		return nil, err
	}
	screens, err := s.store.ClaimedDevices(ctx, org.ID)
	if err != nil {
		return nil, err
	}
	quantity := 1
	if plan.Pricing == billing.PerScreen {
		quantity = max(1, screens)
	}
	success, cancel := s.returnURLs(org, in.Body.Return)
	if url, ok, err := s.resumeCardFirstTrial(ctx, org, plan, cus, success); err != nil {
		return nil, err
	} else if ok {
		return &bodyOut[Redirect]{Body: Redirect{URL: url}}, nil
	}
	ch := billing.Checkout{
		OrgID: org.ID, CustomerID: cus, PriceID: plan.ProviderPriceID, Quantity: quantity,
		TrialEnd:   trialCarryOver(org, time.Now()),
		SuccessURL: success,
		CancelURL:  cancel,
		Tax:        s.billingCfg.Tax,
	}
	if org.Billing.Status == billing.StatusPending {
		// The card comes first: its trial starts with the subscription.
		ch.TrialDays = plan.TrialDays
	}
	started, err := s.payments.CreateCheckout(ctx, ch)
	if err != nil {
		return nil, providerProblem(err)
	}
	if started.SubscriptionID != "" {
		if err := s.store.SetCheckoutSubscription(ctx, org.ID, started.SubscriptionID); err != nil {
			return nil, err
		}
	}
	url := started.URL
	if err := s.audit(ctx, "billing.checkout_started", "org", org.ID, map[string]any{
		"plan": plan.ID, "screens": screens, "provider": s.payments.Name(), "from": orDefault(in.Body.Return, ReturnWeb),
	}); err != nil {
		return nil, err
	}
	return &bodyOut[Redirect]{Body: Redirect{URL: url}}, nil
}

// resumeCardFirstTrial sends an organization still waiting for a card back
// to the trial it already has, rather than starting another: the customer
// adds the card in the portal and returns. Only for a live trial on the same
// price with no card yet; otherwise ok is false and checkout starts afresh.
func (s *server) resumeCardFirstTrial(ctx context.Context, org *store.Organization, plan *store.Plan, customer, back string) (string, bool, error) {
	b := org.Billing
	if b.Status != billing.StatusPending || b.SubscriptionID == "" || b.Provider != s.payments.Name() {
		return "", false, nil
	}
	sub, err := s.payments.Subscription(ctx, b.SubscriptionID)
	if err != nil || sub.Status != "trialing" || sub.PriceID != plan.ProviderPriceID || sub.HasCard == nil || *sub.HasCard {
		return "", false, nil //nolint:nilerr // a subscription we can't read is replaced by a new checkout
	}
	url, err := s.payments.CreatePortal(ctx, customer, back)
	if err != nil {
		return "", false, providerProblem(err)
	}
	if err := s.audit(ctx, "billing.checkout_started", "org", org.ID, map[string]any{
		"plan": plan.ID, "provider": s.payments.Name(), "resumed": sub.ID,
	}); err != nil {
		return "", false, err
	}
	return url, true, nil
}

func (s *server) createPortal(ctx context.Context, in *struct{ Body *PortalStart }) (*bodyOut[Redirect], error) {
	if err := s.needPayments(); err != nil {
		return nil, err
	}
	org, err := s.store.OrgByID(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	if org.Billing.CustomerID == "" || org.Billing.Provider != s.payments.Name() {
		return nil, problem(http.StatusConflict, CodeNotSubscribed, "Subscribe first: there is nothing to manage yet.")
	}
	back := s.hosts.URL(org.Slug, "/billing")
	if in.Body != nil && in.Body.Return == ReturnApp {
		back = s.billingCfg.AppScheme + "://billing/return"
	}
	url, err := s.payments.CreatePortal(ctx, org.Billing.CustomerID, back)
	if err != nil {
		return nil, providerProblem(err)
	}
	return &bodyOut[Redirect]{Body: Redirect{URL: url}}, nil
}

// providerProblem says plainly when the payment provider turned a request
// down, instead of an internal error; anything else passes through.
func providerProblem(err error) error {
	var r billing.Refusal
	if errors.As(err, &r) && r.Refusal() != "" {
		return problem(http.StatusBadGateway, CodeBillingUnavailable,
			"The payment provider turned this down: "+r.Refusal())
	}
	return err
}

type webhookInput struct {
	Signature string `header:"Stripe-Signature" maxLength:"1024"`
	RawBody   []byte
}

// WebhookReceived acknowledges a webhook.
type WebhookReceived struct {
	Received bool `json:"received"`
	// Duplicate: the event was already stored.
	Duplicate bool `json:"duplicate,omitempty"`
}

// stripeWebhook takes Stripe's webhooks.
func (s *server) stripeWebhook(ctx context.Context, in *webhookInput) (*bodyOut[WebhookReceived], error) {
	return s.billingWebhook(ctx, billing.Stripe, "Stripe-Signature", in.Signature, in.RawBody)
}

type paymentsLKWebhookInput struct {
	Signature string `header:"Payments-Signature" maxLength:"1024"`
	RawBody   []byte
}

// paymentsLKWebhook takes payments.lk's webhooks.
func (s *server) paymentsLKWebhook(ctx context.Context, in *paymentsLKWebhookInput) (*bodyOut[WebhookReceived], error) {
	return s.billingWebhook(ctx, billing.PaymentsLK, "Payments-Signature", in.Signature, in.RawBody)
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// billingWebhook stores a provider's signed event once and queues it, in
// one transaction. It answers quickly: providers retry anything slower than
// a few seconds, and the work happens in the job. Only the installation's
// own provider is listened to.
func (s *server) billingWebhook(ctx context.Context, provider, header, signature string, raw []byte) (*bodyOut[WebhookReceived], error) {
	if s.billingCfg.WebhookSecret == "" || s.payments == nil || s.payments.Name() != provider {
		return nil, problem(http.StatusServiceUnavailable, CodeBillingUnavailable, "Webhooks are not configured.")
	}
	if err := s.payments.VerifyWebhook(raw, signature, s.billingCfg.WebhookSecret, time.Now()); err != nil {
		return nil, problem(http.StatusBadRequest, CodeBadRequest, "The "+header+" does not match this endpoint's secret.")
	}
	e, err := s.payments.ParseEvent(raw)
	if err != nil {
		return nil, problem(http.StatusBadRequest, CodeBadRequest, "That is not an event from "+provider+".")
	}
	var fresh bool
	err = s.store.InTx(ctx, func(tx *store.Store) error {
		var err error
		if fresh, err = tx.RecordBillingEvent(ctx, store.BillingEvent{
			Provider: provider, ID: e.ID, Type: e.Type, Created: e.Created, Livemode: e.Livemode, Payload: raw,
		}); err != nil || !fresh {
			return err
		}
		return s.billingJobs.BillingEvent(ctx, tx, provider, e.ID)
	})
	if err != nil {
		return nil, err
	}
	return &bodyOut[WebhookReceived]{Body: WebhookReceived{Received: true, Duplicate: !fresh}}, nil
}

func (s *server) getBilling(ctx context.Context, _ *struct{}) (*bodyOut[BillingView], error) {
	org, err := s.store.OrgByID(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	v, err := s.billingView(ctx, org, false)
	if err != nil {
		return nil, err
	}
	return &bodyOut[BillingView]{Body: *v}, nil
}

// ── Platform: plans ──────────────────────────────────────────────────

type PlanIDPath struct {
	ID string `path:"id" maxLength:"40"`
}

func (s *server) registerPlans(api huma.API) {
	nf := withErrors(http.StatusNotFound)
	huma.Register(api, operation("list-plans", http.MethodGet, "/v1/platform/plans", "Plans", "platform"), s.listPlans)
	huma.Register(api, operation("create-plan", http.MethodPost, "/v1/platform/plans", "Create a plan", "platform",
		withStatus(http.StatusCreated), withErrors(http.StatusConflict)), s.createPlan)
	huma.Register(api, operation("update-plan", http.MethodPatch, "/v1/platform/plans/{id}", "Change a plan", "platform", nf,
		withErrors(http.StatusConflict),
		withDescription("Organizations already on the plan keep the limits they were given; apply the plan to one again to update it.")),
		s.updatePlan)
	huma.Register(api, operation("get-platform-org-billing", http.MethodGet, "/v1/platform/orgs/{id}/billing",
		"An organization's plan, limits and billing", "platform", nf), s.platformOrgBilling)
	huma.Register(api, operation("update-platform-org-billing", http.MethodPatch, "/v1/platform/orgs/{id}/billing",
		"Change an organization's plan, limits or manual billing", "platform", nf,
		withDescription("Setting a plan gives the organization that plan's limits; limits set in the same request override them.")),
		s.updatePlatformOrgBilling)
}

func (s *server) listPlans(ctx context.Context, _ *struct{}) (*bodyOut[[]PlanView], error) {
	plans, err := s.store.Plans(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]PlanView, len(plans))
	for i, p := range plans {
		n, err := s.store.PlanOrgCount(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		out[i] = toPlanView(p, true)
		out[i].Organizations = &n
	}
	return &bodyOut[[]PlanView]{Body: out}, nil
}

var stripePricePattern = regexp.MustCompile(`^price_[A-Za-z0-9]+$`)

func checkFeatures(list []string) error {
	for _, f := range list {
		if !features.Known(f) {
			return problem(http.StatusBadRequest, CodeBadRequest, "There is no feature called “"+f+"”.")
		}
	}
	return nil
}

func checkPlan(p store.Plan) error {
	if err := checkFeatures(p.Features); err != nil {
		return err
	}
	if p.Billing == billing.Manual && (p.SelfServe || p.ProviderPriceID != "") {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A manual plan is sold by sales: it cannot be self-serve or have a provider price.")
	}
	if p.Billing == billing.Stripe && p.ProviderPriceID != "" && !stripePricePattern.MatchString(p.ProviderPriceID) {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "A Stripe price id looks like price_1Abc….")
	}
	if p.Pricing != billing.PerScreen && p.Pricing != billing.Flat {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "pricing is per_screen or flat.")
	}
	if p.Billing == billing.PaymentsLK && p.Pricing != billing.Flat {
		return problem(http.StatusUnprocessableEntity, CodeValidation,
			"payments.lk plans are flat: the plan's price, with its screen limit.")
	}
	return nil
}

func planWriteError(err error) error {
	switch {
	case errors.Is(err, store.ErrPlanExists):
		return problem(http.StatusConflict, CodePlanExists, "A plan with that id exists.")
	case errors.Is(err, store.ErrPlanPriceTaken):
		return problem(http.StatusConflict, CodeConflict, "Another plan is sold with that price.")
	}
	return err
}

func (s *server) createPlan(ctx context.Context, in *struct{ Body PlanCreate }) (*bodyOut[PlanView], error) {
	b := in.Body
	p := store.Plan{
		ID: b.ID, Name: strings.TrimSpace(b.Name), Description: strings.TrimSpace(b.Description), Billing: b.Billing,
		SelfServe: b.SelfServe, ProviderPriceID: b.ProviderPriceID, Pricing: b.Pricing, UnitAmountCents: b.UnitAmountCents,
		Currency: b.Currency, Interval: b.Interval, DeviceLimit: b.DeviceLimit, SeatLimit: b.SeatLimit,
		StorageBytes: b.StorageBytes, Features: b.Features, TrialDays: b.TrialDays, Sort: b.Sort,
	}
	if p.Currency == "" {
		p.Currency = s.currency
	}
	if p.Interval == "" {
		p.Interval = "month"
	}
	if p.Pricing == "" {
		p.Pricing = billing.PerScreen
		if p.Billing == billing.PaymentsLK {
			p.Pricing = billing.Flat
		}
	}
	if madeByCloud(p.Billing) && p.ProviderPriceID != "" {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "payments.lk prices are made by the cloud from the plan's amount.")
	}
	if err := checkPlan(p); err != nil {
		return nil, err
	}
	if err := s.ensurePrice(ctx, &p, nil); err != nil {
		return nil, err
	}
	out, err := s.store.CreatePlan(ctx, p)
	if err != nil {
		return nil, planWriteError(err)
	}
	if err := s.auditIn(ctx, s.store, "", "plan.created", "plan", out.ID, map[string]any{"billing": out.Billing}); err != nil {
		return nil, err
	}
	return &bodyOut[PlanView]{Body: toPlanView(out, true)}, nil
}

func (s *server) updatePlan(ctx context.Context, in *struct {
	PlanIDPath
	Body PlanUpdate
},
) (*bodyOut[PlanView], error) {
	p, err := s.store.PlanByID(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The plan")
	}
	if err != nil {
		return nil, err
	}
	before := *p
	b := in.Body
	if madeByCloud(p.Billing) && b.ProviderPriceID.Set {
		return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "payments.lk prices are made by the cloud from the plan's amount.")
	}
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = strings.TrimSpace(*v)
		}
	}
	set(&p.Name, b.Name)
	set(&p.Description, b.Description)
	set(&p.Currency, b.Currency)
	set(&p.Interval, b.Interval)
	if b.SelfServe != nil {
		p.SelfServe = *b.SelfServe
	}
	if b.ProviderPriceID.Set {
		p.ProviderPriceID = strings.TrimSpace(b.ProviderPriceID.Value)
	}
	if b.Pricing != nil {
		p.Pricing = *b.Pricing
	}
	if b.UnitAmountCents != nil {
		p.UnitAmountCents = *b.UnitAmountCents
	}
	if b.DeviceLimit.Set {
		p.DeviceLimit = nullableValue(b.DeviceLimit)
	}
	if b.SeatLimit.Set {
		p.SeatLimit = nullableValue(b.SeatLimit)
	}
	if b.StorageBytes.Set {
		p.StorageBytes = nullableValue(b.StorageBytes)
	}
	if b.Features != nil {
		p.Features = *b.Features
	}
	if b.TrialDays != nil {
		p.TrialDays = *b.TrialDays
	}
	if b.Sort != nil {
		p.Sort = *b.Sort
	}
	if b.Archived != nil {
		switch {
		case *b.Archived && p.ArchivedAt == nil:
			now := time.Now()
			p.ArchivedAt = &now
		case !*b.Archived:
			p.ArchivedAt = nil
		}
	}
	if err := checkLimits(p.DeviceLimit, p.SeatLimit, p.StorageBytes); err != nil {
		return nil, err
	}
	if err := checkPlan(*p); err != nil {
		return nil, err
	}
	if err := s.ensurePrice(ctx, p, &before); err != nil {
		return nil, err
	}
	out, err := s.store.UpdatePlan(ctx, *p)
	if err != nil {
		return nil, planWriteError(err)
	}
	var details map[string]any
	if out.ProviderPriceID != before.ProviderPriceID {
		details = map[string]any{"price": out.ProviderPriceID, "previous_price": before.ProviderPriceID}
	}
	if err := s.auditIn(ctx, s.store, "", "plan.updated", "plan", out.ID, details); err != nil {
		return nil, err
	}
	return &bodyOut[PlanView]{Body: toPlanView(out, true)}, nil
}

// nullableValue is a PATCH field's new value: nil when it was null.
func nullableValue[T any](n Nullable[T]) *T {
	if n.Null {
		return nil
	}
	v := n.Value
	return &v
}

func checkLimits(devices, seats *int, storage *int64) error {
	if (devices != nil && *devices < 0) || (seats != nil && *seats < 1) || (storage != nil && *storage < 0) {
		return problem(http.StatusUnprocessableEntity, CodeValidation, "Limits are 0 or more screens, 1 or more seats, 0 or more bytes; null is unlimited.")
	}
	return nil
}

// ── Platform: an organization's billing ──────────────────────────────

// OrgBillingUpdate changes an organization's plan, limits or manual
// billing from the platform console.
type OrgBillingUpdate struct {
	Plan         *string          `json:"plan,omitempty" maxLength:"40" doc:"Move it to this plan and give it the plan's limits."`
	DeviceLimit  Nullable[int]    `json:"device_limit,omitzero" doc:"Override: screens; null is unlimited."`
	SeatLimit    Nullable[int]    `json:"seat_limit,omitzero" doc:"Override: seats; null is unlimited."`
	StorageBytes Nullable[int64]  `json:"storage_bytes,omitzero" doc:"Override: storage; null is unlimited."`
	PlanFeatures *[]string        `json:"plan_features,omitempty" maxItems:"16" doc:"Override: the features its plan includes."`
	Status       *string          `json:"status,omitempty" enum:"none,active,past_due,canceled" doc:"Manual billing only: past_due starts dunning."`
	PastDueSince Nullable[string] `json:"past_due_since,omitzero" format:"date-time" doc:"Set or clear (null) the dunning clock."`
	MRRCents     *int64           `json:"mrr_cents,omitempty" minimum:"0" doc:"Manual billing only: the contracted monthly amount."`
	Note         *string          `json:"note,omitempty" maxLength:"2000"`
}

func (s *server) platformOrgBilling(ctx context.Context, in *OrgIDPath) (*bodyOut[BillingView], error) {
	org, err := s.platformOrg(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	v, err := s.billingView(ctx, org, true)
	if err != nil {
		return nil, err
	}
	return &bodyOut[BillingView]{Body: *v}, nil
}

func (s *server) updatePlatformOrgBilling(ctx context.Context, in *struct {
	OrgIDPath
	Body OrgBillingUpdate
},
) (*bodyOut[BillingView], error) {
	b := in.Body
	if b.PlanFeatures != nil {
		if err := checkFeatures(*b.PlanFeatures); err != nil {
			return nil, err
		}
	}
	var pastDue *time.Time
	if b.PastDueSince.Set && !b.PastDueSince.Null {
		t, err := time.Parse(time.RFC3339, b.PastDueSince.Value)
		if err != nil {
			return nil, problem(http.StatusUnprocessableEntity, CodeValidation, "past_due_since is a date-time such as 2026-10-01T00:00:00Z.")
		}
		pastDue = &t
	}
	var org *store.Organization
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		var err error
		if org, err = tx.OrgByID(ctx, in.ID); err != nil {
			return err
		}
		if b.Plan != nil && *b.Plan != org.Plan {
			if org, err = tx.SetOrgPlan(ctx, in.ID, *b.Plan); err != nil {
				return err
			}
		} else if b.Plan != nil {
			// Applying the plan it is on again refreshes its limits.
			if org, err = tx.SetOrgPlan(ctx, in.ID, org.Plan); err != nil {
				return err
			}
		}
		if b.DeviceLimit.Set || b.SeatLimit.Set || b.StorageBytes.Set || b.PlanFeatures != nil {
			e := org.Entitlements
			if b.DeviceLimit.Set {
				e.DeviceLimit = nullableValue(b.DeviceLimit)
			}
			if b.SeatLimit.Set {
				e.SeatLimit = nullableValue(b.SeatLimit)
			}
			if b.StorageBytes.Set {
				e.StorageBytes = nullableValue(b.StorageBytes)
			}
			if b.PlanFeatures != nil {
				e.Features = *b.PlanFeatures
			}
			if err := checkLimits(e.DeviceLimit, e.SeatLimit, e.StorageBytes); err != nil {
				return err
			}
			if org, err = tx.SetEntitlements(ctx, in.ID, e); err != nil {
				return err
			}
		}
		if b.Status != nil || b.PastDueSince.Set || b.MRRCents != nil || b.Note != nil {
			plan, err := tx.PlanByID(ctx, org.Plan)
			if err != nil {
				return err
			}
			if (b.Status != nil || b.MRRCents != nil) && plan.Billing != billing.Manual {
				return problem(http.StatusConflict, CodeConflict,
					"Stripe keeps this organization's status and revenue; change them in Stripe, or move it to a manual plan first.")
			}
			if org, err = tx.SetBilling(ctx, in.ID, store.BillingUpdate{
				Status: b.Status, PastDueSince: pastDue, ClearPastDue: b.PastDueSince.Null,
				MRRCents: b.MRRCents, Note: b.Note,
			}); err != nil {
				return err
			}
		}
		return s.auditIn(ctx, tx, in.ID, "org.billing_updated", "org", in.ID, map[string]any{
			"plan": b.Plan, "device_limit": b.DeviceLimit, "seat_limit": b.SeatLimit, "storage_bytes": b.StorageBytes,
			"status": b.Status, "past_due_since": b.PastDueSince, "mrr_cents": b.MRRCents,
		})
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, notFound("The organization")
	case errors.Is(err, store.ErrUnknownPlan):
		return nil, unknownPlan()
	case err != nil:
		return nil, err
	}
	v, err := s.billingView(ctx, org, true)
	if err != nil {
		return nil, err
	}
	return &bodyOut[BillingView]{Body: *v}, nil
}
