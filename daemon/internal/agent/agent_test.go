package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/ota"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/daemon/internal/sysinfo"
	"github.com/nexiq/signage/protocol/devicewire"
)

type rig struct {
	t      *testing.T
	cloud  *cloudtest.Cloud
	agent  *Agent
	net    *fake.Net
	power  *fake.Power
	player *httptest.Server
	setup  *httptest.Server
	dir    string
	id     *identity.Identity
}

func newRig(t *testing.T, joined string, edit func(*Options)) *rig {
	t.Helper()
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet(joined), power: &fake.Power{}, dir: t.TempDir()}
	var err error
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	return r.start(edit)
}

func (r *rig) start(edit func(*Options)) *rig {
	t := r.t
	o := Options{
		DataDir: r.dir, CloudURL: r.cloud.URL(), AllowInsecure: true, Identity: r.id,
		Net: r.net, Power: r.power, Sys: &sysinfo.Reader{Root: t.TempDir()},
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "1.2.3", Board: "rpi4_64",
		SetupGrace: time.Hour, HandOff: 10 * time.Millisecond, PowerDelay: 10 * time.Millisecond,
		Retry: 50 * time.Millisecond, Tick: 20 * time.Millisecond,
		MinBackoff: 20 * time.Millisecond, MaxBackoff: 50 * time.Millisecond,
	}
	if edit != nil {
		edit(&o)
	}
	a, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	r.agent = a
	r.player = httptest.NewServer(a.PlayerHandler())
	r.setup = httptest.NewServer(a.SetupHandler())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = a.Run(ctx); close(done) }()
	t.Cleanup(func() {
		cancel()
		<-done
		r.player.Close()
		r.setup.Close()
	})
	return r
}

func (r *rig) state() playerapi.State {
	r.t.Helper()
	// What the player's state events carry.
	return (*playerBackend)(r.agent).State()
}

func (r *rig) program() playerapi.Program {
	r.t.Helper()
	var p playerapi.Program
	r.getJSON(r.player.URL+"/v1/player/program", &p)
	return p
}

func (r *rig) getJSON(url string, dst any) {
	r.t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		r.t.Fatal(err)
	}
}

func call(t *testing.T, method, url, token, body string) (int, []byte) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

// eventually polls cond for up to 5 s.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func claimedWelcome(devicewire.Hello) (devicewire.Welcome, int) {
	return devicewire.Welcome{
		State: devicewire.StateClaimed, Org: &devicewire.Org{ID: "org_1", Name: "Acme"}, DeviceName: "Lobby",
		Timezone: "Europe/London", Config: devicewire.DeviceConfig{MetricsIntervalS: 60, Pop: true},
	}, 0
}

func testManifest(id string) *devicewire.Manifest {
	return &devicewire.Manifest{
		V: 1, Version: 2, Device: devicewire.ManifestDevice{ID: id, Name: "Lobby", Timezone: "Europe/London"},
		Default:   devicewire.Target{Kind: devicewire.TargetPlaylist, Ref: "pl_lobby"},
		Schedules: []devicewire.Schedule{},
		Playlists: map[string]devicewire.ManifestPlaylist{"pl_lobby": {Version: 1, Name: "Lobby loop", Items: []devicewire.PlaylistItem{
			{ItemID: "it_1", Kind: "image", Asset: "med_01", DurationMS: 8000},
		}}},
		Layouts: map[string]devicewire.ManifestLayout{},
		Widgets: map[string]devicewire.ManifestWidget{},
		Assets: map[string]devicewire.ManifestAsset{
			"med_01": {Kind: "image", Name: "hello.txt", URL: "data:text/plain;base64,aGVsbG8=", Size: 5},
		},
		Config: devicewire.DeviceConfig{MetricsIntervalS: 60, Pop: true},
	}
}

func TestPairClaimPlayAndReport(t *testing.T) {
	r := newRig(t, "Venue-WiFi", nil)
	s := r.cloud.Next()
	if s.Hello.Board != "rpi4_64" || s.Hello.Versions.Daemon != "1.2.3" || len(s.Hello.Capabilities) == 0 {
		t.Fatalf("hello = %+v", s.Hello)
	}
	var st devicewire.Status
	s.Expect(devicewire.TypeStatus, &st)
	if st.Net == nil || st.Net.SSID != "Venue-WiFi" || st.Net.Signal != 80 || st.Net.IP != "10.0.0.5" ||
		st.Playing.Kind != devicewire.TargetNone {
		t.Fatalf("status = %+v", st)
	}

	// The TV's About page: versions, storage, and the Wi-Fi link.
	eventually(t, "the Wi-Fi link in About", func() bool {
		a := r.state().About
		return a != nil && a.WiFi != nil && a.WiFi.IP == "10.0.0.5"
	})
	if a := r.state().About; a.DaemonVersion != "1.2.3" || a.WiFi.SSID != "Venue-WiFi" || a.WiFi.Signal != 80 ||
		a.StorageTotalMB <= 0 || a.Bluetooth != "" {
		t.Fatalf("about %+v wifi %+v", a, a.WiFi)
	}

	// Unclaimed: the TV shows the code.
	s.Send(devicewire.TypePairingCode, devicewire.PairingCode{Code: "ABCD-EFGH", ClaimURL: "https://app.nexiq.localhost/claim?c=tok", ExpiresAt: time.Now().Add(15 * time.Minute).UTC()})
	eventually(t, "the pairing code on the TV", func() bool { p := r.state().Pairing; return p != nil && p.Code == "ABCD-EFGH" })
	if got := r.state(); got.Pairing == nil || got.Pairing.ClaimURL == "" || !got.CloudOnline || got.Claimed {
		t.Fatalf("state = %+v", got)
	}

	// Claimed: the device fetches its manifest, caches its assets, plays.
	r.cloud.SetManifest(testManifest(r.id.ID()))
	s.Send(devicewire.TypeClaimed, devicewire.Claimed{Org: devicewire.Org{ID: "org_1", Name: "Acme"}, DeviceName: "Lobby"})
	var applied devicewire.ManifestAppliedReport
	s.Expect(devicewire.TypeManifestApplied, &applied)
	if applied.Status != devicewire.ManifestApplied || applied.Version != 2 {
		t.Fatalf("applied = %+v", applied)
	}
	eventually(t, "the cached program", func() bool {
		p := r.program()
		return p.Target.Ref == "pl_lobby" && p.Assets["med_01"].Cached
	})
	p := r.program()
	if a := p.Assets["med_01"]; !a.Cached || !strings.HasPrefix(a.URL, "http://127.0.0.1:8090/v1/player/assets/") {
		t.Fatalf("asset = %+v", a)
	}
	// The player's video engine plays the cached file itself.
	if b, err := os.ReadFile(p.Assets["med_01"].Path); err != nil || string(b) != "hello" {
		t.Fatalf("cached path %q: %q %v", p.Assets["med_01"].Path, b, err)
	}
	if code, body := call(t, "GET", r.player.URL+"/v1/player/assets/med_01", "", ""); code != 200 || string(body) != "hello" {
		t.Fatalf("asset = %d %q", code, body)
	}
	if code, _ := call(t, "GET", r.player.URL+"/v1/player/manifest", "", ""); code != 200 {
		t.Fatal("manifest")
	}
	got := r.state()
	if !got.Claimed || got.Org != "Acme" || got.Name != "Lobby" || got.Pairing != nil || r.program().Target.Ref != "pl_lobby" {
		t.Fatalf("state after the claim = %+v", got)
	}

	// A manifest_available for the same content answers 304 and still
	// reports the new version applied.
	s.Send(devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: 3, ETag: `"x"`})
	s.Expect(devicewire.TypeManifestApplied, &applied)
	if applied.Version != 3 || r.cloud.Fetches() != 1 {
		t.Fatalf("after 304: %+v, %d fetches", applied, r.cloud.Fetches())
	}

	// A phone/admin rename travels in the next authenticated manifest.
	renamed := testManifest(r.id.ID())
	renamed.Version = 4
	renamed.Device.Name = "Front Counter"
	renamed.Config.Home = &devicewire.HomePreferences{ShowHome: true, Tiles: []string{"settings", "output"}}
	r.cloud.SetManifest(renamed)
	s.Send(devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: renamed.Version, ETag: renamed.ETag})
	s.Expect(devicewire.TypeManifestApplied, &applied)
	eventually(t, "the new cloud name on the TV", func() bool { return r.state().Name == "Front Counter" })
	if h := r.state().Home; !h.CloudManaged || h.ShowTopShelf || len(h.Tiles) != 2 || h.Tiles[0] != "settings" {
		t.Fatalf("Home preferences = %+v", h)
	}
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/setup", "", `{"show_home":false}`); code != http.StatusConflict {
		t.Fatalf("local change to managed Home should fail: %d", code)
	}
	if code, _ := call(t, http.MethodPost, r.player.URL+"/v1/player/setup", "", `{"name":"Stale local name","region":"US"}`); code != http.StatusConflict {
		t.Fatalf("claimed rename should fail: %d", code)
	}
	if st := r.state(); st.Name != "Front Counter" || st.Region == "US" {
		t.Fatalf("a rejected rename modified settings: %+v", st)
	}

	// Proof of play: the player posts, the device batches, the cloud acks.
	body := `{"events":[{"started_at":"2026-09-26T12:00:00Z","duration_ms":8000,"playlist_id":"pl_lobby","item_id":"it_1","asset_id":"med_01","outcome":"played"}]}`
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/pop", "", body); code != 200 {
		t.Fatal("pop")
	}
	var batch devicewire.PopBatch
	s.Send(devicewire.TypeCommand, devicewire.Command{CommandID: "cmd_flush", Name: devicewire.CommandRefresh, ExpiresAt: time.Now().Add(time.Minute).UTC()})
	kick(r.agent.popKick)
	s.Expect(devicewire.TypePopBatch, &batch)
	if len(batch.Events) != 1 || batch.Events[0].Seq != 1 || !batch.Events[0].ClockUnsynced {
		t.Fatalf("batch = %+v", batch)
	}
	s.Send(devicewire.TypePopAck, devicewire.PopAck{UpToSeq: 1})
	eventually(t, "the ack", func() bool { return r.agent.journal.Acked() == 1 })

	// Released: the content goes.
	s.Send(devicewire.TypeReleased, nil)
	eventually(t, "the release", func() bool { return !r.state().Claimed && r.program().Target.Kind == devicewire.TargetNone })
	if r.state().Home.CloudManaged {
		t.Fatal("Home policy survived a change of ownership")
	}
	if code, _ := call(t, "GET", r.player.URL+"/v1/player/assets/med_01", "", ""); code != 404 {
		t.Fatal("a released screen still serves its assets")
	}
}

func TestCommands(t *testing.T) {
	r := newRig(t, "Venue-WiFi", nil)
	r.cloud.Welcome = claimedWelcome
	r.cloud.SetManifest(testManifest(r.id.ID()))
	s := r.cloud.Next()
	s.Expect(devicewire.TypeManifestApplied, nil) // welcomed as claimed with no manifest: it fetches one

	exp := time.Now().Add(time.Minute).UTC()
	send := func(id, name, args string) devicewire.CommandResult {
		t.Helper()
		c := devicewire.Command{CommandID: id, Name: name, ExpiresAt: exp}
		if args != "" {
			c.Args = json.RawMessage(args)
		}
		s.Send(devicewire.TypeCommand, c)
		for {
			var res devicewire.CommandResult
			env := s.Expect(devicewire.TypeCommandResult, &res)
			if res.CommandID == id {
				if env.Re == "" {
					t.Fatal("a result that doesn't name its command frame")
				}
				return res
			}
		}
	}
	if res := send("cmd_identify", devicewire.CommandIdentify, `{"seconds":1}`); res.Status != devicewire.CommandSucceeded {
		t.Fatalf("identify = %+v", res)
	}
	if st := r.state(); st.IdentifyUntil == nil {
		t.Fatal("identify did not show")
	}
	eventually(t, "identify to end", func() bool { return r.state().IdentifyUntil == nil })
	if res := send("cmd_off", devicewire.CommandDisplayPower, `{"on":false}`); res.Status != devicewire.CommandSucceeded || r.state().DisplayOn {
		t.Fatalf("display off = %+v", res)
	}
	if res := send("cmd_bad", devicewire.CommandDisplayPower, `{"power":1}`); res.Status != devicewire.CommandFailed {
		t.Fatalf("bad args = %+v", res)
	}
	for _, name := range []string{devicewire.CommandScreenshot, devicewire.CommandUploadLogs, devicewire.CommandFactoryReset} {
		if res := send("cmd_"+name, name, ""); res.Status != devicewire.CommandUnsupported {
			t.Fatalf("%s = %+v", name, res)
		}
	}
	if res := send("cmd_clear", devicewire.CommandClearCache, ""); res.Status != devicewire.CommandSucceeded {
		t.Fatalf("clear = %+v", res)
	}
	s.Expect(devicewire.TypeManifestApplied, nil) // refetched after the clear
	eventually(t, "the asset back in the cache", func() bool { return r.program().Assets["med_01"].Cached })

	exp = time.Now().Add(-time.Second).UTC()
	if res := send("cmd_late", devicewire.CommandReboot, ""); res.Status != devicewire.CommandFailed {
		t.Fatalf("expired = %+v", res)
	}
	exp = time.Now().Add(time.Minute).UTC()
	if res := send("cmd_reboot", devicewire.CommandReboot, ""); res.Status != devicewire.CommandSucceeded {
		t.Fatalf("reboot = %+v", res)
	}
	eventually(t, "the reboot", func() bool { return len(r.power.Actions()) == 1 })
	if r.state().Power != "reboot" {
		t.Fatal("the power screen")
	}
	s.Send(devicewire.TypeCommand, devicewire.Command{CommandID: "cmd_reboot", Name: devicewire.CommandReboot, ExpiresAt: exp})
	time.Sleep(50 * time.Millisecond)
	if len(r.power.Actions()) != 1 {
		t.Fatal("a repeated command ran twice")
	}

	if res := send("cmd_recovery", devicewire.CommandBootRecovery, ""); res.Status != devicewire.CommandAccepted {
		t.Fatalf("recovery acceptance = %+v", res)
	}
	eventually(t, "root recovery request", func() bool { return len(r.power.Actions()) == 2 })
	if r.power.Actions()[1] != "boot_recovery" {
		t.Fatalf("recovery action %v", r.power.Actions())
	}

	s.Send(devicewire.TypeOtaOffer, devicewire.OtaOffer{OfferID: "ota_1", Version: "1.3.0", Channel: "stable", Compatible: "nexiq-signage-rpi64", Bundle: devicewire.Bundle{SHA256: strings.Repeat("a", 64), Size: 10}})
	var ota devicewire.OtaState
	s.Expect(devicewire.TypeOtaState, &ota)
	if ota.OfferID != "ota_1" || ota.Phase != "failed" {
		t.Fatalf("ota = %+v", ota)
	}
}

// Identify ends on time and the TV hears it, without waiting for housekeeping.
func TestIdentifyEndsOnItsOwn(t *testing.T) {
	r := newRig(t, "Venue-WiFi", func(o *Options) { o.Tick = time.Hour })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, r.player.URL+"/v1/player/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	eventually(t, "the TV's stream", func() bool { return r.agent.player.Streams() == 1 })

	r.agent.identify(1)
	shown := false
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var st playerapi.State
		if json.Unmarshal([]byte(data), &st) != nil || st.DeviceID == "" {
			continue // not a state event
		}
		if st.IdentifyUntil != nil {
			shown = true
		} else if shown {
			return
		}
	}
	t.Fatalf("no state event ended identify (shown %v): %v", shown, sc.Err())
}

func TestSetupNetworkAndProvisioning(t *testing.T) {
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet(""), power: &fake.Power{}, dir: t.TempDir()}
	var err error
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	r.cloud.RefuseUpgrade(http.StatusServiceUnavailable) // no internet here yet
	r.start(func(o *Options) { o.SetupGrace = 30 * time.Millisecond; o.ProvisionTimeout = 2 * time.Second })

	eventually(t, "the setup network", func() bool { ssid, _ := r.net.AP(); return ssid != "" })
	ssid, psk := r.net.AP()
	st := r.state()
	if st.Setup == nil || st.Setup.SSID != ssid || st.Setup.PSK != psk || len(st.Setup.PIN) != 6 || !strings.HasPrefix(st.Setup.URL, "nexiq://setup?") {
		t.Fatalf("setup on the TV = %+v (ap %s)", st.Setup, ssid)
	}
	if ssid != SetupSSID(r.id.ID()) || len(psk) != 12 {
		t.Fatalf("ap %q psk %q", ssid, psk)
	}

	// The phone: session with the PIN, networks, then provision.
	if code, _ := call(t, "GET", r.setup.URL+"/v1/info", "", ""); code != 200 {
		t.Fatal("info")
	}
	code, body := call(t, "POST", r.setup.URL+"/v1/session", "", `{"pin":"`+st.Setup.PIN+`"}`)
	if code != 200 {
		t.Fatalf("session = %d %s", code, body)
	}
	var sess struct{ Token string }
	_ = json.Unmarshal(body, &sess)
	if code, body := call(t, "GET", r.setup.URL+"/v1/wifi/networks", sess.Token, ""); code != 200 || !strings.Contains(string(body), "Venue-WiFi") {
		t.Fatalf("networks = %d %s", code, body)
	}

	// First attempt: a wrong passphrase. The setup network comes back and
	// the same session sees why.
	r.net.Refuse = errors.New("secrets were required")
	req := `{"wifi":{"ssid":"Venue-WiFi","psk":"wrong-passphrase"},"claim_intent":"ci_0123456789abcdef","timezone":"America/New_York","name":"Front door"}`
	if code, body := call(t, "POST", r.setup.URL+"/v1/provision", sess.Token, req); code != 202 {
		t.Fatalf("provision = %d %s", code, body)
	}
	var status setup.Status
	eventually(t, "the failure", func() bool {
		_, b := call(t, "GET", r.setup.URL+"/v1/provision", sess.Token, "")
		_ = json.Unmarshal(b, &status)
		return status.State == setup.StateFailed
	})
	if status.Error != "wifi_join_failed" {
		t.Fatalf("status = %+v", status)
	}
	eventually(t, "the setup network back", func() bool { s, _ := r.net.AP(); return s != "" })

	// Second attempt works: the device joins, reaches the cloud and presents
	// the intent.
	r.net.Refuse = nil
	r.cloud.RefuseUpgrade(0)
	r.cloud.Welcome = claimedWelcome
	if code, body := call(t, "POST", r.setup.URL+"/v1/provision", sess.Token, req); code != 202 {
		t.Fatalf("provision = %d %s", code, body)
	}
	s := r.cloud.Next()
	if s.Hello.ClaimIntent != "ci_0123456789abcdef" || s.Hello.Timezone != "America/New_York" {
		t.Fatalf("hello = %+v", s.Hello)
	}
	eventually(t, "provisioned", func() bool {
		_, b := call(t, "GET", r.setup.URL+"/v1/provision", sess.Token, "")
		_ = json.Unmarshal(b, &status)
		return status.State == setup.StateClaimed
	})
	if ap, _ := r.net.AP(); ap != "" {
		t.Fatal("the setup network is still up")
	}
	got := r.agent.state.Get()
	if !got.Provisioned || got.ClaimIntent != "" || !got.Claimed || got.Timezone != "Europe/London" {
		t.Fatalf("state = %+v", got)
	}
	if code, _ := call(t, "POST", r.setup.URL+"/v1/session", "", `{"pin":"`+st.Setup.PIN+`"}`); code != 401 {
		t.Fatal("the setup PIN still opens sessions after setup")
	}

	// Someone at the screen asks for setup again: a new PIN.
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/network-setup", "", ""); code != 204 {
		t.Fatal("network-setup")
	}
	if again := r.state(); again.Setup == nil || again.Setup.PSK != psk {
		t.Fatalf("setup again = %+v", again.Setup)
	}
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/network-setup", "", ""); code != 409 {
		t.Fatal("setup twice")
	}
}

func TestFirstRunSettingsAndPower(t *testing.T) {
	r := newRig(t, "Venue-WiFi", nil)
	r.cloud.Next()
	// Next returns once the welcome is sent, not applied: wait for its
	// device name, or it can land after the setup below and replace "Kiosk".
	eventually(t, "the welcome", func() bool { return r.state().Name == "Screen" })
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/setup", "", `{"region":"US","language":"en_US","name":"Kiosk","done":true}`); code != 200 {
		t.Fatal("setup")
	}
	st := r.state()
	if st.Region != "US" || st.Language != "en_US" || !st.SetupComplete || st.Name != "Kiosk" {
		t.Fatalf("state = %+v", st)
	}
	if st.Home == nil || !st.Home.ShowHome || !st.Home.ShowTopShelf {
		t.Fatalf("Home is shown until someone hides it: %+v", st.Home)
	}
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/setup", "", `{"show_top_shelf":false}`); code != 200 {
		t.Fatal("Home preferences")
	}
	if st = r.state(); !st.Home.ShowHome || st.Home.ShowTopShelf || st.Region != "US" {
		t.Fatalf("after hiding the top shelf: %+v, region %q", st.Home, st.Region)
	}
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/ota", "", `{"download":true}`); code != 200 {
		t.Fatal("ota")
	}
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/frame", "", ""); code != 204 {
		t.Fatal("frame")
	}
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/display", "", `{"on":false}`); code != 204 {
		t.Fatal("display off")
	}
	eventually(t, "asleep", func() bool { return !r.state().DisplayOn })
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/display", "", `{"on":true}`); code != 204 {
		t.Fatal("display on")
	}
	eventually(t, "awake", func() bool { return r.state().DisplayOn })
	if code, _ := call(t, "POST", r.player.URL+"/v1/player/power", "", `{"action":"shutdown"}`); code != 204 {
		t.Fatal("power")
	}
	eventually(t, "the poweroff", func() bool { return len(r.power.Actions()) == 1 && r.power.Actions()[0] == "poweroff" })
	eventually(t, "a heartbeat", r.agent.Healthy)
}

func TestNewRefusesMissingParts(t *testing.T) {
	if _, err := New(Options{DataDir: t.TempDir()}); err == nil {
		t.Fatal("no identity accepted")
	}
	id, _ := identity.LoadOrCreate(t.TempDir())
	if _, err := New(Options{DataDir: t.TempDir(), CloudURL: "ws://insecure/v1/connect", Identity: id, Net: fake.NewNet(""), Power: &fake.Power{}}); err == nil {
		t.Fatal("ws:// accepted without AllowInsecure")
	}
}

func TestListensOnItsAddresses(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet(""), power: &fake.Power{}, dir: t.TempDir()}
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	r.cloud.RefuseUpgrade(http.StatusServiceUnavailable)
	r.start(func(o *Options) {
		o.SetupGrace, o.SetupAddr, o.PlayerAddr = 20*time.Millisecond, addr, "127.0.0.1:0"
	})
	eventually(t, "the setup API on its address", func() bool {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr+"/v1/info", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
	if r.agent.Online() {
		t.Fatal("online with the cloud refusing")
	}
}

func TestPlayerRemembersRollbackAfterActiveUpdateClears(t *testing.T) {
	r := newRig(t, "Harbour", nil)
	r.agent.publishOTA(&ota.Status{Phase: ota.RolledBack, Version: "1.0.1", Error: "internal diagnostic"})
	r.agent.publishOTA(nil)
	state := r.state()
	if state.OTA != nil || state.LastUpdate == nil || state.LastUpdate.Phase != ota.RolledBack ||
		state.LastUpdate.Version != "1.0.1" || state.LastUpdate.FinishedAt.IsZero() {
		t.Fatalf("unexpected player update state: active %s, result %+v", state.OTA, state.LastUpdate)
	}
}
