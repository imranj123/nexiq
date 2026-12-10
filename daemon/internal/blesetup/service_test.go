package blesetup_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/blesetup"
	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/protocol/devicewire"
)

// backend is a screen that joins whatever it's given.
type backend struct {
	mu       sync.Mutex
	status   setup.Status
	provided []setup.Request
}

func (b *backend) Info() setup.Info {
	return setup.Info{DeviceID: "dev", Name: "New screen", Board: "rpi4", Version: "2026.10.0"}
}
func (b *backend) PIN() string { return "123456" }
func (b *backend) Networks(context.Context) ([]hal.Network, error) {
	return []hal.Network{{SSID: "Venue", Signal: 80, Security: "wpa2"}}, nil
}

func (b *backend) Provision(r setup.Request) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.provided = append(b.provided, r)
	b.status = setup.Status{State: setup.StateConnecting}
	go func() {
		time.Sleep(50 * time.Millisecond)
		b.mu.Lock()
		b.status = setup.Status{State: setup.StateClaimed}
		b.mu.Unlock()
	}()
	return nil
}

func (b *backend) Status() setup.Status {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.status.State == "" {
		return setup.Status{State: setup.StateIdle}
	}
	return b.status
}

type owner struct {
	mu       sync.Mutex
	joined   []setup.Wifi
	change   *devicewire.WifiChange
	commands []string
	after    int
}

func (o *owner) Org() string { return "org_acme" }
func (o *owner) ChangeWifi(_ context.Context, w setup.Wifi, _ string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.joined = append(o.joined, w)
	o.change = &devicewire.WifiChange{State: devicewire.WifiJoining, SSID: w.SSID, At: time.Now()}
	return nil
}

func (o *owner) WifiStatus() *devicewire.WifiChange {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.change == nil {
		return nil
	}
	c := *o.change
	return &c
}

func (o *owner) setChange(c devicewire.WifiChange) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.change = &c
}
func (o *owner) Identify() error { return nil }
func (o *owner) Command(name string, args json.RawMessage, user string) (json.RawMessage, func(), error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.commands = append(o.commands, name+" "+string(args)+" "+user)
	return nil, func() { o.mu.Lock(); o.after++; o.mu.Unlock() }, nil
}

type fixture struct {
	radio  *fake.BLE
	server *blesetup.Server
	id     *identity.Identity
	be     *backend
	key    ed25519.PrivateKey
	events chan blesetup.Event
	cancel context.CancelFunc
}

func newFixture(t *testing.T, own blesetup.Owner) *fixture {
	t.Helper()
	id, err := identity.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pub, key, _ := ed25519.GenerateKey(nil)
	f := &fixture{radio: fake.NewBLE(), id: id, be: &backend{}, key: key, events: make(chan blesetup.Event, 64)}
	f.server = blesetup.New(blesetup.Options{
		Identity: id, Backend: f.be, Owner: own, Keys: blesetup.GrantKeys{"test": pub},
		Events: func(e blesetup.Event) { f.events <- e },
	})
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	t.Cleanup(cancel)
	svc := f.server.Service(own != nil, []byte("org beacon key"), time.Time{})
	changed := f.radio.Changed()
	go func() { _ = f.radio.Serve(ctx, svc) }()
	<-changed
	return f
}

func (f *fixture) dial(t *testing.T) (*blesetup.Client, *fake.Phone) {
	t.Helper()
	p, err := f.radio.Connect(185)
	if err != nil {
		t.Fatal(err)
	}
	c, err := blesetup.Dial(p, 185, "Ada's iPhone")
	if err != nil {
		t.Fatal(err)
	}
	return c, p
}

func (f *fixture) grant(t *testing.T, c *blesetup.Client, kind, device, org string) string {
	t.Helper()
	tok, err := blesetup.SignGrant(blesetup.Grant{
		V: 1, KeyID: "test", Type: kind, Device: device, Nonce: c.Info().SetupNonce, Org: org,
		User: "user_1", Expires: time.Now().Add(10 * time.Minute).Unix(),
	}, f.key)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// waitFor reads events until one of phase arrives.
func (f *fixture) waitFor(t *testing.T, phase string) blesetup.Event {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case e := <-f.events:
			if e.Phase == phase {
				return e
			}
		case <-deadline:
			t.Fatalf("no %s event", phase)
		}
	}
}

func refused(err error, code string) bool {
	var re *blesetup.RemoteError
	return errors.As(err, &re) && re.Code == code
}

// The unassigned-screen path: the TV shows the code, the phone confirms,
// then sets the screen up and hears it claimed.
func TestConfirmingTheCodeSetsTheScreenUp(t *testing.T) {
	f := newFixture(t, nil)
	c, _ := f.dial(t)
	if c.Info().DeviceID != f.id.ID() || c.Info().Services[0] != "setup" {
		t.Fatalf("info %+v", c.Info())
	}
	shown := f.waitFor(t, blesetup.PhaseConfirm)
	if shown.Code != c.Code() || len(shown.Code) != 4 || shown.Phone != "Ada's iPhone" {
		t.Fatalf("the TV shows %+v, the phone %s", shown, c.Code())
	}
	if shown.Until == nil || !shown.Until.After(time.Now()) {
		t.Fatal("the TV did not receive the code deadline")
	}
	if err := c.Call("networks", nil, nil); !refused(err, "unauthorized") {
		t.Fatalf("before confirming: %v", err)
	}
	if err := c.Call("confirm", nil, nil); err != nil {
		t.Fatal(err)
	}
	var nets struct{ Networks []hal.Network }
	if err := c.Call("networks", nil, &nets); err != nil || len(nets.Networks) != 1 {
		t.Fatalf("networks %+v %v", nets, err)
	}
	// Validation is the setup API's.
	if err := c.Call("provision", map[string]any{"wifi": map[string]string{"ssid": "Venue", "psk": "short"}}, nil); !refused(err, "invalid_psk") {
		t.Fatalf("bad psk: %v", err)
	}
	req := map[string]any{"wifi": map[string]string{"ssid": "Venue", "psk": "correct horse"}, "claim_intent": "intent-token-0123456789"}
	if err := c.Call("provision", req, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(3 * time.Second)
	for {
		select {
		case e := <-c.Events():
			raw, _ := json.Marshal(e.Body)
			var st setup.Status
			_ = json.Unmarshal(raw, &st)
			if st.State == setup.StateClaimed {
				if f.be.provided[0].Wifi.PSK != "correct horse" || f.be.provided[0].ClaimIntent == "" {
					t.Fatalf("provisioned %+v", f.be.provided[0])
				}
				return
			}
		case <-deadline:
			t.Fatal("never heard the screen claimed")
		}
	}
}

// The pre-assigned path: a grant for this screen and its nonce needs no
// code, and can't be used twice.
func TestAGrantSkipsTheCodeOnce(t *testing.T) {
	f := newFixture(t, nil)
	c, p := f.dial(t)
	if err := c.Call("grant", map[string]string{"grant": f.grant(t, c, blesetup.GrantSetup, "someone-else", "")}, nil); !refused(err, "grant_refused") {
		t.Fatalf("another screen's grant: %v", err)
	}
	tok := f.grant(t, c, blesetup.GrantSetup, f.id.ID(), "")
	if err := c.Call("grant", map[string]string{"grant": tok}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("status", nil, nil); err != nil {
		t.Fatalf("after the grant: %v", err)
	}
	p.Disconnect()
	<-c.Closed()

	again, _ := f.dial(t)
	if again.Info().SetupNonce == c.Info().SetupNonce {
		t.Fatal("the nonce didn't rotate")
	}
	if err := again.Call("grant", map[string]string{"grant": tok}, nil); !refused(err, "grant_refused") {
		t.Fatalf("a used grant: %v", err)
	}
}

// Rejecting the code three times locks the setup service out.
func TestRejectedCodesLockTheService(t *testing.T) {
	f := newFixture(t, nil)
	for range blesetup.FreeFailures {
		c, _ := f.dial(t)
		_ = c.Call("reject", nil, nil)
		<-c.Closed()
	}
	locked := f.waitFor(t, blesetup.PhaseLocked)
	if locked.Until == nil || !locked.Until.After(time.Now()) {
		t.Fatal("the TV did not receive the lockout deadline")
	}
	p, err := f.radio.Connect(185)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blesetup.Dial(p, 185, "Mallory"); err == nil {
		t.Fatal("a locked service made a channel")
	}
}

// The owner service accepts only a grant for its own organization.
func TestTheOwnerServiceNeedsAnOwnerGrant(t *testing.T) {
	own := &owner{}
	f := newFixture(t, own)
	c, _ := f.dial(t)
	if err := c.Call("confirm", nil, nil); !refused(err, "unexpected") {
		t.Fatalf("confirm on the owner service: %v", err)
	}
	if err := c.Call("grant", map[string]string{"grant": f.grant(t, c, blesetup.GrantOwner, f.id.ID(), "org_other")}, nil); !refused(err, "grant_refused") {
		t.Fatalf("another organization's grant: %v", err)
	}
	if err := c.Call("grant", map[string]string{"grant": f.grant(t, c, blesetup.GrantSetup, f.id.ID(), "org_acme")}, nil); !refused(err, "grant_refused") {
		t.Fatalf("a setup grant: %v", err)
	}
	if err := c.Call("grant", map[string]string{"grant": f.grant(t, c, blesetup.GrantOwner, f.id.ID(), "org_acme")}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("provision", map[string]any{}, nil); !refused(err, "unknown_op") {
		t.Fatalf("provision on the owner service: %v", err)
	}
	var accepted struct{ Accepted bool }
	if err := c.Call("wifi", map[string]string{"ssid": "New", "psk": "a new passphrase"}, &accepted); err != nil || len(own.joined) != 1 || !accepted.Accepted {
		t.Fatalf("wifi: %v %v %+v", err, own.joined, accepted)
	}
	if !f.info(t, c, "command") {
		t.Fatal("Info doesn't list command")
	}
}

func (f *fixture) info(t *testing.T, c *blesetup.Client, op string) bool {
	t.Helper()
	for _, o := range c.Info().Ops {
		if o == op {
			return true
		}
	}
	return false
}

// A change of network answers at once and reports its progress as wifi
// events; wifi_status has the latest for a phone that reconnects.
func TestWifiChangesReportProgress(t *testing.T) {
	own := &owner{}
	f := newFixture(t, own)
	c, _ := f.dial(t)
	if err := c.Call("grant", map[string]string{"grant": f.grant(t, c, blesetup.GrantOwner, f.id.ID(), "org_acme")}, nil); err != nil {
		t.Fatal(err)
	}
	var idle struct{ State string }
	if err := c.Call("wifi_status", nil, &idle); err != nil || idle.State != "idle" {
		t.Fatalf("wifi_status before a change: %+v %v", idle, err)
	}
	if err := c.Call("wifi", map[string]string{"ssid": "New", "psk": "a new passphrase"}, nil); err != nil {
		t.Fatal(err)
	}
	own.setChange(devicewire.WifiChange{State: devicewire.WifiFailed, SSID: "New", Error: devicewire.WifiErrNoInternet, Restored: "Old", At: time.Now()})
	deadline := time.After(3 * time.Second)
	for {
		select {
		case e := <-c.Events():
			if e.Event != "wifi" {
				continue
			}
			raw, _ := json.Marshal(e.Body)
			var ch devicewire.WifiChange
			_ = json.Unmarshal(raw, &ch)
			if ch.State != devicewire.WifiFailed {
				continue
			}
			if ch.Restored != "Old" || ch.Error != devicewire.WifiErrNoInternet {
				t.Fatalf("event %+v", ch)
			}
			var st devicewire.WifiChange
			if err := c.Call("wifi_status", nil, &st); err != nil || st.State != devicewire.WifiFailed {
				t.Fatalf("wifi_status %+v %v", st, err)
			}
			return
		case <-deadline:
			t.Fatal("no wifi event")
		}
	}
}

// Scoped grants: a remote grant runs commands but can't change Wi-Fi, and
// only the remote's commands run at all.
func TestOwnerGrantScopes(t *testing.T) {
	own := &owner{}
	f := newFixture(t, own)
	c, _ := f.dial(t)
	tok, _ := blesetup.SignGrant(blesetup.Grant{
		V: 1, KeyID: "test", Type: blesetup.GrantOwner, Device: f.id.ID(), Nonce: c.Info().SetupNonce, Org: "org_acme",
		User: "user_1", Expires: time.Now().Add(10 * time.Minute).Unix(), Scopes: []string{blesetup.ScopeRemote},
	}, f.key)
	if err := c.Call("grant", map[string]string{"grant": tok}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call("wifi", map[string]string{"ssid": "New", "psk": "a new passphrase"}, nil); !refused(err, "forbidden") {
		t.Fatalf("wifi with a remote grant: %v", err)
	}
	if err := c.Call("command", map[string]any{"name": "key", "args": map[string]string{"key": "ok"}}, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"clear_cache", "factory_reset", "wifi", "nonsense"} {
		if err := c.Call("command", map[string]any{"name": name}, nil); !refused(err, "forbidden") {
			t.Fatalf("command %s: %v", name, err)
		}
	}
	own.mu.Lock()
	defer own.mu.Unlock()
	if len(own.commands) != 1 || own.commands[0] != `key {"key":"ok"} user_1` || own.after != 1 {
		t.Fatalf("commands %v after %d", own.commands, own.after)
	}
}

// One phone at a time; a second is turned away while the first is on.
func TestOnePhoneAtATime(t *testing.T) {
	f := newFixture(t, nil)
	f.dial(t)
	p, err := f.radio.Connect(185)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blesetup.Dial(p, 185, "Second phone"); err == nil {
		t.Fatal("a second phone got a channel")
	}
}
