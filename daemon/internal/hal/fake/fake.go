// Package fake is hardware for tests and the nexiq-sim simulator: a network
// that joins whatever it is told to (unless told otherwise), and power that
// only records what was asked.
package fake

import (
	"context"
	"errors"
	"sync"

	"github.com/nexiq/signage/daemon/internal/hal"
)

// Net is an in-memory hal.Net.
type Net struct {
	mu       sync.Mutex
	networks []hal.Network
	joined   string
	apSSID   string
	apPSK    string
	// Refuse, when set, is the error Join returns (a wrong passphrase).
	Refuse error
	// RefuseRestore, when set, is the error RollbackJoin returns.
	RefuseRestore error
	Joins         []string
	saved         string
	staged        bool
}

// NewNet returns a network with a few networks in range, joined to joined
// ("" for none).
func NewNet(joined string) *Net {
	return &Net{joined: joined, networks: []hal.Network{
		{SSID: "Venue-WiFi", Signal: 80, Security: "WPA2"},
		{SSID: "Guest", Signal: 55, Security: "WPA2"},
	}}
}

var _ hal.Net = (*Net)(nil)

// Scan implements hal.Net.
func (n *Net) Scan(context.Context) ([]hal.Network, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]hal.Network(nil), n.networks...), nil
}

// Join implements hal.Net.
func (n *Net) Join(_ context.Context, ssid, _ string, _ bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Joins = append(n.Joins, ssid)
	if n.Refuse != nil {
		return n.Refuse
	}
	n.joined, n.apSSID = ssid, ""
	return nil
}

// StageJoin implements hal.Net.
func (n *Net) StageJoin(_ context.Context, ssid, _ string, _ bool) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.Joins = append(n.Joins, ssid)
	if !n.staged {
		n.saved = n.joined
	}
	n.staged = true
	if n.Refuse != nil {
		n.joined = ""
		return n.Refuse
	}
	n.joined, n.apSSID = ssid, ""
	return nil
}

// CommitJoin implements hal.Net.
func (n *Net) CommitJoin(context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.staged = false
	return nil
}

// RollbackJoin implements hal.Net.
func (n *Net) RollbackJoin(context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.staged = false
	if n.RefuseRestore != nil {
		n.joined = ""
		return n.RefuseRestore
	}
	n.joined = n.saved
	return nil
}

// Connected implements hal.Net.
func (n *Net) Connected(context.Context) (string, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.joined, nil
}

// Link implements hal.Net: the joined network's signal from the scan, and a
// fixed address.
func (n *Net) Link(context.Context) (hal.NetLink, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	l := hal.NetLink{Interface: "wlan0", SSID: n.joined}
	if n.joined == "" {
		return l, nil
	}
	l.IP = "10.0.0.5"
	for _, w := range n.networks {
		if w.SSID == n.joined {
			l.Signal = w.Signal
		}
	}
	return l, nil
}

// StartAP implements hal.Net.
func (n *Net) StartAP(_ context.Context, ssid, psk string) error {
	if len(psk) < 8 {
		return errors.New("fake: passphrase too short")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.apSSID, n.apPSK = ssid, psk
	return nil
}

// StopAP implements hal.Net.
func (n *Net) StopAP(context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.apSSID, n.apPSK = "", ""
	return nil
}

// AP is the setup network being offered, if any.
func (n *Net) AP() (ssid, psk string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.apSSID, n.apPSK
}

// Power records what it was asked.
type Power struct {
	mu    sync.Mutex
	Asked []string
	// InstallErr, when set, fails installs (a broken bundle); Installed
	// records the bundles installed. Installs are unsupported unless
	// Updates is set.
	Updates    bool
	InstallErr error
	Installed  []string
}

var (
	_ hal.Power   = (*Power)(nil)
	_ hal.Updater = (*Power)(nil)
)

// Reboot implements hal.Power.
func (p *Power) Reboot() error { return p.ask("reboot") }

func (p *Power) BootRecovery() error { return p.ask("boot_recovery") }

func (p *Power) BootFactoryReset() error { return p.ask("boot_factory_reset") }

// Poweroff implements hal.Power.
func (p *Power) Poweroff() error { return p.ask("poweroff") }

// Confirm implements hal.Updater.
func (p *Power) Confirm() error { return p.ask("confirm") }

// Install implements hal.Updater.
func (p *Power) Install(_ context.Context, bundle string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.Updates {
		return hal.ErrUnsupported
	}
	p.Asked = append(p.Asked, "install")
	if p.InstallErr != nil {
		return p.InstallErr
	}
	p.Installed = append(p.Installed, bundle)
	return nil
}

func (p *Power) ask(what string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Asked = append(p.Asked, what)
	return nil
}

// Installs returns the bundles installed, in order.
func (p *Power) Installs() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.Installed...)
}

// Actions returns what was asked, in order.
func (p *Power) Actions() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.Asked...)
}
