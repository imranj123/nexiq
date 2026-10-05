package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// StripeVersion pins the API version every request asks for, so a change
// of the account's default version cannot change what the client parses.
const StripeVersion = "2025-03-31.basil"

// ErrNotFound: Stripe has no such object.
var ErrNotFound = errors.New("billing: no such Stripe object")

// Client is Stripe's REST API: the few calls Provider needs, form-encoded
// as Stripe expects, with idempotency keys on everything that creates.
type Client struct {
	key  string
	base string
	http *http.Client
}

// NewClient returns a client for the API at base (https://api.stripe.com,
// or stripe-mock) with a secret or restricted key.
func NewClient(key, base string) *Client {
	return &Client{key: key, base: strings.TrimSuffix(base, "/"), http: &http.Client{Timeout: 20 * time.Second}}
}

var _ Provider = (*Client)(nil)

// Name implements Provider.
func (c *Client) Name() string { return Stripe }

// VerifyWebhook implements Provider: the Stripe-Signature header.
func (c *Client) VerifyWebhook(payload []byte, header, secret string, now time.Time) error {
	return VerifySignature(payload, header, secret, now)
}

// ParseEvent implements Provider.
func (c *Client) ParseEvent(payload []byte) (*Event, error) { return ParseEvent(payload) }

// Error is an error Stripe answered with.
type Error struct {
	Status  int
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("stripe: %d %s %s: %s", e.Status, e.Type, e.Code, e.Message)
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values, idempotencyKey string, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.key, "")
	req.Header.Set("Stripe-Version", StripeVersion)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	if res.StatusCode >= 300 {
		var e struct {
			Error Error `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		e.Error.Status = res.StatusCode
		if res.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%w: %w", ErrNotFound, &e.Error)
		}
		return &e.Error
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// CreateCustomer implements Provider.
func (c *Client) CreateCustomer(ctx context.Context, cu Customer) (string, error) {
	form := url.Values{"name": {cu.Name}, "metadata[org_id]": {cu.OrgID}}
	if cu.Email != "" {
		form.Set("email", cu.Email)
	}
	var out struct {
		ID string `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, "/v1/customers", form, "customer-"+cu.OrgID, &out)
	return out.ID, err
}

// CreateCheckout implements Provider.
func (c *Client) CreateCheckout(ctx context.Context, ch Checkout) (*CheckoutStarted, error) {
	form := url.Values{
		"mode":                                {"subscription"},
		"customer":                            {ch.CustomerID},
		"client_reference_id":                 {ch.OrgID},
		"line_items[0][price]":                {ch.PriceID},
		"line_items[0][quantity]":             {strconv.Itoa(max(1, ch.Quantity))},
		"subscription_data[metadata][org_id]": {ch.OrgID},
		"metadata[org_id]":                    {ch.OrgID},
		"success_url":                         {ch.SuccessURL},
		"cancel_url":                          {ch.CancelURL},
		"allow_promotion_codes":               {"true"},
	}
	if ch.TrialEnd != nil {
		form.Set("subscription_data[trial_end]", strconv.FormatInt(ch.TrialEnd.Unix(), 10))
	}
	if ch.Tax {
		form.Set("automatic_tax[enabled]", "true")
		form.Set("tax_id_collection[enabled]", "true")
		form.Set("billing_address_collection", "required")
		form.Set("customer_update[address]", "auto")
		form.Set("customer_update[name]", "auto")
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := c.do(ctx, http.MethodPost, "/v1/checkout/sessions", form, "", &out); err != nil {
		return nil, err
	}
	return &CheckoutStarted{URL: out.URL}, nil
}

// CreatePortal implements Provider.
func (c *Client) CreatePortal(ctx context.Context, customerID, returnURL string) (string, error) {
	var out struct {
		URL string `json:"url"`
	}
	err := c.do(ctx, http.MethodPost, "/v1/billing_portal/sessions",
		url.Values{"customer": {customerID}, "return_url": {returnURL}}, "", &out)
	return out.URL, err
}

// stripeSubscription is the JSON of a subscription, across the API
// versions that moved the billing period onto its items.
type stripeSubscription struct {
	ID                string            `json:"id"`
	Customer          json.RawMessage   `json:"customer"`
	Status            string            `json:"status"`
	Metadata          map[string]string `json:"metadata"`
	TrialEnd          *int64            `json:"trial_end"`
	CurrentPeriodEnd  *int64            `json:"current_period_end"`
	CancelAtPeriodEnd bool              `json:"cancel_at_period_end"`
	Items             struct {
		Data []struct {
			ID               string `json:"id"`
			Quantity         int    `json:"quantity"`
			CurrentPeriodEnd *int64 `json:"current_period_end"`
			Price            struct {
				ID         string `json:"id"`
				UnitAmount *int64 `json:"unit_amount"`
				Recurring  *struct {
					Interval string `json:"interval"`
				} `json:"recurring"`
			} `json:"price"`
		} `json:"data"`
	} `json:"items"`
}

// objectID reads an expandable field: an id, or an object with one.
func objectID(raw json.RawMessage) string {
	var id string
	if json.Unmarshal(raw, &id) == nil {
		return id
	}
	var obj struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &obj)
	return obj.ID
}

func unixTime(v *int64) *time.Time {
	if v == nil || *v == 0 {
		return nil
	}
	t := time.Unix(*v, 0).UTC()
	return &t
}

// ParseSubscription reads a Stripe subscription object.
func ParseSubscription(raw []byte) (*Subscription, error) {
	var s stripeSubscription
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("stripe: subscription: %w", err)
	}
	out := &Subscription{
		ID: s.ID, CustomerID: objectID(s.Customer), OrgID: s.Metadata["org_id"], Status: s.Status,
		TrialEnd: unixTime(s.TrialEnd), CurrentPeriodEnd: unixTime(s.CurrentPeriodEnd),
		CancelAtPeriodEnd: s.CancelAtPeriodEnd,
	}
	if len(s.Items.Data) > 0 {
		it := s.Items.Data[0]
		out.ItemID, out.Quantity, out.PriceID = it.ID, it.Quantity, it.Price.ID
		if it.Price.UnitAmount != nil {
			out.UnitAmountCents = *it.Price.UnitAmount
		}
		if it.Price.Recurring != nil {
			out.Interval = it.Price.Recurring.Interval
		}
		if end := unixTime(it.CurrentPeriodEnd); end != nil {
			out.CurrentPeriodEnd = end
		}
	}
	return out, nil
}

// Subscription implements Provider.
func (c *Client) Subscription(ctx context.Context, id string) (*Subscription, error) {
	var raw json.RawMessage
	if err := c.do(ctx, http.MethodGet, "/v1/subscriptions/"+url.PathEscape(id), nil, "", &raw); err != nil {
		return nil, err
	}
	return ParseSubscription(raw)
}

// CheckoutSubscription implements Provider.
func (c *Client) CheckoutSubscription(ctx context.Context, sessionID string) (string, string, error) {
	var out struct {
		Subscription      json.RawMessage   `json:"subscription"`
		ClientReferenceID string            `json:"client_reference_id"`
		Metadata          map[string]string `json:"metadata"`
	}
	if err := c.do(ctx, http.MethodGet, "/v1/checkout/sessions/"+url.PathEscape(sessionID), nil, "", &out); err != nil {
		return "", "", err
	}
	org := out.ClientReferenceID
	if org == "" {
		org = out.Metadata["org_id"]
	}
	return objectID(out.Subscription), org, nil
}

// SetQuantity implements Provider.
func (c *Client) SetQuantity(ctx context.Context, itemID string, quantity int) error {
	return c.do(ctx, http.MethodPost, "/v1/subscription_items/"+url.PathEscape(itemID),
		url.Values{"quantity": {strconv.Itoa(max(1, quantity))}, "proration_behavior": {"create_prorations"}}, "", nil)
}

// CancelSubscription implements Provider.
func (c *Client) CancelSubscription(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodPost, "/v1/subscriptions/"+url.PathEscape(id),
		url.Values{"cancel_at_period_end": {"true"}}, "", nil)
}
