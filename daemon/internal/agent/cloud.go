package agent

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/daemon/internal/state"
	"github.com/nexiq/signage/protocol/devicewire"
)

// cloud is the agent as the link's handler.
type cloud Agent

// Capabilities are what this daemon can do, as hello reports them.
var Capabilities = []string{"manifest.v1", "schedule", "pop", "display_power", "identify", "refresh", "clear_cache", "key"}

// Hello implements link.Handler.
func (c *cloud) Hello() devicewire.Hello {
	a := (*Agent)(c)
	st := a.state.Get()
	caps := append([]string(nil), Capabilities...)
	if a.ota.Supported() {
		caps = append(caps, "ota")
	}
	sealingKey := ""
	if a.sealing != nil {
		caps, sealingKey = append(caps, "wifi"), a.sealing.PublicBase64()
	}
	if a.management != nil {
		caps = append(caps, "management.v1", "identify.output", "outputs.independent")
	}
	h := devicewire.Hello{
		Board: a.o.Board, Slot: a.o.Slot, Capabilities: caps, Timezone: st.Timezone, Compatible: a.o.Compatible,
		Versions:    devicewire.Versions{OS: a.o.OSVersion, Daemon: a.o.Version, Player: a.o.PlayerVersion},
		PopAckedSeq: a.journal.Acked(), ClaimIntent: st.ClaimIntent, SealingKey: sealingKey,
	}
	if m := a.manifests.Current(); m != nil {
		h.ManifestVersion = m.Version
	}
	return h
}

// Welcomed implements link.Handler.
func (c *cloud) Welcomed(w devicewire.Welcome) {
	a := (*Agent)(c)
	claimed := w.State == devicewire.StateClaimed
	previous := a.state.Get()
	_, err := a.state.Update(func(s *state.State) {
		if a.management != nil && previous.Claimed && !claimed {
			s.SetupDone = false
		}
		s.Claimed, s.Provisioned, s.ClaimIntent = claimed, true, ""
		s.OrgID, s.OrgName = "", ""
		if w.Org != nil {
			s.OrgID, s.OrgName = w.Org.ID, w.Org.Name
		}
		if previous.OrgID != s.OrgID {
			s.ManagedHome, s.HomeVersion = "", 0
		}
		if w.DeviceName != "" {
			s.Name = w.DeviceName
		}
		if w.Timezone != "" {
			s.Timezone = w.Timezone
		}
		s.BLEBeaconKey, s.BLEOwner = "", false
		if w.BLE != nil && claimed {
			s.BLEBeaconKey, s.BLEOwner = base64.StdEncoding.EncodeToString(w.BLE.BeaconKey), w.BLE.OwnerService
		}
	})
	if err != nil {
		a.log.Error("save the welcome", "err", err)
	}
	if previous.OrgID != "" && previous.OrgID != a.state.Get().OrgID {
		a.setupAPI.Reset()
	}
	a.mu.Lock()
	a.sessions++
	if w.Config.MetricsIntervalS > 0 {
		a.config = w.Config
	}
	if claimed {
		a.pairing, a.claimRejected = nil, ""
	}
	if a.provisionBusy {
		a.provision = setup.Status{State: setup.StateOnline}
		if claimed {
			a.provision.State = setup.StateClaimed
		}
		a.provisionBusy = false
	}
	leaveSetup := a.setupOn && !a.setupAPI.Active()
	a.mu.Unlock()

	cur := a.manifests.Current()
	switch {
	case !claimed && cur != nil:
		go a.forget() // released while offline
	case claimed && (cur == nil || cur.Version != w.ManifestVersion):
		// Don't count on manifest_available alone: catch up now.
		a.requestSync(w.ManifestVersion, false)
	}
	if leaveSetup {
		go a.exitSetup(a.runCtx())
	}
	a.ota.Online()
	kick(a.statusKick)
	kick(a.popKick)
	a.kickBLE()
	a.publishState()
}

// Handle implements link.Handler.
func (c *cloud) Handle(env devicewire.Envelope) {
	a := (*Agent)(c)
	switch env.Type {
	case devicewire.TypePairingCode:
		var p devicewire.PairingCode
		if env.Into(&p) != nil {
			return
		}
		a.mu.Lock()
		a.pairing = &playerapi.Pairing{Code: p.Code, ClaimURL: p.ClaimURL, ExpiresAt: p.ExpiresAt}
		a.mu.Unlock()
		a.publishState()
	case devicewire.TypeClaimed:
		previousOrg := a.state.Get().OrgID
		var cl devicewire.Claimed
		if env.Into(&cl) != nil {
			return
		}
		if _, err := a.state.Update(func(s *state.State) {
			if s.OrgID != cl.Org.ID {
				s.ManagedHome, s.HomeVersion = "", 0
			}
			s.Claimed, s.OrgID, s.OrgName, s.ClaimIntent = true, cl.Org.ID, cl.Org.Name, ""
			if cl.DeviceName != "" {
				s.Name = cl.DeviceName
			}
		}); err != nil {
			a.log.Error("save the claim", "err", err)
		}
		if previousOrg != "" && previousOrg != cl.Org.ID {
			a.setupAPI.Reset()
		}
		a.mu.Lock()
		a.pairing, a.claimRejected = nil, ""
		if a.provision.State == setup.StateOnline {
			a.provision.State = setup.StateClaimed
		}
		a.mu.Unlock()
		a.log.Info("claimed", "org", cl.Org.Name)
		a.requestSync(0, true)
		a.kickBLE()
		a.publishState()
	case devicewire.TypeClaimRejected:
		var r devicewire.ClaimRejected
		_ = env.Into(&r)
		a.mu.Lock()
		a.claimRejected = r.Reason
		a.provision.ClaimRejected = r.Reason
		a.mu.Unlock()
		a.log.Warn("the claim intent was not accepted", "reason", r.Reason)
		a.publishState()
	case devicewire.TypeReleased:
		if _, err := a.state.Update(func(s *state.State) {
			s.Claimed, s.OrgID, s.OrgName = false, "", ""
			s.ManagedHome, s.HomeVersion = "", 0
			if a.management != nil {
				s.SetupDone = false
			}
		}); err != nil {
			a.log.Error("save the release", "err", err)
		}
		a.setupAPI.Reset()
		a.log.Info("released by its organization")
		go a.forget()
		a.kickBLE()
		a.publishState()
	case devicewire.TypeManifestAvailable:
		var m devicewire.ManifestAvailable
		if env.Into(&m) == nil {
			a.requestSync(m.Version, false)
		}
	case devicewire.TypeHomePreferencesResult:
		a.homeReply(env)
	case devicewire.TypeCommand:
		go a.command(env)
	case devicewire.TypePopAck:
		var ack devicewire.PopAck
		if env.Into(&ack) == nil {
			if err := a.journal.Ack(ack.UpToSeq); err != nil {
				a.log.Error("record a pop ack", "err", err)
			}
			kick(a.acks)
		}
	case devicewire.TypeOtaOffer:
		var o devicewire.OtaOffer
		if env.Into(&o) == nil {
			if access := a.managementState(); o.Authorization != "fleet_policy" && access != nil && !access.Unlocked {
				_ = a.link.Reply(env.ID, devicewire.TypeOtaState, devicewire.OtaState{OfferID: o.OfferID, Phase: "failed", ErrorCode: "management_required"})
				return
			}
			go a.ota.Offer(o)
		}
	case devicewire.TypeOtaCancel:
		var c devicewire.OtaCancel
		if env.Into(&c) == nil {
			go a.ota.Cancel(c.OfferID)
		}
	case devicewire.TypeError:
		a.homeReply(env)
		var e devicewire.Error
		_ = env.Into(&e)
		a.log.Warn("the cloud reported an error", "code", e.Code, "message", e.Message, "re", env.Re)
	default:
		a.log.Debug("ignoring a frame", "type", env.Type)
	}
}

// Down implements link.Handler.
func (c *cloud) Down(err error) {
	a := (*Agent)(c)
	a.log.Info("cloud link down", "err", err)
	a.publishState()
}

// command carries out one command and reports how it went.
func (a *Agent) command(env devicewire.Envelope) {
	var c devicewire.Command
	if err := env.Into(&c); err != nil {
		return
	}
	a.mu.Lock()
	dup := a.seen[c.CommandID]
	a.seen[c.CommandID] = true
	a.mu.Unlock()
	if dup {
		return
	}
	result := devicewire.CommandResult{CommandID: c.CommandID, Status: devicewire.CommandSucceeded}
	after := func() {}
	switch {
	case !c.ExpiresAt.IsZero() && time.Now().After(c.ExpiresAt):
		result.Status, result.Error = devicewire.CommandFailed, "expired before it arrived"
	default:
		after = a.run(c, &result)
	}
	a.log.Info("command", "name", c.Name, "status", result.Status)
	if err := a.link.Reply(env.ID, devicewire.TypeCommandResult, result); err != nil {
		a.log.Warn("report a command result", "err", err)
	}
	after()
}

// run acts on a command; what it returns runs once the result is sent.
func (a *Agent) run(c devicewire.Command, result *devicewire.CommandResult) func() {
	fail := func(msg string) { result.Status, result.Error = devicewire.CommandFailed, msg }
	if access := a.managementState(); access != nil && !access.Unlocked {
		protected := c.Name == devicewire.CommandDisplayMode || c.Name == devicewire.CommandFactoryReset || c.Name == devicewire.CommandReboot || c.Name == devicewire.CommandBootRecovery || c.Name == devicewire.CommandClearCache
		if c.Name == devicewire.CommandDisplayPower {
			var args struct {
				On *bool `json:"on"`
			}
			if json.Unmarshal(orEmpty(c.Args), &args) == nil && args.On != nil && !*args.On {
				protected = true
			}
		}
		if protected {
			fail("Unlock management on this screen before continuing.")
			return func() {}
		}
	}
	switch c.Name {
	case devicewire.CommandManagementApprove:
		if a.managementAPI == nil {
			result.Status = devicewire.CommandUnsupported
			return func() {}
		}
		var args struct {
			Grant string `json:"grant"`
		}
		if len(c.Args) > 4096 || json.Unmarshal(c.Args, &args) != nil || a.managementAPI.Approve(args.Grant) != nil {
			fail("Approval expired or did not match this screen. Scan a fresh code.")
		}
	case devicewire.CommandDisplayMode:
		var q devicewire.DisplayModeRequest
		if a.managementAPI == nil || json.Unmarshal(c.Args, &q) != nil {
			result.Status = devicewire.CommandUnsupported
			break
		}
		if c.ExpiresAt.IsZero() || time.Until(c.ExpiresAt) > 3*time.Second {
			fail("Display changes must be live.")
			break
		}
		if q.Action != "test" && q.Action != "keep" && q.Action != "revert" && q.Action != "mirror" && q.Action != "single" {
			fail("Invalid display operation.")
			break
		}
		q.RequestID = c.CommandID
		raw, _ := json.Marshal(q)
		result.Status = devicewire.CommandAccepted
		a.publishPlayer(playerapi.EventCommand, playerapi.Command{Name: c.Name, Args: raw})
	case devicewire.CommandFactoryReset:
		var q struct {
			Confirm string `json:"confirm"`
		}
		_, supported := a.o.Power.(hal.FactoryResetter)
		if !supported || a.managementAPI == nil || !a.o.FactoryReset {
			result.Status = devicewire.CommandUnsupported
			break
		}
		if json.Unmarshal(c.Args, &q) != nil || q.Confirm != "erase-display" {
			fail("Factory reset requires explicit confirmation.")
			break
		}
		result.Status = devicewire.CommandAccepted
		return func() { a.powerAction("factory-reset") }
	case devicewire.CommandBootRecovery:
		if _, ok := a.o.Power.(hal.Recoverer); !ok {
			result.Status, result.Error = devicewire.CommandUnsupported, "recovery is unavailable on this hardware"
			return func() {}
		}
		result.Status = devicewire.CommandAccepted
		return func() { a.powerAction("recovery") }
	case devicewire.CommandReboot:
		return func() { a.powerAction("reboot") }
	case devicewire.CommandDisplayPower:
		var args struct {
			On *bool `json:"on"`
		}
		if json.Unmarshal(orEmpty(c.Args), &args) != nil || args.On == nil {
			fail(`args must be {"on": true|false}`)
			return func() {}
		}
		a.mu.Lock()
		a.displayOn = *args.On
		a.mu.Unlock()
		a.publishPlayer(playerapi.EventCommand, playerapi.Command{Name: c.Name, Args: c.Args})
		a.publishState()
		kick(a.statusKick)
	case devicewire.CommandIdentify:
		var args struct {
			Seconds int    `json:"seconds"`
			Output  string `json:"output"`
		}
		if json.Unmarshal(orEmpty(c.Args), &args) != nil {
			result.Status, result.Error = devicewire.CommandFailed, "invalid Identify request"
			break
		}
		secs := args.Seconds
		if secs <= 0 {
			secs = 30
		}
		if !a.identifyAt(secs, args.Output) {
			result.Status, result.Error = devicewire.CommandFailed, "that HDMI output is not active"
		}
	case devicewire.CommandRefresh:
		a.requestSync(0, true)
		a.publishPlayer(playerapi.EventCommand, playerapi.Command{Name: c.Name})
	case devicewire.CommandKey:
		var args struct {
			Key    string `json:"key"`
			Output string `json:"output"`
		}
		if json.Unmarshal(orEmpty(c.Args), &args) != nil || !remoteKey(args.Key) {
			fail(`args must be {"key":"up|down|left|right|ok|back|home|settings"}`)
			return func() {}
		}
		if args.Output != "" && !a.acceptOutputKey(args.Output, args.Key) {
			fail("that HDMI output cannot receive this key")
			return func() {}
		}
		result.Status = devicewire.CommandAccepted
		// A phone press wakes the display just like a physical key. The
		// sleeping Flutter tree has no remote list to consume that press.
		a.mu.Lock()
		asleep := !a.displayOn
		a.displayOn = true
		a.mu.Unlock()
		if asleep {
			a.publishState()
			kick(a.statusKick)
			return func() {}
		}

		a.publishPlayer(playerapi.EventCommand, playerapi.Command{Name: c.Name, Args: orEmpty(c.Args)})
	case devicewire.CommandWifi:
		var args struct {
			Sealed string `json:"sealed"`
		}
		if a.sealing == nil {
			result.Status = devicewire.CommandUnsupported
			return func() {}
		}
		_ = json.Unmarshal(orEmpty(c.Args), &args)
		creds, err := a.sealing.Open(a.o.Identity.ID(), args.Sealed)
		if err != nil {
			fail("the sealed credentials don't open on this screen")
			return func() {}
		}
		w := setup.Wifi{SSID: creds.SSID, PSK: creds.PSK, Hidden: creds.Hidden}
		if code, detail := setup.Validate(setup.Request{Wifi: &w}); code != "" {
			fail(detail)
			return func() {}
		}
		a.mu.Lock()
		busy := a.wifiBusy
		a.mu.Unlock()
		if busy {
			fail(errWifiBusy.Detail)
			return func() {}
		}
		result.Result = json.RawMessage(`{"accepted":true}`)
		// After the result is sent: the switch takes the link down.
		return func() {
			if err := a.changeWifi(w); err != nil {
				a.log.Warn("wifi change", "err", err)
			}
		}
	case devicewire.CommandClearCache:
		if err := a.assets.Clear(); err != nil {
			fail(err.Error())
			return func() {}
		}
		a.requestSync(0, true)
	default:
		result.Status = devicewire.CommandUnsupported
	}
	return func() {}
}

// powerAction shows the power screen, then asks the hardware.
func (a *Agent) powerAction(action string) {
	a.mu.Lock()
	a.power = action
	a.mu.Unlock()
	a.publishState()
	kick(a.statusKick)
	go func() {
		time.Sleep(a.o.PowerDelay)
		var err error
		switch action {
		case "recovery":
			err = a.o.Power.(hal.Recoverer).BootRecovery()
		case "factory-reset":
			err = a.o.Power.(hal.FactoryResetter).BootFactoryReset()
		case "shutdown":
			err = a.o.Power.Poweroff()
		default:
			err = a.o.Power.Reboot()
		}
		if err != nil {
			a.log.Error("power action", "action", action, "err", err)
			a.mu.Lock()
			a.power = ""
			a.mu.Unlock()
			a.publishState()
		}
	}()
}

// forget drops the organization's content: the manifest, the cached assets
// and what is on screen.
func (a *Agent) forget() {
	if err := a.manifests.Clear(); err != nil {
		a.log.Error("forget the manifest", "err", err)
	}
	if err := a.assets.Clear(); err != nil {
		a.log.Error("clear the asset cache", "err", err)
	}
	kick(a.resolveKick)
}

// sendEvent tells the cloud something an operator should know.
func (a *Agent) sendEvent(level, code string, ctx map[string]any) {
	if err := a.link.Send(devicewire.TypeEvent, devicewire.Event{Level: level, Code: code, Ctx: ctx}); err != nil && !errors.Is(err, errOffline) {
		a.log.Warn("send an event", "code", code, "err", err)
	}
}

func remoteKey(key string) bool {
	switch key {
	case "up", "down", "left", "right", "ok", "back", "home", "settings":
		return true
	default:
		return false
	}
}

func orEmpty(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}
	return raw
}

// identify flashes the screen for secs seconds (1 to 300).
func (a *Agent) identify(secs int) {
	a.identifyAt(secs, "")
}

func (a *Agent) acceptOutputKey(output, key string) bool {
	st := a.state.Get()
	if !st.Claimed || !st.SetupDone || !devicewire.ValidHDMIPort(output) {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.displayOn || a.power != "" || time.Since(a.outputsAt) > outputStatusTTL {
		return false
	}
	for _, port := range a.outputs {
		if port.Port != output || !port.Connected || port.ActiveMode == "" {
			continue
		}
		_, independent := a.program.Outputs[output]
		return port.Primary || (independent && port.Worker == "presenting" && key != "home" && key != "settings")
	}
	return false
}

func (a *Agent) identifyAt(secs int, output string) bool {
	secs = min(max(secs, 1), 300)
	if output != "" {
		st := a.state.Get()
		if !st.Claimed || !st.SetupDone {
			return false
		}
	}
	a.mu.Lock()
	if output != "" {
		active := false
		for _, port := range a.outputs {
			active = active || (port.Port == output && port.Connected && port.ActiveMode != "")
		}
		if !active || !a.displayOn || a.power != "" || time.Since(a.outputsAt) > outputStatusTTL {
			a.mu.Unlock()
			return false
		}
	}
	if a.identifyTimer != nil {
		a.identifyTimer.Stop()
	}
	a.identifyUntil = time.Now().Add(time.Duration(secs) * time.Second)
	a.identifyPort = output
	// Clear it when it ends, so the screen stops flashing without waiting
	// for the next state change.
	a.identifyTimer = time.AfterFunc(time.Duration(secs)*time.Second, func() {
		a.mu.Lock()
		if !a.identifyUntil.IsZero() && !time.Now().Before(a.identifyUntil) {
			a.identifyUntil = time.Time{}
			a.identifyPort = ""
		}
		a.identifyTimer = nil
		a.mu.Unlock()
		a.publishState()
	})
	a.mu.Unlock()
	if output == "" {
		a.publishPlayer(playerapi.EventCommand, playerapi.Command{Name: devicewire.CommandIdentify, Args: json.RawMessage(`{"seconds":` + itoa(secs) + `}`)})
	}
	a.publishState()
	return true
}
