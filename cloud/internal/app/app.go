// Package app assembles the cloud's processes from their parts. cmd/nexiq-cloud
// chooses the roles; Run starts them and shuts them down in order.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/nexiq/signage/cloud/internal/auth"
	"github.com/nexiq/signage/cloud/internal/config"
	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/httpx"
	"github.com/nexiq/signage/cloud/internal/obs"
)

// Role is one part of the cloud a process runs.
type Role string

// The roles. Production runs each as its own Deployment of the same image;
// development and small installs run them all in one process.
const (
	// RoleAPI serves the HTTP API and the admin web app.
	RoleAPI Role = "api"
	// RoleGateway holds device websockets.
	RoleGateway Role = "gateway"
	// RoleWorker runs background jobs.
	RoleWorker Role = "worker"
	// RoleMedia converts uploads with ffmpeg (the media-worker image).
	RoleMedia Role = "media-worker"
)

// AllRoles is every role but the media worker, for `nexiq-cloud all`.
var AllRoles = []Role{RoleAPI, RoleGateway, RoleWorker}

// DefaultRoles is what `nexiq-cloud all` runs: every role, the media worker
// only where ffmpeg is installed (not in the distroless cloud image).
func DefaultRoles() []Role {
	roles := slices.Clone(AllRoles)
	if _, err := exec.LookPath("ffmpeg"); err == nil {
		if _, err := exec.LookPath("ffprobe"); err == nil {
			roles = append(roles, RoleMedia)
		}
	}
	return roles
}

// maxBodyBytes backs up the per-operation limits of the typed API. Media is
// still sent inline by older app builds, hence the size.
const maxBodyBytes = 16 << 20

// Run starts roles and blocks until ctx is cancelled, then shuts down: it
// reports not-ready, waits for load balancers to notice, drains devices,
// finishes in-flight requests and jobs, and closes the database last.
func Run(ctx context.Context, cfg *config.Config, log *slog.Logger, roles []Role) error {
	name := "nexiq-cloud-" + joinRoles(roles)
	log = log.With("instance", cfg.InstanceID, "roles", joinRoles(roles))

	flushTraces, err := obs.SetupTracing(ctx, "nexiq-cloud", cfg.InstanceID)
	if err != nil {
		return fmt.Errorf("tracing: %w", err)
	}
	defer func() {
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := flushTraces(fctx); err != nil {
			log.Warn("flush traces", "err", err)
		}
	}()

	reg := obs.NewRegistry()
	health := &obs.Health{}
	// Not ready until everything below has started and the public listener
	// accepts connections: probes pass before that on the admin listener, and
	// traffic sent in between would be refused.
	var started atomic.Bool
	health.Add("started", func(context.Context) error {
		if !started.Load() {
			return errors.New("starting")
		}
		return nil
	})
	log.Info("password hashing concurrency", "slots", auth.SetConcurrency(cfg.Argon2Concurrency))

	// Probes must answer while the process waits for the database or the
	// schema, so the admin listener starts first.
	var lc net.ListenConfig
	adminLn, err := lc.Listen(ctx, "tcp", cfg.AdminAddr)
	if err != nil {
		return fmt.Errorf("admin listener: %w", err)
	}
	admin := &http.Server{Handler: obs.AdminHandler(reg, health), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := admin.Serve(adminLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("admin listener stopped", "err", err)
		}
	}()
	defer func() { _ = admin.Close() }()
	log.Info("admin listener up", "addr", adminLn.Addr().String())

	// Two pools on the same login: the platform pool sees every
	// organization (sign-in, the gateway, the platform console, jobs), the
	// tenant pool only the one a transaction names — row-level security's
	// second lock behind every organization query. Each may open up to
	// NEXIQ_DATABASE_MAX_CONNS connections.
	opts := db.Options{MaxConns: cfg.DatabaseMaxConns, AppName: name, Platform: true}
	if obs.TracingEnabled() {
		opts.Tracer = otelpgx.NewTracer()
	}
	pool, err := openPool(ctx, cfg.DatabaseURL, opts, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.CheckRole(ctx, pool); err != nil {
		if cfg.Env != config.Development {
			return err
		}
		log.Warn("row-level security is off for this login; tenant isolation rests on the queries alone", "err", err)
	}
	tenantOpts := opts
	tenantOpts.Platform = false
	tenantOpts.AppName = name + "-tenant"
	tenant, err := db.Open(ctx, cfg.DatabaseURL, tenantOpts)
	if err != nil {
		return err
	}
	defer tenant.Close()
	reg.MustRegister(db.NewPoolCollector(pool))
	health.Add("database", pool.Ping)
	health.Add("schema", func(ctx context.Context) error { return db.CheckSchema(ctx, pool) })

	if cfg.AutoMigrate {
		if err := db.Migrate(ctx, pool, log); err != nil {
			return err
		}
	}
	if err := waitForSchema(ctx, pool, log); err != nil {
		return err
	}

	parts, err := assemble(ctx, cfg, log, reg, health, pool, tenant, roles)
	if err != nil {
		return err
	}
	for _, start := range parts.start {
		if err := start(ctx); err != nil {
			return err
		}
	}
	// Background loops outlive ctx: the device bus keeps delivering while
	// sockets drain, and stops after the listener has closed.
	bgCtx, stopBackground := context.WithCancel(context.WithoutCancel(ctx))
	defer stopBackground()
	var background sync.WaitGroup
	for _, run := range parts.run {
		background.Go(func() { run(bgCtx) })
	}

	var public *http.Server
	serveErr := make(chan error, 1)
	if parts.handler != nil {
		ln, err := lc.Listen(ctx, "tcp", cfg.HTTPAddr)
		if err != nil {
			return fmt.Errorf("listener: %w", err)
		}
		metrics := httpx.NewMetrics(reg)
		public = &http.Server{
			Handler: httpx.Chain(parts.handler,
				httpx.RequestIDs(),
				httpx.ClientIPs(cfg.TrustedProxies),
				httpx.Observe(log, metrics),
				httpx.Recover(log),
				httpx.SecurityHeaders(hsts(cfg)),
				httpx.BodyLimit(maxBodyBytes),
				func(h http.Handler) http.Handler { return otelhttp.NewHandler(h, "http") },
			),
			// No ReadTimeout or WriteTimeout: device websockets live for
			// days. API requests get per-request deadlines instead.
			ReadHeaderTimeout: 5 * time.Second,
			IdleTimeout:       120 * time.Second,
			MaxHeaderBytes:    64 << 10,
			ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
		}
		go func() { serveErr <- public.Serve(ln) }()
		log.Info("listening", "addr", ln.Addr().String())
	}
	started.Store(true)
	log.Info("ready", "version", obs.BuildInfo().Version)

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		return fmt.Errorf("listener stopped: %w", err)
	}

	// Graceful shutdown, bounded as a whole by ShutdownTimeout.
	log.Info("shutting down")
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
	defer cancel()
	health.SetDraining()
	if cfg.ShutdownDelay > 0 {
		select {
		case <-time.After(cfg.ShutdownDelay):
		case <-sctx.Done():
		}
	}
	for _, drain := range parts.drain {
		drain(sctx)
	}
	if public != nil {
		if err := public.Shutdown(sctx); err != nil {
			log.Warn("listener shutdown", "err", err)
		}
	}
	stopBackground()
	waitOrTimeout(sctx, &background)
	for _, stop := range slices.Backward(parts.stop) {
		stop(sctx)
	}
	log.Info("stopped")
	return nil
}

// parts is what the roles contribute to a process.
type parts struct {
	handler http.Handler                  // public listener, nil for worker-only
	start   []func(context.Context) error // before the listener opens
	run     []func(context.Context)       // background loops, until after the listener closes
	drain   []func(context.Context)       // before the listener closes
	stop    []func(context.Context)       // after it closed, in reverse order
}

func waitOrTimeout(ctx context.Context, wg *sync.WaitGroup) {
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func openPool(ctx context.Context, url string, opts db.Options, log *slog.Logger) (*pgxpool.Pool, error) {
	for attempt := 1; ; attempt++ {
		pool, err := db.Open(ctx, url, opts)
		if err == nil {
			return pool, nil
		}
		if ctx.Err() != nil {
			return nil, err
		}
		// Kubernetes may start us before the database is reachable.
		log.Warn("database unreachable; retrying", "attempt", attempt, "err", redact(err))
		select {
		case <-time.After(min(time.Duration(attempt)*time.Second, 10*time.Second)):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// waitForSchema blocks until the database has every migration this release
// needs. The migrate job runs before a rollout, so this normally returns at
// once; meanwhile the process reports not-ready.
func waitForSchema(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	var last time.Time
	for {
		err := db.CheckSchema(ctx, pool)
		if err == nil {
			return nil
		}
		if !errors.Is(err, db.ErrSchemaBehind) && ctx.Err() == nil && !isTransient(err) {
			return err
		}
		if time.Since(last) > 30*time.Second {
			log.Warn("waiting for the database schema", "err", err)
			last = time.Now()
		}
		select {
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func isTransient(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) || errors.Is(err, pgx.ErrTxClosed)
}

// redact hides a connection string's password if a driver error quotes it.
func redact(err error) string {
	s := err.Error()
	if i := strings.Index(s, "://"); i >= 0 {
		if j := strings.Index(s[i:], "@"); j > 0 {
			return s[:i+3] + "…" + s[i+j:]
		}
	}
	return s
}

func joinRoles(roles []Role) string {
	s := make([]string, len(roles))
	for i, r := range roles {
		s[i] = string(r)
	}
	return strings.Join(s, "+")
}

func has(roles []Role, r Role) bool { return slices.Contains(roles, r) }

// hsts is how strongly the deployment asks browsers for HTTPS: not at all
// in development, where nothing terminates TLS in front of it.
func hsts(cfg *config.Config) httpx.HSTS {
	switch {
	case cfg.Env == config.Development:
		return httpx.NoHSTS
	case cfg.Security.HSTSPreload:
		return httpx.HSTSPreload
	default:
		return httpx.HSTSOn
	}
}
