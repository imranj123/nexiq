package agent

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/blesetup"
	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/protocol/devicewire"
)

// A new screen with Bluetooth waits for a phone instead of raising the
// setup network; a phone confirms the code, sets it up and hears it claimed;
// then the screen offers only the owner service, which needs a grant for
// its organization.
func TestBluetoothSetupEndToEnd(t *testing.T) {
	defer func(d time.Duration) { leaveSetupAfter = d }(leaveSetupAfter)
	leaveSetupAfter = 50 * time.Millisecond

	pub, grantKey, _ := ed25519.GenerateKey(nil)
	keysFile := filepath.Join(t.TempDir(), "setup-grant-keys")
	if err := os.WriteFile(keysFile, []byte("test "+base64.StdEncoding.EncodeToString(pub)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	radio := fake.NewBLE()
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet(""), power: &fake.Power{}, dir: t.TempDir()}
	var err error
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	r.cloud.RefuseUpgrade(http.StatusServiceUnavailable) // no internet yet
	r.start(func(o *Options) {
		o.BLE, o.GrantKeysPath, o.SetupGrace = radio, keysFile, 30*time.Millisecond
		o.TimeSynced = func() bool { return true }
	})

	eventually(t, "the setup service", func() bool {
		s := radio.Advertising()
		return s != nil && s.UUID == blesetup.SetupServiceUUID
	})
	if st := r.state(); st.BLE == nil || st.BLE.Phase != blesetup.PhaseAdvertising {
		t.Fatalf("the TV shows %+v", st.BLE)
	}
	time.Sleep(100 * time.Millisecond) // well past the setup grace
	if ssid, _ := r.net.AP(); ssid != "" {
		t.Fatal("the setup network came up although Bluetooth is here")
	}

	phone, err := radio.Connect(185)
	if err != nil {
		t.Fatal(err)
	}
	c, err := blesetup.Dial(phone, 185, "Ada's iPhone")
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the code on the TV", func() bool {
		st := r.state()
		return st.BLE != nil && st.BLE.Phase == blesetup.PhaseConfirm && st.BLE.Code == c.Code() && st.BLE.Phone == "Ada's iPhone"
	})
	if err := c.Call("confirm", nil, nil); err != nil {
		t.Fatal(err)
	}
	var nets struct {
		Networks []struct{ SSID string }
	}
	if err := c.Call("networks", nil, &nets); err != nil || len(nets.Networks) == 0 {
		t.Fatalf("networks %+v %v", nets, err)
	}

	// The cloud is reachable once the screen is on the venue's Wi-Fi, and
	// claims it from the phone's intent.
	beacon := []byte("an organization beacon key, 32b!")
	r.cloud.RefuseUpgrade(0)
	r.cloud.Welcome = func(devicewire.Hello) (devicewire.Welcome, int) {
		w, n := claimedWelcome(devicewire.Hello{})
		w.BLE = &devicewire.WelcomeBLE{BeaconKey: beacon, OwnerService: true}
		return w, n
	}
	req := setup.Request{Wifi: &setup.Wifi{SSID: "Venue-WiFi", PSK: "a venue passphrase"}, ClaimIntent: "ci_0123456789abcdef"}
	if err := c.Call("provision", req, nil); err != nil {
		t.Fatal(err)
	}
	if s := r.cloud.Next(); s.Hello.ClaimIntent != "ci_0123456789abcdef" {
		t.Fatalf("hello %+v", s.Hello)
	}
	deadline := time.After(5 * time.Second)
	for claimed := false; !claimed; {
		select {
		case e := <-c.Events():
			raw, _ := json.Marshal(e.Body)
			var st setup.Status
			_ = json.Unmarshal(raw, &st)
			claimed = st.State == setup.StateClaimed
		case <-deadline:
			t.Fatal("the phone never heard the screen claimed")
		}
	}

	// Claimed: the setup service goes, the owner service comes.
	eventually(t, "the owner service", func() bool {
		s := radio.Advertising()
		return s != nil && s.UUID == blesetup.OwnerServiceUUID
	})
	adv := radio.Advertising()
	data := adv.ServiceData()
	slot := uint64(time.Now().Unix() / 900) //nolint:gosec // G115: positive
	if len(data) != 10 || string(data[2:]) != string(blesetup.OwnerToken(beacon, r.id.ID(), slot)) || adv.LocalName != "" {
		t.Fatalf("owner advertisement %x name %q", data, adv.LocalName)
	}
	owner, err := radio.Connect(185)
	if err != nil {
		t.Fatal(err)
	}
	oc, err := blesetup.Dial(owner, 185, "Ada's iPhone")
	if err != nil {
		t.Fatal(err)
	}
	if err := oc.Call("wifi", map[string]string{"ssid": "Other", "psk": "another passphrase"}, nil); err == nil {
		t.Fatal("the owner service changed Wi-Fi without a grant")
	}
	tok, _ := blesetup.SignGrant(blesetup.Grant{
		V: 1, KeyID: "test", Type: blesetup.GrantOwner, Device: r.id.ID(), Nonce: oc.Info().SetupNonce,
		Org: "org_1", Expires: time.Now().Add(time.Minute).Unix(),
	}, grantKey)
	if err := oc.Call("grant", map[string]string{"grant": tok}, nil); err != nil {
		t.Fatal(err)
	}
	if err := oc.Call("wifi", map[string]string{"ssid": "Other", "psk": "another passphrase"}, nil); err != nil {
		t.Fatal(err)
	}
	// Kept only once the cloud answers on the new network.
	waitWifi(t, oc, devicewire.WifiJoined)
	if joined, _ := r.net.Connected(context.Background()); joined != "Other" {
		t.Fatalf("joined %q", joined)
	}
	if err := oc.Call("identify", nil, nil); err != nil {
		t.Fatal(err)
	}
	if st := r.state(); st.IdentifyUntil == nil {
		t.Fatal("identify didn't reach the TV")
	}
	// The remote, nearby: the same commands as through the cloud.
	if err := oc.Call("command", map[string]any{"name": "display_power", "args": map[string]bool{"on": false}}, nil); err != nil {
		t.Fatal(err)
	}
	if r.state().DisplayOn {
		t.Fatal("display_power over Bluetooth didn't reach the TV")
	}
	if err := oc.Call("command", map[string]any{"name": "key", "args": map[string]string{"key": "sideways"}}, nil); err == nil {
		t.Fatal("a bad key was accepted")
	}
}

// On hardware without Bluetooth, the setup network comes up as before.
func TestNoBluetoothFallsBackToTheSetupNetwork(t *testing.T) {
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet(""), power: &fake.Power{}, dir: t.TempDir()}
	var err error
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	r.cloud.RefuseUpgrade(http.StatusServiceUnavailable)
	r.start(func(o *Options) { o.SetupGrace = 30 * time.Millisecond })
	eventually(t, "the setup network", func() bool { ssid, _ := r.net.AP(); return ssid != "" })
	if st := r.state(); st.BLE != nil {
		t.Fatalf("BLE shown without a radio: %+v", st.BLE)
	}
}

// waitWifi follows a phone's wifi events until one in state arrives.
func waitWifi(t *testing.T, c *blesetup.Client, state string) devicewire.WifiChange {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-c.Events():
			if e.Event != "wifi" {
				continue
			}
			raw, _ := json.Marshal(e.Body)
			var ch devicewire.WifiChange
			_ = json.Unmarshal(raw, &ch)
			if ch.State == state {
				return ch
			}
			if ch.State == devicewire.WifiFailed || ch.State == devicewire.WifiJoined {
				t.Fatalf("wifi change ended %+v, want %s", ch, state)
			}
		case <-deadline:
			t.Fatalf("no wifi event %s", state)
		}
	}
}
