package setup

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/nexiq/signage/daemon/internal/hal"
)

type backend struct {
	mu      sync.Mutex
	pin     string
	got     []Request
	busy    bool
	scanErr error
}

func (b *backend) Info() Info { return Info{DeviceID: "dev", Name: "Screen", Provision: b.Status()} }

func (b *backend) PIN() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.pin
}

func (b *backend) Networks(context.Context) ([]hal.Network, error) {
	if b.scanErr != nil {
		return nil, b.scanErr
	}
	return []hal.Network{{SSID: "Venue", Signal: 70, Security: "WPA2"}}, nil
}

func (b *backend) Provision(r Request) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.busy {
		return ErrBusy
	}
	b.got = append(b.got, r)
	return nil
}
func (b *backend) Status() Status { return Status{State: StateIdle} }

type client struct {
	t     *testing.T
	url   string
	token string
}

func (c *client) do(method, path, body string) (int, map[string]any) {
	c.t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), method, c.url+path, strings.NewReader(body))
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestSessionAndProvision(t *testing.T) {
	b := &backend{pin: "482910"}
	srv := httptest.NewServer(New(b).Handler())
	defer srv.Close()
	c := &client{t: t, url: srv.URL}

	if code, info := c.do("GET", "/v1/info", ""); code != 200 || info["device_id"] != "dev" {
		t.Fatalf("info = %d %v", code, info)
	}
	for _, path := range []string{"/v1/wifi/networks", "/v1/provision"} {
		if code, _ := c.do("GET", path, ""); code != 401 {
			t.Fatalf("%s without a session = %d", path, code)
		}
	}
	c.token = "made-up"
	if code, _ := c.do("GET", "/v1/provision", ""); code != 401 {
		t.Fatal("a made-up token was accepted")
	}
	c.token = ""
	if code, _ := c.do("POST", "/v1/session", `nope`); code != 400 {
		t.Fatal("junk session request")
	}
	code, body := c.do("POST", "/v1/session", `{"pin":"482910"}`)
	if code != 200 || body["token"] == "" {
		t.Fatalf("session = %d %v", code, body)
	}
	c.token = body["token"].(string)

	if code, body := c.do("GET", "/v1/wifi/networks", ""); code != 200 || len(body["networks"].([]any)) != 1 {
		t.Fatalf("networks = %d %v", code, body)
	}
	b.scanErr = errors.New("radio busy")
	if code, _ := c.do("GET", "/v1/wifi/networks", ""); code != 503 {
		t.Fatalf("failed scan = %d", code)
	}

	good := `{"wifi":{"ssid":"Venue","psk":"correct horse"},"claim_intent":"ci_0123456789abcdef","timezone":"Europe/London","name":"Lobby"}`
	if code, body := c.do("POST", "/v1/provision", good); code != 202 || body["state"] != StateIdle {
		t.Fatalf("provision = %d %v", code, body)
	}
	if code, _ := c.do("GET", "/v1/provision", ""); code != 200 {
		t.Fatal("status")
	}
	bad := map[string]string{
		`{"wifi":{"ssid":""}}`:                                          "invalid_ssid",
		`{"wifi":{"ssid":"` + strings.Repeat("x", 33) + `"}}`:           "invalid_ssid",
		`{"wifi":{"ssid":"a","psk":"short"}}`:                           "invalid_psk",
		`{"wifi":{"ssid":"a","psk":"` + strings.Repeat("g", 64) + `"}}`: "invalid_psk",
		`{"wifi":{"ssid":"a","psk":"tab\there!"}}`:                      "invalid_psk",
		`{"claim_intent":"short"}`:                                      "invalid_claim_intent",
		`{"claim_intent":"has spaces in it, sixteen+"}`:                 "invalid_claim_intent",
		`{"timezone":"Mars/Olympus"}`:                                   "invalid_timezone",
		`{"timezone":"Local"}`:                                          "invalid_timezone",
		`{"name":"` + strings.Repeat("n", 121) + `"}`:                   "invalid_name",
	}
	for req, want := range bad {
		if code, body := c.do("POST", "/v1/provision", req); code != 422 || body["code"] != want {
			t.Errorf("%.50s = %d %v, want %s", req, code, body["code"], want)
		}
	}
	if code, _ := c.do("POST", "/v1/provision", `{"cloud_url":"wss://evil"}`); code != 400 {
		t.Fatal("an unknown field (a cloud override) was accepted")
	}
	if code, _ := c.do("POST", "/v1/provision", `{"wifi":{"ssid":"a","psk":"`+strings.Repeat("A", 64)+`"}}`); code != 202 {
		t.Fatal("a hex PSK was refused")
	}
	b.busy = true
	if code, _ := c.do("POST", "/v1/provision", `{}`); code != 409 {
		t.Fatal("busy")
	}
	if len(b.got) != 2 || b.got[0].Wifi.SSID != "Venue" || b.got[0].ClaimIntent != "ci_0123456789abcdef" {
		t.Fatalf("backend got %+v", b.got)
	}
}

func TestPINLockout(t *testing.T) {
	b := &backend{pin: "111111"}
	s := New(b)
	now := time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	c := &client{t: t, url: srv.URL}
	for i := range FreeTries {
		if code, _ := c.do("POST", "/v1/session", `{"pin":"000000"}`); code != 401 {
			t.Fatalf("miss %d = %d", i, code)
		}
	}
	if code, _ := c.do("POST", "/v1/session", `{"pin":"111111"}`); code != 429 {
		t.Fatalf("the right PIN during a lockout = %d", code)
	}
	now = now.Add(FirstLock)
	if code, _ := c.do("POST", "/v1/session", `{"pin":"000000"}`); code != 401 {
		t.Fatal("after the lock")
	}
	now = now.Add(FirstLock) // the second lock is twice as long
	if code, _ := c.do("POST", "/v1/session", `{"pin":"111111"}`); code != 429 {
		t.Fatal("the lock did not grow")
	}
	now = now.Add(FirstLock)
	if code, _ := c.do("POST", "/v1/session", `{"pin":"111111"}`); code != 200 {
		t.Fatal("the right PIN after the lock")
	}
	s.Reset()
	b.pin = ""
	if code, _ := c.do("POST", "/v1/session", `{"pin":""}`); code != 401 {
		t.Fatal("an empty PIN opened a session")
	}
	b.pin = "222222"
	_, body := c.do("POST", "/v1/session", `{"pin":"222222"}`)
	c.token = body["token"].(string)
	now = now.Add(SessionTTL)
	if code, _ := c.do("GET", "/v1/provision", ""); code != 401 {
		t.Fatal("an expired session was accepted")
	}
}

// Routes mounted by other parts of the daemon (the OTA sideload) are behind
// the same session.
func TestMountedRoutesNeedTheSession(t *testing.T) {
	b := &backend{pin: "482910"}
	s := New(b)
	s.Mount("GET /v1/ota/status", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, map[string]any{"phase": "idle"}) })
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	c := &client{t: t, url: srv.URL}
	if code, _ := c.do("GET", "/v1/ota/status", ""); code != 401 {
		t.Fatalf("without a session: %d", code)
	}
	_, body := c.do("POST", "/v1/session", `{"pin":"482910"}`)
	c.token = body["token"].(string)
	if code, out := c.do("GET", "/v1/ota/status", ""); code != 200 || out["phase"] != "idle" {
		t.Fatalf("with a session: %d %v", code, out)
	}
}
