package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/nexiq/signage/cloud/internal/obs"
)

func TestRequestIDs(t *testing.T) {
	var seen string
	h := RequestIDs()(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = RequestID(r.Context())
	}))

	for _, tc := range []struct {
		name, in string
		keep     bool
	}{
		{"absent", "", false},
		{"from a proxy", "4bf92f3577b34da6a3ce929d0e0e4736", true},
		{"too short", "abc", false},
		{"log injection", "abcdefgh\nlevel=error", false},
		{"too long", strings.Repeat("a", 129), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.in != "" {
				r.Header.Set(RequestIDHeader, tc.in)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if seen == "" || w.Header().Get(RequestIDHeader) != seen {
				t.Fatalf("id %q, header %q", seen, w.Header().Get(RequestIDHeader))
			}
			if (seen == tc.in) != tc.keep {
				t.Fatalf("incoming %q, used %q", tc.in, seen)
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct {
		name, peer, xff, want string
	}{
		{"direct client", "203.0.113.9:4000", "", "203.0.113.9"},
		{"untrusted peer cannot forge", "203.0.113.9:4000", "198.51.100.1", "203.0.113.9"},
		{"behind the load balancer", "10.0.0.2:4000", "198.51.100.1", "198.51.100.1"},
		{"client-supplied hops are ignored", "10.0.0.2:4000", "1.2.3.4, 198.51.100.1", "198.51.100.1"},
		{"chained proxies", "10.0.0.2:4000", "198.51.100.1, 10.0.0.7", "198.51.100.1"},
		{"only proxies", "10.0.0.2:4000", "10.0.0.5", "10.0.0.5"},
		{"malformed header", "10.0.0.2:4000", "198.51.100.1, bogus", "10.0.0.2"},
		{"mapped IPv4", "[::ffff:10.0.0.2]:4000", "198.51.100.1", "198.51.100.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tc.peer
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := clientIP(r, trusted).String(); got != tc.want {
				t.Fatalf("clientIP = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := SecurityHeaders(HSTSOn)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'")
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	for k, want := range map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Strict-Transport-Security": "max-age=63072000; includeSubDomains",
		"Content-Security-Policy":   "default-src 'self'", // the handler's own policy wins
	} {
		if got := w.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	w = httptest.NewRecorder()
	SecurityHeaders(NoHSTS)(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS sent without TLS in front")
	}
	w = httptest.NewRecorder()
	SecurityHeaders(HSTSPreload)(http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := w.Header().Get("Strict-Transport-Security"); got != "max-age=63072000; includeSubDomains; preload" {
		t.Errorf("preload: %q", got)
	}
	if w.Header().Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" {
		t.Errorf("default CSP = %q", w.Header().Get("Content-Security-Policy"))
	}
}

func TestRecoverAnswersWithAProblem(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	h := Chain(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }),
		RequestIDs(), Recover(log))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/x", nil))

	if w.Code != http.StatusInternalServerError || w.Header().Get("Content-Type") != ProblemContentType {
		t.Fatalf("status %d, type %q", w.Code, w.Header().Get("Content-Type"))
	}
	var p Problem
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Status != 500 || p.Code != "internal" || p.RequestID == "" || p.Instance != "/v1/x" {
		t.Fatalf("problem = %+v", p)
	}
	if strings.Contains(p.Detail, "boom") {
		t.Fatal("the panic value leaked to the client")
	}
	if !strings.Contains(logs.String(), "boom") {
		t.Fatal("the panic was not logged")
	}
}

func TestRecoverKeepsAbortHandler(t *testing.T) {
	h := Recover(slog.New(slog.DiscardHandler))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		if v := recover(); v == nil || !errors.Is(v.(error), http.ErrAbortHandler) {
			t.Fatalf("recovered %v, want http.ErrAbortHandler to propagate", v)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestObserve(t *testing.T) {
	var logs bytes.Buffer
	log := obs.NewLogger(&logs, "json", slog.LevelInfo)
	reg := prometheus.NewRegistry()
	m := NewMetrics(reg)
	h := Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetRoute(r.Context(), "GET /v1/devices/{id}")
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("short and stout"))
	}), RequestIDs(), ClientIPs(nil), Observe(log, m))

	r := httptest.NewRequest(http.MethodGet, "/v1/devices/dev_1?token=secret", nil)
	h.ServeHTTP(httptest.NewRecorder(), r)

	var rec map[string]any
	if err := json.Unmarshal(logs.Bytes(), &rec); err != nil {
		t.Fatalf("%v: %s", err, logs.String())
	}
	if rec["route"] != "GET /v1/devices/{id}" || rec["status"] != float64(418) || rec["bytes"] != float64(15) {
		t.Fatalf("log = %v", rec)
	}
	if rec["request_id"] == nil || rec["client_ip"] != "192.0.2.1" {
		t.Fatalf("log = %v", rec)
	}
	if strings.Contains(logs.String(), "secret") {
		t.Fatal("the query string was logged")
	}
	if got := testutil.ToFloat64(m.requests.WithLabelValues("GET /v1/devices/{id}", "418")); got != 1 {
		t.Fatalf("requests counter = %v", got)
	}
}

func TestObserveLabelsUnmatchedRoutes(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	h := Observe(slog.New(slog.DiscardHandler), m)(http.NotFoundHandler())
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/random/dev_123", nil))
	if got := testutil.ToFloat64(m.requests.WithLabelValues("unmatched", "404")); got != 1 {
		t.Fatalf("unmatched counter = %v", got)
	}
}

func TestHijackedRequestsAreNotLatencies(t *testing.T) {
	m := NewMetrics(prometheus.NewRegistry())
	h := Observe(slog.New(slog.DiscardHandler), m)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		SetRoute(r.Context(), "GET /ws")
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	srv := httptest.NewServer(h)
	defer srv.Close()
	res, err := http.Get(srv.URL) //nolint:noctx // test
	if err == nil {
		res.Body.Close()
	}
	// The client sees the connection close before the server's goroutine
	// has returned through the middleware: wait for it to count.
	deadline := time.Now().Add(5 * time.Second)
	for testutil.ToFloat64(m.requests.WithLabelValues("GET /ws", "101")) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := testutil.ToFloat64(m.requests.WithLabelValues("GET /ws", "101")); got != 1 {
		t.Fatalf("requests counter = %v", got)
	}
	if n := testutil.CollectAndCount(m.duration); n != 0 {
		t.Fatalf("a hijacked connection was observed as a latency (%d series)", n)
	}
}

func TestBodyLimit(t *testing.T) {
	var readErr error
	h := BodyLimit(8)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", strings.NewReader("123456789")))
	var tooBig *http.MaxBytesError
	if !errors.As(readErr, &tooBig) {
		t.Fatalf("read error = %v, want *http.MaxBytesError", readErr)
	}
}

func TestSecurityTxt(t *testing.T) {
	exp := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	h := SecurityTxt("mailto:security@nexiq.app", "https://app.nexiq.app/security", exp)
	r := httptest.NewRequest(http.MethodGet, "/.well-known/security.txt", nil)
	r.Host = "acme.nexiq.app"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	body := w.Body.String()
	for _, line := range []string{
		"Contact: mailto:security@nexiq.app\n",
		"Expires: 2027-03-01T00:00:00Z\n",
		"Policy: https://app.nexiq.app/security\n",
		"Canonical: https://acme.nexiq.app/.well-known/security.txt\n",
	} {
		if !strings.Contains(body, line) {
			t.Errorf("missing %q in\n%s", line, body)
		}
	}
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("%d %s", w.Code, w.Header().Get("Content-Type"))
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/.well-known/security.txt", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", w.Code)
	}
}
