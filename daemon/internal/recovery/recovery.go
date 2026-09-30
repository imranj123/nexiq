// Package recovery is nexiqd in the recovery system. U-Boot boots it when
// every slot is out of attempts (os/buildroot/board/nexiq/common/boot.cmd):
// both slots failed, and the screen shows nothing.
//
// It keeps the unit visible and reachable: it connects to the cloud with
// the unit's own identity, says it is in recovery, and answers what it can't
// do yet. Pulling a bundle from the cloud arrives with the OTA agent (P10);
// until then a bundle comes on a USB stick, which the recovery init script
// installs with rauc.
package recovery

import (
	"context"
	"log/slog"
	"time"

	"github.com/nexiq/signage/daemon/internal/link"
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
	Board         string
	Log           *slog.Logger
	// Backoffs; see link.Options.
	MinBackoff, MaxBackoff time.Duration
}

type handler struct {
	o    Options
	link *link.Link
	log  *slog.Logger
}

// Run keeps the unit on the cloud until ctx ends.
func Run(ctx context.Context, o Options) error {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	h := &handler{o: o, log: o.Log.With("component", "recovery")}
	l, err := link.New(link.Options{
		URL: o.URL, AllowInsecure: o.AllowInsecure, Signer: o.Signer, Handler: h,
		BootID: o.BootID, UserAgent: "nexiqd/" + o.Version + " (recovery)", Log: o.Log,
		MinBackoff: o.MinBackoff, MaxBackoff: o.MaxBackoff,
	})
	if err != nil {
		return err
	}
	h.link = l
	l.Run(ctx)
	return nil
}

// Hello implements link.Handler: the "slot" is recovery.
func (h *handler) Hello() devicewire.Hello {
	return devicewire.Hello{
		Board: h.o.Board, Slot: slot.Recovery, Capabilities: []string{},
		Versions: devicewire.Versions{OS: slot.Recovery, Daemon: h.o.Version},
	}
}

// Welcomed implements link.Handler.
func (h *handler) Welcomed(devicewire.Welcome) {
	h.log.Warn("connected from recovery: every slot failed to boot")
	go func() {
		ev := devicewire.Event{Level: "error", Code: "recovery.entered", Ctx: map[string]any{
			"reason":  "every slot ran out of boot attempts",
			"install": "a signed bundle on a USB stick; cloud updates arrive with the OTA agent",
		}}
		if err := h.link.Send(devicewire.TypeEvent, ev); err != nil {
			h.log.Warn("report recovery", "err", err)
		}
	}()
}

// Handle implements link.Handler: nothing the cloud asks can be done here
// yet, and it is told so rather than left waiting.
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
			_ = h.link.Send(devicewire.TypeOtaState, devicewire.OtaState{
				OfferID: o.OfferID, Phase: "failed", Slot: slot.Recovery, ErrorCode: "unsupported",
			})
		}
	default:
		h.log.Debug("ignoring a frame in recovery", "type", env.Type)
	}
}

// Down implements link.Handler.
func (h *handler) Down(err error) { h.log.Info("cloud link down", "err", err) }
