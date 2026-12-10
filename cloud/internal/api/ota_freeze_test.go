package api_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestAFleetWideFreezeStopsEveryUpdateUntilLifted(t *testing.T) {
	f := newOTAFixture(t)
	ctx := context.Background()
	rel := f.upload(t, "2026.10.0", "stable", bytes.Repeat([]byte("bundle"), 1000))
	res := do(t, f.h, http.MethodPost, "/v1/platform/rollouts", f.masterToken, "",
		`{"release_id":"`+rel["id"].(string)+`","stages":[100],"min_sample":1}`)
	if res.code != http.StatusCreated {
		t.Fatalf("rollout: %d %s", res.code, res.raw)
	}
	rolloutID := res.body["id"].(string)
	f.connect(t, f.acmeDeviceID)
	if err := f.engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(f.link.messages(devicewire.TypeOtaOffer)); n != 1 {
		t.Fatalf("offers before the freeze: %d", n)
	}

	support := addAccount(t, f.store, "help@nexiq.app", store.PlatformSupport)
	helper := mobileSession(t, f.store, support.Email, "")
	if r := do(t, f.h, http.MethodPut, "/v1/platform/ota-freeze", helper, "", `{"reason":"bad bundle"}`); r.code != http.StatusForbidden {
		t.Fatalf("support freezing: %d", r.code)
	}
	if r := do(t, f.h, http.MethodGet, "/v1/platform/ota-freeze", helper, "", ""); r.code != http.StatusOK || r.body["frozen"] != false {
		t.Fatalf("before: %d %s", r.code, r.raw)
	}
	if r := do(t, f.h, http.MethodPut, "/v1/platform/ota-freeze", f.masterToken, "", `{"reason":""}`); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("no reason: %d %s", r.code, r.raw)
	}
	frozen := do(t, f.h, http.MethodPut, "/v1/platform/ota-freeze", f.masterToken, "", `{"reason":"2026.10.0 fails on Pi 4"}`)
	if frozen.code != http.StatusOK || frozen.body["frozen"] != true || frozen.body["reason"] != "2026.10.0 fails on Pi 4" {
		t.Fatalf("freeze: %d %s", frozen.code, frozen.raw)
	}

	// The rollout pauses and the screen's open offer is withdrawn.
	got := do(t, f.h, http.MethodGet, "/v1/platform/rollouts/"+rolloutID, helper, "", "")
	if got.body["status"] != "paused" || got.body["halted_reason"] != "fleet-wide update freeze" {
		t.Fatalf("rollout after freeze: %s", got.raw)
	}
	if n := len(f.link.messages(devicewire.TypeOtaCancel)); n != 1 {
		t.Fatalf("cancels: %d", n)
	}
	// Nothing new is offered, started, resumed or pushed by hand.
	if err := f.engine.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(f.link.messages(devicewire.TypeOtaOffer)); n != 1 {
		t.Fatalf("offers while frozen: %d", n)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/platform/rollouts/"+rolloutID+"/resume", f.masterToken, "", ""); r.code != http.StatusConflict {
		t.Fatalf("resume while frozen: %d %s", r.code, r.raw)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/platform/rollouts/"+rolloutID+"/cancel", f.masterToken, "", ""); r.code != http.StatusOK {
		t.Fatalf("cancel while frozen is allowed: %d %s", r.code, r.raw)
	}
	other := f.upload(t, "2026.10.1", "stable", bytes.Repeat([]byte("fixed"), 1000))
	if r := do(t, f.h, http.MethodPost, "/v1/platform/rollouts", f.masterToken, "",
		`{"release_id":"`+other["id"].(string)+`"}`); r.code != http.StatusConflict {
		t.Fatalf("new rollout while frozen: %d %s", r.code, r.raw)
	}
	if r := f.acme(t, http.MethodPost, "/v1/devices/"+f.acmeDeviceID+"/update", ""); r.code != http.StatusConflict {
		t.Fatalf("update by hand while frozen: %d %s", r.code, r.raw)
	}
	audit, _, err := f.store.AuditPage(ctx, store.AuditFilter{Action: "ota.frozen"}, nil, 10)
	if err != nil || len(audit) != 1 {
		t.Fatalf("audit: %v %d", err, len(audit))
	}

	// Lifted, rollouts can start again.
	if r := do(t, f.h, http.MethodDelete, "/v1/platform/ota-freeze", f.masterToken, "", ""); r.code != http.StatusNoContent {
		t.Fatalf("thaw: %d %s", r.code, r.raw)
	}
	if r := do(t, f.h, http.MethodDelete, "/v1/platform/ota-freeze", f.masterToken, "", ""); r.code != http.StatusNotFound {
		t.Fatalf("thaw twice: %d", r.code)
	}
	if r := do(t, f.h, http.MethodPost, "/v1/platform/rollouts", f.masterToken, "",
		`{"release_id":"`+other["id"].(string)+`","stages":[100],"min_sample":1}`); r.code != http.StatusCreated {
		t.Fatalf("rollout after thaw: %d %s", r.code, r.raw)
	}
}
