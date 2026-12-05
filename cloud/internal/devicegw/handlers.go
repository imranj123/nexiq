package devicegw

import (
	"context"
	"errors"
	"slices"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// handler acts on one device frame.
type handler func(ctx context.Context, s *session, env devicewire.Envelope) error

// errBadFrame is a frame whose payload could not be read.
var errBadFrame = errors.New("devicegw: malformed payload")

func (h *Hub) baseHandlers() map[string]handler {
	telemetry := func(key string, v func() any) handler {
		return func(ctx context.Context, s *session, env devicewire.Envelope) error {
			p := v()
			if env.Into(p) != nil {
				return errBadFrame
			}
			return h.store.MergeTelemetry(ctx, s.deviceID, key, p)
		}
	}
	return map[string]handler{
		devicewire.TypePairingCodeRequest: func(ctx context.Context, s *session, _ devicewire.Envelope) error {
			return h.sendPairing(ctx, s)
		},
		devicewire.TypeCommandResult: func(ctx context.Context, s *session, env devicewire.Envelope) error {
			var r devicewire.CommandResult
			if env.Into(&r) != nil {
				return errBadFrame
			}
			err := h.store.CompleteCommand(ctx, s.deviceID, r.CommandID, r.Status, r.Error, r.Result)
			if errors.Is(err, store.ErrNotFound) {
				return nil // expired meanwhile, or not this device's: nothing to record
			}
			return err
		},
		devicewire.TypePopBatch: func(ctx context.Context, s *session, env devicewire.Envelope) error {
			var b devicewire.PopBatch
			if env.Into(&b) != nil || len(b.Events) == 0 {
				return errBadFrame
			}
			r, err := h.store.RecordPlays(ctx, s.deviceID, b.Events)
			if err != nil {
				return err
			}
			if r.Skipped > 0 {
				h.log.InfoContext(ctx, "play events not stored", "skipped", r.Skipped, "batch", b.BatchSeq)
			}
			return h.send(s, env.ID, devicewire.TypePopAck, devicewire.PopAck{UpToSeq: r.AckedSeq})
		},
		devicewire.TypeManifestApplied: func(ctx context.Context, s *session, env devicewire.Envelope) error {
			var r devicewire.ManifestAppliedReport
			if env.Into(&r) != nil {
				return errBadFrame
			}
			if r.Status != devicewire.ManifestApplied {
				h.log.WarnContext(ctx, "manifest not fully applied", "version", r.Version, "status", r.Status,
					"missing_assets", len(r.MissingAssets), "error", r.Error)
			}
			lag, ok, err := h.store.RecordManifestApplied(ctx, s.deviceID, r.Version, r.Status)
			if ok {
				h.propagation.Observe(lag.Seconds())
			}
			return err
		},
		devicewire.TypeHomePreferencesSet: h.saveTVHome,
		devicewire.TypeStatus:             telemetry("status", func() any { return new(devicewire.Status) }),
		devicewire.TypeMetrics:            telemetry("metrics", func() any { return new(devicewire.Metrics) }),
		devicewire.TypeOtaState: func(ctx context.Context, s *session, env devicewire.Envelope) error {
			var st devicewire.OtaState
			if env.Into(&st) != nil || !slices.Contains(devicewire.OtaPhases, st.Phase) {
				return errBadFrame
			}
			// The latest state shows on the screen's page; the offer's attempt
			// is what rollouts count.
			if err := h.store.MergeTelemetry(ctx, s.deviceID, "ota", st); err != nil {
				return err
			}
			if st.OfferID == "" {
				return nil // a sideload, or an update the cloud did not offer
			}
			var progress *float32
			if st.Progress > 0 {
				p := float32(min(st.Progress, 1))
				progress = &p
			}
			_, err := h.store.ApplyOTAState(ctx, s.deviceID, store.OTAReport{
				OfferID: st.OfferID, Phase: st.Phase, Slot: st.Slot, ErrorCode: st.ErrorCode, Error: st.Error, Progress: progress,
			})
			if errors.Is(err, store.ErrNotFound) {
				// Not this screen's, withdrawn, or already over: tell it, so a
				// cancelled offer stops.
				if st.Phase != "cancelled" && !slices.Contains([]string{"succeeded", "failed", "rolled_back"}, st.Phase) {
					return h.send(s, "", devicewire.TypeOtaCancel, devicewire.OtaCancel{OfferID: st.OfferID})
				}
				return nil
			}
			return err
		},
		devicewire.TypeEvent: func(ctx context.Context, s *session, env devicewire.Envelope) error {
			var e devicewire.Event
			if env.Into(&e) != nil {
				return errBadFrame
			}
			log := h.log.InfoContext
			switch e.Level {
			case devicewire.LevelWarn:
				log = h.log.WarnContext
			case devicewire.LevelError:
				log = h.log.ErrorContext
			}
			log(ctx, "device event", "code", e.Code, "ctx", e.Ctx)
			return h.store.MergeTelemetry(ctx, s.deviceID, "last_event", e)
		},
	}
}

func (h *Hub) saveTVHome(ctx context.Context, s *session, env devicewire.Envelope) error {
	var request devicewire.HomePreferencesSet
	if env.Into(&request) != nil || len(request.OrganizationID) == 0 || len(request.OrganizationID) > 128 ||
		request.Version <= 0 || !request.Preferences.Valid() {
		return errBadFrame
	}
	version, err := h.store.SaveTVHome(ctx, s.deviceID, s.epoch, request)
	result := devicewire.HomePreferencesResult{Status: devicewire.HomeSaved, Version: version}
	if errors.Is(err, store.ErrHomeVersionConflict) {
		result.Status = devicewire.HomeConflict
	} else if err != nil {
		return err
	}
	return h.send(s, env.ID, devicewire.TypeHomePreferencesResult, result)
}

// handle dispatches one frame from the device. A frame the gateway can't
// act on is answered with an error naming it, never with a disconnect.
func (h *Hub) handle(ctx context.Context, s *session, data []byte) {
	env, err := devicewire.Decode(data)
	if err != nil {
		_ = h.send(s, "", devicewire.TypeError, devicewire.Error{Code: "bad_frame", Message: "The frame is not a v1 envelope."})
		return
	}
	fn, ok := h.handlers[env.Type]
	if !ok {
		_ = h.send(s, env.ID, devicewire.TypeError, devicewire.Error{Code: "unexpected_type", Message: "Devices don't send " + env.Type + "."})
		return
	}
	hctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	switch err := fn(hctx, s, env); {
	case errors.Is(err, errBadFrame):
		_ = h.send(s, env.ID, devicewire.TypeError, devicewire.Error{Code: "bad_request", Message: "The " + env.Type + " payload is invalid."})
	case err != nil:
		h.log.ErrorContext(ctx, "device message failed", "type", env.Type, "err", err)
		_ = h.send(s, env.ID, devicewire.TypeError, devicewire.Error{Code: "internal", Retryable: true})
	}
}
