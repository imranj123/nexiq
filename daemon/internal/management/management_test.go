package management

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type rig struct {
	manager *Manager
	dir     string
	now     time.Time
	private ed25519.PrivateKey
	options Options
}

func newRig(t *testing.T) *rig {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := &rig{dir: t.TempDir(), now: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC), private: private}
	r.options = Options{Device: "device-a", Organization: "org-a", Keys: map[string]ed25519.PublicKey{"test": public}, Now: func() time.Time { return r.now }}
	r.manager, err = Open(r.dir, r.options)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) grant(t *testing.T, change func(*Grant)) string {
	t.Helper()
	challenge, err := r.manager.Challenge()
	if err != nil {
		t.Fatal(err)
	}
	g := Grant{V: 1, KeyID: "test", Type: "management", Device: "device-a", Organization: "org-a", Nonce: challenge.Nonce, Subject: "owner-a", Role: "owner", Expires: r.now.Add(time.Minute).Unix()}
	if change != nil {
		change(&g)
	}
	payload, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(r.private, payload))
}

func (r *rig) configure(t *testing.T) {
	t.Helper()
	token, err := r.manager.UnlockGrant(r.grant(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.manager.SetPIN(token, "24681357"); err != nil {
		t.Fatal(err)
	}
	r.manager.Lock()
}

func TestStartsLockedWithoutAFactoryPIN(t *testing.T) {
	r := newRig(t)
	if r.manager.Status().Unlocked || r.manager.Status().PINConfigured {
		t.Fatal("factory state unlocked or had a PIN")
	}
	if _, err := r.manager.UnlockPIN("00000000"); !errors.Is(err, ErrNoPIN) {
		t.Fatalf("default PIN: %v", err)
	}
	if err := r.manager.SetPIN("", "12345678"); !errors.Is(err, ErrDenied) {
		t.Fatalf("unauthorized PIN configuration: %v", err)
	}
}

func TestPINIsHashedAndAnOfflineSessionHasIdleAndAbsoluteExpiry(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	raw, err := os.ReadFile(filepath.Join(r.dir, "management.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "24681357") {
		t.Fatal("plaintext PIN persisted")
	}
	info, err := os.Stat(filepath.Join(r.dir, "management.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatal("credential file is not private")
	}
	if _, err := r.manager.UnlockPIN("13572468"); !errors.Is(err, ErrDenied) {
		t.Fatalf("wrong PIN: %v", err)
	}
	token, err := r.manager.UnlockPIN("24681357")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		r.now = r.now.Add(4 * time.Minute)
		if err := r.manager.Authorize(token); err != nil {
			t.Fatal(err)
		}
	}
	r.now = r.now.Add(3 * time.Minute)
	if err := r.manager.Authorize(token); !errors.Is(err, ErrDenied) {
		t.Fatalf("absolute expiry extended: %v", err)
	}
	token, err = r.manager.UnlockPIN("24681357")
	if err != nil {
		t.Fatal(err)
	}
	r.now = r.now.Add(5 * time.Minute)
	if err := r.manager.Authorize(token); !errors.Is(err, ErrDenied) {
		t.Fatalf("idle expiry: %v", err)
	}
}

func TestFiveFailuresSurviveRebootAndClockChanges(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	for i := 0; i < 5; i++ {
		if _, err := r.manager.UnlockPIN("11111111"); !errors.Is(err, ErrDenied) {
			t.Fatalf("failure %d: %v", i, err)
		}
	}
	if _, err := r.manager.UnlockPIN("24681357"); !errors.Is(err, ErrCooldown) {
		t.Fatalf("cooldown: %v", err)
	}
	r.now = r.now.Add(24 * time.Hour)
	var err error
	r.manager, err = Open(r.dir, r.options)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.manager.UnlockPIN("24681357"); !errors.Is(err, ErrCooldown) {
		t.Fatalf("reboot bypassed cooldown: %v", err)
	}
	r.now = r.now.Add(15 * time.Minute)
	if _, err := r.manager.UnlockPIN("24681357"); err != nil {
		t.Fatalf("cooldown never ended: %v", err)
	}
}

func TestApprovalIsBoundToRoleDeviceOrganizationAndFreshChallenge(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Grant)
	}{
		{"setup grant", func(g *Grant) { g.Type = "setup" }},
		{"BLE owner grant", func(g *Grant) { g.Type = "owner" }},
		{"other device", func(g *Grant) { g.Device = "device-b" }},
		{"other organization", func(g *Grant) { g.Organization = "org-b" }},
		{"operator role", func(g *Grant) { g.Role = "operator" }},
		{"expired", func(g *Grant) { g.Expires = 0 }},
		{"no subject", func(g *Grant) { g.Subject = "" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRig(t)
			if _, err := r.manager.UnlockGrant(r.grant(t, test.change)); !errors.Is(err, ErrDenied) {
				t.Fatalf("accepted invalid approval: %v", err)
			}
		})
	}
	r := newRig(t)
	grant := r.grant(t, nil)
	if _, err := r.manager.UnlockGrant(grant); err != nil {
		t.Fatal(err)
	}
	if _, err := r.manager.UnlockGrant(grant); !errors.Is(err, ErrDenied) {
		t.Fatal("approval replayed")
	}
	grant = r.grant(t, nil)
	r.now = r.now.Add(2 * time.Minute)
	if _, err := r.manager.UnlockGrant(grant); !errors.Is(err, ErrDenied) {
		t.Fatal("challenge lifetime extended")
	}
}

func TestRebootAndOwnershipChangeInvalidateSessionAndOldPIN(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	token, err := r.manager.UnlockPIN("24681357")
	if err != nil {
		t.Fatal(err)
	}
	r.manager, err = Open(r.dir, r.options)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.manager.Authorize(token); !errors.Is(err, ErrDenied) {
		t.Fatal("session survived reboot")
	}
	token, err = r.manager.UnlockPIN("24681357")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.manager.Bind("device-a", "org-b"); err != nil {
		t.Fatal(err)
	}
	if err := r.manager.Authorize(token); !errors.Is(err, ErrDenied) {
		t.Fatal("session survived owner change")
	}
	if r.manager.Status().PINConfigured {
		t.Fatal("previous owner's service PIN retained")
	}
}

func TestCorruptCredentialStateFailsClosed(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	if err := os.WriteFile(filepath.Join(r.dir, "management.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(r.dir, r.options); err == nil {
		t.Fatal("corrupt state silently reset")
	}
}

func TestConcurrentAttemptsCannotExceedTheFailureBudget(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = r.manager.UnlockPIN("00000000") }()
	}
	wg.Wait()
	if _, err := r.manager.UnlockPIN("24681357"); !errors.Is(err, ErrCooldown) {
		t.Fatalf("parallel requests bypassed throttle: %v", err)
	}
}

func TestInvalidRequestsDoNotLogOutTheAuthorizedOwner(t *testing.T) {
	r := newRig(t)
	token, err := r.manager.UnlockGrant(r.grant(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", "another-token"} {
		if err := r.manager.Authorize(invalid); !errors.Is(err, ErrDenied) {
			t.Fatal("invalid bearer accepted")
		}
		if err := r.manager.Authorize(token); err != nil {
			t.Fatal("invalid caller logged the owner out", err)
		}
	}
}

func TestPersistenceFailureLocksManagementUntilStateIsReopened(t *testing.T) {
	r := newRig(t)
	r.configure(t)
	token, err := r.manager.UnlockPIN("24681357")
	if err != nil {
		t.Fatal(err)
	}
	r.manager.path = filepath.Join(r.dir, "absent-directory", "management.json")
	if err := r.manager.SetPIN(token, "13572468"); err == nil {
		t.Fatal("write failure ignored")
	}
	if err := r.manager.Authorize(token); !errors.Is(err, ErrDenied) {
		t.Fatal("old authority survived an ambiguous write")
	}
	r.now = r.now.Add(time.Hour)
	if _, err := r.manager.UnlockPIN("24681357"); !errors.Is(err, ErrDenied) {
		t.Fatal("failed storage did not stay locked")
	}
}
