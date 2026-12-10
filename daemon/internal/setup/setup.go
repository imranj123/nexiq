// Package setup is the API a phone uses to set a screen up. It has two
// transports over the same operations (Networks, Provision, the Backend):
//
//   - HTTP on the setup network (Server): only while the setup network is
//     up, and only on it (192.168.4.1:8080). The phone joins the network with
//     the passphrase shown on the TV and opens a session with the PIN shown
//     beside it. Five wrong PINs lock sessions out, for longer after each
//     further miss.
//   - Bluetooth LE (internal/blesetup), which authorizes the phone its own
//     way (protocol/ble-setup.md).
//
// Either way the phone picks the venue's Wi-Fi and hands over a claim intent.
package setup

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
)

// Info describes the screen before any session.
type Info struct {
	DeviceID   string          `json:"device_id"`
	Recovery   bool            `json:"recovery,omitempty"`
	Name       string          `json:"name"`
	Board      string          `json:"board,omitempty"`
	Version    string          `json:"version"`
	Claimed    bool            `json:"claimed"`
	Online     bool            `json:"online"`
	Provision  Status          `json:"provision"`
	Management *ManagementInfo `json:"management,omitempty"`
}

// ManagementInfo is a public challenge, never a management credential.
type ManagementInfo struct {
	Required bool   `json:"required"`
	Nonce    string `json:"nonce,omitempty"`
}

// Wifi is the network to join.
type Wifi struct {
	SSID   string `json:"ssid"`
	PSK    string `json:"psk,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// Request is what the phone provisions. Wifi may be left out when the
// screen is already online (Ethernet).
type Request struct {
	ManagementToken string `json:"-"`
	Wifi            *Wifi  `json:"wifi,omitempty"`
	ClaimIntent     string `json:"claim_intent,omitempty"`
	Timezone        string `json:"timezone,omitempty"`
	Name            string `json:"name,omitempty"`
}

// Provisioning states.
const (
	StateIdle       = "idle"
	StateConnecting = "connecting"
	StateOnline     = "online"
	StateClaimed    = "claimed"
	StateFailed     = "failed"
)

// Status is how provisioning is going.
type Status struct {
	State         string `json:"state"`
	Error         string `json:"error,omitempty"`
	ClaimRejected string `json:"claim_rejected,omitempty"`
}

// ErrBusy: provisioning is already under way.
var ErrBusy = errors.New("setup: provisioning is already under way")

// OpError is an operation refused, as either transport reports it: an HTTP
// status, and a code and detail for the phone.
type OpError struct {
	Status int
	Code   string
	Detail string
}

func (e *OpError) Error() string { return "setup: " + e.Code + ": " + e.Detail }

// Networks lists the networks in range, never nil.
func Networks(ctx context.Context, b Backend) ([]hal.Network, error) {
	nets, err := b.Networks(ctx)
	if err != nil {
		return nil, &OpError{http.StatusServiceUnavailable, "scan_failed", "Could not scan for networks; try again."}
	}
	if nets == nil {
		nets = []hal.Network{}
	}
	return nets, nil
}

// Provision checks req and starts provisioning, returning the status it
// starts from.
func Provision(b Backend, req Request) (Status, error) {
	if code, detail := Validate(req); code != "" {
		return Status{}, &OpError{http.StatusUnprocessableEntity, code, detail}
	}
	if err := b.Provision(req); err != nil {
		var refusal *OpError
		if errors.As(err, &refusal) {
			return Status{}, refusal
		}
		if errors.Is(err, ErrBusy) {
			return Status{}, &OpError{http.StatusConflict, "busy", "The screen is already connecting."}
		}
		return Status{}, &OpError{http.StatusInternalServerError, "failed", err.Error()}
	}
	return b.Status(), nil
}

// Backend is the agent.
type Backend interface {
	Info() Info
	// PIN is the PIN on the TV now.
	PIN() string
	Networks(ctx context.Context) ([]hal.Network, error)
	// Provision starts provisioning; it returns once it is under way.
	Provision(Request) error
	Status() Status
}

// Limits on PIN guessing.
const (
	FreeTries   = 5
	FirstLock   = 30 * time.Second
	LongestLock = time.Hour
	SessionTTL  = 15 * time.Minute
)

// Server is the setup API.
type Server struct {
	b   Backend
	now func() time.Time
	// extra are routes other parts of the daemon serve behind the session
	// (the OTA sideload).
	extra []route

	mu         sync.Mutex
	misses     int
	lockedTo   time.Time
	sessions   map[string]time.Time
	management map[string]string
}

type route struct {
	pattern string
	h       http.HandlerFunc
}

// Mount adds a route served behind the session. Call it before Handler.
func (s *Server) Mount(pattern string, h http.HandlerFunc) {
	s.extra = append(s.extra, route{pattern, h})
}

// New returns a setup API over b.
func New(b Backend) *Server {
	return &Server{b: b, now: time.Now, sessions: map[string]time.Time{}, management: map[string]string{}}
}

// Reset ends every session and forgets misses (a new PIN is on the TV).
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.misses, s.lockedTo, s.sessions = 0, time.Time{}, map[string]time.Time{}
	s.management = map[string]string{}
}

// Active reports whether a phone holds a session that has not expired.
func (s *Server) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, exp := range s.sessions {
		if now.Before(exp) {
			return true
		}
	}
	return false
}

// Handler routes the API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/info", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, s.b.Info()) })
	mux.HandleFunc("POST /v1/session", s.session)
	mux.Handle("GET /v1/wifi/networks", s.authed(func(w http.ResponseWriter, r *http.Request) {
		nets, err := Networks(r.Context(), s.b)
		if err != nil {
			opProblem(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"networks": nets})
	}))
	mux.Handle("POST /v1/provision", s.authed(s.provision))
	mux.Handle("GET /v1/provision", s.authed(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, s.b.Status()) }))
	for _, r := range s.extra {
		mux.Handle(r.pattern, s.authed(r.h))
	}
	return mux
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		problem(w, http.StatusBadRequest, "bad_request", "Send {\"pin\": \"123456\"}.")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if now.Before(s.lockedTo) {
		w.Header().Set("Retry-After", strconv.Itoa(int(s.lockedTo.Sub(now).Seconds())+1))
		problem(w, http.StatusTooManyRequests, "locked", "Too many wrong PINs; wait and try again.")
		return
	}
	pin := s.b.PIN()
	if pin == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.PIN)), []byte(pin)) != 1 {
		s.misses++
		if s.misses >= FreeTries {
			lock := FirstLock << min(s.misses-FreeTries, 10)
			s.lockedTo = now.Add(min(lock, LongestLock))
		}
		problem(w, http.StatusUnauthorized, "wrong_pin", "That is not the PIN on the screen.")
		return
	}
	s.misses = 0
	raw := make([]byte, 24)
	_, _ = rand.Read(raw)
	token := base64.RawURLEncoding.EncodeToString(raw)
	exp := now.Add(SessionTTL)
	for t, e := range s.sessions {
		if !now.Before(e) {
			delete(s.sessions, t)
			delete(s.management, t)
		}
	}
	s.sessions[token] = exp
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "expires_at": exp.UTC()})
}

func (s *Server) authed(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		exp, ok := s.sessions[token]
		s.mu.Unlock()
		if token == "" || !ok || !s.now().Before(exp) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="nexiq-setup"`)
			problem(w, http.StatusUnauthorized, "no_session", "Open a session with the PIN on the screen first.")
			return
		}
		next(w, r)
	})
}

// GrantManagement upgrades this one setup session only after a separate signed
// management proof has been verified. The bearer remains inside the daemon.
func (s *Server) GrantManagement(r *http.Request, bearer string) bool {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	defer s.mu.Unlock()
	if exp, ok := s.sessions[token]; token != "" && ok && s.now().Before(exp) {
		s.management[token] = bearer
		return true
	}
	return false
}

func (s *Server) ManagementToken(r *http.Request) string {
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	defer s.mu.Unlock()
	if exp, ok := s.sessions[token]; token != "" && ok && s.now().Before(exp) {
		return s.management[token]
	}
	return ""
}

var intentPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

// Validate checks a request before anything is changed.
func Validate(req Request) (code, detail string) {
	if req.Wifi != nil {
		if n := len(req.Wifi.SSID); n == 0 || n > 32 {
			return "invalid_ssid", "The network name must be 1 to 32 bytes."
		}
		if !validPSK(req.Wifi.PSK) {
			return "invalid_psk", "The passphrase must be 8 to 63 characters (or 64 hex digits), or empty for an open network."
		}
	}
	if req.ClaimIntent != "" && !intentPattern.MatchString(req.ClaimIntent) {
		return "invalid_claim_intent", "That claim intent is not one the NEXIQ app made."
	}
	if req.Timezone != "" {
		if _, err := time.LoadLocation(req.Timezone); err != nil || req.Timezone == "Local" {
			return "invalid_timezone", "Use an IANA time zone such as Europe/London."
		}
	}
	if len(req.Name) > 120 {
		return "invalid_name", "Names are at most 120 characters."
	}
	return "", ""
}

func validPSK(psk string) bool {
	switch n := len(psk); {
	case n == 0:
		return true
	case n == 64:
		for _, c := range psk {
			if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
				return false
			}
		}
		return true
	case n >= 8 && n <= 63:
		for _, c := range psk {
			if c < 0x20 || c > 0x7e {
				return false
			}
		}
		return true
	}
	return false
}

func (s *Server) provision(w http.ResponseWriter, r *http.Request) {
	var req Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		problem(w, http.StatusBadRequest, "bad_request", "The request is not valid JSON of the expected shape.")
		return
	}
	req.ManagementToken = s.ManagementToken(r)
	st, err := Provision(s.b, req)
	if err != nil {
		opProblem(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, st)
}

func opProblem(w http.ResponseWriter, err error) {
	var op *OpError
	if errors.As(err, &op) {
		problem(w, op.Status, op.Code, op.Detail)
		return
	}
	problem(w, http.StatusInternalServerError, "failed", err.Error())
}

func problem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "code": code, "detail": detail})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
