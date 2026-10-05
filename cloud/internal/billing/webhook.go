package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// WebhookTolerance is how old a signed webhook may be: older ones are
// refused as replays.
const WebhookTolerance = 5 * time.Minute

// ErrBadSignature: the webhook was not signed with the endpoint's secret,
// or is too old.
var ErrBadSignature = errors.New("billing: bad webhook signature")

// VerifySignature checks a Stripe-Signature header ("t=…,v1=…[,v1=…]")
// over payload with the endpoint's secret, at now.
func VerifySignature(payload []byte, header, secret string, now time.Time) error {
	if secret == "" {
		return ErrBadSignature
	}
	var ts int64
	var sigs [][]byte
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch k {
		case "t":
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return ErrBadSignature
			}
			ts = n
		case "v1":
			if b, err := hex.DecodeString(v); err == nil {
				sigs = append(sigs, b)
			}
		}
	}
	if ts == 0 || len(sigs) == 0 {
		return ErrBadSignature
	}
	if age := now.Sub(time.Unix(ts, 0)); age > WebhookTolerance || age < -WebhookTolerance {
		return fmt.Errorf("%w: signed %s ago", ErrBadSignature, age.Round(time.Second))
	}
	want := Sign(payload, secret, ts)
	for _, s := range sigs {
		if hmac.Equal(s, want) {
			return nil
		}
	}
	return ErrBadSignature
}

// Sign is the v1 signature of payload at unix time ts.
func Sign(payload []byte, secret string, ts int64) []byte {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(ts, 10)))
	m.Write([]byte("."))
	m.Write(payload)
	return m.Sum(nil)
}

// SignatureHeader is the Stripe-Signature header for payload, as Stripe
// sends it (for tests and the fake).
func SignatureHeader(payload []byte, secret string, at time.Time) string {
	ts := at.Unix()
	return fmt.Sprintf("t=%d,v1=%s", ts, hex.EncodeToString(Sign(payload, secret, ts)))
}

// Event is a provider's webhook event.
type Event struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Created  time.Time `json:"-"`
	Livemode bool      `json:"livemode"`
	// Object is data.object, the object a Stripe event is about.
	Object json.RawMessage `json:"-"`
	// Subscription and Checkout are what a provider's parser found the
	// event to be about, when it knows (payments.lk); otherwise
	// SubscriptionOf reads Object as Stripe's.
	Subscription string `json:"-"`
	Checkout     bool   `json:"-"`
}

// ParseEvent reads a webhook payload.
func ParseEvent(payload []byte) (*Event, error) {
	var raw struct {
		ID       string `json:"id"`
		Object   string `json:"object"`
		Type     string `json:"type"`
		Created  int64  `json:"created"`
		Livemode bool   `json:"livemode"`
		Data     struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, fmt.Errorf("billing: event: %w", err)
	}
	if raw.Object != "event" || raw.ID == "" || raw.Type == "" {
		return nil, errors.New("billing: not a Stripe event")
	}
	return &Event{
		ID: raw.ID, Type: raw.Type, Created: time.Unix(raw.Created, 0).UTC(), Livemode: raw.Livemode,
		Object: raw.Data.Object,
	}, nil
}

// SubscriptionOf names the subscription an event is about, whatever kind
// of object it carries; "" for events about none. For a completed checkout
// it is the session's id instead, with checkout true: the subscription is
// looked up from the session.
func (e *Event) SubscriptionOf() (id string, checkout bool) {
	if e.Subscription != "" {
		return e.Subscription, e.Checkout
	}
	var o struct {
		ID           string          `json:"id"`
		Object       string          `json:"object"`
		Subscription json.RawMessage `json:"subscription"`
		Parent       struct {
			SubscriptionDetails struct {
				Subscription json.RawMessage `json:"subscription"`
			} `json:"subscription_details"`
		} `json:"parent"`
	}
	if json.Unmarshal(e.Object, &o) != nil {
		return "", false
	}
	switch o.Object {
	case "subscription":
		return o.ID, false
	case "checkout.session":
		return o.ID, true
	case "invoice":
		if id := objectID(o.Subscription); id != "" {
			return id, false
		}
		// Since 2025-03-31 an invoice names its subscription under parent.
		return objectID(o.Parent.SubscriptionDetails.Subscription), false
	}
	return "", false
}
