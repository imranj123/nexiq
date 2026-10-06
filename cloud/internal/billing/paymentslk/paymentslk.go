// Package paymentslk is the payments.lk API as billing.Provider: customers,
// subscriptions in LKR through its hosted checkout, its billing portal, and
// its signed webhooks (https://payments.lk/developers). There is no Go SDK;
// like the Stripe client, this is our own, small and pinned to what the
// cloud uses.
package paymentslk

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/billing"
)

// DefaultBase is the API, for test (sk_test_) and live (sk_live_) keys alike.
const DefaultBase = "https://api.payments.lk"

// SignatureHeader carries a webhook's signature: t=<unix>,v1=<hex HMAC-SHA256
// of "t.body"> with the endpoint's secret, the scheme Stripe uses too.
const SignatureHeader = "Payments-Signature"

// maxAttempts bounds retries of a request payments.lk asks to be retried.
const maxAttempts = 3

// Client is payments.lk's REST API.
type Client struct {
	key  string
	base string
	http *http.Client
	// sleep waits between retries; tests replace it.
	sleep func(context.Context, time.Duration) error
}

// New returns a client for a secret key (sk_test_… or sk_live_…) at base
// (DefaultBase, or a test server).
func New(key, base string) *Client {
	if base == "" {
		base = DefaultBase
	}
	return &Client{
		key: key, base: strings.TrimSuffix(base, "/"), http: &http.Client{Timeout: 20 * time.Second},
		sleep: func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		},
	}
}

var (
	_ billing.Provider      = (*Client)(nil)
	_ billing.PriceMaker    = (*Client)(nil)
	_ billing.PlanChanger   = (*Client)(nil)
	_ billing.InvoiceLister = (*Client)(nil)
	_ billing.EventLister   = (*Client)(nil)
)

// Error is an error payments.lk answered with.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	DocURL  string `json:"docUrl"`
	TraceID string `json:"traceId"`
	// Details names each field payments.lk refused, and why.
	Details []struct {
		Path    string `json:"path"`
		Message string `json:"message"`
	} `json:"details"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("payments.lk: %d %s/%s: %s%s (trace %s)", e.Status, e.Code, e.Reason, e.Message, e.fields(), e.TraceID)
}

func (e *Error) fields() string {
	var b strings.Builder
	for _, d := range e.Details {
		fmt.Fprintf(&b, " %s: %s", d.Path, d.Message)
	}
	return b.String()
}

// Refusal implements billing.Refusal: what payments.lk turned down, when it
// was the request (a 4xx other than a rate limit), not its own failure.
func (e *Error) Refusal() string {
	if e.Status < 400 || e.Status >= 500 || e.Status == http.StatusTooManyRequests {
		return ""
	}
	return strings.TrimSpace(e.Message + e.fields())
}

// retryable is what payments.lk says may be sent again, with the same
// idempotency key: rate limits, its own failures, and a request with that
// key still running.
func (e *Error) retryable() bool {
	switch e.Status {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusServiceUnavailable:
		return true
	}
	return e.Reason == "idempotency_key_in_progress"
}

// newKey is an idempotency key for a write that has no natural one.
func newKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// do sends one request, retrying what payments.lk asks to be retried with
// the same idempotency key. Every write carries a key: it is required.
func (c *Client) do(ctx context.Context, method, path string, body any, key string, out any) error {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return err
		}
	}
	if method != http.MethodGet && key == "" {
		key = newKey()
	}
	for attempt := 1; ; attempt++ {
		wait, err := c.once(ctx, method, path, raw, key, out)
		var e *Error
		if err == nil || !errors.As(err, &e) || !e.retryable() || attempt == maxAttempts {
			return err
		}
		if wait <= 0 {
			wait = time.Duration(attempt*attempt) * 500 * time.Millisecond
		}
		if err := c.sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// once sends a request once; wait is the Retry-After it was given.
func (c *Client) once(ctx context.Context, method, path string, body []byte, key string, out any) (time.Duration, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd) //nolint:gosec // G704: the host is the configured API base; ids reach only escaped path segments
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := c.http.Do(req) //nolint:gosec // G704: as above
	if err != nil {
		return 0, fmt.Errorf("payments.lk: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return 0, fmt.Errorf("payments.lk: %w", err)
	}
	if res.StatusCode >= 300 {
		e := &Error{Status: res.StatusCode}
		_ = json.Unmarshal(raw, e)
		wait := time.Duration(0)
		if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s > 0 && s <= 60 {
			wait = time.Duration(s) * time.Second
		}
		if res.StatusCode == http.StatusNotFound {
			return 0, fmt.Errorf("%w: %w", billing.ErrNotFound, e)
		}
		return wait, e
	}
	if out == nil {
		return 0, nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return 0, fmt.Errorf("payments.lk: %w", err)
	}
	return 0, nil
}

// Name implements billing.Provider.
func (c *Client) Name() string { return billing.PaymentsLK }

// CreateCustomer implements billing.Provider.
func (c *Client) CreateCustomer(ctx context.Context, cu billing.Customer) (string, error) {
	body := map[string]any{"email": cu.Email, "locale": "en"}
	if name := strings.TrimSpace(cu.Name); name != "" {
		body["name"] = truncate(name, 120)
	}
	var out struct {
		ID string `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, "/v1/customers", body, "customer-"+cu.OrgID, &out)
	return out.ID, err
}

// CreateCheckout implements billing.Provider. The subscription is made now,
// incomplete until the customer pays (or, with a trial, saves a card) at its
// checkoutUrl; its reference is the organization.
func (c *Client) CreateCheckout(ctx context.Context, ch billing.Checkout) (*billing.CheckoutStarted, error) {
	body := map[string]any{
		"customerId": ch.CustomerID,
		"priceId":    ch.PriceID,
		"quantity":   max(1, ch.Quantity),
		"reference":  ch.OrgID,
		"successUrl": ch.SuccessURL,
		"cancelUrl":  ch.CancelURL,
	}
	if ch.TrialDays > 0 {
		body["trialDays"] = ch.TrialDays
		// No card by the trial's end: nothing more is lent.
		body["trialEndBehavior"] = "cancel"
	}
	var out subscription
	// A new key each time: a customer who left one checkout may start
	// another, and must not be handed the first again.
	if err := c.do(ctx, http.MethodPost, "/v1/subscriptions", body, "", &out); err != nil {
		return nil, err
	}
	started := &billing.CheckoutStarted{URL: deref(out.CheckoutURL), SubscriptionID: out.ID}
	switch {
	case started.URL != "":
	case out.CardID == nil:
		// A trial starts at once with nothing to pay, so payments.lk hands
		// back no checkout, and no card is taken. The customer adds one in
		// the billing portal (checked with Rs. 10, refunded), then returns.
		u, err := c.CreatePortal(ctx, ch.CustomerID, ch.SuccessURL)
		if err != nil {
			return nil, err
		}
		started.URL = u
	default:
		// Nothing to pay and a card already on file: straight back.
		started.URL = ch.SuccessURL
	}
	return started, nil
}

// CreatePortal implements billing.Provider.
func (c *Client) CreatePortal(ctx context.Context, customerID, returnURL string) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	err := c.do(ctx, http.MethodPost, "/v1/billing_portal/sessions",
		map[string]any{"customerId": customerID, "returnUrl": returnURL}, "", &out)
	return out.URL, err
}

// subscription is the JSON of a payments.lk subscription.
type subscription struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	CustomerID string  `json:"customerId"`
	Reference  *string `json:"reference"`
	Quantity   int     `json:"quantity"`
	Price      struct {
		ID              string `json:"id"`
		UnitAmountCents int64  `json:"unitAmountCents"`
		Interval        string `json:"interval"`
		IntervalCount   int    `json:"intervalCount"`
	} `json:"price"`
	Items []struct {
		ID       *string `json:"id"`
		Quantity int     `json:"quantity"`
	} `json:"items"`
	CurrentPeriodEnd  *string `json:"currentPeriodEnd"`
	CancelAtPeriodEnd bool    `json:"cancelAtPeriodEnd"`
	TrialEnd          *string `json:"trialEnd"`
	CardID            *string `json:"cardId"`
	CheckoutURL       *string `json:"checkoutUrl"`
}

// ParseSubscription reads a payments.lk subscription object.
func ParseSubscription(raw []byte) (*billing.Subscription, error) {
	var s subscription
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("payments.lk: subscription: %w", err)
	}
	hasCard := s.CardID != nil && *s.CardID != ""
	out := &billing.Subscription{
		ID: s.ID, CustomerID: s.CustomerID, OrgID: deref(s.Reference), Status: s.Status,
		PriceID: s.Price.ID, Quantity: max(1, s.Quantity), UnitAmountCents: s.Price.UnitAmountCents,
		Interval:         interval(s.Price.Interval, s.Price.IntervalCount),
		CurrentPeriodEnd: isoTime(s.CurrentPeriodEnd), TrialEnd: isoTime(s.TrialEnd),
		CancelAtPeriodEnd: s.CancelAtPeriodEnd, HasCard: &hasCard,
	}
	if len(s.Items) > 0 && s.Items[0].ID != nil {
		out.ItemID = *s.Items[0].ID
	}
	return out, nil
}

// interval is the cloud's month or year for a price that bills every count
// intervals; anything else is reported as a month (only MRR reads it).
func interval(i string, count int) string {
	if i == "year" && count <= 1 {
		return "year"
	}
	return "month"
}

// Subscription implements billing.Provider.
func (c *Client) Subscription(ctx context.Context, id string) (*billing.Subscription, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/v1/subscriptions/"+url.PathEscape(id), nil, "", &raw); err != nil {
		return nil, err
	}
	return ParseSubscription(raw)
}

// CheckoutSubscription implements billing.Provider: payments.lk's checkout
// is the subscription, so this reads it back with its organization.
func (c *Client) CheckoutSubscription(ctx context.Context, id string) (string, string, error) {
	s, err := c.Subscription(ctx, id)
	if err != nil {
		return "", "", err
	}
	return s.ID, s.OrgID, nil
}

// ErrPerScreen: payments.lk plans are flat. Quantities are changed per
// subscription there, and the cloud keeps per-screen billing on Stripe.
var ErrPerScreen = errors.New("payments.lk: per-screen quantities are not used; payments.lk plans are flat")

// SetQuantity implements billing.Provider; payments.lk plans are flat.
func (c *Client) SetQuantity(context.Context, string, int) error { return ErrPerScreen }

// CancelSubscription implements billing.Provider: at the end of the period
// already paid for.
func (c *Client) CancelSubscription(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/v1/subscriptions/"+url.PathEscape(id)+"/cancel",
		map[string]any{"atPeriodEnd": true}, "cancel-"+id, nil)
}

// VerifyWebhook implements billing.Provider: the Payments-Signature header.
func (c *Client) VerifyWebhook(payload []byte, header, secret string, now time.Time) error {
	return billing.VerifySignature(payload, header, secret, now)
}

// event is a payments.lk webhook body.
type event struct {
	ID      string          `json:"id"`
	Object  string          `json:"object"`
	Type    string          `json:"type"`
	Mode    string          `json:"mode"`
	Created string          `json:"created"`
	Data    json.RawMessage `json:"data"`
}

// ParseEvent implements billing.Provider. The subscription an event is about
// is the data itself (customer.subscription.*), or the one an invoice or a
// payment names.
func (c *Client) ParseEvent(payload []byte) (*billing.Event, error) { return ParseEvent(payload) }

// ParseEvent reads a payments.lk webhook body.
func ParseEvent(payload []byte) (*billing.Event, error) {
	var e event
	if err := json.Unmarshal(payload, &e); err != nil {
		return nil, fmt.Errorf("payments.lk: event: %w", err)
	}
	if e.Object != "event" || e.ID == "" || e.Type == "" {
		return nil, errors.New("payments.lk: not an event")
	}
	created := time.Now().UTC()
	if t := isoTime(&e.Created); t != nil {
		created = *t
	}
	out := &billing.Event{ID: e.ID, Type: e.Type, Created: created, Livemode: e.Mode == "live", Object: e.Data}
	var data struct {
		ID             string  `json:"id"`
		Object         string  `json:"object"`
		SubscriptionID *string `json:"subscriptionId"`
	}
	_ = json.Unmarshal(e.Data, &data)
	switch {
	case data.Object == "subscription":
		out.Subscription = data.ID
	case data.SubscriptionID != nil:
		out.Subscription = *data.SubscriptionID
	}
	return out, nil
}

// CreatePrice implements billing.PriceMaker.
func (c *Client) CreatePrice(ctx context.Context, p billing.PriceSpec) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, "/v1/prices", map[string]any{
		"product":         map[string]any{"name": truncate(p.ProductName, 120)},
		"unitAmountCents": p.UnitAmountCents,
		"interval":        p.Interval,
	}, p.Key, &out)
	return out.ID, err
}

// ChangePrice implements billing.PlanChanger: the new price applies from the
// next period, with nothing prorated.
func (c *Client) ChangePrice(ctx context.Context, subscriptionID, priceID string) error {
	return c.do(ctx, http.MethodPost, "/v1/subscriptions/"+url.PathEscape(subscriptionID),
		map[string]any{"priceId": priceID, "prorationBehavior": "none"}, "price-"+subscriptionID+"-"+priceID, nil)
}

// Invoices implements billing.InvoiceLister.
func (c *Client) Invoices(ctx context.Context, customerID string, limit int) ([]billing.Invoice, error) {
	q := url.Values{"customerId": {customerID}, "limit": {strconv.Itoa(min(max(limit, 1), 100))}}
	var out struct {
		Data []struct {
			ID               string  `json:"id"`
			Number           *string `json:"number"`
			Status           string  `json:"status"`
			TotalCents       int64   `json:"totalCents"`
			PeriodStart      *string `json:"periodStart"`
			PeriodEnd        *string `json:"periodEnd"`
			CreatedAt        *string `json:"createdAt"`
			HostedInvoiceURL *string `json:"hostedInvoiceUrl"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/invoices?"+q.Encode(), nil, "", &out); err != nil {
		return nil, err
	}
	list := make([]billing.Invoice, 0, len(out.Data))
	for _, in := range out.Data {
		inv := billing.Invoice{
			ID: in.ID, Number: deref(in.Number), Status: in.Status, TotalCents: in.TotalCents, Currency: "lkr",
			PeriodStart: isoTime(in.PeriodStart), PeriodEnd: isoTime(in.PeriodEnd), URL: deref(in.HostedInvoiceURL),
		}
		if t := isoTime(in.CreatedAt); t != nil {
			inv.CreatedAt = *t
		}
		list = append(list, inv)
	}
	return list, nil
}

// EventsSince implements billing.EventLister. payments.lk lists newest
// first; the result is oldest first, so a caller can advance a cursor.
func (c *Client) EventsSince(ctx context.Context, since time.Time) ([][]byte, error) {
	var all [][]byte
	cursor := ""
	for page := 0; page < 20; page++ {
		q := url.Values{"limit": {"100"}, "since": {since.UTC().Format(time.RFC3339)}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var out struct {
			Data       []json.RawMessage `json:"data"`
			HasMore    bool              `json:"hasMore"`
			NextCursor *string           `json:"nextCursor"`
		}
		if err := c.do(ctx, http.MethodGet, "/v1/events?"+q.Encode(), nil, "", &out); err != nil {
			return nil, err
		}
		for _, e := range out.Data {
			all = append(all, []byte(e))
		}
		if !out.HasMore || out.NextCursor == nil || *out.NextCursor == "" {
			break
		}
		cursor = *out.NextCursor
	}
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	return all, nil
}

func isoTime(s *string) *time.Time {
	if s == nil || *s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, *s)
	if err != nil {
		return nil
	}
	t = t.UTC()
	return &t
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
