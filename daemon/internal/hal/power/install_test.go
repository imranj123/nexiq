package power

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/slot"
)

// answer plays nexiq-install.service: it takes the request and writes the
// outcome.
func answer(t *testing.T, dir, state, why string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		b, err := os.ReadFile(filepath.Join(dir, "install"))
		if err != nil {
			continue
		}
		var req slot.InstallRequest
		if err := json.Unmarshal(b, &req); err != nil {
			t.Error(err)
			return
		}
		_ = os.Remove(filepath.Join(dir, "install"))
		out, _ := json.Marshal(slot.InstallStatus{ID: req.ID, State: state, Error: why})
		if err := os.WriteFile(filepath.Join(dir, "install-status.json"), out, 0o600); err != nil {
			t.Error(err)
		}
		return
	}
	t.Error("no install request")
}

func TestInstallAsksAndWaits(t *testing.T) {
	dir := t.TempDir()
	f := Flags{Dir: dir, Poll: 5 * time.Millisecond}
	go answer(t, dir, slot.InstallDone, "")
	if err := f.Install(context.Background(), "/data/nexiq/daemon/ota/x.raucb"); err != nil {
		t.Fatalf("install: %v", err)
	}
	go answer(t, dir, slot.InstallFailed, "signature verification failed")
	if err := f.Install(context.Background(), "/data/nexiq/daemon/ota/x.raucb"); err == nil || err.Error() != "signature verification failed" {
		t.Fatalf("failed install: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := f.Install(ctx, "/x.raucb"); err == nil {
		t.Fatal("no answer and no error")
	}
}
