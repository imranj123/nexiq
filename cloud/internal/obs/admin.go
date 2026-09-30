package obs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/pprof"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Check is one readiness condition, such as "the database answers".
type Check struct {
	Name string
	Fn   func(context.Context) error
}

// Health decides readiness: every check must pass and the process must not be
// shutting down. Liveness only says the process is up: a database outage must
// not make Kubernetes restart every pod.
type Health struct {
	mu       sync.Mutex
	checks   []Check
	draining atomic.Bool
}

// Add registers a readiness check.
func (h *Health) Add(name string, fn func(context.Context) error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.checks = append(h.checks, Check{Name: name, Fn: fn})
}

// SetDraining makes the process report not-ready from now on, so load
// balancers stop sending it work while it shuts down.
func (h *Health) SetDraining() { h.draining.Store(true) }

// Ready runs every check concurrently and returns each one's outcome, "ok"
// or the error text.
func (h *Health) Ready(ctx context.Context) (bool, map[string]string) {
	h.mu.Lock()
	checks := append([]Check(nil), h.checks...)
	h.mu.Unlock()

	results := make(map[string]string, len(checks)+1)
	ok := !h.draining.Load()
	if !ok {
		results["shutdown"] = "draining"
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, c := range checks {
		wg.Go(func() {
			cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			res := "ok"
			if err := c.Fn(cctx); err != nil {
				res = err.Error()
			}
			mu.Lock()
			defer mu.Unlock()
			results[c.Name] = res
			if res != "ok" {
				ok = false
			}
		})
	}
	wg.Wait()
	return ok, results
}

// AdminHandler serves the internal endpoints: /livez, /readyz, /metrics and
// /debug/pprof. It must only be reachable from inside the cluster.
func AdminHandler(reg *prometheus.Registry, health *Health) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ok, results := health.Ready(r.Context())
		status, code := "ok", http.StatusOK
		if !ok {
			status, code = "unavailable", http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "checks": results, "build": BuildInfo()})
	})
	mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg, EnableOpenMetrics: true}))
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}
