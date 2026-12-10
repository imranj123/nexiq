package recovery

import (
	"context"
	"errors"
	"sync"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/setup"
)

// NetworkSetup is the recovery BLE backend. No claiming, organization state,
// timezone, content, grants or destructive storage operations are available.
type NetworkSetup struct {
	Context                  context.Context
	Net                      hal.Net
	DeviceID, Board, Version string
	mu                       sync.Mutex
	state                    setup.Status
}

func (b *NetworkSetup) Info() setup.Info {
	return setup.Info{Recovery: true, DeviceID: b.DeviceID, Name: "NEXIQ recovery", Board: b.Board, Version: b.Version, Provision: b.Status()}
}
func (*NetworkSetup) PIN() string                                           { return "" }
func (b *NetworkSetup) Networks(ctx context.Context) ([]hal.Network, error) { return b.Net.Scan(ctx) }

func (b *NetworkSetup) Status() setup.Status { b.mu.Lock(); defer b.mu.Unlock(); return b.state }

func (b *NetworkSetup) Provision(req setup.Request) error {
	if req.Wifi == nil || req.ClaimIntent != "" || req.Name != "" || req.Timezone != "" {
		return errors.New("recovery accepts Wi-Fi only; pair after repair")
	}
	if _, detail := setup.Validate(req); detail != "" {
		return errors.New(detail)
	}
	b.mu.Lock()
	if b.state.State == setup.StateConnecting {
		b.mu.Unlock()
		return setup.ErrBusy
	}
	b.state = setup.Status{State: setup.StateConnecting}
	b.mu.Unlock()
	wifi := *req.Wifi
	go func() {
		err := b.Net.Join(b.Context, wifi.SSID, wifi.PSK, wifi.Hidden)
		b.mu.Lock()
		defer b.mu.Unlock()
		if err != nil {
			b.state = setup.Status{State: setup.StateFailed, Error: "Could not join Wi-Fi. Try again."}
		} else {
			b.state = setup.Status{State: setup.StateOnline}
		}
	}()
	return nil
}
