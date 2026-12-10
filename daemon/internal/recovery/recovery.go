// Package recovery is nexiqd in the recovery system. U-Boot boots it when
// every slot is out of attempts (os/buildroot/board/nexiq/common/boot.cmd):
// both slots failed, and the screen shows nothing.
//
// Recovery reuses the normal resumable OTA worker, but accepts only releases
// independently approved for rescue. RAUC verifies signatures before install.
package recovery

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal"
	"github.com/nexiq/signage/daemon/internal/link"
	"github.com/nexiq/signage/daemon/internal/ota"
	"github.com/nexiq/signage/daemon/internal/slot"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Options configure the recovery link.
type Options struct {
	URL           string
	AllowInsecure bool
	Signer        link.Signer
	BootID        string
	Version       string // nexiqd's
	Compatible    string
	Dir           string
	Updater       hal.Updater
	Reboot        func() error
	HTTP          *http.Client
	Poll          time.Duration
	Board         string
	Log           *slog.Logger
	// Backoffs; see link.Options.
	MinBackoff, MaxBackoff time.Duration
}

type handler struct {
	o          Options
	link       *link.Link
	log        *slog.Logger
	manager    *ota.Manager
	wake       chan struct{}
	discoverMu sync.Mutex
}

// Run keeps the unit on the cloud until ctx ends.
func Run(ctx context.Context, o Options) error {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	h := &handler{o: o, log: o.Log.With("component", "recovery"), wake: make(chan struct{}, 1)}
	l, err := link.New(link.Options{
		URL: o.URL, AllowInsecure: o.AllowInsecure, Signer: o.Signer, Handler: h,
		BootID: o.BootID, UserAgent: "nexiqd/" + o.Version + " (recovery)", Log: o.Log,
		MinBackoff: o.MinBackoff, MaxBackoff: o.MaxBackoff,
	})
	if err != nil {
		return err
	}
	h.link = l
	if o.Updater != nil && o.Compatible != "" {
		h.manager, err = ota.New(ota.Options{
			Dir: o.Dir, HTTP: o.HTTP, Updater: o.Updater, Compatible: o.Compatible,
			OSVersion: slot.Recovery, BootID: o.BootID, Slot: slot.Recovery,
			Source: func() (string, string) { return l.BaseURL(), l.Token() },
			Send:   func(state devicewire.OtaState) error { return l.Send(devicewire.TypeOtaState, state) },
			Reboot: o.Reboot, Log: h.log,
		})
		if err != nil {
			return err
		}
		var workers sync.WaitGroup
		workers.Add(2)
		go func() { defer workers.Done(); h.manager.Run(ctx) }()
		go func() { defer workers.Done(); h.discoverLoop(ctx) }()
		defer workers.Wait()
	}
	l.Run(ctx)
	return nil
}

// Hello implements link.Handler: the "slot" is recovery.
func (h *handler) Hello() devicewire.Hello {
	return devicewire.Hello{
		Board: h.o.Board, Compatible: h.o.Compatible, Slot: slot.Recovery, Capabilities: h.capabilities(),
		Versions: devicewire.Versions{OS: slot.Recovery, Daemon: h.o.Version},
	}
}

// Welcomed implements link.Handler.
func (h *handler) Welcomed(devicewire.Welcome) {
	h.log.Warn("connected from recovery")
	if h.manager != nil {
		h.manager.Online()
		select {
		case h.wake <- struct{}{}:
		default:
		}
	}
	go func() {
		ev := devicewire.Event{Level: "error", Code: "recovery.entered", Ctx: map[string]any{
			"reason":  "every slot ran out of boot attempts",
			"install": "an explicitly approved signed rescue bundle, or local USB repair",
		}}
		if err := h.link.Send(devicewire.TypeEvent, ev); err != nil {
			h.log.Warn("report recovery", "err", err)
		}
	}()
}

// Handle implements link.Handler: only independently approved rescue offers
// can enter the recovery installer. Normal commands are rejected explicitly.
func (h *handler) Handle(env devicewire.Envelope) {
	switch env.Type {
	case devicewire.TypeCommand:
		var c devicewire.Command
		if env.Into(&c) == nil {
			_ = h.link.Reply(env.ID, devicewire.TypeCommandResult, devicewire.CommandResult{
				CommandID: c.CommandID, Status: devicewire.CommandUnsupported, Error: "the unit is in recovery",
			})
		}
	case devicewire.TypeOtaOffer:
		var o devicewire.OtaOffer
		if env.Into(&o) == nil {
			if h.manager != nil && o.Recovery {
				o.Mandatory = true
				o.Window = nil
				h.manager.Offer(o)
				return
			}
			_ = h.link.Send(devicewire.TypeOtaState, devicewire.OtaState{
				OfferID: o.OfferID, Phase: "failed", Slot: slot.Recovery, ErrorCode: "unsupported",
			})
		}
	default:
		h.log.Debug("ignoring a frame in recovery", "type", env.Type)
	}
}

func (h *handler) capabilities() []string {
	if h.manager != nil {
		return []string{"ota", "recovery"}
	}
	return []string{}
}

func (h *handler) discoverLoop(ctx context.Context) {
	every := h.o.Poll
	if every <= 0 {
		every = time.Minute
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-h.wake:
		}
		h.discover(ctx)
	}
}

func (h *handler) discover(ctx context.Context) {
	// Serialize discovery with reconnects; the OTA worker serializes install.
	h.discoverMu.Lock()
	defer h.discoverMu.Unlock()
	if h.link.Token() == "" || h.manager.Busy() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.link.BaseURL()+"/v1/device/recovery/offer", nil)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+h.link.Token())
	client := h.o.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		h.log.Warn("rescue discovery unavailable", "err", err)
		return
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent {
		return
	}
	if res.StatusCode != http.StatusOK {
		h.log.Warn("rescue discovery refused", "status", res.StatusCode)
		return
	}
	var offer devicewire.OtaOffer
	decoder := json.NewDecoder(io.LimitReader(res.Body, 64<<10))
	if err := decoder.Decode(&offer); err != nil || !offer.Recovery {
		return
	}
	offer.Mandatory = true
	offer.Window = nil
	h.manager.Offer(offer)
}

// Down implements link.Handler.
func (h *handler) Down(err error) { h.log.Info("cloud link down", "err", err) }
