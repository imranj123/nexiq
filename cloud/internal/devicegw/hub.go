// Package devicegw serves the device protocol v1 (protocol/devicewire) at
// /v1/connect. Each replica holds some of the fleet's sockets; the device
// bus (internal/devicebus) routes messages to whichever replica holds a
// device's socket.
//
// A device proves who it is before anything is written about it: the
// replica sends a challenge, the device signs it with the P-256 key its id
// derives from, and only then is the device enrolled, its session recorded
// and the device welcomed.
package devicegw

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	mathrand "math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used -- jitter and load spreading, not secrets

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/blegrant"

	"github.com/gorilla/websocket"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/obs"
	"github.com/nexiq/signage/cloud/internal/storage"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

const (
	writeWait    = 10 * time.Second
	storeTimeout = 5 * time.Second
	// maxGoawayDelay bounds the extra wait a draining replica asks for.
	maxGoawayDelay = 5 * time.Second
	// commandTTL bounds how long a command sent on connect stays valid.
	commandTTL = 5 * time.Minute
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	Subprotocols:    []string{devicewire.Subprotocol},
	// Devices are not browsers: there is no Origin to check. The socket
	// proves its identity in the handshake before anything is recorded.
	CheckOrigin: func(*http.Request) bool { return true },
}

// Options configure a Hub.
type Options struct {
	Store *store.Store
	Bus   *devicebus.Bus
	// Instance names this replica in presence rows (the pod name).
	Instance string
	Log      *slog.Logger
	Metrics  prometheus.Registerer
	Tokens   *AccessTokens
	// Enroll is store.EnrollTOFU (default) or store.EnrollAllowlist.
	Enroll string
	// ClaimURL is the link a pairing QR code carries for a claim token.
	ClaimURL func(token string) string
	// Config is what devices are told in welcome.
	Config devicewire.DeviceConfig
	// Objects is the media bucket devices download from; nil answers asset
	// requests 503.
	Objects *storage.Store
	// Box opens organizations' Bluetooth beacon keys, which claimed devices
	// get in welcome; nil sends none.
	Box *auth.SecretBox
	// Claimed is told the organization of a screen that claimed itself
	// with a phone's claim intent (billing counts screens). Nil: nobody.
	Claimed func(ctx context.Context, orgID string)
}

// Hub holds this replica's device sockets.
type Hub struct {
	store   *store.Store
	bus     *devicebus.Gateway
	log     *slog.Logger
	tokens  *AccessTokens
	box     *auth.SecretBox
	enroll  string
	claim   func(string) string
	config  devicewire.DeviceConfig
	objects *storage.Store
	claimed func(ctx context.Context, orgID string)

	mu       sync.Mutex
	sessions map[string]*session
	// active counts serving sockets, so shutdown can wait for them to record
	// that they went away. closing (guarded by mu) refuses new sockets.
	active  sync.WaitGroup
	closing bool

	connected prometheus.Gauge
	connects  *prometheus.CounterVec
	clones    prometheus.Counter
	// propagation is how long a manifest change took to be applied.
	propagation prometheus.Histogram

	// handlers is the message table (see baseHandlers and Handle).
	handlers map[string]handler
}

// New returns a Hub.
func New(o Options) *Hub {
	h := &Hub{
		store: o.Store, log: o.Log, tokens: o.Tokens, enroll: o.Enroll, claim: o.ClaimURL, config: o.Config, objects: o.Objects, box: o.Box,
		claimed:  o.Claimed,
		sessions: map[string]*session{},
		connected: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "nexiq_gateway_connected_devices",
			Help: "Device sockets open on this replica.",
		}),
		connects: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "nexiq_gateway_connects_total",
			Help: "Device connection attempts by outcome.",
		}, []string{"outcome"}),
		clones: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "nexiq_device_clone_suspected_total",
			Help: "Devices newly suspected of sharing one identity (a cloned SD card).",
		}),
		propagation: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "nexiq_manifest_propagation_seconds",
			Help: "From a screen's program changing (or the screen reconnecting behind) to the screen applying it.",
			// The SLO is p95 under 30 s.
			Buckets: []float64{1, 2, 5, 10, 15, 20, 30, 45, 60, 120, 300, 900},
		}),
	}
	if h.enroll == "" {
		h.enroll = store.EnrollTOFU
	}
	if h.claim == nil {
		h.claim = func(t string) string { return "https://app.nexiq.localhost/claim?c=" + t }
	}
	if h.config.MetricsIntervalS == 0 {
		h.config = devicewire.DeviceConfig{MetricsIntervalS: 60, Pop: true}
	}
	h.handlers = h.baseHandlers()
	h.bus = o.Bus.Gateway(o.Instance, h)
	if o.Metrics != nil {
		o.Metrics.MustRegister(h.connected, h.connects, h.clones, h.propagation)
	}
	return h
}

// Reply is what a handler answers a device frame with: a message of Type
// (nothing when Type is ""), sent with re set to the frame's id.
type Reply struct {
	Type    string
	Payload any
}

// Handle adds (or replaces) the handler for a device message type.
func (h *Hub) Handle(typ string, fn func(ctx context.Context, deviceID string, env devicewire.Envelope) (Reply, error)) {
	h.handlers[typ] = func(ctx context.Context, s *session, env devicewire.Envelope) error {
		r, err := fn(ctx, s.deviceID, env)
		if err != nil || r.Type == "" {
			return err
		}
		return h.send(s, env.ID, r.Type, r.Payload)
	}
}

// Start registers the replica on the device bus. Call it before serving.
func (h *Hub) Start(ctx context.Context) error { return h.bus.Start(ctx) }

// Run receives messages for this replica's devices until ctx is done.
func (h *Hub) Run(ctx context.Context) { h.bus.Run(ctx) }

// Ready reports whether the replica can receive messages.
func (h *Hub) Ready(ctx context.Context) error { return h.bus.Ready(ctx) }

// ServeHTTP upgrades a device's connection and runs the v1 handshake.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "Devices connect with GET.")
		return
	}
	if !websocket.IsWebSocketUpgrade(r) || !slices.Contains(websocket.Subprotocols(r), devicewire.Subprotocol) {
		h.connects.WithLabelValues("upgrade_required").Inc()
		w.Header().Set("Sec-WebSocket-Protocol", devicewire.Subprotocol)
		httpx.WriteProblem(w, r, http.StatusUpgradeRequired, "upgrade_required",
			"Connect with a WebSocket speaking the "+devicewire.Subprotocol+" subprotocol.")
		return
	}
	h.mu.Lock()
	closing := h.closing
	h.mu.Unlock()
	if closing {
		// A draining replica takes no new sockets; the device retries and
		// the load balancer sends it elsewhere.
		w.Header().Set("Retry-After", "1")
		httpx.WriteProblem(w, r, http.StatusServiceUnavailable, "draining", "This server is restarting.")
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return // Upgrade has already answered the request.
	}
	h.mu.Lock()
	if h.closing {
		h.mu.Unlock()
		closeWith(conn, devicewire.CloseServiceRestarted, "server restarting")
		return
	}
	h.active.Add(1)
	h.mu.Unlock()
	defer h.active.Done()
	h.serve(context.Background(), conn, strings.ToLower(r.Host))
}

// closeWith ends a socket that has no session (yet).
func closeWith(conn *websocket.Conn, code int, reason string) {
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, reason), time.Now().Add(writeWait))
	_ = conn.Close()
}

func newSessionID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "ses_" + hex.EncodeToString(b)
}

// handshakeError ends the handshake with a close code.
type handshakeError struct {
	code    int
	reason  string
	outcome string
}

func (e *handshakeError) Error() string { return e.reason }

func refuse(code int, outcome, reason string) error {
	return &handshakeError{code: code, reason: reason, outcome: outcome}
}

// handshake sends the challenge and checks the hello that answers it.
func (h *Hub) handshake(ctx context.Context, conn *websocket.Conn, host string) (*devicewire.Envelope, *devicewire.Hello, []byte, error) {
	nonce := make([]byte, 32)
	_, _ = rand.Read(nonce)
	challenge, err := devicewire.Encode(devicewire.TypeChallenge, devicewire.Challenge{
		Nonce: base64.RawURLEncoding.EncodeToString(nonce), ServerTime: time.Now().UTC().Truncate(time.Millisecond),
	})
	if err != nil {
		return nil, nil, nil, err
	}
	_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
	if err := conn.WriteMessage(websocket.TextMessage, challenge); err != nil {
		return nil, nil, nil, err
	}
	_, data, err := conn.ReadMessage()
	if err != nil {
		return nil, nil, nil, refuse(devicewire.CloseAuth, "timeout", "no hello")
	}
	env, err := devicewire.Decode(data)
	if errors.Is(err, devicewire.ErrVersion) {
		return nil, nil, nil, refuse(devicewire.CloseUpgradeRequired, "upgrade_required", "unsupported protocol version")
	}
	if err != nil || env.Type != devicewire.TypeHello {
		return nil, nil, nil, refuse(devicewire.CloseAuth, "unauthorized", "expected hello")
	}
	var hello devicewire.Hello
	if err := env.Into(&hello); err != nil {
		return nil, nil, nil, refuse(devicewire.CloseAuth, "unauthorized", "malformed hello")
	}
	if hello.Versions.Proto != devicewire.Version {
		return nil, nil, nil, refuse(devicewire.CloseUpgradeRequired, "upgrade_required", "unsupported protocol version")
	}
	spki, err1 := base64.StdEncoding.DecodeString(hello.PublicKey)
	sig, err2 := base64.StdEncoding.DecodeString(hello.Sig)
	if err1 != nil || err2 != nil || hello.BootID == "" ||
		devicewire.VerifyHello(spki, nonce, hello.DeviceID, host, sig) != nil {
		return nil, nil, nil, refuse(devicewire.CloseAuth, "unauthorized", "the device could not prove its identity")
	}
	return &env, &hello, spki, nil
}

func (h *Hub) serve(ctx context.Context, conn *websocket.Conn, host string) {
	conn.SetReadLimit(devicewire.MaxMessage)
	_ = conn.SetReadDeadline(time.Now().Add(devicewire.AuthTimeout))
	_, hello, spki, err := h.handshake(ctx, conn, host)
	if err != nil {
		var he *handshakeError
		if errors.As(err, &he) {
			h.connects.WithLabelValues(he.outcome).Inc()
			closeWith(conn, he.code, he.reason)
			return
		}
		h.connects.WithLabelValues("error").Inc()
		_ = conn.Close()
		return
	}
	ctx = obs.With(ctx, slog.String("device_id", hello.DeviceID))

	sctx, cancel := context.WithTimeout(ctx, storeTimeout)
	trust, rejected, epoch, err := h.admit(sctx, hello, spki)
	cancel()
	if err != nil {
		var he *handshakeError
		if errors.As(err, &he) {
			h.connects.WithLabelValues(he.outcome).Inc()
			h.log.WarnContext(ctx, "device refused", "reason", he.reason)
			closeWith(conn, he.code, he.reason)
			return
		}
		h.connects.WithLabelValues("error").Inc()
		h.log.ErrorContext(ctx, "device admission failed", "err", err)
		closeWith(conn, websocket.CloseInternalServerErr, "try again")
		return
	}

	s := newSession(newSessionID(), trust.ID, epoch, hello.BootID, conn)
	go s.writer()
	defer s.shutdown(0, "")
	h.attach(s)
	defer h.detach(ctx, s)
	actx, cancel := context.WithTimeout(ctx, storeTimeout)
	err = h.bus.Attach(actx, s.deviceID, s.id, epoch, hello.BootID)
	cancel()
	if err != nil {
		// Without a presence row nothing could reach the device: drop it so
		// it reconnects, rather than look offline while connected.
		h.log.ErrorContext(ctx, "record device presence failed", "err", err)
		return
	}
	h.connects.WithLabelValues("accepted").Inc()

	if err := h.welcome(ctx, s, trust, rejected); err != nil {
		h.log.WarnContext(ctx, "welcome failed", "err", err)
		return
	}
	h.log.InfoContext(ctx, "device connected", "claimed", trust.Claimed(), "session", s.id, "epoch", epoch)
	if trust.Claimed() {
		h.syncManifest(ctx, s, hello.ManifestVersion)
	}

	refresh := time.NewTicker(h.tokens.ttl * 3 / 4)
	defer refresh.Stop()
	go func() {
		for {
			select {
			case <-s.closed:
				return
			case <-refresh.C:
				if tok, err := h.tokens.Mint(s.deviceID); err == nil {
					_ = h.send(s, "", devicewire.TypeAccessToken, tok)
				}
			}
		}
	}()

	_ = conn.SetReadDeadline(time.Now().Add(devicewire.PongWait))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(devicewire.PongWait))
	})
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(devicewire.PongWait))
		h.handle(ctx, s, data)
	}
}

// admit enrolls the device, redeems a claim intent it carries, and starts
// its session. rejected is why an intent could not be used, or "".
func (h *Hub) admit(ctx context.Context, hello *devicewire.Hello, spki []byte) (*store.DeviceTrust, string, int64, error) {
	trust, err := h.store.EnrollDevice(ctx, store.Enrollment{
		PublicKey: spki, Board: hello.Board, Timezone: hello.Timezone, Versions: hello.Versions, Slot: hello.Slot,
		Compatible: hello.Compatible, Capabilities: hello.Capabilities, SealingKey: sealingKey(hello),
	}, h.enroll)
	switch {
	case errors.Is(err, store.ErrRetired):
		return nil, "", 0, refuse(devicewire.CloseRetired, "retired", "this unit is retired")
	case errors.Is(err, store.ErrNotEnrolled), errors.Is(err, store.ErrKeyMismatch):
		return nil, "", 0, refuse(devicewire.CloseAuth, "unauthorized", "this device is not enrolled")
	case err != nil:
		return nil, "", 0, err
	}
	var rejected string
	if hello.ClaimIntent != "" {
		_, reason, err := h.store.RedeemClaimIntent(ctx, trust.ID, hello.ClaimIntent)
		if err != nil {
			return nil, "", 0, err
		}
		rejected = reason
		if reason == "" {
			if trust, err = h.store.DeviceTrustByID(ctx, trust.ID); err != nil {
				return nil, "", 0, err
			}
			if h.claimed != nil {
				h.claimed(ctx, trust.OrgID)
			}
		}
	}
	start, err := h.store.BeginSession(ctx, trust.ID, hello.BootID)
	if err != nil {
		return nil, "", 0, err
	}
	if start.Suspected {
		h.clones.Inc()
		h.log.WarnContext(ctx, "device suspected of being cloned: two units present its key")
		if err := h.store.Audit(ctx, store.AuditEntry{
			OrgID: trust.OrgID, ActorType: "system", Action: "device.clone_suspected",
			TargetType: "device", TargetID: trust.ID,
		}); err != nil {
			h.log.WarnContext(ctx, "audit clone suspicion", "err", err)
		}
	}
	return trust, rejected, start.Epoch, nil
}

// welcome ends the handshake and brings the device up to date: a pairing
// code for an unclaimed one, waiting commands for a claimed one.
func (h *Hub) welcome(ctx context.Context, s *session, trust *store.DeviceTrust, rejected string) error {
	tok, err := h.tokens.Mint(trust.ID)
	if err != nil {
		return err
	}
	w := devicewire.Welcome{
		State: devicewire.StateUnclaimed, DeviceName: trust.Name, Timezone: trust.Timezone,
		Config: h.config, ManifestVersion: trust.ManifestVersion, AccessToken: tok,
	}
	if trust.Claimed() {
		w.State = devicewire.StateClaimed
		w.Org = &devicewire.Org{ID: trust.OrgID, Name: trust.OrgName}
		if h.box != nil {
			// A screen still works without it: it just can't be reached
			// over Bluetooth until its next connection.
			if key, owner, err := blegrant.BeaconKey(ctx, h.store, h.box, trust.OrgID); err != nil {
				h.log.WarnContext(ctx, "the organization's beacon key", "err", err)
			} else {
				w.BLE = &devicewire.WelcomeBLE{BeaconKey: key, OwnerService: owner}
			}
		}
	}
	if err := h.send(s, "", devicewire.TypeWelcome, w); err != nil {
		return err
	}
	if rejected != "" {
		if err := h.send(s, "", devicewire.TypeClaimRejected, devicewire.ClaimRejected{Reason: rejected}); err != nil {
			return err
		}
	}
	if !trust.Claimed() {
		return h.sendPairing(ctx, s)
	}
	return h.sendCommands(ctx, s)
}

// sendPairing issues a new code and link and sends them.
func (h *Hub) sendPairing(ctx context.Context, s *session) error {
	pctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	p, err := h.store.IssuePairing(pctx, s.deviceID)
	switch {
	case errors.Is(err, store.ErrPairingRateLimited):
		return h.send(s, "", devicewire.TypeError, devicewire.Error{
			Code: "rate_limited", Message: "Too many pairing codes; try again later.", Retryable: true,
		})
	case errors.Is(err, store.ErrNotClaimable):
		return nil // claimed or retired meanwhile
	case err != nil:
		return err
	}
	return h.send(s, "", devicewire.TypePairingCode, devicewire.PairingCode{
		Code: devicewire.FormatCode(p.Code), ClaimURL: h.claim(p.LinkToken), ExpiresAt: p.ExpiresAt.UTC(),
	})
}

// sendCommands takes the device's queued commands and sends them.
func (h *Hub) sendCommands(ctx context.Context, s *session) error {
	cctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	cmds, err := h.store.TakeCommands(cctx, s.deviceID)
	if err != nil {
		return err
	}
	for _, c := range cmds {
		exp := c.ExpiresAt.UTC()
		if exp.IsZero() {
			exp = time.Now().Add(commandTTL).UTC()
		}
		args := c.Args
		if string(args) == "{}" {
			args = nil
		}
		if err := h.send(s, "", devicewire.TypeCommand, devicewire.Command{
			CommandID: c.ID, Name: c.Name, Args: args, ExpiresAt: exp,
		}); err != nil {
			return err
		}
	}
	return nil
}

// send queues a frame for the device without waiting.
func (h *Hub) send(s *session, re, typ string, payload any) error {
	body, err := devicewire.EncodeReply(re, typ, payload)
	if err != nil {
		return err
	}
	return s.enqueue(outgoing{data: body})
}

// attach makes s the device's socket on this replica, closing any it replaces.
func (h *Hub) attach(s *session) {
	h.mu.Lock()
	old := h.sessions[s.deviceID]
	h.sessions[s.deviceID] = s
	h.mu.Unlock()
	h.connected.Inc()
	if old != nil {
		old.shutdown(devicewire.CloseReplaced, "replaced by a newer connection")
	}
}

// detach forgets s. Its presence row goes only if it is still the device's
// current session, so a replaced socket winding down never marks offline the
// connection that replaced it — on this replica or another.
func (h *Hub) detach(ctx context.Context, s *session) {
	h.mu.Lock()
	current := h.sessions[s.deviceID] == s
	if current {
		delete(h.sessions, s.deviceID)
	}
	h.mu.Unlock()
	h.connected.Dec()

	dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	if err := h.bus.Detach(dctx, s.deviceID, s.id); err != nil {
		h.log.ErrorContext(ctx, "clear device presence failed", "err", err)
	}
	if current {
		if err := h.store.TouchDevice(dctx, s.deviceID); err != nil {
			h.log.WarnContext(ctx, "record last seen failed", "err", err)
		}
		h.log.InfoContext(ctx, "device disconnected", "session", s.id)
	}
}

func (h *Hub) session(deviceID string) *session {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.sessions[deviceID]
}

// WriteLocal implements devicebus.Local: it writes a frame queued on the bus
// to the device's socket here, or acts on one of the bus's own types.
func (h *Hub) WriteLocal(deviceID string, body []byte) error {
	s := h.session(deviceID)
	if s == nil {
		return devicebus.ErrOffline
	}
	env, err := devicewire.Decode(body)
	if err != nil {
		return err
	}
	switch env.Type {
	case devicebus.TypeRelease:
		if released, err := devicewire.Encode(devicewire.TypeReleased, nil); err == nil {
			_ = s.write(released)
		}
		s.shutdown(websocket.CloseNormalClosure, "released")
		return nil
	case devicebus.TypeCommands:
		ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
		defer cancel()
		return h.sendCommands(ctx, s)
	case devicewire.TypeClaimed:
		// The device's next hello gets a claimed welcome; pairing is over.
	}
	return s.write(body)
}

// WriteLiveLocal holds the original session pointer, never a replacement.
func (h *Hub) WriteLiveLocal(deviceID, sessionID string, body []byte, expires time.Time) error {
	s := h.session(deviceID)
	if s == nil || s.id != sessionID {
		return devicebus.ErrOffline
	}
	return s.writeUntil(body, expires)
}

// Supersede implements devicebus.Local. A notice can arrive late, after a
// newer session attached here: only a session older than the notice's is
// closed.
func (h *Hub) Supersede(deviceID, sessionID string, epoch int64) {
	if s := h.session(deviceID); s != nil && s.id != sessionID && (epoch < 0 || s.epoch < epoch) {
		s.shutdown(devicewire.CloseReplaced, "replaced by a newer connection")
	}
}

// HasSession implements devicebus.Local.
func (h *Hub) HasSession(deviceID string) bool { return h.session(deviceID) != nil }

// Sessions implements devicebus.Local.
func (h *Hub) Sessions() map[string]devicebus.SessionInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make(map[string]devicebus.SessionInfo, len(h.sessions))
	for id, s := range h.sessions {
		out[id] = devicebus.SessionInfo{ID: s.id, Epoch: s.epoch, BootID: s.bootID}
	}
	return out
}

// Send queues a message for a device on this replica without waiting.
func (h *Hub) Send(_ context.Context, deviceID, typ string, payload any) error {
	s := h.session(deviceID)
	if s == nil {
		return devicebus.ErrOffline
	}
	return h.send(s, "", typ, payload)
}

// Drain ends every socket on shutdown without a reconnect storm: sockets are
// closed one by one, evenly spread over window, each after a goaway that
// asks the device to wait a random moment before reconnecting (to another
// replica — this one refuses new sockets from now on). Drain returns when
// every socket has cleared its presence, or when ctx ends.
func (h *Hub) Drain(ctx context.Context, window time.Duration) {
	h.mu.Lock()
	h.closing = true
	all := make([]*session, 0, len(h.sessions))
	for _, s := range h.sessions {
		all = append(all, s)
	}
	h.mu.Unlock()
	h.log.InfoContext(ctx, "draining device sockets", "sockets", len(all), "window", window)

	mathrand.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] }) //nolint:gosec // G404: spreading load, not a secret
	var step time.Duration
	if len(all) > 1 {
		step = window / time.Duration(len(all))
	}
	for i, s := range all {
		go func() {
			delay := mathrand.N(maxGoawayDelay) //nolint:gosec // G404: jitter, not a secret
			if body, err := devicewire.Encode(devicewire.TypeGoaway, devicewire.Goaway{ReconnectAfterMS: int(delay.Milliseconds())}); err == nil {
				_ = s.write(body)
			}
			s.shutdown(devicewire.CloseServiceRestarted, "server restarting")
		}()
		if step > 0 && i < len(all)-1 {
			select {
			case <-time.After(step):
			case <-ctx.Done():
				step = 0 // out of time: close the rest at once
			}
		}
	}

	done := make(chan struct{})
	go func() {
		h.active.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	if err := h.bus.Close(cctx); err != nil {
		h.log.WarnContext(ctx, "unregister gateway", "err", err)
	}
}

// sealingKey is hello's Wi-Fi sealing key when it is a P-256 public key
// (anything else is dropped: the phone would seal to it).
func sealingKey(h *devicewire.Hello) string {
	if h.SealingKey == "" {
		return ""
	}
	der, err := base64.StdEncoding.DecodeString(h.SealingKey)
	if err != nil {
		return ""
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return ""
	}
	if k, ok := pub.(*ecdsa.PublicKey); !ok || k.Curve != elliptic.P256() {
		return ""
	}
	return h.SealingKey
}
