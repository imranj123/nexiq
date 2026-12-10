package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/store"
)

// OTAFreeze is the fleet-wide stop for OS updates.
type OTAFreeze struct {
	Frozen bool `json:"frozen"`
	// Why, who and when, while frozen.
	Reason   string `json:"reason,omitempty"`
	FrozenBy string `json:"frozen_by,omitempty"`
	FrozenAt string `json:"frozen_at,omitempty" format:"date-time"`
}

// OTAFreezeRequest turns the freeze on.
type OTAFreezeRequest struct {
	Reason string `json:"reason" minLength:"1" maxLength:"500" doc:"Why updates stop, for the audit log and the console."`
}

// frozenReason is how a rollout paused by the freeze says why.
const frozenReason = "fleet-wide update freeze"

func (s *server) registerOTAFreeze(api huma.API) {
	huma.Register(api, operation("get-ota-freeze", http.MethodGet, "/v1/platform/ota-freeze",
		"Whether OS updates are frozen fleet-wide", "updates"), s.getOTAFreeze)
	huma.Register(api, operation("freeze-ota", http.MethodPut, "/v1/platform/ota-freeze",
		"Freeze OS updates fleet-wide", "updates", withDescription(
			"Every running rollout pauses and its open offers are withdrawn. While frozen, no rollout starts or "+
				"resumes and no screen can be updated by hand. Screens already installing finish.")), s.freezeOTA)
	huma.Register(api, operation("thaw-ota", http.MethodDelete, "/v1/platform/ota-freeze",
		"Lift the fleet-wide freeze", "updates", withStatus(http.StatusNoContent), withErrors(http.StatusNotFound), withDescription(
			"Rollouts the freeze paused stay paused: resume each one when it is safe.")), s.thawOTA)
}

func toOTAFreeze(f *store.OTAFreeze) OTAFreeze {
	if f == nil {
		return OTAFreeze{}
	}
	return OTAFreeze{Frozen: true, Reason: f.Reason, FrozenBy: f.FrozenBy, FrozenAt: rfc3339(f.FrozenAt)}
}

func (s *server) getOTAFreeze(ctx context.Context, _ *struct{}) (*bodyOut[OTAFreeze], error) {
	f, err := s.store.OTAFrozen(ctx)
	if err != nil {
		return nil, err
	}
	return &bodyOut[OTAFreeze]{Body: toOTAFreeze(f)}, nil
}

func (s *server) freezeOTA(ctx context.Context, in *struct{ Body OTAFreezeRequest }) (*bodyOut[OTAFreeze], error) {
	f, err := s.store.FreezeOTA(ctx, in.Body.Reason, caller(ctx).User().ID)
	if err != nil {
		return nil, err
	}
	// The freeze is on before anything is paused, so the worker can't make a
	// new offer in between.
	rollouts, err := s.store.Rollouts(ctx, true)
	if err != nil {
		return nil, err
	}
	paused := []string{}
	for _, r := range rollouts {
		if r.Status == store.RolloutRunning {
			if _, err := s.store.SetRolloutStatus(ctx, r.ID, store.RolloutPaused, frozenReason, store.RolloutRunning); err != nil {
				return nil, err
			}
			paused = append(paused, r.ID)
		}
		if err := s.withdrawOffers(ctx, r.ID); err != nil {
			return nil, err
		}
	}
	if err := s.audit(ctx, "ota.frozen", "ota_freeze", "fleet",
		map[string]any{"reason": in.Body.Reason, "paused_rollouts": paused}); err != nil {
		return nil, err
	}
	return &bodyOut[OTAFreeze]{Body: toOTAFreeze(f)}, nil
}

func (s *server) thawOTA(ctx context.Context, _ *struct{}) (*struct{}, error) {
	if err := s.store.ThawOTA(ctx); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, problem(http.StatusNotFound, CodeNotFound, "Updates aren't frozen.")
		}
		return nil, err
	}
	if err := s.audit(ctx, "ota.thawed", "ota_freeze", "fleet", nil); err != nil {
		return nil, err
	}
	return nil, nil
}

// refuseWhileFrozen stops anything that would start an update.
func (s *server) refuseWhileFrozen(ctx context.Context) error {
	f, err := s.store.OTAFrozen(ctx)
	if err != nil {
		return err
	}
	if f != nil {
		return problem(http.StatusConflict, CodeConflict, "OS updates are frozen fleet-wide: "+f.Reason)
	}
	return nil
}
