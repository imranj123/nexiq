package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/daemon/internal/state"
	"github.com/nexiq/signage/protocol/devicewire"
)

var errSetupOn = errors.New("agent: the setup network is already up")

// SetupSSID is the setup network's name: NEXIQ- and the end of the id.
func SetupSSID(deviceID string) string {
	return "NEXIQ-" + strings.ToUpper(deviceID[max(len(deviceID)-4, 0):])
}

// newPSK makes a setup passphrase: 12 Crockford characters (60 bits),
// easy to read off a TV and type.
func newPSK() string { return devicewire.NewCode() + devicewire.NewCode()[:4] }

// newPIN makes a 6-digit setup PIN.
func newPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic("agent: no randomness for a PIN: " + err.Error())
	}
	return fmt.Sprintf("%06d", n.Int64())
}

// enterSetup raises the setup network and its API. fresh starts a new PIN
// and ends phone sessions; after a failed provisioning they are kept, so
// the phone that tried can see why.
func (a *Agent) enterSetup(ctx context.Context, fresh bool) error {
	a.mu.Lock()
	if a.setupOn {
		a.mu.Unlock()
		return errSetupOn
	}
	a.setupOn = true
	if fresh || a.setupPIN == "" {
		a.setupPIN = newPIN()
		a.setupAPI.Reset()
	}
	a.mu.Unlock()

	if a.management != nil && a.state.Get().SetupDone && fresh {
		if _, err := a.management.Challenge(); err != nil {
			return err
		}
	}

	st := a.state.Get()
	psk := st.SetupPSK
	if psk == "" {
		psk = newPSK()
		if _, err := a.state.Update(func(s *state.State) { s.SetupPSK = psk }); err != nil {
			a.setOff()
			return err
		}
	}
	// One radio: scan before it becomes an access point.
	sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	if nets, err := a.o.Net.Scan(sctx); err == nil {
		a.mu.Lock()
		a.networks = nets
		a.mu.Unlock()
	}
	cancel()
	ssid := SetupSSID(a.o.Identity.ID())
	if err := a.o.Net.StartAP(ctx, ssid, psk); err != nil {
		a.setOff()
		return fmt.Errorf("agent: start the setup network: %w", err)
	}
	a.log.Info("setup network up", "ssid", ssid)
	if a.o.SetupAddr != "" {
		go a.serveSetup(ctx)
	}
	a.publishState()
	return nil
}

func (a *Agent) setOff() {
	a.mu.Lock()
	a.setupOn = false
	a.mu.Unlock()
}

// serveSetup listens on the setup address once the access point has it.
func (a *Agent) serveSetup(ctx context.Context) {
	var ln net.Listener
	for i := 0; ; i++ {
		var err error
		ln, err = (&net.ListenConfig{}).Listen(ctx, "tcp", a.o.SetupAddr)
		if err == nil {
			break
		}
		if i == 30 || ctx.Err() != nil {
			a.log.Error("setup API could not listen", "addr", a.o.SetupAddr, "err", err)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
	srv := &http.Server{
		Handler: a.setupAPI.Handler(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second,
	}
	a.mu.Lock()
	if !a.setupOn {
		a.mu.Unlock()
		_ = ln.Close()
		return
	}
	a.setupSrv = srv
	a.mu.Unlock()
	a.log.Info("setup API listening", "addr", a.o.SetupAddr)
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		a.log.Error("setup API stopped", "err", err)
	}
}

// exitSetup takes the setup network and its API down.
func (a *Agent) exitSetup(ctx context.Context) {
	a.mu.Lock()
	if !a.setupOn {
		a.mu.Unlock()
		return
	}
	a.setupOn = false
	srv := a.setupSrv
	a.setupSrv = nil
	a.mu.Unlock()
	if srv != nil {
		sctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_ = srv.Shutdown(sctx)
		cancel()
	}
	if err := a.o.Net.StopAP(ctx); err != nil {
		a.log.Warn("stop the setup network", "err", err)
	}
	a.log.Info("setup network down")
	a.publishState()
}

// setupBackend is the agent as the setup API's backend.
type setupBackend Agent

func (b *setupBackend) Info() setup.Info {
	a := (*Agent)(b)
	st := a.state.Get()
	a.mu.Lock()
	defer a.mu.Unlock()
	var access *setup.ManagementInfo
	if a.management != nil && st.Claimed {
		access = &setup.ManagementInfo{Required: true}
		if challenge := a.management.CurrentChallenge(); challenge != nil {
			access.Nonce = challenge.Nonce
		}
	}
	return setup.Info{
		DeviceID: a.o.Identity.ID(), Name: st.Name, Board: a.o.Board, Version: a.o.Version,
		Claimed: st.Claimed, Online: a.link.Online(), Provision: a.provision, Management: access,
	}
}

func (b *setupBackend) PIN() string {
	a := (*Agent)(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.setupOn {
		return ""
	}
	return a.setupPIN
}

func (b *setupBackend) Networks(ctx context.Context) ([]hal.Network, error) {
	a := (*Agent)(b)
	nets, err := a.o.Net.Scan(ctx)
	if err == nil && len(nets) > 0 {
		a.mu.Lock()
		a.networks = nets
		a.mu.Unlock()
		return nets, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.networks != nil {
		return a.networks, nil
	}
	return nil, err
}

func (b *setupBackend) Status() setup.Status {
	a := (*Agent)(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.provision
}

// Provision implements setup.Backend: it answers at once and carries on in
// the background, since joining the venue's network drops the phone.
func (b *setupBackend) Provision(req setup.Request) error {
	a := (*Agent)(b)
	if st := a.state.Get(); a.management != nil && st.SetupDone && st.Claimed && a.requireManagement(req.ManagementToken) != nil {
		return &setup.OpError{Status: 403, Code: "management_required", Detail: "Approve management with an organization owner or admin before changing this screen."}
	}
	a.mu.Lock()
	if a.provisionBusy {
		a.mu.Unlock()
		return setup.ErrBusy
	}
	a.provisionBusy = true
	a.provision = setup.Status{State: setup.StateConnecting}
	a.mu.Unlock()
	if _, err := a.state.Update(func(s *state.State) {
		if req.ClaimIntent != "" {
			s.ClaimIntent = req.ClaimIntent
		}
		if req.Timezone != "" {
			s.Timezone = req.Timezone
		}
		if req.Name != "" && !s.Claimed {
			s.Name = req.Name
		}
	}); err != nil {
		a.mu.Lock()
		a.provisionBusy, a.provision = false, setup.Status{State: setup.StateFailed, Error: "storage"}
		a.mu.Unlock()
		return err
	}
	go a.provisionRun(a.runCtx(), req)
	return nil
}

func (a *Agent) provisionRun(ctx context.Context, req setup.Request) {
	fail := func(code string, err error) {
		a.log.Warn("provisioning failed", "code", code, "err", err)
		a.mu.Lock()
		a.provisionBusy = false
		a.provision = setup.Status{State: setup.StateFailed, Error: code}
		a.mu.Unlock()
		if err := a.enterSetup(ctx, false); err != nil && !errors.Is(err, errSetupOn) {
			a.log.Error("bring the setup network back", "err", err)
		}
		a.publishState()
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(a.o.HandOff):
	}
	if req.Wifi != nil {
		a.exitSetup(ctx)
		jctx, cancel := context.WithTimeout(ctx, time.Minute)
		err := a.o.Net.Join(jctx, req.Wifi.SSID, req.Wifi.PSK, req.Wifi.Hidden)
		cancel()
		if err != nil {
			fail("wifi_join_failed", err)
			return
		}
		a.refreshSSID(ctx)
	}
	a.link.Reconnect() // the next hello carries the claim intent
	deadline := time.NewTimer(a.o.ProvisionTimeout)
	defer deadline.Stop()
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			fail("cloud_unreachable", errors.New("no welcome in time"))
			return
		case <-t.C:
			a.mu.Lock()
			done := !a.provisionBusy
			a.mu.Unlock()
			if done {
				return
			}
		}
	}
}

// setupState is the setup network as the TV shows it, or nil.
func (a *Agent) setupState() *playerapi.Setup {
	if !a.setupOn {
		return nil
	}
	ssid := SetupSSID(a.o.Identity.ID())
	psk := a.state.Get().SetupPSK
	q := url.Values{"ssid": {ssid}, "psk": {psk}, "pin": {a.setupPIN}, "device": {a.o.Identity.ID()}}
	return &playerapi.Setup{SSID: ssid, PSK: psk, PIN: a.setupPIN, URL: "nexiq://setup?" + q.Encode()}
}
