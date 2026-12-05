package management

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func socketDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "nexiq-mgmt-")
	if err != nil {
		t.Fatal(err)
	}
	// Keep Darwin's Unix socket path below sockaddr_un's length limit.
	if len(dir) > 60 {
		_ = os.Remove(dir)
		dir, err = os.MkdirTemp("/private/tmp", "nexiq-mgmt-")
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestPrivateSocketUsesKernelCredentials(t *testing.T) {
	for _, allowed := range []bool{true, false} {
		t.Run(map[bool]string{true: "shell peer", false: "other uid"}[allowed], func(t *testing.T) {
			r := newRig(t)
			dir := socketDir(t)
			listener, err := Listen(dir)
			if err != nil {
				t.Fatal(err)
			}
			uid := uint32(os.Geteuid())
			if !allowed {
				uid++
			}
			server := NewServer(r.manager, ServerOptions{AllowedUID: uid, Binding: func() (string, string) { return "device-a", "org-a" }}).HTTPServer()
			t.Cleanup(func() { _ = server.Close(); _ = listener.Close() })
			go func() { _ = server.Serve(listener) }()
			transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", listener.Addr().String())
			}}
			t.Cleanup(transport.CloseIdleConnections)
			client := &http.Client{Transport: transport, Timeout: 2 * time.Second}
			response, err := client.Get("http://localhost/v1/management/state")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = response.Body.Close() }()
			_, _ = io.Copy(io.Discard, response.Body)
			want := 403
			if allowed {
				want = 200
			}
			if response.StatusCode != want {
				t.Fatalf("kernel peer check: got %d want %d", response.StatusCode, want)
			}
		})
	}
}

func TestSocketRestartDoesNotDeleteActiveOrForeignFiles(t *testing.T) {
	dir := socketDir(t)
	listener, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Listen(dir); err == nil {
		_ = other.Close()
		t.Fatal("replaced active socket")
	}
	_ = listener.Close()
	path := filepath.Join(dir, "management.sock")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if other, err := Listen(dir); err == nil {
		_ = other.Close()
		t.Fatal("replaced foreign file")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "keep" {
		t.Fatal("foreign file was removed")
	}
}

func TestSocketRecoversOnlyItsOwnStaleListener(t *testing.T) {
	dir := socketDir(t)
	listener, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = listener.Close()
	restarted, err := Listen(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = restarted.Close()
	if err := os.Chmod(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if listener, err := Listen(dir); err == nil {
		_ = listener.Close()
		t.Fatal("accepted group-readable runtime directory")
	}
}
