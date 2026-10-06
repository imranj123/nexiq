package paymentslk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/billing"
)

// request is what the fake API saw.
type request struct {
	Method, Path, Query, Auth, Key string
	Body                           map[string]any
}

// fakeAPI answers with the replies queued for each "METHOD /path", in turn.
type fakeAPI struct {
	mu      sync.Mutex
	seen    []request
	replies map[string][]reply
}

type reply struct {
	status int
	body   string
	header map[string]string
}

func (f *fakeAPI) on(route string, r ...reply) { f.replies[route] = append(f.replies[route], r...) }

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(raw, &body)
	f.mu.Lock()
	f.seen = append(f.seen, request{
		Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Auth: r.Header.Get("Authorization"),
		Key: r.Header.Get("Idempotency-Key"), Body: body,
	})
	route := r.Method + " " + r.URL.Path
	queue := f.replies[route]
	if len(queue) == 0 {
		f.mu.Unlock()
		http.Error(w, `{"code":"NOT_FOUND","reason":"no_route","message":"no such route"}`, http.StatusNotFound)
		return
	}
	rep := queue[0]
	if len(queue) > 1 {
		f.replies[route] = queue[1:]
	}
	f.mu.Unlock()
	for k, v := range rep.header {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rep.status)
	_, _ = io.WriteString(w, rep.body)
}

func newFake(t *testing.T) (*Client, *fakeAPI) {
	t.Helper()
	f := &fakeAPI{replies: map[string][]reply{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	c := New("sk_test_abc", srv.URL)
	c.sleep = func(context.Context, time.Duration) error { return nil }
	return c, f
}

func TestCustomersAndCheckoutsAreSentAsPaymentsLKExpects(t *testing.T) {
	c, f := newFake(t)
	ctx := context.Background()
	f.on("POST /v1/customers", reply{status: 200, body: `{"object":"customer","id":"cus_1"}`})
	f.on("POST /v1/subscriptions", reply{status: 200, body: `{"object":"subscription","id":"sub_1","status":"incomplete",
		"checkoutUrl":"https://payments.lk/c/abc","reference":"org_1","price":{"id":"price_1"}}`})

	id, err := c.CreateCustomer(ctx, billing.Customer{OrgID: "org_1", Name: "Ada's Café", Email: "ada@cafe.test"})
	if err != nil || id != "cus_1" {
		t.Fatalf("customer %q %v", id, err)
	}
	started, err := c.CreateCheckout(ctx, billing.Checkout{
		OrgID: "org_1", CustomerID: "cus_1", PriceID: "price_1", Quantity: 1, TrialDays: 14,
		SuccessURL: "https://ada.nexiqcloud.com/billing?checkout=done", CancelURL: "https://ada.nexiqcloud.com/billing",
	})
	if err != nil || started.URL != "https://payments.lk/c/abc" || started.SubscriptionID != "sub_1" {
		t.Fatalf("checkout %+v %v", started, err)
	}

	cus, sub := f.seen[0], f.seen[1]
	if cus.Auth != "Bearer sk_test_abc" || cus.Key != "customer-org_1" || cus.Body["email"] != "ada@cafe.test" ||
		cus.Body["name"] != "Ada's Café" || cus.Body["locale"] != "en" {
		t.Fatalf("customer request %+v", cus)
	}
	if sub.Key == "" || sub.Body["customerId"] != "cus_1" || sub.Body["priceId"] != "price_1" || sub.Body["quantity"] != 1.0 ||
		sub.Body["reference"] != "org_1" || sub.Body["trialDays"] != 14.0 || sub.Body["trialEndBehavior"] != "cancel" ||
		sub.Body["successUrl"] != "https://ada.nexiqcloud.com/billing?checkout=done" {
		t.Fatalf("subscription request %+v", sub)
	}
	if _, ok := sub.Body["currency"]; ok {
		t.Fatal("payments.lk has no currency field: LKR only")
	}
}

// What the sandbox answers for a trial: trialing at once, no checkout, no
// card. The customer is sent to the portal to add one, returning to the app.
func TestATrialWithoutACardSendsTheCustomerToThePortal(t *testing.T) {
	c, f := newFake(t)
	f.on("POST /v1/subscriptions", reply{status: 200, body: `{"object":"subscription","id":"sub_1","status":"trialing",
		"checkoutUrl":null,"cardId":null,"reference":"org_1","price":{"id":"price_1"}}`})
	f.on("POST /v1/billing_portal/sessions", reply{status: 200, body: `{"url":"https://payments.lk/billing/abc"}`})
	started, err := c.CreateCheckout(context.Background(), billing.Checkout{
		OrgID: "org_1", CustomerID: "cus_1", PriceID: "price_1", TrialDays: 14,
		SuccessURL: "nexiq://billing/return?checkout=done", CancelURL: "nexiq://billing/return?checkout=canceled",
	})
	if err != nil || started.URL != "https://payments.lk/billing/abc" || started.SubscriptionID != "sub_1" {
		t.Fatalf("checkout %+v %v", started, err)
	}
	portal := f.seen[1]
	if portal.Path != "/v1/billing_portal/sessions" || portal.Body["customerId"] != "cus_1" ||
		portal.Body["returnUrl"] != "nexiq://billing/return?checkout=done" {
		t.Fatalf("portal request %+v", portal)
	}
}

func TestNothingToPayWithACardOnFileGoesStraightBack(t *testing.T) {
	c, f := newFake(t)
	f.on("POST /v1/subscriptions", reply{status: 200, body: `{"object":"subscription","id":"sub_1","status":"trialing",
		"checkoutUrl":null,"cardId":"card_1","reference":"org_1","price":{"id":"price_1"}}`})
	started, err := c.CreateCheckout(context.Background(), billing.Checkout{
		OrgID: "org_1", CustomerID: "cus_1", PriceID: "price_1", TrialDays: 14, SuccessURL: "nexiq://billing/return?checkout=done",
	})
	if err != nil || started.URL != "nexiq://billing/return?checkout=done" || len(f.seen) != 1 {
		t.Fatalf("checkout %+v %v, %d requests", started, err, len(f.seen))
	}
}

// A refused field comes back named, so the cloud can say what was wrong.
func TestARefusalNamesTheField(t *testing.T) {
	c, f := newFake(t)
	f.on("POST /v1/billing_portal/sessions", reply{status: 400, body: `{"code":"VALIDATION_FAILED","message":"Some of the details provided are not valid.",
		"details":[{"path":"returnUrl","message":"Use an https URL, or your app's own scheme such as myshop://paid."}]}`})
	_, err := c.CreatePortal(context.Background(), "cus_1", "http://acme.nexiq.localhost/billing")
	var r billing.Refusal
	if !errors.As(err, &r) || !strings.Contains(r.Refusal(), "returnUrl: Use an https URL") {
		t.Fatalf("refusal %v", err)
	}
}

func TestRetriesWhatPaymentsLKAsksToBeRetriedWithTheSameKey(t *testing.T) {
	c, f := newFake(t)
	f.on("POST /v1/billing_portal/sessions",
		reply{status: 503, body: `{"code":"UNAVAILABLE","reason":"maintenance","message":"Try again.","traceId":"t1"}`},
		reply{status: 429, body: `{"code":"RATE_LIMITED","reason":"rate_limited"}`, header: map[string]string{"Retry-After": "1"}},
		reply{status: 200, body: `{"url":"https://payments.lk/portal/x"}`})
	u, err := c.CreatePortal(context.Background(), "cus_1", "nexiq://billing/return")
	if err != nil || u != "https://payments.lk/portal/x" {
		t.Fatalf("portal %q %v", u, err)
	}
	if len(f.seen) != 3 || f.seen[0].Key == "" || f.seen[1].Key != f.seen[0].Key || f.seen[2].Key != f.seen[0].Key {
		t.Fatalf("attempts %+v", f.seen)
	}

	// A mistake is not retried, and reads as payments.lk said it.
	f.on("POST /v1/subscriptions/sub_9/cancel",
		reply{status: 409, body: `{"code":"CONFLICT","reason":"merchant_not_live","message":"Go live first.","traceId":"t2"}`})
	err = c.CancelSubscription(context.Background(), "sub_9")
	var e *Error
	if !errors.As(err, &e) || e.Reason != "merchant_not_live" || e.TraceID != "t2" || len(f.seen) != 4 {
		t.Fatalf("conflict: %v (%d requests)", err, len(f.seen))
	}
	if err := c.SetQuantity(context.Background(), "si_1", 3); !errors.Is(err, ErrPerScreen) {
		t.Fatalf("quantity on a flat provider: %v", err)
	}
}

func TestASubscriptionReadsAsTheCloudNeedsIt(t *testing.T) {
	c, f := newFake(t)
	f.on("GET /v1/subscriptions/sub_1", reply{status: 200, body: `{"object":"subscription","id":"sub_1","status":"trialing",
		"customerId":"cus_1","reference":"org_1","quantity":1,
		"price":{"id":"price_1","productName":"Standard","unitAmountCents":450000,"interval":"month","intervalCount":1},
		"items":[{"id":"si_1","quantity":1,"price":{"id":"price_1"}}],
		"currentPeriodEnd":"2026-11-05T00:00:00Z","trialEnd":"2026-10-19T00:00:00Z","cancelAtPeriodEnd":false,
		"cardId":"card_1"}`})
	f.on("GET /v1/subscriptions/sub_2", reply{status: 200, body: `{"object":"subscription","id":"sub_2","status":"trialing",
		"customerId":"cus_1","price":{"id":"price_1","interval":"year","intervalCount":1},"cardId":null}`})
	s, err := c.Subscription(context.Background(), "sub_1")
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "sub_1" || s.OrgID != "org_1" || s.CustomerID != "cus_1" || s.Status != "trialing" || s.PriceID != "price_1" ||
		s.ItemID != "si_1" || s.Quantity != 1 || s.UnitAmountCents != 450000 || s.Interval != "month" ||
		s.TrialEnd == nil || !s.TrialEnd.Equal(time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC)) ||
		s.CurrentPeriodEnd == nil || s.HasCard == nil || !*s.HasCard {
		t.Fatalf("subscription %+v", s)
	}
	s2, err := c.Subscription(context.Background(), "sub_2")
	if err != nil || s2.HasCard == nil || *s2.HasCard || s2.Interval != "year" {
		t.Fatalf("no card: %+v %v", s2, err)
	}
	if _, err := c.Subscription(context.Background(), "sub_gone"); !errors.Is(err, billing.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

// The vector was made with @payments-lk/node 0.4.1's own crypto, and its
// verifyWebhookSignature accepts it (and refuses it 301 s later).
func TestWebhookSignaturesMatchPaymentsLKsLibrary(t *testing.T) {
	const (
		secret = "whsec_test_vector_nexiq"
		header = "t=1790000000,v1=ceab7887416254829c669a744d0372d96765fb8014927f07e624f991d1b9ccc7"
		body   = `{"id":"evt_1","object":"event","type":"customer.subscription.updated","mode":"test",` +
			`"created":"2026-09-21T08:53:20Z","data":{"object":"subscription","id":"sub_1","customerId":"cus_1","status":"active"}}`
	)
	c := New("sk_test_abc", "")
	at := time.Unix(1790000000, 0)
	if err := c.VerifyWebhook([]byte(body), header, secret, at.Add(10*time.Second)); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if err := c.VerifyWebhook([]byte(body), header, secret, at.Add(301*time.Second)); !errors.Is(err, billing.ErrBadSignature) {
		t.Fatalf("stale: %v", err)
	}
	if err := c.VerifyWebhook([]byte(strings.Replace(body, "active", "canceled", 1)), header, secret, at); err == nil {
		t.Fatal("a tampered body verified")
	}
	if err := c.VerifyWebhook([]byte(body), header, "whsec_other", at); err == nil {
		t.Fatal("another endpoint's secret verified")
	}
	e, err := c.ParseEvent([]byte(body))
	if err != nil || e.ID != "evt_1" || e.Type != "customer.subscription.updated" || e.Livemode ||
		!e.Created.Equal(time.Date(2026, 9, 21, 8, 53, 20, 0, time.UTC)) {
		t.Fatalf("event %+v %v", e, err)
	}
	if id, checkout := e.SubscriptionOf(); id != "sub_1" || checkout {
		t.Fatalf("subject %q %v", id, checkout)
	}
}

func TestEventsNameTheirSubscription(t *testing.T) {
	for _, tc := range []struct {
		body, want string
	}{
		{`{"id":"evt_1","object":"event","type":"invoice.payment_failed","mode":"live","created":"2026-10-01T00:00:00Z",
			"data":{"object":"invoice","id":"in_1","subscriptionId":"sub_7"}}`, "sub_7"},
		{`{"id":"evt_2","object":"event","type":"customer.subscription.deleted","mode":"live","created":"2026-10-01T00:00:00Z",
			"data":{"object":"subscription","id":"sub_8"}}`, "sub_8"},
		{`{"id":"evt_3","object":"event","type":"card.saved","mode":"live","created":"2026-10-01T00:00:00Z",
			"data":{"object":"card","id":"card_1","customerEmail":"ada@cafe.test"}}`, ""},
	} {
		e, err := ParseEvent([]byte(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if id, _ := e.SubscriptionOf(); id != tc.want || !e.Livemode {
			t.Errorf("%s: subject %q live %v", e.Type, id, e.Livemode)
		}
	}
	if _, err := ParseEvent([]byte(`{"id":"x","object":"payment"}`)); err == nil {
		t.Fatal("a payment parsed as an event")
	}
}

func TestPricesInvoicesAndTheEventLog(t *testing.T) {
	c, f := newFake(t)
	ctx := context.Background()
	f.on("POST /v1/prices", reply{status: 200, body: `{"object":"price","id":"price_lk1","currency":"LKR"}`})
	id, err := c.CreatePrice(ctx, billing.PriceSpec{Key: "price-standard-1", ProductName: "Standard", UnitAmountCents: 450000, Interval: "month"})
	if err != nil || id != "price_lk1" {
		t.Fatalf("price %q %v", id, err)
	}
	p := f.seen[0]
	product, _ := p.Body["product"].(map[string]any)
	if p.Key != "price-standard-1" || product["name"] != "Standard" || p.Body["unitAmountCents"] != 450000.0 ||
		p.Body["interval"] != "month" {
		t.Fatalf("price request %+v", p)
	}

	f.on("POST /v1/subscriptions/sub_1", reply{status: 200, body: `{"id":"sub_1"}`})
	if err := c.ChangePrice(ctx, "sub_1", "price_lk2"); err != nil {
		t.Fatal(err)
	}
	if b := f.seen[1].Body; b["priceId"] != "price_lk2" || b["prorationBehavior"] != "none" {
		t.Fatalf("change %+v", b)
	}

	f.on("GET /v1/invoices", reply{status: 200, body: `{"object":"list","data":[{"id":"in_1","number":"NX-0001","status":"paid",
		"totalCents":450000,"periodStart":"2026-10-01T00:00:00Z","periodEnd":"2026-11-01T00:00:00Z",
		"createdAt":"2026-10-01T00:00:05Z","hostedInvoiceUrl":"https://payments.lk/i/in_1"}],"hasMore":false,"nextCursor":null}`})
	invoices, err := c.Invoices(ctx, "cus_1", 10)
	if err != nil || len(invoices) != 1 || invoices[0].Number != "NX-0001" || invoices[0].TotalCents != 450000 ||
		invoices[0].URL != "https://payments.lk/i/in_1" || invoices[0].Currency != "lkr" || invoices[0].PeriodEnd == nil {
		t.Fatalf("invoices %+v %v", invoices, err)
	}
	if q := f.seen[2].Query; !strings.Contains(q, "customerId=cus_1") || !strings.Contains(q, "limit=10") {
		t.Fatalf("invoice query %q", q)
	}

	// Newest first over two pages; returned oldest first.
	f.on("GET /v1/events",
		reply{status: 200, body: `{"object":"list","data":[{"id":"evt_4"},{"id":"evt_3"}],"hasMore":true,"nextCursor":"c2"}`},
		reply{status: 200, body: `{"object":"list","data":[{"id":"evt_2"}],"hasMore":false,"nextCursor":null}`})
	events, err := c.EventsSince(ctx, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(events) != 3 || !strings.Contains(string(events[0]), "evt_2") || !strings.Contains(string(events[2]), "evt_4") {
		t.Fatalf("events %q %v", events, err)
	}
	if q := f.seen[4].Query; !strings.Contains(q, "cursor=c2") || !strings.Contains(q, "since=2026-10-01T00%3A00%3A00Z") {
		t.Fatalf("second page %q", q)
	}
}
