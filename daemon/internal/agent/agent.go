// Package agent is nexiqd's core: it keeps the cloud link, turns the
// manifest into what the player shows, journals and sends proof of play,
// answers commands, reports telemetry, and runs the setup network while the
// screen needs one. It reaches hardware only through internal/hal, so it
// runs the same on a device, in tests and in the simulator.
package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nexiq/signage/daemon/internal/assets"
	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/daemon/internal/link"
	"github.com/nexiq/signage/daemon/internal/management"
	"github.com/nexiq/signage/daemon/internal/manifest"
	"github.com/nexiq/signage/daemon/internal/ota"
	"github.com/nexiq/signage/daemon/internal/playerapi"
	"github.com/nexiq/signage/daemon/internal/pop"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/daemon/internal/state"
	"github.com/nexiq/signage/daemon/internal/sysinfo"
	"github.com/nexiq/signage/daemon/internal/wifiseal"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Options configure an Agent. Zero durations take the defaults noted.
type Options struct {
	DataDir       string
	CloudURL      string
	AllowInsecure bool
	Identity      *identity.Identity
	Net           hal.Net
	Power         hal.Power
	// Updater confirms an updated slot and installs bundles (nil: no A/B
	// slots, nothing to do).
	Updater hal.Updater
	// BLE is the Bluetooth radio; nil is none (setup uses the setup network).
	BLE hal.BLE
	// GrantKeysPath is the cloud keys BLE grants are checked with
	// (default /etc/nexiq/setup-grant-keys).
	GrantKeysPath string
	// TimeSynced reports whether the clock is synchronized; nil checks
	// systemd-timesyncd.
	TimeSynced func() bool
	// Compatible is the system's RAUC compatible (/etc/rauc/system.conf);
	// with an Updater that installs, the screen takes updates.
	Compatible string
	// BundleHTTP downloads update bundles (a long timeout: 3 h).
	BundleHTTP *http.Client
	// OTADir is where the system keeps the update state (/data/nexiq/ota).
	OTADir string
	Sys    *sysinfo.Reader
	HTTP   *http.Client
	Log    *slog.Logger
	// CacheBudget is what media the current manifest no longer names may
	// keep taking on disk; 0 is 70% of the free space at start.
	CacheBudget int64

	// Slot is the slot this boot came from (A, B, or slot.Recovery), from
	// the kernel command line; hello reports it.
	Version, OSVersion, PlayerVersion, Board, Slot string

	// PlayerAddr is where the player API listens (127.0.0.1:8090); "" to
	// not listen (tests use PlayerHandler).
	PlayerAddr string
	// PlayerURL is the player API's base as the player reaches it, for
	// asset URLs (http://127.0.0.1:8090).
	PlayerURL string
	// ManagementDir enables OS 1's private, kernel-authenticated socket. The
	// deployed shell runs as root; development tests can explicitly select a UID.
	ManagementDir string
	// FactoryReset enables a local, twice-confirmed wipe on software-identity boards.
	FactoryReset  bool
	ManagementUID uint32
	// SetupAddr is where the setup API listens while the setup network is
	// up (192.168.4.1:8080); "" to not listen (tests use SetupHandler).
	SetupAddr string

	// SetupGrace is how long a screen that was never set up waits for the
	// cloud before raising the setup network (20 s).
	SetupGrace time.Duration
	// ProvisionTimeout is how long provisioning waits for the cloud once on
	// the new network before it gives up and brings setup back (2 min).
	ProvisionTimeout time.Duration
	// HandOff is how long provisioning waits before taking the setup network
	// down, so the phone gets its answer first (1 s).
	HandOff time.Duration
	// PowerDelay is how long a reboot waits, so the player can paint the
	// power screen first (5 s).
	PowerDelay time.Duration
	// Retry is how long a failed manifest fetch or asset sync waits (30 s).
	Retry time.Duration
	// Tick is the housekeeping interval (5 s).
	Tick time.Duration
	// ConfirmAfter is how long nexiqd runs before it confirms an updated
	// slot (30 s); see health.go.
	ConfirmAfter time.Duration
	// WifiCheck is how long a change of network waits for the cloud on the
	// new network before it goes back to the old one (45 s).
	WifiCheck time.Duration
	// Link backoffs; see link.Options.
	MinBackoff, MaxBackoff time.Duration
}

func (o *Options) defaults() {
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&o.SetupGrace, 20*time.Second)
	def(&o.ProvisionTimeout, 2*time.Minute)
	def(&o.HandOff, time.Second)
	def(&o.PowerDelay, 5*time.Second)
	def(&o.Retry, 30*time.Second)
	def(&o.Tick, 5*time.Second)
	def(&o.ConfirmAfter, 30*time.Second)
	def(&o.WifiCheck, 45*time.Second)
	if o.PlayerURL == "" {
		o.PlayerURL = "http://127.0.0.1:8090"
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: 30 * time.Minute}
	}
	if o.BundleHTTP == nil {
		o.BundleHTTP = &http.Client{Timeout: 3 * time.Hour}
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Sys == nil {
		o.Sys = &sysinfo.Reader{Root: "/"}
	}
	if o.Version == "" {
		o.Version = "dev"
	}
	if o.BLE == nil {
		o.BLE = hal.NoBLE{}
	}
	if o.GrantKeysPath == "" {
		o.GrantKeysPath = "/etc/nexiq/setup-grant-keys"
	}
}

// Agent is the running daemon.
type Agent struct {
	o   Options
	log *slog.Logger

	state         *state.Store
	manifests     *manifest.Store
	assets        *assets.Cache
	journal       *pop.Journal
	link          *link.Link
	player        *playerapi.Server
	systemPlayer  *playerapi.Server
	setupAPI      *setup.Server
	management    *management.Manager
	managementAPI *management.Server
	ota           *ota.Manager

	playerServing atomic.Bool
	// bleUp: the radio is serving a BLE service.
	bleUp atomic.Bool

	// Wake-ups for the workers (buffered, coalescing).
	syncKick, popKick, statusKick, resolveKick chan struct{}
	acks                                       chan struct{}
	bleKick                                    chan struct{}

	mu            sync.Mutex
	ctx           context.Context
	want          syncWant
	pairing       *playerapi.Pairing
	claimRejected string
	power         string
	powerLow      bool
	displayOn     bool
	outputs       []devicewire.OutputStatus
	outputsAt     time.Time
	homeWrite     *homeWrite
	identifyUntil time.Time
	identifyTimer *time.Timer
	identifyPort  string
	program       playerapi.Program
	programJSON   string
	config        devicewire.DeviceConfig
	ssid          string
	netLink       hal.NetLink // for the status: signal and address too
	firstFrame    time.Time
	beat          time.Time
	seen          map[string]bool
	journalFull   bool
	pairingAsked  time.Time
	sessions      int // welcomed sessions so far
	gate          gate
	// decodersChecked: this boot already looked for video decoders.
	decodersChecked bool

	setupOn       bool
	setupPIN      string
	setupSrv      *http.Server
	networks      []hal.Network
	provision     setup.Status
	provisionBusy bool
	ble           *playerapi.BLE

	sealing    *wifiseal.Key // nil: no Wi-Fi changes through the cloud
	wifiBusy   bool
	wifiChange *devicewire.WifiChange
}

// syncWant is a manifest fetch waiting to happen.
type syncWant struct {
	pending bool
	version int64
	force   bool // fetch even when the etag matches
}

// New opens the device's stores and returns an agent ready to Run.
func New(o Options) (*Agent, error) {
	o.defaults()
	if o.Identity == nil || o.Net == nil || o.Power == nil {
		return nil, errors.New("agent: an identity, a network and power are required")
	}
	a := &Agent{
		o: o, log: o.Log.With("component", "agent"), ctx: context.Background(),
		syncKick: make(chan struct{}, 1), popKick: make(chan struct{}, 1),
		statusKick: make(chan struct{}, 1), resolveKick: make(chan struct{}, 1),
		acks: make(chan struct{}, 1), bleKick: make(chan struct{}, 1), seen: map[string]bool{}, displayOn: true,
		config:    devicewire.DeviceConfig{MetricsIntervalS: 60, Pop: true},
		provision: setup.Status{State: setup.StateIdle},
	}
	var err error
	if a.state, err = state.Open(o.DataDir); errors.Is(err, state.ErrCorrupt) {
		a.log.Error("device state was unreadable; starting from defaults", "err", err)
	} else if err != nil {
		return nil, err
	}
	if a.sealing, err = wifiseal.LoadOrCreate(o.DataDir); err != nil {
		a.log.Error("no sealing key: Wi-Fi changes only over Bluetooth", "err", err)
		a.sealing = nil
	}
	if a.manifests, err = manifest.Open(o.DataDir); err != nil {
		return nil, err
	}
	cacheDir := filepath.Join(o.DataDir, "assets")
	budget := o.CacheBudget
	if budget == 0 {
		budget = assets.DefaultBudget(o.DataDir)
	}
	if a.assets, err = assets.New(cacheDir, o.HTTP, budget); err != nil {
		return nil, err
	}
	if a.journal, err = pop.Open(o.DataDir, 0); err != nil {
		return nil, err
	}
	bootID := o.Sys.BootID()
	if bootID == "" {
		bootID = "boot-" + devicewire.NewULID()
	}
	a.link, err = link.New(link.Options{
		URL: o.CloudURL, AllowInsecure: o.AllowInsecure, Signer: o.Identity, Handler: (*cloud)(a),
		BootID: bootID, UserAgent: "nexiqd/" + o.Version, Log: o.Log,
		MinBackoff: o.MinBackoff, MaxBackoff: o.MaxBackoff,
	})
	if err != nil {
		_ = a.journal.Close()
		return nil, err
	}
	a.player = playerapi.New((*playerBackend)(a))
	if o.ManagementDir != "" {
		if err := a.openManagement(); err != nil {
			_ = a.journal.Close()
			return nil, err
		}
	}
	a.setupAPI = setup.New((*setupBackend)(a))
	a.mountManagementApproval()
	if err := a.openOTA(bootID); err != nil {
		_ = a.journal.Close()
		return nil, err
	}
	a.openGate()
	a.resolve()
	return a, nil
}

// PlayerHandler serves the player API.
func (a *Agent) PlayerHandler() http.Handler { return a.player.Handler() }

// SetupHandler serves the setup API.
func (a *Agent) SetupHandler() http.Handler { return a.setupAPI.Handler() }

// Online reports whether the cloud link is up.
func (a *Agent) Online() bool { return a.link.Online() }

// Healthy reports whether the housekeeping loop ran recently (for the
// systemd watchdog).
func (a *Agent) Healthy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return time.Since(a.beat) < 3*a.o.Tick+time.Second
}

// Run runs the agent until ctx ends.
func (a *Agent) Run(ctx context.Context) error {
	a.mu.Lock()
	a.ctx, a.beat = ctx, time.Now()
	a.gate.started = a.beat
	a.mu.Unlock()
	defer func() { _ = a.journal.Close() }()

	var player *http.Server
	var manage *http.Server
	if a.managementAPI != nil {
		listener, err := management.Listen(a.o.ManagementDir)
		if err != nil {
			return fmt.Errorf("agent: management socket: %w", err)
		}
		manage = a.managementAPI.HTTPServer()
		defer func() { _ = manage.Close() }()
		go func() { _ = manage.Serve(listener) }()
	}
	if a.o.PlayerAddr != "" {
		ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", a.o.PlayerAddr)
		if err != nil {
			return fmt.Errorf("agent: player API: %w", err)
		}
		player = &http.Server{
			Handler: a.player.Handler(), ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second,
		}
		go func() { _ = player.Serve(ln) }()
		a.playerServing.Store(true)
		a.log.Info("player API listening", "addr", ln.Addr().String())
	}

	var wg sync.WaitGroup
	for _, run := range []func(context.Context){a.link.Run, a.syncLoop, a.programLoop, a.popLoop, a.telemetryLoop, a.housekeeping, a.ota.Run, a.bleLoop} {
		wg.Add(1)
		go func() { defer wg.Done(); run(ctx) }()
	}
	a.refreshSSID(ctx)
	<-ctx.Done()

	stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if player != nil {
		_ = player.Shutdown(stop)
	}
	if manage != nil {
		_ = manage.Shutdown(stop)
	}
	a.exitSetup(stop)
	wg.Wait()
	return nil
}

// housekeeping beats for the watchdog, raises the setup network when a new
// screen can't reach the cloud, asks for a fresh pairing code when the last
// expired, and ends identify.
func (a *Agent) housekeeping(ctx context.Context) {
	var managementStatus management.Status
	t := time.NewTicker(a.o.Tick)
	defer t.Stop()
	grace := time.NewTimer(a.o.SetupGrace)
	defer grace.Stop()
	var ssidAt time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-grace.C:
			// With Bluetooth the screen waits for a phone to come close; the
			// setup network is for someone who asks at the TV.
			if !a.state.Get().Provisioned && !a.link.Online() && !a.bleAvailable() {
				if err := a.enterSetup(ctx, true); err != nil && !errors.Is(err, errSetupOn) {
					a.log.Error("raise the setup network", "err", err)
				}
			}
		case now := <-t.C:
			if a.management != nil {
				current := a.management.Status()
				if current != managementStatus {
					managementStatus = current
					a.publishState()
				}
			}
			a.mu.Lock()
			a.beat = now
			expired := a.pairing != nil && !now.Before(a.pairing.ExpiresAt) && now.Sub(a.pairingAsked) > time.Minute
			if expired {
				a.pairingAsked = now
			}
			identifyEnded := !a.identifyUntil.IsZero() && !now.Before(a.identifyUntil)
			if identifyEnded {
				if a.identifyTimer != nil {
					a.identifyTimer.Stop()
					a.identifyTimer = nil
				}
				a.identifyUntil = time.Time{}
			}
			a.mu.Unlock()
			if expired && a.link.Online() && !a.state.Get().Claimed {
				_ = a.link.Send(devicewire.TypePairingCodeRequest, nil)
			}
			if identifyEnded {
				a.publishState()
			}
			a.watchPower()
			if now.Sub(ssidAt) > 30*time.Second {
				ssidAt = now
				a.refreshSSID(ctx)
			}
			a.checkGate(now)
			a.reportUpdate()
		}
	}
}

// watchPower tells the player when the supply sags or recovers, so the
// screen can say so. The firmware's sticky bit is ignored: a warning that
// never clears is not a warning.
func (a *Agent) watchPower() {
	if a.o.Sys == nil {
		return
	}
	low := a.o.Sys.UnderVoltage()
	a.mu.Lock()
	changed := a.powerLow != low
	a.powerLow = low
	a.mu.Unlock()
	if changed {
		a.publishState()
	}
}

func (a *Agent) refreshSSID(ctx context.Context) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	l, err := a.o.Net.Link(cctx)
	if err != nil {
		return
	}
	ssid := l.SSID
	a.mu.Lock()
	// The signal moves all the time: a new one alone isn't a change to send.
	changed := a.ssid != ssid || a.netLink.IP != l.IP
	a.ssid, a.netLink = ssid, l
	a.mu.Unlock()
	if changed {
		a.publishState()
		kick(a.statusKick)
	}
}

func kick(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (a *Agent) runCtx() context.Context {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ctx
}
