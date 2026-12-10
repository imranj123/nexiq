package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/testdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

type trustFixture struct {
	s        *store.Store
	platform *pgxpool.Pool
	org      *store.Organization
	other    *store.Organization
}

func newTrust(t *testing.T) *trustFixture {
	t.Helper()
	platform, tenant := testdb.NewPools(t)
	s := store.New(platform, tenant)
	ctx := context.Background()
	org, err := s.CreateOrg(ctx, "Acme", "acme")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateOrg(ctx, "Globex", "globex")
	if err != nil {
		t.Fatal(err)
	}
	return &trustFixture{s: s, platform: platform, org: org, other: other}
}

// key makes a device key and returns its public DER and id.
func key(t *testing.T) ([]byte, string) {
	t.Helper()
	k, err := devicewire.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	der, err := devicewire.PublicDER(k)
	if err != nil {
		t.Fatal(err)
	}
	return der, devicewire.DeviceID(der)
}

func (f *trustFixture) enroll(t *testing.T) (*store.DeviceTrust, []byte) {
	t.Helper()
	der, _ := key(t)
	d, err := f.s.EnrollDevice(context.Background(), store.Enrollment{PublicKey: der, Board: "rpi4_64", Timezone: "Europe/London"}, store.EnrollTOFU)
	if err != nil {
		t.Fatal(err)
	}
	return d, der
}

func TestEnrollmentDerivesTheIDFromTheKey(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	d, der := f.enroll(t)
	if d.ID != devicewire.DeviceID(der) || d.Status != store.DeviceUnassigned || d.Claimed() {
		t.Fatalf("enrolled %+v", d)
	}
	again, err := f.s.EnrollDevice(ctx, store.Enrollment{PublicKey: der}, store.EnrollTOFU)
	if err != nil || again.ID != d.ID {
		t.Fatalf("re-enroll: %+v %v", again, err)
	}
	// Allowlist: a key nobody registered is refused; a registered one is admitted.
	der2, _ := key(t)
	if _, err := f.s.EnrollDevice(ctx, store.Enrollment{PublicKey: der2}, store.EnrollAllowlist); !errors.Is(err, store.ErrNotEnrolled) {
		t.Fatalf("allowlist, unknown key: %v", err)
	}
	unit, err := f.s.RegisterDeviceKey(ctx, der2, "NQ-1", "rpi4", "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.s.EnrollDevice(ctx, store.Enrollment{PublicKey: der2, Board: "rpi4_64"}, store.EnrollAllowlist)
	if err != nil || got.ID != unit.ID {
		t.Fatalf("allowlist, registered key: %+v %v", got, err)
	}
	if _, err := f.s.RegisterDeviceKey(ctx, der2, "NQ-2", "rpi4", ""); !errors.Is(err, store.ErrKeyTaken) {
		t.Fatalf("second registration of a key: %v", err)
	}
	if _, err := f.s.RegisterDeviceKey(ctx, []byte("junk"), "NQ-3", "rpi4", ""); err == nil {
		t.Fatal("registered a non-key")
	}
	if _, err := f.s.RetireDevice(ctx, unit.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.EnrollDevice(ctx, store.Enrollment{PublicKey: der2}, store.EnrollTOFU); !errors.Is(err, store.ErrRetired) {
		t.Fatalf("retired unit: %v", err)
	}
}

func TestAPairingCodeClaimsOnceWhateverWayItIsTyped(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	d, _ := f.enroll(t)
	p, err := f.s.IssuePairing(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Code) != devicewire.CodeLength || p.LinkToken == "" || time.Until(p.ExpiresAt) < 14*time.Minute {
		t.Fatalf("pairing %+v", p)
	}
	typed := devicewire.FormatCode(p.Code)
	claimed, err := f.s.ClaimByCode(ctx, f.org.ID, "", " "+typed+" ", "Lobby")
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if claimed.OrgID != f.org.ID || claimed.Name != "Lobby" || claimed.Status != store.DeviceActive {
		t.Fatalf("claimed %+v", claimed)
	}
	if _, err := f.s.ClaimByCode(ctx, f.other.ID, "", p.Code, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second claim: %v", err)
	}
	if _, err := f.s.ClaimByLink(ctx, f.other.ID, "", p.LinkToken, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("link after the code was used: %v", err)
	}
	// A claimed device gets no new code.
	if _, err := f.s.IssuePairing(ctx, d.ID); !errors.Is(err, store.ErrNotClaimable) {
		t.Fatalf("code for a claimed device: %v", err)
	}
}

// A screen that reconnects while a phone claims it is issued a new code:
// IssuePairing holds the screen's device row, then writes its pairing row.
// The claim must take the two in the same order, or Postgres aborts one of
// them with a deadlock and the phone's claim fails.
func TestAClaimAndANewCodeForTheSameScreenDontDeadlock(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	d, _ := f.enroll(t)
	p, err := f.s.IssuePairing(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}

	// IssuePairing's first half: the device row, held.
	issuing, err := f.platform.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = issuing.Rollback(ctx) }()
	if _, err := issuing.Exec(ctx, `UPDATE devices SET status = status WHERE id = $1`, d.ID); err != nil {
		t.Fatal(err)
	}

	claimed := make(chan error, 1)
	go func() {
		_, err := f.s.ClaimByCode(ctx, f.org.ID, "", p.Code, "Lobby")
		claimed <- err
	}()
	waitForALockWait(t, f.platform)

	// Its second half: the pairing row (the code stays the one typed).
	if _, err := issuing.Exec(ctx, `UPDATE device_pairing SET issued_at = now() WHERE device_id = $1`, d.ID); err != nil {
		t.Fatalf("issuing a code while the screen is claimed: %v", err)
	}
	if err := issuing.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-claimed:
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the claim never finished")
	}
}

// waitForALockWait returns once a session on the test's database waits on
// another's lock.
func waitForALockWait(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		var waiting bool
		if err := pool.QueryRow(context.Background(),
			`SELECT EXISTS (SELECT 1 FROM pg_stat_activity
			  WHERE datname = current_database() AND cardinality(pg_blocking_pids(pid)) > 0)`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
	}
	t.Fatal("no session waited on a lock")
}

func TestClaimByLinkAndExpiry(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	d, _ := f.enroll(t)
	p, err := f.s.IssuePairing(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A new code replaces the old one.
	p2, err := f.s.IssuePairing(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ClaimByCode(ctx, f.org.ID, "", p.Code, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("replaced code still claims: %v", err)
	}
	if _, err := f.platform.Exec(ctx, `UPDATE device_pairing SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ClaimByLink(ctx, f.org.ID, "", p2.LinkToken, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expired link claims: %v", err)
	}
	p3, _ := f.s.IssuePairing(ctx, d.ID)
	if got, err := f.s.ClaimByLink(ctx, f.org.ID, "", p3.LinkToken, ""); err != nil || got.OrgID != f.org.ID {
		t.Fatalf("link claim: %v", err)
	}
}

func TestAShippedUnitIsClaimableOnlyByItsOrganization(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	der, _ := key(t)
	unit, err := f.s.RegisterDeviceKey(ctx, der, "NQ-9", "rpi4", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.AssignDevice(ctx, unit.ID, f.org.ID, "", true); err != nil {
		t.Fatal(err)
	}
	p, err := f.s.IssuePairing(ctx, unit.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ClaimByCode(ctx, f.other.ID, "", p.Code, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another org claimed a shipped unit: %v", err)
	}
	if got, err := f.s.ClaimByCode(ctx, f.org.ID, "", p.Code, ""); err != nil || got.OrgID != f.org.ID {
		t.Fatalf("its org: %v", err)
	}
}

func TestClaimRefusesAnotherOrgsWorkspaceAndTooManyCodes(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	ws, err := f.s.CreateWorkspace(ctx, f.other.ID, "Theirs")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := f.enroll(t)
	p, _ := f.s.IssuePairing(ctx, d.ID)
	if _, err := f.s.ClaimByCode(ctx, f.org.ID, ws.ID, p.Code, ""); !errors.Is(err, store.ErrInvalidReference) {
		t.Fatalf("claim into another org's workspace: %v", err)
	}
	var last error
	for range 25 {
		_, last = f.s.IssuePairing(ctx, d.ID)
	}
	if !errors.Is(last, store.ErrPairingRateLimited) {
		t.Fatalf("25 codes in a row: %v", last)
	}
}

func TestClaimIntents(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	ws, err := f.s.CreateWorkspace(ctx, f.org.ID, "Front")
	if err != nil {
		t.Fatal(err)
	}
	intent, token, err := f.s.CreateClaimIntent(ctx, f.org.ID, ws.ID, "Counter", "")
	if err != nil {
		t.Fatal(err)
	}
	if intent.Status(time.Now()) != store.IntentPending || token == "" {
		t.Fatalf("intent %+v", intent)
	}
	d, _ := f.enroll(t)
	dev, reason, err := f.s.RedeemClaimIntent(ctx, d.ID, token)
	if err != nil || reason != "" || dev.OrgID != f.org.ID || dev.WorkspaceID != ws.ID || dev.Name != "Counter" {
		t.Fatalf("redeem: %+v %q %v", dev, reason, err)
	}
	// The same device presenting it again (a reconnect) is fine; another is not.
	if again, reason, err := f.s.RedeemClaimIntent(ctx, d.ID, token); err != nil || reason != "" || again.ID != d.ID {
		t.Fatalf("again: %q %v", reason, err)
	}
	d2, _ := f.enroll(t)
	if _, reason, _ := f.s.RedeemClaimIntent(ctx, d2.ID, token); reason != devicewire.RejectUsed {
		t.Fatalf("second device: %q", reason)
	}
	got, err := f.s.ClaimIntentByID(ctx, f.org.ID, intent.ID)
	if err != nil || got.Status(time.Now()) != store.IntentClaimed || got.DeviceID != d.ID {
		t.Fatalf("after: %+v %v", got, err)
	}
	if _, err := f.s.ClaimIntentByID(ctx, f.other.ID, intent.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another org reads the intent: %v", err)
	}
	if _, reason, _ := f.s.RedeemClaimIntent(ctx, d2.ID, "not-a-token"); reason != devicewire.RejectInvalid {
		t.Fatalf("unknown token: %q", reason)
	}
	// Expired.
	_, tok2, _ := f.s.CreateClaimIntent(ctx, f.org.ID, "", "", "")
	if _, err := f.platform.Exec(ctx, `UPDATE claim_intents SET expires_at = now() - interval '1 second' WHERE used_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	if _, reason, _ := f.s.RedeemClaimIntent(ctx, d2.ID, tok2); reason != devicewire.RejectExpired {
		t.Fatalf("expired: %q", reason)
	}
	// Shipped to another organization: wrong_org, and the intent says so.
	der3, _ := key(t)
	unit, _ := f.s.RegisterDeviceKey(ctx, der3, "NQ-5", "rpi4", "")
	if _, err := f.s.AssignDevice(ctx, unit.ID, f.other.ID, "", true); err != nil {
		t.Fatal(err)
	}
	i3, tok3, _ := f.s.CreateClaimIntent(ctx, f.org.ID, "", "", "")
	if _, reason, _ := f.s.RedeemClaimIntent(ctx, unit.ID, tok3); reason != devicewire.RejectWrongOrg {
		t.Fatalf("shipped elsewhere: %q", reason)
	}
	if got, _ := f.s.ClaimIntentByID(ctx, f.org.ID, i3.ID); got.Status(time.Now()) != store.IntentRejected {
		t.Fatalf("rejected intent reads %q", got.Status(time.Now()))
	}
}

func TestCloneStrikes(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	d, _ := f.enroll(t)
	online := func() {
		t.Helper()
		if _, err := f.platform.Exec(ctx, `INSERT INTO gateway_instances (instance_id) VALUES ('gw') ON CONFLICT DO NOTHING`); err != nil {
			t.Fatal(err)
		}
		if _, err := f.platform.Exec(ctx,
			`INSERT INTO device_sessions (device_id, session_id, instance_id) VALUES ($1, 's', 'gw')
			 ON CONFLICT (device_id) DO UPDATE SET session_id = 's'`, d.ID); err != nil {
			t.Fatal(err)
		}
	}
	start, err := f.s.BeginSession(ctx, d.ID, "boot-a")
	if err != nil || start.Epoch != 1 || start.Strike {
		t.Fatalf("first: %+v %v", start, err)
	}
	online()
	// The same boot reconnecting is no strike.
	if s, _ := f.s.BeginSession(ctx, d.ID, "boot-a"); s.Strike || s.Epoch != 2 {
		t.Fatalf("same boot: %+v", s)
	}
	// Two units with one key take turns: strikes, then suspicion, once.
	var suspected int
	for i, boot := range []string{"boot-b", "boot-a", "boot-b", "boot-a"} {
		s, err := f.s.BeginSession(ctx, d.ID, boot)
		if err != nil || !s.Strike {
			t.Fatalf("takeover %d: %+v %v", i, s, err)
		}
		if s.Suspected {
			suspected++
		}
	}
	if suspected != 1 {
		t.Fatalf("suspected %d times", suspected)
	}
	tr, _ := f.s.DeviceTrustByID(ctx, d.ID)
	if tr.CloneSuspectedAt == nil {
		t.Fatal("not flagged")
	}
	if err := f.s.ClearCloneSuspicion(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if tr, _ := f.s.DeviceTrustByID(ctx, d.ID); tr.CloneSuspectedAt != nil {
		t.Fatal("still flagged")
	}
}

func TestCommandsQueueAndComplete(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	d, _ := f.enroll(t)
	p, _ := f.s.IssuePairing(ctx, d.ID)
	if _, err := f.s.ClaimByCode(ctx, f.org.ID, "", p.Code, ""); err != nil {
		t.Fatal(err)
	}
	c, err := f.s.QueueCommand(ctx, f.org.ID, d.ID, "display_power", []byte(`{"on":false}`), time.Minute, "")
	if err != nil || c.Status != store.CommandQueued {
		t.Fatalf("queue: %+v %v", c, err)
	}
	if _, err := f.s.QueueCommand(ctx, f.other.ID, d.ID, "reboot", nil, time.Minute, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another org's command: %v", err)
	}
	taken, err := f.s.TakeCommands(ctx, d.ID)
	if err != nil || len(taken) != 1 || taken[0].Status != store.CommandSent {
		t.Fatalf("take: %v %v", taken, err)
	}
	if again, _ := f.s.TakeCommands(ctx, d.ID); len(again) != 0 {
		t.Fatal("taken twice")
	}
	other, _ := f.enroll(t)
	if err := f.s.CompleteCommand(ctx, other.ID, c.ID, store.CommandSucceeded, "", nil); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another device completed it: %v", err)
	}
	if err := f.s.CompleteCommand(ctx, d.ID, c.ID, store.CommandSucceeded, "", nil); err != nil {
		t.Fatal(err)
	}
	list, _ := f.s.DeviceCommands(ctx, f.org.ID, d.ID, 10)
	if len(list) != 1 || list[0].Status != store.CommandSucceeded || list[0].CompletedAt == nil {
		t.Fatalf("history: %+v", list)
	}
	// An unanswered one expires; leaving the organization clears history.
	if _, err := f.s.QueueCommand(ctx, f.org.ID, d.ID, "reboot", nil, time.Millisecond, ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if n, err := f.s.ExpireCommands(ctx); err != nil || n != 1 {
		t.Fatalf("expire: %d %v", n, err)
	}
	if err := f.s.UnassignDevice(ctx, f.org.ID, d.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	_ = f.platform.QueryRow(ctx, `SELECT count(*) FROM device_commands WHERE device_id = $1`, d.ID).Scan(&left)
	if left != 0 {
		t.Fatalf("%d commands outlived the claim", left)
	}
}
