package agent

import (
	"context"
	"errors"
	"time"

	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Changing the network of a screen that is already set up (P14), over
// Bluetooth or through the cloud. The new network is tried beside the saved
// one and kept only if the cloud answers on it; otherwise the screen goes
// back. A wrong password must never leave a screen with no Wi-Fi.

// wifiChangeShown is how long the last change stays in the status.
const wifiChangeShown = 10 * time.Minute

var errWifiBusy = &setup.OpError{Status: 409, Code: "busy", Detail: "The screen is already changing networks."}

// changeWifi starts moving the screen to w, in the background.
func (a *Agent) changeWifi(w setup.Wifi) error {
	a.mu.Lock()
	if a.wifiBusy {
		a.mu.Unlock()
		return errWifiBusy
	}
	a.wifiBusy = true
	a.mu.Unlock()
	a.setWifiChange(devicewire.WifiChange{State: devicewire.WifiJoining, SSID: w.SSID})
	go a.switchWifi(a.runCtx(), w)
	return nil
}

func (a *Agent) switchWifi(ctx context.Context, w setup.Wifi) {
	defer func() {
		a.mu.Lock()
		a.wifiBusy = false
		a.mu.Unlock()
		a.refreshSSID(ctx)
		kick(a.statusKick)
	}()
	old, _ := a.o.Net.Connected(ctx)
	a.mu.Lock()
	before := a.sessions
	a.mu.Unlock()

	jctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	err := a.o.Net.StageJoin(jctx, w.SSID, w.PSK, w.Hidden)
	cancel()
	if err != nil {
		code := devicewire.WifiErrJoinFailed
		if errors.Is(err, context.DeadlineExceeded) {
			code = devicewire.WifiErrTimeout
		}
		a.log.Warn("wifi change: couldn't join", "err", err)
		a.restoreWifi(ctx, w.SSID, old, code)
		return
	}

	a.setWifiChange(devicewire.WifiChange{State: devicewire.WifiChecking, SSID: w.SSID})
	a.refreshSSID(ctx)
	a.link.Reconnect()
	if !a.awaitSession(ctx, before) {
		a.log.Warn("wifi change: no cloud on the new network", "ssid", w.SSID)
		a.restoreWifi(ctx, w.SSID, old, devicewire.WifiErrNoInternet)
		return
	}
	if err := a.o.Net.CommitJoin(ctx); err != nil {
		// It works now, but may not come back after a reboot.
		a.log.Error("wifi change: keep the new network", "err", err)
	}
	a.log.Info("wifi change: joined", "ssid", w.SSID)
	a.setWifiChange(devicewire.WifiChange{State: devicewire.WifiJoined, SSID: w.SSID})
}

// awaitSession waits for a session welcomed after before (a fresh one on
// the new network: the old socket may linger a while after the switch).
func (a *Agent) awaitSession(ctx context.Context, before int) bool {
	deadline := time.Now().Add(a.o.WifiCheck)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		n := a.sessions
		a.mu.Unlock()
		if n > before && a.link.Online() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
	return false
}

// restoreWifi goes back to the saved network, or raises the setup network
// when that doesn't come back either.
func (a *Agent) restoreWifi(ctx context.Context, ssid, old, code string) {
	restored := old
	if err := a.o.Net.RollbackJoin(ctx); err != nil {
		a.log.Error("wifi change: the old network didn't come back; raising the setup network", "err", err)
		restored = ""
		if err := a.enterSetup(ctx, false); err != nil && !errors.Is(err, errSetupOn) {
			a.log.Error("bring the setup network up", "err", err)
		}
	}
	a.link.Reconnect()
	a.setWifiChange(devicewire.WifiChange{State: devicewire.WifiFailed, SSID: ssid, Error: code, Restored: restored})
}

func (a *Agent) setWifiChange(c devicewire.WifiChange) {
	c.At = time.Now().UTC().Truncate(time.Second)
	a.mu.Lock()
	a.wifiChange = &c
	a.mu.Unlock()
	kick(a.statusKick)
}

// lastWifiChange is the last change, while it is recent.
func (a *Agent) lastWifiChange() *devicewire.WifiChange {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.wifiChangeLocked()
}

func (a *Agent) wifiChangeLocked() *devicewire.WifiChange {
	if a.wifiChange == nil || time.Since(a.wifiChange.At) > wifiChangeShown {
		return nil
	}
	c := *a.wifiChange
	return &c
}
