package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// route is filled in by the handler that matched the request, and read by
// the access log and metrics after it returns.
type route struct{ name string }

// SetRoute records the route template that matched the request (for example
// "GET /v1/devices/{id}"). Logs, metrics and trace spans are keyed by it, so
// ids in paths never become label values.
func SetRoute(ctx context.Context, name string) {
	if r, ok := ctx.Value(routeKey).(*route); ok {
		r.name = name
	}
	span := trace.SpanFromContext(ctx)
	span.SetName(name)
	span.SetAttributes(attribute.String("http.route", name))
}

// Observe logs one line per request and records request metrics. Query
// strings are never logged: older devices still send credentials in them.
func Observe(log *slog.Logger, m *Metrics) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rt := &route{}
			r = r.WithContext(context.WithValue(r.Context(), routeKey, rt))
			rw := wrap(w)
			m.inFlight.Inc()
			defer m.inFlight.Dec()

			next.ServeHTTP(rw, r)

			name := rt.name
			if name == "" {
				name = "unmatched"
			}
			elapsed := time.Since(start)
			code := strconv.Itoa(rw.status)
			m.requests.WithLabelValues(name, code).Inc()
			if !rw.hijacked { // a websocket's lifetime is not a latency
				m.duration.WithLabelValues(name).Observe(elapsed.Seconds())
			}

			level := slog.LevelInfo
			if rw.status >= 500 {
				level = slog.LevelError
			}
			log.LogAttrs(r.Context(), level, "request",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.String("route", name),
				slog.Int("status", rw.status),
				slog.Int64("bytes", rw.bytes),
				slog.Duration("duration", elapsed),
				slog.String("client_ip", ClientIP(r.Context()).String()),
				slog.String("user_agent", truncate(r.UserAgent(), 200)),
			)
		})
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Metrics are the HTTP server's Prometheus metrics.
type Metrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight prometheus.Gauge
}

// NewMetrics registers the HTTP metrics on reg.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "nexiq_http_requests_total",
			Help: "HTTP requests by route and status code.",
		}, []string{"route", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "nexiq_http_request_duration_seconds",
			Help:    "HTTP request latency by route (websockets excluded).",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
		}, []string{"route"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "nexiq_http_in_flight_requests",
			Help: "Requests being served, websockets included.",
		}),
	}
	reg.MustRegister(m.requests, m.duration, m.inFlight)
	return m
}

// BodyLimit caps request bodies. The typed API sets tighter limits per
// operation; this is the backstop for everything else.
func BodyLimit(n int64) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && r.Body != http.NoBody {
				r.Body = http.MaxBytesReader(w, r.Body, n)
			}
			next.ServeHTTP(w, r)
		})
	}
}
