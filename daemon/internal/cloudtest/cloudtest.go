// Package cloudtest is a cloud for the daemon's tests: it speaks the v1
// handshake, verifies the device's signature, checks every frame the device
// sends against the protocol's schemas, and serves a manifest.
package cloudtest

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nexiq/signage/protocol/devicewire"
	"github.com/nexiq/signage/protocol/devicewire/wiretest"
)

// Cloud is a fake cloud.
type Cloud struct {
	t      testing.TB
	Server *httptest.Server

	// Welcome builds the welcome for a verified hello; it may return a close
	// code instead (4403, 4401, …). The default welcomes an unclaimed device.
	Welcome  func(h devicewire.Hello) (devicewire.Welcome, int)
	mu       sync.Mutex
	sessions chan *Session
	hellos   []devicewire.Hello
	manifest []byte
	etag     string
	fetches  int
	token    string
	refuse   int
	bundles  map[string][]byte
	rescue   *devicewire.OtaOffer
}

// Session is one device socket.
type Session struct {
	t      testing.TB
	conn   *websocket.Conn
	Hello  devicewire.Hello
	frames chan devicewire.Envelope
	ended  chan struct{}
	wmu    sync.Mutex
}

// New starts a cloud; it stops when the test ends.
func New(t testing.TB) *Cloud {
	c := &Cloud{t: t, sessions: make(chan *Session, 16), token: "tok-" + devicewire.NewULID()}
	c.Welcome = func(devicewire.Hello) (devicewire.Welcome, int) {
		return devicewire.Welcome{State: devicewire.StateUnclaimed, DeviceName: "Screen", Config: devicewire.DeviceConfig{MetricsIntervalS: 60, Pop: true}}, 0
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/connect", c.connect)
	mux.HandleFunc("/v1/device/recovery/offer", c.serveRescue)
	mux.HandleFunc("/v1/device/manifest", c.serveManifest)
	mux.HandleFunc("/v1/device/ota/{offer}/bundle", c.serveBundle)
	c.Server = httptest.NewServer(mux)
	t.Cleanup(c.Server.Close)
	return c
}

func (c *Cloud) SetRescueOffer(offer devicewire.OtaOffer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rescue = &offer
}

func (c *Cloud) serveRescue(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+c.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rescue == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_ = json.NewEncoder(w).Encode(c.rescue)
}

// SetBundle serves body as the bundle of offer.
func (c *Cloud) SetBundle(offer string, body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.bundles == nil {
		c.bundles = map[string][]byte{}
	}
	c.bundles[offer] = body
}

// serveBundle answers the bundle endpoint, with Range, for the access token.
func (c *Cloud) serveBundle(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+c.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	c.mu.Lock()
	body, ok := c.bundles[r.PathValue("offer")]
	c.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	http.ServeContent(w, r, "bundle.raucb", time.Time{}, bytes.NewReader(body))
}

// URL is the device endpoint (ws://).
func (c *Cloud) URL() string {
	return "ws" + strings.TrimPrefix(c.Server.URL, "http") + "/v1/connect"
}

// Token is the access token welcomes carry.
func (c *Cloud) Token() string { return c.token }

// Hellos returns every verified hello so far.
func (c *Cloud) Hellos() []devicewire.Hello {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]devicewire.Hello(nil), c.hellos...)
}

// SetManifest serves m (its etag computed) from now on.
func (c *Cloud) SetManifest(m *devicewire.Manifest) {
	c.t.Helper()
	etag, err := m.ContentETag()
	if err != nil {
		c.t.Fatal(err)
	}
	m.ETag = etag
	if m.GeneratedAt.IsZero() {
		m.GeneratedAt = time.Now().UTC().Truncate(time.Millisecond)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		c.t.Fatal(err)
	}
	wiretest.Manifest(c.t, raw)
	c.mu.Lock()
	c.manifest, c.etag = raw, etag
	c.mu.Unlock()
}

// Fetches is how many manifest requests were answered 200.
func (c *Cloud) Fetches() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fetches
}

// Next waits for the next welcomed session.
func (c *Cloud) Next() *Session {
	c.t.Helper()
	select {
	case s := <-c.sessions:
		return s
	case <-time.After(10 * time.Second):
		c.t.Fatal("cloudtest: no device connected within 10s")
		return nil
	}
}

// NoSession fails the test if a session arrives within d.
func (c *Cloud) NoSession(d time.Duration) {
	c.t.Helper()
	select {
	case <-c.sessions:
		c.t.Fatal("cloudtest: a device connected when it should have waited")
	case <-time.After(d):
	}
}

// RefuseUpgrade makes upgrades fail with status (0 to accept them again).
func (c *Cloud) RefuseUpgrade(status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.refuse = status
}

func (c *Cloud) connect(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	refuse := c.refuse
	c.mu.Unlock()
	if refuse != 0 {
		http.Error(w, "refused", refuse)
		return
	}
	up := websocket.Upgrader{
		Subprotocols: []string{devicewire.Subprotocol},
		// Devices send no Origin; anything with one is a browser.
		CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" },
	}
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	nonce := make([]byte, 32)
	_, _ = rand.Read(nonce)
	s := &Session{t: c.t, conn: conn, frames: make(chan devicewire.Envelope, 256), ended: make(chan struct{})}
	s.send("", devicewire.TypeChallenge, devicewire.Challenge{Nonce: base64.RawURLEncoding.EncodeToString(nonce), ServerTime: time.Now().UTC()})
	_ = conn.SetReadDeadline(time.Now().Add(devicewire.AuthTimeout))
	_, data, err := conn.ReadMessage()
	if err != nil {
		_ = conn.Close()
		return
	}
	if verr := wiretest.Check("envelope", data); verr != nil {
		c.t.Errorf("the device's hello breaks the protocol: %v\n%s", verr, data)
	}
	env, err := devicewire.Decode(data)
	if err != nil || env.Type != devicewire.TypeHello {
		c.t.Errorf("cloudtest: expected hello, got %s", data)
		_ = conn.Close()
		return
	}
	var h devicewire.Hello
	_ = env.Into(&h)
	spki, _ := base64.StdEncoding.DecodeString(h.PublicKey)
	sig, _ := base64.StdEncoding.DecodeString(h.Sig)
	if err := devicewire.VerifyHello(spki, nonce, h.DeviceID, strings.ToLower(r.Host), sig); err != nil {
		c.t.Errorf("cloudtest: hello does not verify: %v", err)
		s.close(devicewire.CloseAuth, "bad signature")
		return
	}
	c.mu.Lock()
	c.hellos = append(c.hellos, h)
	c.mu.Unlock()
	welcome, code := c.Welcome(h)
	if code != 0 {
		s.close(code, "refused")
		return
	}
	if welcome.AccessToken.Token == "" {
		welcome.AccessToken = devicewire.AccessToken{Token: c.token, ExpiresAt: time.Now().Add(time.Hour).UTC().Truncate(time.Millisecond)}
	}
	_ = conn.SetReadDeadline(time.Time{})
	s.Hello = h
	s.send("", devicewire.TypeWelcome, welcome)
	go s.read()
	c.sessions <- s
}

func (c *Cloud) serveManifest(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+c.token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	c.mu.Lock()
	raw, etag := c.manifest, c.etag
	c.mu.Unlock()
	if raw == nil {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	c.mu.Lock()
	c.fetches++
	c.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func (s *Session) read() {
	defer close(s.ended)
	defer close(s.frames)
	for {
		_, data, err := s.conn.ReadMessage()
		if err != nil {
			return
		}
		if verr := wiretest.Check("envelope", data); verr != nil {
			s.t.Errorf("the device sent a frame that breaks the protocol: %v\n%s", verr, data)
			continue
		}
		env, err := devicewire.Decode(data)
		if err != nil {
			s.t.Errorf("cloudtest: %v", err)
			continue
		}
		s.frames <- env
	}
}

func (s *Session) send(re, typ string, payload any) {
	body, err := devicewire.EncodeReply(re, typ, payload)
	if err != nil {
		s.t.Error(err)
		return
	}
	if err := wiretest.Check("envelope", body); err != nil {
		s.t.Errorf("cloudtest sends a frame that breaks the protocol: %v\n%s", err, body)
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = s.conn.WriteMessage(websocket.TextMessage, body)
}

// Send sends the device a frame.
func (s *Session) Send(typ string, payload any) { s.send("", typ, payload) }

func (s *Session) Reply(re, typ string, payload any) { s.send(re, typ, payload) }

// Next waits for the device's next frame of one of types (any when none),
// skipping others.
func (s *Session) Next(types ...string) devicewire.Envelope {
	s.t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case env, ok := <-s.frames:
			if !ok {
				s.t.Fatalf("cloudtest: the socket closed waiting for %v", types)
			}
			if len(types) == 0 {
				return env
			}
			for _, t := range types {
				if env.Type == t {
					return env
				}
			}
		case <-deadline:
			s.t.Fatalf("cloudtest: no %v within 10s", types)
		}
	}
}

// Expect waits for a frame of typ and decodes it into dst.
func (s *Session) Expect(typ string, dst any) devicewire.Envelope {
	s.t.Helper()
	env := s.Next(typ)
	if dst != nil {
		if err := env.Into(dst); err != nil {
			s.t.Fatal(err)
		}
	}
	return env
}

// Close ends the socket with code.
func (s *Session) Close(code int, reason string) { s.close(code, reason) }

func (s *Session) close(code int, reason string) {
	s.wmu.Lock()
	_ = s.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(time.Second))
	s.wmu.Unlock()
	_ = s.conn.Close()
}

// Ended waits for the device to hang up.
func (s *Session) Ended() {
	s.t.Helper()
	select {
	case <-s.ended:
	case <-time.After(10 * time.Second):
		s.t.Fatal("cloudtest: the socket did not end")
	}
}
