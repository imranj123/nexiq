package app_test

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/app"
	"github.com/nexiq/signage/cloud/internal/config"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// freeAddr returns a loopback address nothing listens on.
func freeAddr(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

func get(t *testing.T, url string) (int, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	_ = res.Body.Close()
	return res.StatusCode, nil
}

// Kubernetes routes traffic to a pod as soon as /readyz passes, so readiness
// must never come before the public listener accepts connections; on SIGTERM
// the process must report not-ready, finish, and return cleanly.
func TestReadyOnlyWhenServingAndGracefulStop(t *testing.T) {
	url, _ := testdb.NewWithURL(t)
	cfg := &config.Config{
		Env:              config.Development,
		InstanceID:       "test-gateway",
		HTTPAddr:         freeAddr(t),
		AdminAddr:        freeAddr(t),
		DatabaseURL:      url,
		DatabaseMaxConns: 4,
		ShutdownDelay:    200 * time.Millisecond,
		ShutdownTimeout:  5 * time.Second,
		GatewayDrain:     100 * time.Millisecond,
		DataKey:          make([]byte, 32),
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- app.Run(ctx, cfg, slog.New(slog.DiscardHandler), []app.Role{app.RoleAPI, app.RoleGateway})
	}()

	ready := false
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
		select {
		case err := <-done:
			t.Fatalf("Run stopped before becoming ready: %v", err)
		default:
		}
		code, err := get(t, "http://"+cfg.AdminAddr+"/readyz")
		if err == nil && code == http.StatusOK {
			ready = true
			// The moment readiness passes, the public listener must answer.
			if code, err := get(t, "http://"+cfg.HTTPAddr+"/v1/me"); err != nil || code != http.StatusUnauthorized {
				t.Fatalf("ready, but the API answered %d, %v", code, err)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !ready {
		t.Fatal("never became ready")
	}

	stop()
	// During the shutdown delay the process keeps serving but is not ready.
	time.Sleep(50 * time.Millisecond)
	if code, err := get(t, "http://"+cfg.AdminAddr+"/readyz"); err != nil || code != http.StatusServiceUnavailable {
		t.Fatalf("draining: readyz answered %d, %v; want 503", code, err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after shutdown")
	}
}
