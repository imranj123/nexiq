package blesetup

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Limits.
const (
	// FreeFailures before the setup service locks.
	FreeFailures = 3
	// LockFor is how long it stays locked.
	LockFor = 5 * time.Minute
	// ConfirmWithin is how long a phone has to confirm the code.
	ConfirmWithin = 60 * time.Second
	// HandshakeWithin is how long a phone has from connecting to a channel.
	HandshakeWithin = 30 * time.Second
	// IdleFor drops a connection nobody uses.
	IdleFor = 10 * time.Minute
)

// Phases, as the TV shows them (Event.Phase).
const (
	PhaseAdvertising = "advertising"
	PhaseConnected   = "connected"
	PhaseConfirm     = "confirm"
	PhaseAuthorized  = "authorized"
	PhaseLocked      = "locked"
)

// Event is what the TV should show about BLE setup.
type Event struct {
	Phase string
	// Code is set in PhaseConfirm.
	Code string
	// Phone is what the phone called itself.
	Phone string
	// Until is the deadline for a matching code or the end of a lockout.
	Until *time.Time
}

// Identity is the device's key.
type Identity interface {
	ID() string
	PublicDER() []byte
	Sign(message []byte) ([]byte, error)
}

// Owner is what the owner service can do beyond reading status.
type Owner interface {
	// Org is the organization the screen belongs to.
	Org() string
	// ChangeWifi starts moving the screen to a network, once management is
	// approved when the screen asks for it; WifiStatus follows it. The old
	// network stays until the new one proves itself.
	ChangeWifi(ctx context.Context, w setup.Wifi, managementToken string) error
	// WifiStatus is the last change of network, or nil.
	WifiStatus() *devicewire.WifiChange
	// Identify flashes the screen.
	Identify() error
	// Command runs a device command (one of RemoteCommands) for user, as
	// the cloud's command message would. after runs once the reply is sent.
	Command(name string, args json.RawMessage, user string) (result json.RawMessage, after func(), err error)
}

// RemoteCommands are the device commands the owner service runs.
var RemoteCommands = map[string]bool{
	devicewire.CommandKey: true, devicewire.CommandDisplayPower: true, devicewire.CommandIdentify: true,
	devicewire.CommandRefresh: true, devicewire.CommandReboot: true,
}

// Operations each service answers once the phone is authorized (Info's ops).
var (
	setupOps = []string{"info", "networks", "status", "ota_status", "provision"}
	ownerOps = []string{"info", "networks", "status", "ota_status", "wifi", "wifi_status", "identify", "command"}
)

// Options configure a Server.
type Options struct {
	Identity Identity
	Backend  setup.Backend
	Keys     GrantKeys
	// Owner serves the owner service; nil when unclaimed.
	Owner Owner
	// OTAStatus answers ota_status; nil answers {"phase": "idle"}.
	OTAStatus           func() any
	ManagementChallenge func() (*setup.ManagementInfo, error)
	ApproveManagement   func(string) (string, error)
	// Clock is the time, and whether it's synchronized (grant expiry is
	// checked only then). Nil uses time.Now, trusted.
	Clock func() (time.Time, bool)
	// Events reports what the TV should show.
	Events func(Event)
	Log    *slog.Logger
}

// Server answers phones over one BLE service at a time.
type Server struct {
	o Options

	mu       sync.Mutex
	nonce    string
	busy     bool
	failures int
	locked   time.Time
}

// New returns a server with a fresh setup nonce.
func New(o Options) *Server {
	if o.Clock == nil {
		o.Clock = func() (time.Time, bool) { return time.Now(), true }
	}
	if o.Events == nil {
		o.Events = func(Event) {}
	}
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.OTAStatus == nil {
		o.OTAStatus = func() any { return map[string]string{"phase": "idle"} }
	}
	s := &Server{o: o}
	s.rotate()
	return s
}

func (s *Server) rotate() {
	b := make([]byte, NonceSize)
	_, _ = rand.Read(b)
	s.nonce = base64.StdEncoding.EncodeToString(b)
}

func (s *Server) now() (time.Time, bool) { return s.o.Clock() }

// Service is the setup service (unclaimed) or the owner service, ready for
// hal.BLE.Serve. orgKey is the organization's beacon key (owner service).
func (s *Server) Service(owner bool, orgKey []byte, fastUntil time.Time) hal.BLEService {
	uuid := SetupServiceUUID
	name := "NEXIQ-" + strings.ToUpper(s.o.Identity.ID()[max(len(s.o.Identity.ID())-4, 0):])
	if owner {
		uuid, name = OwnerServiceUUID, ""
	}
	svc := hal.BLEService{
		UUID: uuid, CharUUIDs: CharUUIDs(uuid), LocalName: name, FastUntil: fastUntil,
		Info:    func() []byte { return s.info(owner) },
		Connect: func(c hal.BLEConn) { s.serve(c, owner) },
	}
	// A legacy advertisement (31 bytes, all a Pi 3 does) holds the setup
	// service's UUID, or the owner token's service data, but not both. The
	// setup service is found by its UUID; the rest is in Info.
	if owner {
		svc.ServiceData = func() []byte { return s.ownerData(orgKey) }
	}
	return svc
}

// Advertisement flags.
const (
	FlagWifi        = 1 << 0
	FlagProvisioned = 1 << 1
	FlagBusy        = 1 << 2
)

// ownerData is the owner service's service data: version, flags and the
// rotating token.
func (s *Server) ownerData(orgKey []byte) []byte {
	s.mu.Lock()
	busy := s.busy
	s.mu.Unlock()
	flags := byte(FlagWifi)
	if st := s.o.Backend.Status().State; st != setup.StateIdle && st != "" {
		flags |= FlagProvisioned
	}
	if busy {
		flags |= FlagBusy
	}
	now, _ := s.now()
	return append([]byte{Version, flags}, OwnerToken(orgKey, s.o.Identity.ID(), uint64(now.Unix()/900))...) //nolint:gosec // G115: seconds since 1970 are positive
}

// InfoDoc is the Info characteristic.
type InfoDoc struct {
	V          int                   `json:"v"`
	DeviceID   string                `json:"device_id"`
	PublicKey  string                `json:"public_key"`
	Name       string                `json:"name"`
	Model      string                `json:"model,omitempty"`
	Version    string                `json:"version"`
	Claimed    bool                  `json:"claimed"`
	Recovery   bool                  `json:"recovery,omitempty"`
	SetupNonce string                `json:"setup_nonce"`
	Services   []string              `json:"services"`
	Management *setup.ManagementInfo `json:"management,omitempty"`
	// Ops are the operations an authorized phone may ask for (P14).
	Ops []string `json:"ops,omitempty"`
}

func (s *Server) info(owner bool) []byte {
	in := s.o.Backend.Info()
	s.mu.Lock()
	nonce := s.nonce
	s.mu.Unlock()
	svc, ops := GrantSetup, setupOps
	if owner {
		svc, ops = GrantOwner, ownerOps
	}
	b, _ := json.Marshal(InfoDoc{
		V: Version, DeviceID: s.o.Identity.ID(), PublicKey: base64.StdEncoding.EncodeToString(s.o.Identity.PublicDER()),
		Recovery: in.Recovery, Name: in.Name, Model: in.Board, Version: in.Version, Claimed: in.Claimed, SetupNonce: nonce, Services: []string{svc}, Ops: ops, Management: in.Management,
	})
	return b
}

// fail counts a failed attempt; the setup service locks after too many.
func (s *Server) fail() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures++
	if s.failures >= FreeFailures {
		now, _ := s.now()
		s.locked = now.Add(LockFor)
		s.failures = 0
		until := s.locked
		s.o.Events(Event{Phase: PhaseLocked, Until: &until})
	}
}

// ── One connection ───────────────────────────────────────────────────────

type handshakeMsg struct {
	T   string `json:"t"`
	PK  []byte `json:"pk,omitempty"`
	C   []byte `json:"c,omitempty"`
	Sig []byte `json:"sig,omitempty"`
	N   []byte `json:"n,omitempty"`
	// Phone is what the phone calls itself ("Ada's iPhone"), shown on the TV.
	Phone string `json:"phone,omitempty"`
}

// Request is a record a phone sends.
type Request struct {
	ID   int64           `json:"id"`
	Op   string          `json:"op"`
	Body json.RawMessage `json:"body,omitempty"`
}

// Reply is a record the screen sends.
type Reply struct {
	ID    int64    `json:"id,omitempty"`
	OK    bool     `json:"ok"`
	Body  any      `json:"body,omitempty"`
	Error *ErrBody `json:"error,omitempty"`
	Event string   `json:"event,omitempty"`
}

// ErrBody is a refused operation.
type ErrBody struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

type session struct {
	s     *Server
	c     hal.BLEConn
	owner bool

	hs, rq Assembler
	eph    *ecdh.PrivateKey
	pka    []byte
	nb, cb []byte
	phone  string

	open            *Opener
	seal            *Sealer
	code            string
	authorized      bool
	managementToken string
	confirmBy       time.Time
	sendMu          sync.Mutex
	lastStatus      string
	// grant is the owner grant the phone presented.
	grant    *Grant
	lastWifi devicewire.WifiChange
}

func (s *Server) serve(c hal.BLEConn, owner bool) {
	s.mu.Lock()
	if s.busy || (!owner && s.lockedLocked()) {
		s.mu.Unlock()
		_ = c.Close()
		return
	}
	s.busy = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.busy = false
		s.mu.Unlock()
		_ = c.Close()
	}()
	if !owner {
		s.o.Events(Event{Phase: PhaseConnected})
	}
	ss := &session{s: s, c: c, owner: owner}
	failed := ss.run()
	if failed && !owner {
		s.fail()
	}
	if !owner {
		s.o.Events(Event{Phase: PhaseAdvertising})
	}
}

func (s *Server) lockedLocked() bool {
	now, _ := s.now()
	return now.Before(s.locked)
}

// run serves the connection; it reports whether it ended as a failed
// attempt (a channel made but never authorized).
func (ss *session) run() (failed bool) {
	handshake := time.NewTimer(HandshakeWithin)
	defer handshake.Stop()
	idle := time.NewTimer(IdleFor)
	defer idle.Stop()
	status := time.NewTicker(500 * time.Millisecond)
	defer status.Stop()
	for {
		var confirm <-chan time.Time
		if ss.open != nil && !ss.authorized && !ss.owner {
			confirm = time.After(time.Until(ss.confirmBy))
		}
		select {
		case w, ok := <-ss.c.Writes():
			if !ok {
				return ss.open != nil && !ss.authorized
			}
			idle.Reset(IdleFor)
			if err := ss.write(w); err != nil {
				ss.s.o.Log.Info("ble: dropping a phone", "err", err)
				return ss.open != nil && !ss.authorized || errors.Is(err, errRejected)
			}
			if ss.open != nil {
				handshake.Stop()
			}
		case <-handshake.C:
			if ss.open == nil {
				return false
			}
		case <-confirm:
			return true
		case <-idle.C:
			return ss.open != nil && !ss.authorized
		case <-status.C:
			ss.pushStatus()
		}
	}
}

var errRejected = errors.New("blesetup: the phone said the codes don't match")

func (ss *session) write(w hal.BLEWrite) error {
	switch w.Char {
	case hal.CharHandshake:
		msg, err := ss.hs.Add(w.Value)
		if err != nil || msg == nil {
			return err
		}
		return ss.handshake(msg)
	case hal.CharRequest:
		msg, err := ss.rq.Add(w.Value)
		if err != nil || msg == nil {
			return err
		}
		if ss.open == nil {
			return errors.New("blesetup: a request before the handshake")
		}
		plain, err := ss.open.Open(msg)
		if err != nil {
			return err
		}
		var req Request
		if err := json.Unmarshal(plain, &req); err != nil {
			return errors.New("blesetup: a request that isn't JSON")
		}
		return ss.request(req)
	}
	return nil
}

func (ss *session) notify(char string, msg []byte) error {
	ss.sendMu.Lock()
	defer ss.sendMu.Unlock()
	frags, err := Fragment(msg, ss.c.MTU())
	if err != nil {
		return err
	}
	for _, f := range frags {
		if err := ss.c.Notify(char, f); err != nil {
			return err
		}
	}
	return nil
}

func (ss *session) handshake(raw []byte) error {
	var m handshakeMsg
	if err := json.Unmarshal(raw, &m); err != nil {
		return errors.New("blesetup: a handshake message that isn't JSON")
	}
	id := ss.s.o.Identity
	switch {
	case m.T == "hello" && ss.eph == nil:
		if _, err := ecdh.P256().NewPublicKey(m.PK); err != nil {
			return errors.New("blesetup: the phone's key isn't a P-256 point")
		}
		eph, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		ss.eph, ss.pka, ss.phone = eph, m.PK, truncate(m.Phone, 40)
		ss.nb = make([]byte, NonceSize)
		_, _ = rand.Read(ss.nb)
		pkb := eph.PublicKey().Bytes()
		ss.cb = Commitment(ss.pka, pkb, ss.nb)
		sig, err := id.Sign(SignedPart(id.PublicDER(), ss.pka, pkb, ss.cb))
		if err != nil {
			return err
		}
		out, _ := json.Marshal(handshakeMsg{T: "commit", PK: pkb, C: ss.cb, Sig: sig})
		return ss.notify(hal.CharHandshake, out)
	case m.T == "nonce" && ss.eph != nil && ss.open == nil:
		if len(m.N) != NonceSize {
			return errors.New("blesetup: the phone's nonce is the wrong size")
		}
		z, err := Shared(ss.eph, ss.pka)
		if err != nil {
			return err
		}
		keys, err := Derive(z, id.PublicDER(), ss.pka, ss.eph.PublicKey().Bytes(), ss.cb, m.N, ss.nb)
		if err != nil {
			return err
		}
		if ss.open, err = NewOpener(keys.PhoneToDevice, PhoneToDevice); err != nil {
			return err
		}
		if ss.seal, err = NewSealer(keys.DeviceToPhone, DeviceToPhone); err != nil {
			return err
		}
		ss.code, ss.confirmBy = keys.Code, time.Now().Add(ConfirmWithin)
		out, _ := json.Marshal(handshakeMsg{T: "reveal", N: ss.nb})
		if err := ss.notify(hal.CharHandshake, out); err != nil {
			return err
		}
		if !ss.owner {
			until := ss.confirmBy
			ss.s.o.Events(Event{Phase: PhaseConfirm, Code: ss.code, Phone: ss.phone, Until: &until})
		}
		return nil
	}
	return errors.New("blesetup: a handshake message out of turn")
}

func (ss *session) reply(r Reply) error {
	plain, err := json.Marshal(r)
	if err != nil {
		return err
	}
	ss.sendMu.Lock()
	rec := ss.seal.Seal(plain)
	ss.sendMu.Unlock()
	return ss.notify(hal.CharReply, rec)
}

func (ss *session) refuse(id int64, code, detail string) error {
	return ss.reply(Reply{ID: id, Error: &ErrBody{Code: code, Detail: detail}})
}

func (ss *session) request(req Request) error {
	s := ss.s
	switch req.Op {
	case "grant":
		var body struct {
			Grant string `json:"grant"`
		}
		_ = json.Unmarshal(req.Body, &body)
		kind := GrantSetup
		want := Expect{Device: s.o.Identity.ID()}
		if ss.owner {
			kind = GrantOwner
			if s.o.Owner != nil {
				want.Org = s.o.Owner.Org()
			}
		}
		want.Type = kind
		if now, synced := s.now(); synced {
			want.Now = now
		}
		s.mu.Lock()
		want.Nonce = s.nonce
		s.mu.Unlock()
		g, err := VerifyGrant(body.Grant, s.o.Keys, want)
		if err != nil {
			return ss.refuse(req.ID, "grant_refused", "That grant isn't for this screen, or it has been used.")
		}
		ss.grant = g
		s.mu.Lock()
		s.rotate()
		s.failures = 0
		s.mu.Unlock()
		return ss.authorize(req.ID)
	case "confirm":
		if ss.owner || ss.authorized {
			return ss.refuse(req.ID, "unexpected", "Nothing to confirm.")
		}
		s.mu.Lock()
		s.failures = 0
		s.mu.Unlock()
		return ss.authorize(req.ID)
	case "reject":
		_ = ss.reply(Reply{ID: req.ID, OK: true})
		return errRejected
	}
	if !ss.authorized {
		return ss.refuse(req.ID, "unauthorized", "Confirm the code on the screen, or present a grant, first.")
	}
	body, after, err := ss.op(req)
	if err != nil {
		var op *setup.OpError
		if errors.As(err, &op) {
			return ss.refuse(req.ID, op.Code, op.Detail)
		}
		return ss.refuse(req.ID, "failed", err.Error())
	}
	err = ss.reply(Reply{ID: req.ID, OK: true, Body: body})
	if after != nil {
		after()
	}
	return err
}

func (ss *session) authorize(id int64) error {
	ss.authorized = true
	if o := ss.s.o.Owner; ss.owner && o != nil {
		// Only changes from now on are news; wifi_status has the last one.
		if c := o.WifiStatus(); c != nil {
			ss.lastWifi = *c
		}
	}
	if !ss.owner {
		ss.s.o.Events(Event{Phase: PhaseAuthorized, Phone: ss.phone})
	}
	return ss.reply(Reply{ID: id, OK: true})
}

func (ss *session) op(req Request) (any, func(), error) {
	s := ss.s
	b := s.o.Backend
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	switch req.Op {
	case "info":
		return b.Info(), nil, nil
	case "networks":
		nets, err := setup.Networks(ctx, b)
		if err != nil {
			return nil, nil, err
		}
		return map[string]any{"networks": nets}, nil, nil
	case "status":
		return b.Status(), nil, nil
	case "ota_status":
		return s.o.OTAStatus(), nil, nil
	case "management_challenge":
		if s.o.ManagementChallenge != nil {
			body, err := s.o.ManagementChallenge()
			return body, nil, err
		}
	case "management_approve":
		if s.o.ApproveManagement == nil {
			break
		}
		var proof struct {
			Grant string `json:"grant"`
		}
		if json.Unmarshal(req.Body, &proof) != nil {
			return nil, nil, &setup.OpError{Status: 400, Code: "bad_request", Detail: "Send a management approval."}
		}
		token, err := s.o.ApproveManagement(proof.Grant)
		if err != nil {
			return nil, nil, &setup.OpError{Status: 403, Code: "management_required", Detail: "Approval expired or did not match this screen."}
		}
		ss.managementToken = token
		return map[string]bool{"ok": true}, nil, nil
	case "provision":
		if ss.owner {
			break
		}
		var r setup.Request
		dec := json.NewDecoder(strings.NewReader(string(req.Body)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&r); err != nil {
			return nil, nil, &setup.OpError{Status: http.StatusBadRequest, Code: "bad_request", Detail: "The request is not valid JSON of the expected shape."}
		}
		r.ManagementToken = ss.managementToken
		st, err := setup.Provision(b, r)
		if err == nil {
			ss.lastStatus = st.State
		}
		return st, nil, err
	case "wifi":
		if !ss.owner || s.o.Owner == nil {
			break
		}
		if !ss.grant.Allows(ScopeWifi) {
			return nil, nil, errForbidden
		}
		var w setup.Wifi
		if err := json.Unmarshal(req.Body, &w); err != nil {
			return nil, nil, &setup.OpError{Status: http.StatusBadRequest, Code: "bad_request", Detail: "Send {\"ssid\": …, \"psk\": …}."}
		}
		if code, detail := setup.Validate(setup.Request{Wifi: &w}); code != "" {
			return nil, nil, &setup.OpError{Status: http.StatusUnprocessableEntity, Code: code, Detail: detail}
		}
		if err := s.o.Owner.ChangeWifi(ctx, w, ss.managementToken); err != nil {
			return nil, nil, err
		}
		return map[string]bool{"accepted": true}, nil, nil
	case "wifi_status":
		if !ss.owner || s.o.Owner == nil {
			break
		}
		if c := s.o.Owner.WifiStatus(); c != nil {
			return c, nil, nil
		}
		return map[string]string{"state": "idle"}, nil, nil
	case "identify":
		if !ss.owner || s.o.Owner == nil {
			break
		}
		if !ss.grant.Allows(ScopeRemote) {
			return nil, nil, errForbidden
		}
		return map[string]bool{"ok": true}, nil, s.o.Owner.Identify()
	case "command":
		if !ss.owner || s.o.Owner == nil {
			break
		}
		var c struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"args"`
		}
		if err := json.Unmarshal(req.Body, &c); err != nil {
			return nil, nil, &setup.OpError{Status: http.StatusBadRequest, Code: "bad_request", Detail: "Send {\"name\": …, \"args\": …}."}
		}
		if !ss.grant.Allows(ScopeRemote) || !RemoteCommands[c.Name] {
			return nil, nil, errForbidden
		}
		res, after, err := s.o.Owner.Command(c.Name, c.Args, ss.grant.User)
		if err != nil {
			return nil, nil, err
		}
		if len(res) == 0 {
			res = json.RawMessage(`{}`)
		}
		return res, after, nil
	}
	return nil, nil, &setup.OpError{Status: http.StatusNotFound, Code: "unknown_op", Detail: "This screen doesn't know " + req.Op + "."}
}

var errForbidden = &setup.OpError{Status: http.StatusForbidden, Code: "forbidden", Detail: "This phone's grant doesn't allow that."}

// pushStatus sends a status event when provisioning moves, so a phone
// doesn't have to poll.
func (ss *session) pushStatus() {
	if !ss.authorized || ss.seal == nil {
		return
	}
	if o := ss.s.o.Owner; ss.owner && o != nil {
		if c := o.WifiStatus(); c != nil && *c != ss.lastWifi {
			ss.lastWifi = *c
			_ = ss.reply(Reply{OK: true, Event: "wifi", Body: c})
		}
	}
	st := ss.s.o.Backend.Status()
	if st.State == ss.lastStatus {
		return
	}
	ss.lastStatus = st.State
	_ = ss.reply(Reply{OK: true, Event: "status", Body: st})
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}
