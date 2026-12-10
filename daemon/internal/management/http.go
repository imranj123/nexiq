package management

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type (
	peerKey       struct{}
	trustedKey    struct{}
	authorizedKey struct{}
)

// Trusted and Authorized are set only after kernel peer checking on the private
// socket. HTTP headers cannot manufacture either permission on the player API.
func Trusted(ctx context.Context) bool { value, _ := ctx.Value(trustedKey{}).(bool); return value }

func Authorized(ctx context.Context) bool {
	value, _ := ctx.Value(authorizedKey{}).(bool)
	return value
}

type ServerOptions struct {
	AllowedUID uint32
	Binding    func() (device, organization string)
	Changed    func()
	Next       http.Handler
}

type Server struct {
	manager *Manager
	options ServerOptions
	mu      sync.Mutex
	pending string
}

func NewServer(manager *Manager, options ServerOptions) *Server {
	return &Server{manager: manager, options: options}
}

func (s *Server) refresh() error {
	if s.options.Binding == nil {
		return nil
	}
	device, organization := s.options.Binding()
	return s.manager.Bind(device, organization)
}

func (s *Server) changed() {
	if s.options.Changed != nil {
		s.options.Changed()
	}
}

// Approve accepts only the separately signed management purpose. Its bearer is
// held for one private socket claim, never sent through SSE or command results.
func (s *Server) Approve(grant string) error {
	_, err := s.ApproveSession(grant)
	return err
}

// ApproveSession is also used to upgrade one already authenticated phone setup
// session. Its bearer stays in daemon memory; setup authentication alone never
// creates it. The shell can claim the same owner-authorized session privately.
func (s *Server) ApproveSession(grant string) (string, error) {
	if err := s.refresh(); err != nil {
		return "", err
	}
	token, err := s.manager.UnlockGrant(grant)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.pending = token
	s.mu.Unlock()
	s.changed()
	return token, nil
}

// ApprovePIN upgrades an authenticated phone transport using the separately
// configured offline management PIN, with the same durable guessing limits.
func (s *Server) ApprovePIN(pin string) (string, error) {
	if err := s.refresh(); err != nil {
		return "", err
	}
	token, err := s.manager.UnlockPIN(pin)
	if err == nil {
		s.mu.Lock()
		s.pending = token
		s.mu.Unlock()
	}
	s.changed()
	return token, err
}

func (s *Server) HTTPServer() *http.Server {
	return &http.Server{
		Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
		ConnContext: func(ctx context.Context, connection net.Conn) context.Context {
			uid, err := connectionUID(connection)
			if err != nil {
				return ctx
			}
			return context.WithValue(ctx, peerKey{}, uid)
		},
	}
}

func bearer(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || scheme != "Bearer" || len(token) > 128 {
		return ""
	}
	return token
}

func jsonResponse(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func requestJSON(w http.ResponseWriter, r *http.Request, value any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(value) != nil || decoder.Decode(&extra) != io.EOF {
		jsonResponse(w, 400, map[string]string{"error": "invalid_request", "message": "Invalid management request."})
		return false
	}
	return true
}

func (s *Server) failure(w http.ResponseWriter, err error) {
	status, message := http.StatusServiceUnavailable, "Management is unavailable. Try again after restarting the device."
	code := "management_unavailable"
	switch {
	case errors.Is(err, ErrDenied):
		status, code, message = 403, "authorization_required", "Unlock management with the NEXIQ app or service PIN."
	case errors.Is(err, ErrNoPIN):
		status, code, message = 409, "pin_not_configured", "Set a service PIN through owner-authorized management."
	case errors.Is(err, ErrPINFormat):
		status, code, message = 400, "invalid_pin", "Enter eight digits."
	case errors.Is(err, ErrCooldown):
		status, code, message = 429, "pin_locked", "Too many attempts. Wait before trying again."
		w.Header().Set("Retry-After", strconv.Itoa(s.manager.Status().RetryAfterSeconds))
	}
	jsonResponse(w, status, map[string]string{"error": code, "message": message})
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/management/state", func(w http.ResponseWriter, _ *http.Request) { jsonResponse(w, 200, s.manager.Status()) })
	mux.HandleFunc("POST /v1/management/challenge", func(w http.ResponseWriter, _ *http.Request) {
		challenge, err := s.manager.Challenge()
		if err != nil {
			s.failure(w, err)
			return
		}
		s.mu.Lock()
		s.pending = ""
		s.mu.Unlock()
		s.changed()
		jsonResponse(w, 200, challenge)
	})
	mux.HandleFunc("POST /v1/management/unlock-pin", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			PIN string `json:"pin"`
		}
		if !requestJSON(w, r, &request) {
			return
		}
		token, err := s.manager.UnlockPIN(request.PIN)
		s.changed()
		if err != nil {
			s.failure(w, err)
			return
		}
		s.mu.Lock()
		s.pending = ""
		s.mu.Unlock()
		jsonResponse(w, 200, map[string]string{"token": token})
	})
	mux.HandleFunc("POST /v1/management/pin", func(w http.ResponseWriter, r *http.Request) {
		if err := s.manager.Authorize(bearer(r)); err != nil {
			s.failure(w, err)
			return
		}
		var request struct {
			PIN string `json:"pin"`
		}
		if !requestJSON(w, r, &request) {
			return
		}
		if err := s.manager.SetPIN(bearer(r), request.PIN); err != nil {
			s.failure(w, err)
			return
		}
		s.changed()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/management/lock", func(w http.ResponseWriter, _ *http.Request) {
		s.manager.Lock()
		s.mu.Lock()
		s.pending = ""
		s.mu.Unlock()
		s.changed()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/management/touch", func(w http.ResponseWriter, r *http.Request) {
		if err := s.manager.Authorize(bearer(r)); err != nil {
			s.failure(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/management/session", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		token := s.pending
		s.pending = ""
		s.mu.Unlock()
		if token == "" && s.manager.Check(bearer(r)) == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if token == "" || s.manager.Check(token) != nil {
			jsonResponse(w, 404, map[string]string{"error": "no_pending_approval"})
			return
		}
		jsonResponse(w, 200, map[string]string{"token": token})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if s.options.Next == nil {
			http.NotFound(w, r)
			return
		}
		// First-run setup and wake are checked separately by the player handler.
		// Content telemetry never acquires management authority.
		if r.Method == http.MethodPost && r.URL.Path != "/v1/player/frame" &&
			r.URL.Path != "/v1/player/pop" && r.URL.Path != "/v1/player/outputs" {
			err := s.manager.Authorize(bearer(r))
			if err == nil {
				r = r.WithContext(context.WithValue(r.Context(), authorizedKey{}, true))
			} else if r.URL.Path != "/v1/player/setup" && r.URL.Path != "/v1/player/display" && r.URL.Path != "/v1/player/network-setup" {
				s.failure(w, err)
				return
			}
		}
		s.options.Next.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uid, ok := r.Context().Value(peerKey{}).(uint32)
		if !ok || uid != s.options.AllowedUID {
			s.failure(w, ErrDenied)
			return
		}
		if err := s.refresh(); err != nil {
			s.failure(w, err)
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), trustedKey{}, true)))
	})
}
