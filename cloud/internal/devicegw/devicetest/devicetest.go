// Package devicetest is a device for tests: it holds a P-256 key, speaks
// the v1 handshake, and checks every frame it sends and receives against
// the protocol's schemas.
package devicetest

import (
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nexiq/signage/protocol/devicewire"
	"github.com/nexiq/signage/protocol/devicewire/wiretest"
)

// Device is one simulated screen. Its identity survives reconnects.
type Device struct {
	t      testing.TB
	Key    *ecdsa.PrivateKey
	SPKI   []byte
	ID     string
	BootID string

	mu      sync.Mutex
	conn    *websocket.Conn
	frames  chan devicewire.Envelope
	ended   chan error
	Welcome devicewire.Welcome
}

// New makes a device with a fresh key.
func New(t testing.TB) *Device {
	t.Helper()
	key, err := devicewire.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	spki, err := devicewire.PublicDER(key)
	if err != nil {
		t.Fatal(err)
	}
	return &Device{t: t, Key: key, SPKI: spki, ID: devicewire.DeviceID(spki), BootID: "boot-" + devicewire.NewULID()}
}

// URL turns an httptest server URL into the device endpoint.
func URL(serverURL string) string {
	return "ws" + strings.TrimPrefix(serverURL, "http") + "/v1/connect"
}

// Hello is what the device says unless a test changes it.
func (d *Device) Hello() devicewire.Hello {
	return devicewire.Hello{
		DeviceID: d.ID, PublicKey: base64.StdEncoding.EncodeToString(d.SPKI), BootID: d.BootID,
		Board: "rpi4_64", Versions: devicewire.Versions{Daemon: "test", Proto: devicewire.Version},
		Capabilities: []string{}, Timezone: "Europe/London",
	}
}

// Refused is a handshake the cloud ended: an HTTP status before the
// upgrade, or a close code after it.
type Refused struct {
	Status int
	Close  int
}

func (r *Refused) Error() string {
	return fmt.Sprintf("refused: status %d, close %d", r.Status, r.Close)
}

// Connect dials endpoint and completes the handshake; edit changes hello
// before it is signed and sent. It returns *Refused when the cloud says no.
func (d *Device) Connect(endpoint string, edit func(*devicewire.Hello)) error {
	d.t.Helper()
	dialer := websocket.Dialer{Subprotocols: []string{devicewire.Subprotocol}, HandshakeTimeout: 5 * time.Second}
	conn, resp, err := dialer.Dial(endpoint, nil)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			return &Refused{Status: resp.StatusCode}
		}
		return err
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, data, err := conn.ReadMessage()
	if err != nil {
		_ = conn.Close()
		return closed(err)
	}
	wiretest.Frame(d.t, data)
	env, err := devicewire.Decode(data)
	if err != nil || env.Type != devicewire.TypeChallenge {
		_ = conn.Close()
		return fmt.Errorf("devicetest: expected a challenge, got %s", data)
	}
	var ch devicewire.Challenge
	if err := env.Into(&ch); err != nil {
		return err
	}
	nonce, err := base64.RawURLEncoding.DecodeString(ch.Nonce)
	if err != nil {
		return err
	}
	hello := d.Hello()
	if edit != nil {
		edit(&hello)
	}
	u, _ := url.Parse(endpoint)
	sig, err := devicewire.SignHello(d.Key, nonce, hello.DeviceID, u.Host)
	if err != nil {
		return err
	}
	if hello.Sig == "" {
		hello.Sig = base64.StdEncoding.EncodeToString(sig)
	}
	if err := d.write(conn, devicewire.TypeHello, hello, false); err != nil {
		return err
	}
	_, data, err = conn.ReadMessage()
	if err != nil {
		_ = conn.Close()
		return closed(err)
	}
	wiretest.Frame(d.t, data)
	env, err = devicewire.Decode(data)
	if err != nil || env.Type != devicewire.TypeWelcome {
		_ = conn.Close()
		return fmt.Errorf("devicetest: expected welcome, got %s", data)
	}
	var w devicewire.Welcome
	if err := env.Into(&w); err != nil {
		return err
	}
	_ = conn.SetReadDeadline(time.Time{})

	d.mu.Lock()
	d.conn, d.Welcome = conn, w
	d.frames, d.ended = make(chan devicewire.Envelope, 256), make(chan error, 1)
	frames, ended := d.frames, d.ended
	d.mu.Unlock()
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				ended <- closed(err)
				close(frames)
				return
			}
			if verr := wiretest.Check("envelope", data); verr != nil {
				d.t.Errorf("the cloud sent a frame that breaks the protocol: %v\n%s", verr, data)
				continue
			}
			env, err := devicewire.Decode(data)
			if err != nil {
				d.t.Errorf("undecodable frame: %v", err)
				continue
			}
			frames <- env
		}
	}()
	d.t.Cleanup(d.Close)
	return nil
}

func closed(err error) error {
	var ce *websocket.CloseError
	if errors.As(err, &ce) {
		return &Refused{Close: ce.Code}
	}
	return err
}

// MustConnect connects or fails the test.
func (d *Device) MustConnect(endpoint string) *Device {
	d.t.Helper()
	if err := d.Connect(endpoint, nil); err != nil {
		d.t.Fatalf("connect %s: %v", d.ID, err)
	}
	return d
}

func (d *Device) write(conn *websocket.Conn, typ string, payload any, check bool) error {
	body, err := devicewire.Encode(typ, payload)
	if err != nil {
		return err
	}
	if check {
		wiretest.Frame(d.t, body)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return conn.WriteMessage(websocket.TextMessage, body)
}

// Send sends a message, failing the test if it breaks the protocol.
func (d *Device) Send(typ string, payload any) {
	d.t.Helper()
	d.mu.Lock()
	conn := d.conn
	d.mu.Unlock()
	if err := d.write(conn, typ, payload, true); err != nil {
		d.t.Fatalf("send %s: %v", typ, err)
	}
}

// SendRaw sends bytes as they are (for malformed-frame tests).
func (d *Device) SendRaw(data []byte) {
	d.t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if err := d.conn.WriteMessage(websocket.TextMessage, data); err != nil {
		d.t.Fatal(err)
	}
}

// Next waits for the next frame of one of types (any when none given),
// skipping others.
func (d *Device) Next(types ...string) devicewire.Envelope {
	d.t.Helper()
	d.mu.Lock()
	frames := d.frames
	d.mu.Unlock()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case env, ok := <-frames:
			if !ok {
				d.t.Fatalf("%s: the socket closed waiting for %v", d.ID, types)
			}
			if len(types) == 0 || contains(types, env.Type) {
				return env
			}
		case <-deadline:
			d.t.Fatalf("%s: no %v within 5s", d.ID, types)
		}
	}
}

// Expect waits for a frame of typ and decodes its payload into dst.
func (d *Device) Expect(typ string, dst any) devicewire.Envelope {
	d.t.Helper()
	env := d.Next(typ)
	if dst != nil {
		if err := env.Into(dst); err != nil {
			d.t.Fatal(err)
		}
	}
	return env
}

// Ended waits for the socket to end and returns how (a *Refused with the
// close code, usually).
func (d *Device) Ended() error {
	d.t.Helper()
	d.mu.Lock()
	ended, frames := d.ended, d.frames
	d.mu.Unlock()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case err := <-ended:
			return err
		case <-frames:
		case <-timeout:
			d.t.Fatalf("%s: the socket did not end", d.ID)
			return nil
		}
	}
}

// Close hangs up.
func (d *Device) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn != nil {
		_ = d.conn.Close()
	}
}

// Manifest fetches the device's manifest over HTTPS the way a screen does.
func (d *Device) Manifest(baseURL, etag string) (*http.Response, *devicewire.Manifest) {
	d.t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, baseURL+"/v1/device/manifest", nil)
	if err != nil {
		d.t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+d.Welcome.AccessToken.Token)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		d.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return resp, nil
	}
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		d.t.Fatal(err)
	}
	wiretest.Manifest(d.t, raw)
	var m devicewire.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		d.t.Fatal(err)
	}
	return resp, &m
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
