// Package link keeps the device's socket to the cloud (protocol v1): dial
// /v1/connect with the nexiq.v1 subprotocol, sign the challenge, and hand
// every frame after welcome to the agent. It reconnects on its own, with
// jittered exponential backoff so a fleet never comes back in lockstep,
// after the delay a restarting replica asks for (goaway), and only rarely
// once the cloud has said the unit is retired or too old.
package link

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used -- backoff jitter, not a secret
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/nexiq/signage/protocol/devicewire"
)

// Signer is the device's identity.
type Signer interface {
	ID() string
	PublicBase64() string
	SignHello(nonce []byte, host string) ([]byte, error)
}

// Handler is the agent: it fills hello, and hears everything after it.
type Handler interface {
	// Hello returns hello's fields that change (versions, progress, a claim
	// intent); the link sets the id, key, signature and boot id.
	Hello() devicewire.Hello
	// Welcomed is called once per session, before any other frame.
	Welcomed(w devicewire.Welcome)
	// Handle is called for each later frame the link doesn't act on itself,
	// on the read loop: it must not block.
	Handle(env devicewire.Envelope)
	// Down is called when a welcomed session ends.
	Down(err error)
}

// Options configure a Link.
type Options struct {
	// URL is wss://host/v1/connect. ws:// only with AllowInsecure (a
	// development cloud on the same machine).
	URL           string
	AllowInsecure bool
	Signer        Signer
	Handler       Handler
	BootID        string
	UserAgent     string
	Log           *slog.Logger

	// Reconnect delays: MinBackoff doubling to MaxBackoff between failures;
	// LongWait after the cloud refused the unit (retired, or a protocol it
	// no longer serves). Zero means 1 s, 5 min and 1 h.
	MinBackoff, MaxBackoff, LongWait time.Duration
}

// Errors a session ends with.
var (
	ErrOffline = errors.New("link: not connected")
	// ErrRetired: the cloud closed with 4403.
	ErrRetired = errors.New("link: the cloud says this unit is retired")
	// ErrUpgradeRequired: the cloud no longer speaks this protocol.
	ErrUpgradeRequired = errors.New("link: the cloud requires a newer protocol")
	// ErrAuth: the cloud could not verify this device (4401).
	ErrAuth = errors.New("link: the cloud refused the device's identity")
)

// GoawayError is a replica going away, asking for a reconnect after After.
type GoawayError struct{ After time.Duration }

func (e *GoawayError) Error() string { return fmt.Sprintf("link: goaway, reconnect in %s", e.After) }

// CloseError is the cloud ending the socket with a code.
type CloseError struct {
	Code   int
	Reason string
}

func (e *CloseError) Error() string { return fmt.Sprintf("link: closed %d %s", e.Code, e.Reason) }

const writeWait = 10 * time.Second

// Link is the device's connection to the cloud.
type Link struct {
	o    Options
	u    *url.URL
	base string
	dial websocket.Dialer

	kick chan struct{}

	mu     sync.Mutex
	conn   *websocket.Conn
	online bool
	token  devicewire.AccessToken
	wmu    sync.Mutex
}

// New checks o and returns a Link.
func New(o Options) (*Link, error) {
	u, err := url.Parse(o.URL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("link: %q is not a cloud URL", o.URL)
	}
	base := "https://" + u.Host
	switch u.Scheme {
	case "wss":
	case "ws":
		if !o.AllowInsecure {
			return nil, errors.New("link: refusing an unencrypted cloud URL (ws://); set NEXIQ_ALLOW_INSECURE=1 for local development")
		}
		base = "http://" + u.Host
	default:
		return nil, fmt.Errorf("link: %q is not a ws(s) URL", o.URL)
	}
	if o.Signer == nil || o.Handler == nil {
		return nil, errors.New("link: a signer and a handler are required")
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	o.Log = o.Log.With("component", "link")
	if o.MinBackoff <= 0 {
		o.MinBackoff = time.Second
	}
	if o.MaxBackoff <= 0 {
		o.MaxBackoff = 5 * time.Minute
	}
	if o.LongWait <= 0 {
		o.LongWait = time.Hour
	}
	if o.UserAgent == "" {
		o.UserAgent = "nexiqd"
	}
	return &Link{
		o: o, u: u, base: base, kick: make(chan struct{}, 1),
		dial: websocket.Dialer{
			Proxy: http.ProxyFromEnvironment, HandshakeTimeout: 15 * time.Second,
			Subprotocols: []string{devicewire.Subprotocol},
		},
	}, nil
}

// BaseURL is the cloud's HTTPS origin, for the device endpoints.
func (l *Link) BaseURL() string { return l.base }

// Online reports whether a welcomed session is up.
func (l *Link) Online() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.online
}

// Token is the current access token, or "" when there is none or it expired.
func (l *Link) Token() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.token.Token == "" || !time.Now().Before(l.token.ExpiresAt) {
		return ""
	}
	return l.token.Token
}

// Kick makes a link waiting to reconnect try now.
func (l *Link) Kick() {
	select {
	case l.kick <- struct{}{}:
	default:
	}
}

// Reconnect ends the current session (if any) and dials again at once: a
// new claim intent goes out in the next hello.
func (l *Link) Reconnect() {
	l.mu.Lock()
	conn := l.conn
	l.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	l.Kick()
}

// Send writes a frame. It is safe from any goroutine.
func (l *Link) Send(typ string, payload any) error { return l.Reply("", typ, payload) }

// Reply writes a frame answering the frame with id re.
func (l *Link) Reply(re, typ string, payload any) error {
	env, err := devicewire.NewEnvelope(re, typ, payload)
	if err != nil {
		return err
	}
	return l.SendEnvelope(env)
}

// SendEnvelope writes a frame whose ID the caller uses to correlate a reply.
func (l *Link) SendEnvelope(env devicewire.Envelope) error {
	l.mu.Lock()
	conn, online := l.conn, l.online
	l.mu.Unlock()
	if conn == nil || !online {
		return ErrOffline
	}
	body, err := json.Marshal(env)
	if err != nil {
		return err
	}
	return l.write(conn, body)
}

func (l *Link) write(conn *websocket.Conn, body []byte) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	if err := conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
		return err
	}
	return conn.WriteMessage(websocket.TextMessage, body)
}

// Run keeps the device connected until ctx ends.
func (l *Link) Run(ctx context.Context) {
	backoff := l.o.MinBackoff
	for ctx.Err() == nil {
		started := time.Now()
		welcomed, err := l.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if welcomed && time.Since(started) > time.Minute {
			backoff = l.o.MinBackoff
		}
		wait := backoff/2 + rand.N(backoff/2+1) //nolint:gosec // G404: jitter, not a secret
		var ga *GoawayError
		switch {
		case errors.As(err, &ga):
			// A planned restart: come back when asked, not later.
			wait, backoff = min(ga.After, l.o.MaxBackoff), l.o.MinBackoff
		case errors.Is(err, ErrRetired), errors.Is(err, ErrUpgradeRequired):
			wait = l.o.LongWait
		default:
			backoff = min(backoff*2, l.o.MaxBackoff)
		}
		l.o.Log.Info("reconnecting", "in", wait.Round(time.Millisecond), "err", err)
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-l.kick:
			t.Stop()
		case <-t.C:
		}
	}
}

// session dials, completes the handshake and reads until the socket ends.
func (l *Link) session(ctx context.Context) (welcomed bool, err error) {
	hdr := http.Header{}
	hdr.Set("User-Agent", l.o.UserAgent)
	conn, resp, err := l.dial.DialContext(ctx, l.u.String(), hdr)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUpgradeRequired {
			return false, ErrUpgradeRequired
		}
		if resp != nil {
			return false, fmt.Errorf("link: dial: HTTP %d: %w", resp.StatusCode, err)
		}
		return false, fmt.Errorf("link: dial: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if conn.Subprotocol() != devicewire.Subprotocol {
		return false, ErrUpgradeRequired
	}
	conn.SetReadLimit(devicewire.MaxMessage)

	// Close the socket when ctx ends so the blocking read returns.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.WriteControl(websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseGoingAway, "shutting down"), time.Now().Add(time.Second))
			_ = conn.Close()
		case <-stop:
		}
	}()

	l.mu.Lock()
	l.conn = conn
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.conn, l.online = nil, false
		l.mu.Unlock()
	}()

	w, err := l.handshake(conn)
	if err != nil {
		return false, err
	}
	l.mu.Lock()
	l.online, l.token = true, w.AccessToken
	l.mu.Unlock()
	l.o.Log.Info("connected", "state", w.State)
	l.o.Handler.Welcomed(w)
	err = l.read(conn)
	l.mu.Lock()
	l.online = false
	l.mu.Unlock()
	l.o.Handler.Down(err)
	return true, err
}

func (l *Link) handshake(conn *websocket.Conn) (devicewire.Welcome, error) {
	var w devicewire.Welcome
	_ = conn.SetReadDeadline(time.Now().Add(devicewire.AuthTimeout))
	env, err := l.next(conn)
	if err != nil {
		return w, err
	}
	if env.Type != devicewire.TypeChallenge {
		return w, fmt.Errorf("link: expected a challenge, got %s", env.Type)
	}
	var ch devicewire.Challenge
	if err := env.Into(&ch); err != nil {
		return w, err
	}
	nonce, err := base64.RawURLEncoding.DecodeString(ch.Nonce)
	if err != nil || len(nonce) < 16 {
		return w, errors.New("link: a challenge without a usable nonce")
	}
	hello := l.o.Handler.Hello()
	hello.DeviceID, hello.PublicKey, hello.BootID = l.o.Signer.ID(), l.o.Signer.PublicBase64(), l.o.BootID
	hello.Versions.Proto = devicewire.Version
	if hello.Capabilities == nil {
		hello.Capabilities = []string{}
	}
	sig, err := l.o.Signer.SignHello(nonce, strings.ToLower(l.u.Host))
	if err != nil {
		return w, err
	}
	hello.Sig = base64.StdEncoding.EncodeToString(sig)
	body, err := devicewire.EncodeReply(env.ID, devicewire.TypeHello, hello)
	if err != nil {
		return w, err
	}
	if err := l.write(conn, body); err != nil {
		return w, err
	}
	if env, err = l.next(conn); err != nil {
		return w, err
	}
	if env.Type != devicewire.TypeWelcome {
		return w, fmt.Errorf("link: expected welcome, got %s", env.Type)
	}
	if err := env.Into(&w); err != nil {
		return w, err
	}
	return w, nil
}

// read handles frames until the socket ends.
func (l *Link) read(conn *websocket.Conn) error {
	alive := func() { _ = conn.SetReadDeadline(time.Now().Add(devicewire.PongWait)) }
	alive()
	conn.SetPingHandler(func(data string) error {
		alive()
		err := conn.WriteControl(websocket.PongMessage, []byte(data), time.Now().Add(writeWait))
		if errors.Is(err, websocket.ErrCloseSent) {
			return nil
		}
		return err
	})
	for {
		env, err := l.next(conn)
		if err != nil {
			return err
		}
		alive()
		switch env.Type {
		case devicewire.TypeGoaway:
			var g devicewire.Goaway
			_ = env.Into(&g)
			return &GoawayError{After: max(time.Duration(g.ReconnectAfterMS)*time.Millisecond, 0)}
		case devicewire.TypeAccessToken:
			var t devicewire.AccessToken
			if env.Into(&t) == nil && t.Token != "" {
				l.mu.Lock()
				l.token = t
				l.mu.Unlock()
			}
		default:
			l.o.Handler.Handle(env)
		}
	}
}

// next reads one frame, mapping the cloud's close codes to errors.
func (l *Link) next(conn *websocket.Conn) (devicewire.Envelope, error) {
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			var ce *websocket.CloseError
			if errors.As(err, &ce) {
				switch ce.Code {
				case devicewire.CloseRetired:
					return devicewire.Envelope{}, ErrRetired
				case devicewire.CloseUpgradeRequired:
					return devicewire.Envelope{}, ErrUpgradeRequired
				case devicewire.CloseAuth:
					return devicewire.Envelope{}, ErrAuth
				}
				return devicewire.Envelope{}, &CloseError{Code: ce.Code, Reason: ce.Text}
			}
			return devicewire.Envelope{}, err
		}
		env, err := devicewire.Decode(data)
		if err != nil {
			l.o.Log.Warn("ignoring an undecodable frame", "err", err)
			continue
		}
		return env, nil
	}
}
