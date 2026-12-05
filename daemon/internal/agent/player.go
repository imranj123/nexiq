package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/sdnotify"
	"github.com/nexiq/signage/daemon/internal/state"
	"github.com/nexiq/signage/daemon/internal/sysinfo"
	"github.com/nexiq/signage/protocol/devicewire"
)

// playerBackend is the agent as the player API's backend.
type playerBackend Agent

func (b *playerBackend) ReportOutputs(outputs []devicewire.OutputStatus) {
	a := (*Agent)(b)
	a.mu.Lock()
	changed := !reflect.DeepEqual(a.outputs, outputs) || time.Since(a.outputsAt) > outputStatusTTL
	a.outputs, a.outputsAt = outputs, time.Now()
	a.mu.Unlock()
	if changed {
		kick(a.statusKick)
	}
}

// publishState tells the player the state changed.
func (a *Agent) publishState() {
	a.publishPlayer(playerapi.EventState, (*playerBackend)(a).State())
}

func (a *Agent) publishPlayer(name string, value any) {
	a.player.Publish(name, value)
	if a.systemPlayer != nil {
		a.systemPlayer.Publish(name, value)
	}
}

// State implements playerapi.Backend.
func (b *playerBackend) State() playerapi.State {
	a := (*Agent)(b)
	st := a.state.Get()
	managementState := a.managementState()
	online := a.link.Online()
	a.mu.Lock()
	defer a.mu.Unlock()
	_, canRecover := a.o.Power.(hal.Recoverer)
	_, canReset := a.o.Power.(hal.FactoryResetter)
	s := playerapi.State{
		DeviceID: a.o.Identity.ID(), Name: st.Name, Claimed: st.Claimed, Org: st.OrgName,
		CloudOnline: online, NetworkSSID: a.ssid, Setup: a.setupState(),
		Region: st.Region, Language: st.Language, Timezone: st.Timezone, SetupComplete: st.SetupDone,
		Power: a.power, PowerLow: a.powerLow, DisplayOn: a.displayOn,
		CanBootRecovery: a.managementAPI != nil && canRecover,
		CanFactoryReset: st.Claimed && a.managementAPI != nil && a.o.FactoryReset && canReset,
		Home:            &playerapi.Home{ShowHome: !st.HideHome, ShowTopShelf: !st.HideTopShelf},
		Management:      managementState,
	}
	var home devicewire.HomePreferences
	if st.Claimed && st.ManagedHome != "" && json.Unmarshal([]byte(st.ManagedHome), &home) == nil && home.Valid() {
		s.Home = &playerapi.Home{ShowHome: home.ShowHome, ShowTopShelf: home.ShowTopShelf, CloudManaged: true, Tiles: home.Tiles, Version: st.HomeVersion}
	}
	if a.ble != nil {
		b := *a.ble
		s.BLE = &b
	}
	s.About = a.about()
	if !a.identifyUntil.IsZero() {
		until := a.identifyUntil
		s.IdentifyUntil = &until
		s.IdentifyPort = a.identifyPort
	}
	if !st.Claimed {
		if a.pairing != nil && time.Now().Before(a.pairing.ExpiresAt) {
			p := *a.pairing
			s.Pairing = &p
		}
		s.ClaimRejected = a.claimRejected
	}
	if ota := readOTA(a.o.DataDir); ota != nil {
		s.OTA = ota
	}
	var result playerapi.UpdateResult
	if payload := readUpdateFile(a.o.DataDir, otaResultFile); json.Unmarshal(payload, &result) == nil {
		s.LastUpdate = &result
	}
	return s
}

// Program implements playerapi.Backend.
func (b *playerBackend) Program() playerapi.Program {
	a := (*Agent)(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.program
}

// Manifest implements playerapi.Backend.
func (b *playerBackend) Manifest() []byte { return (*Agent)(b).manifests.Raw() }

// AssetFile implements playerapi.Backend.
func (b *playerBackend) AssetFile(id string) (string, bool) {
	a := (*Agent)(b)
	m := a.manifests.Current()
	if m == nil {
		return "", false
	}
	asset, ok := m.Assets[id]
	if !ok {
		return "", false
	}
	return a.assets.Path(asset)
}

// RecordPlays implements playerapi.Backend.
func (b *playerBackend) RecordPlays(events []devicewire.PlayEvent) error {
	return (*Agent)(b).recordPlays(events)
}

// FirstFrame implements playerapi.Backend: the player painted, the signal
// the A/B health gate waits for after an update (health.go).
func (b *playerBackend) FirstFrame() {
	a := (*Agent)(b)
	a.mu.Lock()
	first := a.firstFrame.IsZero()
	if first {
		a.firstFrame = time.Now()
	}
	a.mu.Unlock()
	if first {
		a.log.Info("the player painted its first frame")
		sdnotify.Status("playing")
		a.rememberFrame()
	}
}

// Setup implements playerapi.Backend.
func (b *playerBackend) Setup(req playerapi.SetupRequest) error {
	a := (*Agent)(b)
	var conflict error
	changed, err := a.state.Update(func(s *state.State) {
		if req.Name != "" && s.Claimed && req.Name != s.Name {
			conflict = playerapi.ErrCloudManagedName
			return
		}
		if s.Claimed && s.ManagedHome != "" && (req.ShowHome != nil || req.ShowTopShelf != nil) {
			conflict = playerapi.ErrCloudManagedHome
			return
		}
		if req.Region != "" {
			s.Region = req.Region
		}
		if req.Language != "" {
			s.Language = req.Language
		}
		if req.Name != "" && !s.Claimed {
			s.Name = req.Name
		}
		if req.Done {
			s.SetupDone = true
		}
		if req.ShowHome != nil {
			s.HideHome = !*req.ShowHome
		}
		if req.ShowTopShelf != nil {
			s.HideTopShelf = !*req.ShowTopShelf
		}
	})
	if conflict != nil {
		return conflict
	}
	if changed {
		a.publishState()
	}
	return err
}

// Display implements playerapi.Backend: Sleep on the TV, or a wake.
func (b *playerBackend) Display(on bool) error {
	a := (*Agent)(b)
	a.mu.Lock()
	a.displayOn = on
	a.mu.Unlock()
	a.publishState()
	kick(a.statusKick)
	return nil
}

// Power implements playerapi.Backend.
func (b *playerBackend) Power(action string) error {
	(*Agent)(b).powerAction(action)
	return nil
}

// OTAChoice implements playerapi.Backend: Download or Later for an
// optional update.
func (b *playerBackend) OTAChoice(download bool) error {
	(*Agent)(b).ota.Choose(download)
	return nil
}

// EnterSetup implements playerapi.Backend: someone at the screen asked for
// the setup network (to move the screen to another Wi-Fi).
func (b *playerBackend) EnterSetup() error {
	a := (*Agent)(b)
	return a.enterSetup(a.runCtx(), true)
}

// readOTA is ota.json from the data directory, which the update agent
// writes while an update is under way (ota.go).
func readOTA(dir string) json.RawMessage {
	return readUpdateFile(dir, otaFile)
}

func readUpdateFile(dir, name string) json.RawMessage {
	b, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // G304: fixed names in the daemon's data directory
	if err != nil || !json.Valid(b) {
		return nil
	}
	return b
}

// State is what the player's state events carry now (for the simulator).
func (a *Agent) State() playerapi.State { return (*playerBackend)(a).State() }

// Program is what the player's program events carry now.
func (a *Agent) Program() playerapi.Program { return (*playerBackend)(a).Program() }

// RecordPlays journals plays as the player's POST /v1/player/pop does.
func (a *Agent) RecordPlays(events []devicewire.PlayEvent) error { return a.recordPlays(events) }

// about is the box for the TV's About page. Called with a.mu held: it reads
// the agent's fields and cheap system files only (no CPU sampling, which the
// metrics loop owns).
func (a *Agent) about() *playerapi.About {
	ab := &playerapi.About{
		Model: a.o.Sys.Model(), OSVersion: a.o.OSVersion, DaemonVersion: a.o.Version, PlayerVersion: a.o.PlayerVersion,
	}
	if st := sysinfo.Storage(a.o.DataDir); st != nil {
		ab.StorageFreeMB, ab.StorageTotalMB = st.FreeMB, st.TotalMB
	}
	ab.MemoryUsedMB, ab.MemoryTotalMB = a.o.Sys.Memory()
	ab.UptimeSeconds = a.o.Sys.Uptime()
	if l := a.netLink; l.SSID != "" || l.IP != "" {
		ab.WiFi = &playerapi.AboutWiFi{SSID: l.SSID, Signal: l.Signal, IP: l.IP, MAC: a.o.Sys.MAC(l.Interface)}
	}
	if info, ok := a.o.BLE.(hal.BLEInfo); ok {
		ab.Bluetooth = info.Address()
	}
	return ab
}
