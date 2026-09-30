package identity_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestTheIdentitySurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	first, err := identity.LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !devicewire.ValidDeviceID(first.ID()) || first.ID() != devicewire.DeviceID(first.PublicDER()) {
		t.Fatalf("id %q", first.ID())
	}
	info, err := os.Stat(filepath.Join(dir, identity.FileName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", info, err)
	}
	again, err := identity.LoadOrCreate(dir)
	if err != nil || again.ID() != first.ID() {
		t.Fatalf("after restart: %v %v", again, err)
	}
	nonce := []byte("0123456789abcdef0123456789abcdef")
	sig, err := again.SignHello(nonce, "devices.nexiq.app")
	if err != nil {
		t.Fatal(err)
	}
	if err := devicewire.VerifyHello(first.PublicDER(), nonce, first.ID(), "devices.nexiq.app", sig); err != nil {
		t.Fatalf("the cloud would refuse it: %v", err)
	}
}

func TestAnUnreadableKeyIsSetAsideNotLost(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, identity.FileName)
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := identity.LoadOrCreate(dir)
	if !errors.Is(err, identity.ErrReplaced) || id == nil {
		t.Fatalf("got %v %v", id, err)
	}
	matches, _ := filepath.Glob(path + ".unreadable-*")
	if len(matches) != 1 {
		t.Fatalf("the old key was not kept: %v", matches)
	}
}
