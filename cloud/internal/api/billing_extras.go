package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/store"
)

// What the consoles and the app use of billing beyond subscribing: prices
// the cloud makes for plans, moving subscribers to a new price, invoices,
// and the platform's billing settings.

// ── Prices ───────────────────────────────────────────────────────────

// ensurePrice makes the provider's price for a plan sold through a provider
// whose prices the cloud makes (payments.lk), when it has none yet or its
// amount or interval changed. Prices there cannot be edited: a change is a
// new price, and subscribers stay on the old one until moved.
func (s *server) ensurePrice(ctx context.Context, p *store.Plan, before *store.Plan) error {
	if s.payments == nil || p.Billing != s.payments.Name() {
		return nil
	}
	maker, ok := s.payments.(billing.PriceMaker)
	if !ok || p.UnitAmountCents <= 0 {
		return nil
	}
	if before != nil && before.ProviderPriceID != "" && before.UnitAmountCents == p.UnitAmountCents && before.Interval == p.Interval {
		return nil
	}
	id, err := maker.CreatePrice(ctx, billing.PriceSpec{
		Key:         fmt.Sprintf("plan-%s-%d-%s", p.ID, p.UnitAmountCents, p.Interval),
		ProductName: p.Name, UnitAmountCents: p.UnitAmountCents, Interval: p.Interval,
	})
	if err != nil {
		return fmt.Errorf("make the plan's price at %s: %w", p.Billing, err)
	}
	p.ProviderPriceID = id
	return nil
}

// madeByCloud reports whether plans sold through kind get their prices from
// the cloud, so none may be given by hand.
func madeByCloud(kind string) bool { return kind == billing.PaymentsLK }

// MoveResult says what moving a plan's subscribers did.
type MoveResult struct {
	Moved  int          `json:"moved" doc:"Subscriptions now on the plan's current price, from their next period."`
	Failed []MoveFailed `json:"failed" doc:"Those the provider refused; moving again retries them."`
}

// MoveFailed is one subscription that was not moved.
type MoveFailed struct {
	OrgID  string `json:"org_id"`
	Detail string `json:"detail"`
}

func (s *server) moveSubscribers(ctx context.Context, in *PlanIDPath) (*bodyOut[MoveResult], error) {
	if err := s.needPayments(); err != nil {
		return nil, err
	}
	changer, ok := s.payments.(billing.PlanChanger)
	if !ok {
		return nil, problem(http.StatusConflict, CodeConflict, "Move subscribers in the provider's own dashboard.")
	}
	plan, err := s.store.PlanByID(ctx, in.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The plan")
	}
	if err != nil {
		return nil, err
	}
	if plan.Billing != s.payments.Name() || plan.ProviderPriceID == "" {
		return nil, problem(http.StatusConflict, CodeConflict, "The plan has no price at "+s.payments.Name()+" to move anyone to.")
	}
	orgs, err := s.store.OrgsSubscribedTo(ctx, plan.ID, s.payments.Name())
	if err != nil {
		return nil, err
	}
	out := MoveResult{Failed: []MoveFailed{}}
	for _, o := range orgs {
		if err := changer.ChangePrice(ctx, o.Billing.SubscriptionID, plan.ProviderPriceID); err != nil {
			s.log.WarnContext(ctx, "move a subscription to the plan's price", "org_id", o.ID, "err", err)
			out.Failed = append(out.Failed, MoveFailed{OrgID: o.ID, Detail: err.Error()})
			continue
		}
		out.Moved++
	}
	if err := s.auditIn(ctx, s.store, "", "plan.subscribers_moved", "plan", plan.ID, map[string]any{
		"price": plan.ProviderPriceID, "moved": out.Moved, "failed": len(out.Failed),
	}); err != nil {
		return nil, err
	}
	return &bodyOut[MoveResult]{Body: out}, nil
}

// ── Invoices ─────────────────────────────────────────────────────────

// InvoiceView is one of the organization's invoices.
type InvoiceView struct {
	ID          string `json:"id"`
	Number      string `json:"number,omitempty"`
	Status      string `json:"status" doc:"draft, open, paid, void or uncollectible."`
	TotalCents  int64  `json:"total_cents"`
	Currency    string `json:"currency"`
	PeriodStart string `json:"period_start,omitempty" format:"date-time"`
	PeriodEnd   string `json:"period_end,omitempty" format:"date-time"`
	CreatedAt   string `json:"created_at" format:"date-time"`
	URL         string `json:"url,omitempty" doc:"The provider's page for it: to read, download or pay."`
}

type invoicesOutput struct {
	Body struct {
		Items []InvoiceView `json:"items"`
	}
}

func (s *server) listInvoices(ctx context.Context, _ *struct{}) (*invoicesOutput, error) {
	out := &invoicesOutput{}
	out.Body.Items = []InvoiceView{}
	org, err := s.store.OrgByID(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	if s.payments == nil || org.Billing.CustomerID == "" || org.Billing.Provider != s.payments.Name() {
		return out, nil
	}
	lister, ok := s.payments.(billing.InvoiceLister)
	if !ok {
		return out, nil
	}
	list, err := lister.Invoices(ctx, org.Billing.CustomerID, 24)
	if err != nil {
		s.log.WarnContext(ctx, "list invoices", "org_id", org.ID, "err", err)
		return nil, problem(http.StatusServiceUnavailable, CodeBillingUnavailable, "Invoices can't be read right now. Try again shortly.")
	}
	for _, in := range list {
		out.Body.Items = append(out.Body.Items, InvoiceView{
			ID: in.ID, Number: in.Number, Status: in.Status, TotalCents: in.TotalCents, Currency: in.Currency,
			PeriodStart: timeString(in.PeriodStart), PeriodEnd: timeString(in.PeriodEnd),
			CreatedAt: in.CreatedAt.UTC().Format(time.RFC3339), URL: in.URL,
		})
	}
	return out, nil
}

// ── Platform billing settings ────────────────────────────────────────

// MobileCheckout says where the mobile app may buy a plan.
type MobileCheckout struct {
	Android bool `json:"android"`
	IOS     bool `json:"ios"`
}

// BillingSettings are the platform's billing settings.
type BillingSettings struct {
	TrialScreens   int            `json:"trial_screens" minimum:"0" maximum:"100" doc:"Screens a trial may claim."`
	MobileCheckout MobileCheckout `json:"mobile_checkout" doc:"Where the mobile app may start a purchase; elsewhere it shows the plan and points to the web."`
}

// BillingSettingsUpdate changes them; absent fields stay.
type BillingSettingsUpdate struct {
	TrialScreens   *int            `json:"trial_screens,omitempty" minimum:"0" maximum:"100"`
	MobileCheckout *MobileCheckout `json:"mobile_checkout,omitempty"`
}

func (s *server) billingSettings(ctx context.Context) (BillingSettings, error) {
	n, err := s.store.TrialScreens(ctx)
	if err != nil {
		return BillingSettings{}, err
	}
	m, err := s.store.MobileCheckout(ctx)
	if err != nil {
		return BillingSettings{}, err
	}
	return BillingSettings{TrialScreens: n, MobileCheckout: MobileCheckout{Android: m.Android, IOS: m.IOS}}, nil
}

func (s *server) getBillingSettings(ctx context.Context, _ *struct{}) (*bodyOut[BillingSettings], error) {
	b, err := s.billingSettings(ctx)
	if err != nil {
		return nil, err
	}
	return &bodyOut[BillingSettings]{Body: b}, nil
}

func (s *server) updateBillingSettings(ctx context.Context, in *struct{ Body BillingSettingsUpdate }) (*bodyOut[BillingSettings], error) {
	by := ""
	if u := caller(ctx).User(); u != nil {
		by = u.ID
	}
	changed := map[string]any{}
	if n := in.Body.TrialScreens; n != nil {
		if err := s.store.SetSetting(ctx, store.SettingTrialScreens, *n, by); err != nil {
			return nil, err
		}
		changed["trial_screens"] = *n
	}
	if m := in.Body.MobileCheckout; m != nil {
		if err := s.store.SetSetting(ctx, store.SettingMobileCheckout, store.MobileCheckout{Android: m.Android, IOS: m.IOS}, by); err != nil {
			return nil, err
		}
		changed["mobile_checkout"] = *m
	}
	if len(changed) > 0 {
		if err := s.auditIn(ctx, s.store, "", "billing.settings_changed", "platform", "billing", changed); err != nil {
			return nil, err
		}
	}
	return s.getBillingSettings(ctx, nil)
}

func (s *server) registerBillingExtras(api huma.API) {
	huma.Register(api, operation("list-billing-invoices", http.MethodGet, "/v1/billing/invoices",
		"The organization's invoices", "billing", withErrors(http.StatusServiceUnavailable),
		withDescription("Newest first, from the provider; each links to the provider's page for it.")), s.listInvoices)
	huma.Register(api, operation("move-plan-subscribers", http.MethodPost, "/v1/platform/plans/{id}/move-subscribers",
		"Move a plan's subscribers to its current price", "platform",
		withErrors(http.StatusNotFound, http.StatusConflict, http.StatusServiceUnavailable),
		withDescription("After its amount changed: each running subscription pays the new price from its next period, with nothing prorated.")),
		s.moveSubscribers)
	huma.Register(api, operation("get-billing-settings", http.MethodGet, "/v1/platform/billing-settings",
		"The platform's billing settings", "platform"), s.getBillingSettings)
	huma.Register(api, operation("update-billing-settings", http.MethodPatch, "/v1/platform/billing-settings",
		"Change the platform's billing settings", "platform"), s.updateBillingSettings)
}
