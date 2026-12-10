package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"time"

	"github.com/nexiq/signage/daemon/internal/blesetup"
	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Bluetooth setup (ADR 0018). While the screen is unclaimed it offers the
// setup service; once claimed, the owner service (when its organization
// allows it and a welcome has given it the beacon key). The setup network
// is only the fallback: on hardware without Bluetooth, or when someone at
// the TV asks for it.

// fastAdvertising is how long after a boot the setup service advertises
// quickly, so a phone that's already there finds it at once.
const fastAdvertising = 10 * time.Minute

// leaveSetupAfter keeps the setup service a moment after the screen is
// claimed, so the phone that set it up hears so over Bluetooth.
var leaveSetupAfter = 8 * time.Second

// bleMode is which service to offer.
type bleMode int

const (
	bleOff bleMode = iota
	bleSetup
	bleOwner
)

func (a *Agent) bleMode() (bleMode, []byte) {
	st := a.state.Get()
	if !st.Claimed {
		return bleSetup, nil
	}
	key, err := base64.StdEncoding.DecodeString(st.BLEBeaconKey)
	if !st.BLEOwner || err != nil || len(key) != 32 {
		return bleOff, nil
	}
	return bleOwner, key
}

// kickBLE asks the BLE loop to look at the state again.
func (a *Agent) kickBLE() {
	select {
	case a.bleKick <- struct{}{}:
	default:
	}
}

// bleAvailable reports whether the radio serves (so the setup network can
// wait for someone to ask for it).
func (a *Agent) bleAvailable() bool { return a.bleUp.Load() }

// bleLoop serves the service the state calls for, switching when it changes.
func (a *Agent) bleLoop(ctx context.Context) {
	keys, err := blesetup.LoadGrantKeys(a.o.GrantKeysPath)
	if err != nil {
		a.log.Error("read the BLE grant keys; every phone will need the code", "err", err)
		keys = blesetup.GrantKeys{}
	}
	fastUntil := time.Now().Add(fastAdvertising)
	var (
		current    = bleMode(-1)
		currentKey []byte
		stop       context.CancelFunc
		done       chan error
	)
	defer func() {
		if stop != nil {
			stop()
			<-done
		}
	}()
	for {
		mode, key := a.bleMode()
		if mode != current || !bytes.Equal(key, currentKey) {
			if current == bleSetup && stop != nil {
				select {
				case <-ctx.Done():
					return
				case <-time.After(leaveSetupAfter):
				}
			}
			if stop != nil {
				stop()
				<-done
				stop, done = nil, nil
			}
			current = mode
			currentKey = append([]byte(nil), key...)
			a.setBLE(nil)
			if mode != bleOff {
				srv := blesetup.New(blesetup.Options{
					Identity: a.o.Identity, Backend: (*setupBackend)(a), Keys: keys, Owner: a.ownerFor(mode),
					OTAStatus: func() any { return readOTA(a.o.DataDir) }, Clock: a.bleClock,
					ManagementChallenge: a.phoneManagementChallenge, ApproveManagement: a.approvePhoneManagement,
					Events: a.bleEvent, Log: a.log,
				})
				sctx, cancel := context.WithCancel(ctx)
				stop, done = cancel, make(chan error, 1)
				svc := srv.Service(mode == bleOwner, key, fastUntil)
				if mode == bleSetup {
					a.bleEvent(blesetup.Event{Phase: blesetup.PhaseAdvertising})
				}
				a.bleUp.Store(true)
				go func() { done <- a.o.BLE.Serve(sctx, svc) }()
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-a.bleKick:
		case err := <-done:
			// The radio gave up (no adapter, or it went away): fall back to
			// the setup network, and try again later.
			a.bleUp.Store(false)
			a.setBLE(nil)
			stop, done, current = nil, nil, bleMode(-1)
			if errors.Is(err, hal.ErrUnsupported) {
				a.log.Info("no Bluetooth here: setup uses the setup network")
				return
			}
			a.log.Warn("Bluetooth stopped; trying again", "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(30 * time.Second):
			}
		}
	}
}

func (a *Agent) ownerFor(mode bleMode) blesetup.Owner {
	if mode != bleOwner {
		return nil
	}
	return (*ownerBackend)(a)
}

// bleClock is the time, and whether systemd-timesyncd has synchronized it
// (a Pi has no RTC: before that, a grant's expiry can't be judged).
func (a *Agent) bleClock() (time.Time, bool) {
	if a.o.TimeSynced != nil {
		return time.Now(), a.o.TimeSynced()
	}
	_, err := os.Stat("/run/systemd/timesync/synchronized")
	return time.Now(), err == nil
}

func (a *Agent) bleEvent(e blesetup.Event) {
	a.setBLE(&playerapi.BLE{Phase: e.Phase, Code: e.Code, Phone: e.Phone, Until: e.Until})
}

func (a *Agent) setBLE(b *playerapi.BLE) {
	a.mu.Lock()
	a.ble = b
	a.mu.Unlock()
	a.publishState()
}

// ownerBackend is the agent as the owner service's backend.
type ownerBackend Agent

func (o *ownerBackend) Org() string { return (*Agent)(o).state.Get().OrgID }

// ChangeWifi moves the screen to another network, once an owner or admin has
// approved management when the screen asks for it. The old network stays
// until the new one reaches the cloud (changeWifi).
func (o *ownerBackend) ChangeWifi(_ context.Context, w setup.Wifi, token string) error {
	a := (*Agent)(o)
	if a.management != nil && a.requireManagement(token) != nil {
		return &setup.OpError{Status: 403, Code: "management_required", Detail: "Approve management with an organization owner or admin before changing Wi-Fi."}
	}
	return a.changeWifi(w)
}

func (o *ownerBackend) WifiStatus() *devicewire.WifiChange { return (*Agent)(o).lastWifiChange() }

func (o *ownerBackend) Identify() error {
	(*Agent)(o).identify(10)
	return nil
}

// Command runs a command from a phone nearby exactly as one from the
// cloud, and leaves a record with the cloud (not for every key press).
func (o *ownerBackend) Command(name string, args json.RawMessage, user string) (json.RawMessage, func(), error) {
	a := (*Agent)(o)
	result := devicewire.CommandResult{Status: devicewire.CommandSucceeded}
	after := a.run(devicewire.Command{Name: name, Args: args}, &result)
	a.log.Info("command over Bluetooth", "name", name, "status", result.Status)
	if name != devicewire.CommandKey && name != devicewire.CommandIdentify {
		a.sendEvent("info", "ble_command", map[string]any{"name": name, "user": user, "status": result.Status})
	}
	switch result.Status {
	case devicewire.CommandSucceeded:
		return result.Result, after, nil
	case devicewire.CommandUnsupported:
		return nil, nil, &setup.OpError{Status: 501, Code: "unsupported", Detail: "This screen can't do " + name + "."}
	default:
		return nil, nil, &setup.OpError{Status: 422, Code: "failed", Detail: result.Error}
	}
}
