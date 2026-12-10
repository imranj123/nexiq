package agent

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/daemon/internal/wifiseal"
	"github.com/nexiq/signage/protocol/devicewire"
)

// wifiRig is a claimed screen on Venue-WiFi, online.
func wifiRig(t *testing.T) (*rig, *cloudtest.Session) {
	t.Helper()
	// The cloud welcomes the screen as claimed from its first hello: set
	// before the agent starts, which connects at once.
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet("Venue-WiFi"), power: &fake.Power{}, dir: t.TempDir()}
	r.cloud.Welcome = claimedWelcome
	var err error
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	r.start(func(o *Options) { o.WifiCheck = 300 * time.Millisecond })
	s := r.cloud.Next()
	eventually(t, "online", r.agent.Online)
	return r, s
}

func (r *rig) waitChange(state string) devicewire.WifiChange {
	r.t.Helper()
	var c *devicewire.WifiChange
	eventually(r.t, "wifi change "+state, func() bool {
		c = r.agent.lastWifiChange()
		return c != nil && c.State == state
	})
	eventually(r.t, "the switch to end", func() bool {
		r.agent.mu.Lock()
		defer r.agent.mu.Unlock()
		return !r.agent.wifiBusy
	})
	return *c
}

func TestAWifiChangeIsKeptWhenTheCloudAnswers(t *testing.T) {
	r, _ := wifiRig(t)
	if err := r.agent.changeWifi(setup.Wifi{SSID: "Guest", PSK: "a guest passphrase"}); err != nil {
		t.Fatal(err)
	}
	if err := r.agent.changeWifi(setup.Wifi{SSID: "Guest", PSK: "a guest passphrase"}); !errors.Is(err, errWifiBusy) {
		t.Fatalf("a second change while one runs: %v", err)
	}
	c := r.waitChange(devicewire.WifiJoined)
	if c.SSID != "Guest" {
		t.Fatalf("change %+v", c)
	}
	if ssid, _ := r.net.Connected(context.Background()); ssid != "Guest" {
		t.Fatalf("on %q", ssid)
	}
	if st := r.agent.status(); st.Net == nil || st.Net.WifiChange == nil || st.Net.WifiChange.State != devicewire.WifiJoined {
		t.Fatalf("status %+v", st.Net)
	}
}

func TestAWrongPasswordGoesBackToTheOldNetwork(t *testing.T) {
	r, _ := wifiRig(t)
	r.net.Refuse = errors.New("secrets were required")
	if err := r.agent.changeWifi(setup.Wifi{SSID: "Guest", PSK: "the wrong passphrase"}); err != nil {
		t.Fatal(err)
	}
	c := r.waitChange(devicewire.WifiFailed)
	if c.Error != devicewire.WifiErrJoinFailed || c.Restored != "Venue-WiFi" {
		t.Fatalf("change %+v", c)
	}
	if ssid, _ := r.net.Connected(context.Background()); ssid != "Venue-WiFi" {
		t.Fatalf("on %q", ssid)
	}
}

func TestANetworkWithoutInternetIsNotKept(t *testing.T) {
	r, _ := wifiRig(t)
	r.cloud.RefuseUpgrade(http.StatusServiceUnavailable) // the new network can't reach the cloud
	if err := r.agent.changeWifi(setup.Wifi{SSID: "Guest", PSK: "a guest passphrase"}); err != nil {
		t.Fatal(err)
	}
	c := r.waitChange(devicewire.WifiFailed)
	if c.Error != devicewire.WifiErrNoInternet || c.Restored != "Venue-WiFi" {
		t.Fatalf("change %+v", c)
	}
	if ssid, _ := r.net.Connected(context.Background()); ssid != "Venue-WiFi" {
		t.Fatalf("on %q", ssid)
	}
}

func TestWhenTheOldNetworkIsGoneTooTheSetupNetworkComesUp(t *testing.T) {
	r, _ := wifiRig(t)
	r.net.Refuse = errors.New("secrets were required")
	r.net.RefuseRestore = errors.New("no network")
	r.cloud.RefuseUpgrade(http.StatusServiceUnavailable) // no network, no cloud
	if err := r.agent.changeWifi(setup.Wifi{SSID: "Guest", PSK: "the wrong passphrase"}); err != nil {
		t.Fatal(err)
	}
	c := r.waitChange(devicewire.WifiFailed)
	if c.Restored != "" {
		t.Fatalf("change %+v", c)
	}
	eventually(t, "the setup network", func() bool { ssid, _ := r.net.AP(); return ssid != "" })
}

// Through the cloud: the phone seals the credentials to the screen's key
// from hello, and the cloud relays them without being able to read them.
func TestAWifiCommandFromTheCloud(t *testing.T) {
	r, s := wifiRig(t)
	h := s.Hello
	if !contains(h.Capabilities, "wifi") || h.SealingKey == "" {
		t.Fatalf("hello %+v", h)
	}
	der, _ := base64.StdEncoding.DecodeString(h.SealingKey)
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		t.Fatal(err)
	}
	ecdsaPub, ok := pub.(interface {
		ECDH() (*ecdh.PublicKey, error)
	})
	if !ok {
		t.Fatalf("sealing key %T", pub)
	}
	rpk, _ := ecdsaPub.ECDH()
	eph, _ := ecdh.P256().GenerateKey(rand.Reader)
	nonce := make([]byte, wifiseal.NonceSize)
	_, _ = rand.Read(nonce)
	sealed, err := wifiseal.Seal(rpk, r.id.ID(), wifiseal.Credentials{SSID: "Guest", PSK: "a guest passphrase"}, eph, nonce)
	if err != nil {
		t.Fatal(err)
	}

	send := func(id, sealed string) devicewire.CommandResult {
		t.Helper()
		args, _ := json.Marshal(map[string]string{"sealed": sealed})
		s.Send(devicewire.TypeCommand, devicewire.Command{
			CommandID: id, Name: devicewire.CommandWifi, Args: args, ExpiresAt: time.Now().Add(time.Minute),
		})
		for {
			var res devicewire.CommandResult
			s.Expect(devicewire.TypeCommandResult, &res)
			if res.CommandID == id {
				return res
			}
		}
	}
	// Sealed for another screen: refused, and nothing changes.
	other, _ := wifiseal.Seal(rpk, "ANOTHERSCREEN0000000", wifiseal.Credentials{SSID: "Guest", PSK: "a guest passphrase"}, eph, nonce)
	if res := send("cmd_other", other); res.Status != devicewire.CommandFailed {
		t.Fatalf("another screen's credentials: %+v", res)
	}
	if res := send("cmd_wifi", sealed); res.Status != devicewire.CommandSucceeded || string(res.Result) != `{"accepted":true}` {
		t.Fatalf("wifi: %+v", res)
	}
	if c := r.waitChange(devicewire.WifiJoined); c.SSID != "Guest" {
		t.Fatalf("change %+v", c)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// The owner's Bluetooth Wi-Fi op (P14) and OS 1's management gate meet in
// ownerBackend.ChangeWifi: with no management to satisfy, it must still take
// the safe switch, so a wrong network is never kept.
func TestAnOwnerWifiChangeOverBluetoothTakesTheSafeSwitch(t *testing.T) {
	r, _ := wifiRig(t)
	if r.agent.management != nil {
		t.Skip("this rig asks for management approval")
	}
	owner := (*ownerBackend)(r.agent)
	if err := owner.ChangeWifi(context.Background(), setup.Wifi{SSID: "Guest", PSK: "a guest passphrase"}, ""); err != nil {
		t.Fatal(err)
	}
	if c := r.waitChange(devicewire.WifiJoined); c.SSID != "Guest" {
		t.Fatalf("change %+v", c)
	}
	if c := owner.WifiStatus(); c == nil || c.State != devicewire.WifiJoined {
		t.Fatalf("WifiStatus %+v", c)
	}
}
