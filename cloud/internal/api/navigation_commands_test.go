package api_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
)

func TestNavigationKeyIsNotQueuedForAnOfflineScreen(t *testing.T) {
	f := newAPIFixture(t, newFakeLink())
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	res := f.acme(t, http.MethodPost, path, `{"name":"key","args":{"key":"up"}}`)
	if res.code < 400 || res.code >= 500 {
		t.Errorf("offline key: %d %s, want a client-visible refusal", res.code, res.raw)
	}
	commands, err := f.store.DeviceCommands(context.Background(), f.acmeID, f.acmeDeviceID, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range commands {
		if command.Status == store.CommandQueued || command.Status == store.CommandSent {
			t.Errorf("offline key left an active command: %+v", command)
		}
	}
}

func TestNavigationKeyExpiryCannotBeExtendedByTheCaller(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	res := f.acme(t, http.MethodPost, path, `{"name":"key","args":{"key":"right"},"ttl_s":600}`)
	if res.code != http.StatusAccepted {
		t.Fatalf("online key: %d %s", res.code, res.raw)
	}
	commands, err := f.store.DeviceCommands(context.Background(), f.acmeID, f.acmeDeviceID, 10)
	if err != nil || len(commands) != 1 {
		t.Fatalf("history: %v, %v", commands, err)
	}
	if ttl := commands[0].ExpiresAt.Sub(commands[0].CreatedAt); ttl <= 0 || ttl > 2*time.Second {
		t.Fatalf("navigation key TTL = %v, want at most two seconds", ttl)
	}
}

func TestLegacyQueuedNavigationKeyIsNotReplayedAfterTwoSeconds(t *testing.T) {
	f := newAPIFixture(t, nil)
	ctx := context.Background()
	command, err := f.store.QueueCommand(ctx, f.acmeID, f.acmeDeviceID, "key", []byte(`{"key":"down"}`), 5*time.Minute, "")
	if err != nil {
		t.Fatal(err)
	}
	// Age the creation time instead of sleeping: this is a legacy row whose
	// old five-minute expiration has not yet passed.
	if _, err := f.platform.Exec(ctx, `UPDATE device_commands SET created_at = now() - interval '3 seconds' WHERE id = $1`, command.ID); err != nil {
		t.Fatal(err)
	}
	commands, err := f.store.TakeCommands(ctx, f.acmeDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, queued := range commands {
		if queued.ID == command.ID {
			t.Fatalf("replayed a navigation key older than two seconds: %+v", queued)
		}
	}
}

func TestNavigationKeyIsNotReplayedToAReplacementSession(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	ctx := context.Background()
	link.online[f.acmeDeviceID] = true
	if _, err := f.platform.Exec(ctx, `INSERT INTO gateway_instances (instance_id) VALUES ('navigation-test-gateway')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.platform.Exec(ctx, `INSERT INTO device_sessions (device_id, session_id, instance_id, epoch, boot_id)
		VALUES ($1, 'navigation-original', 'navigation-test-gateway', 1, 'boot')`, f.acmeDeviceID); err != nil {
		t.Fatal(err)
	}
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	res := f.acme(t, http.MethodPost, path, `{"name":"key","args":{"key":"ok"}}`)
	if res.code != http.StatusAccepted {
		t.Fatalf("online key: %d %s", res.code, res.raw)
	}
	commandID, _ := res.body["id"].(string)
	if commandID == "" {
		t.Fatalf("missing command id: %s", res.raw)
	}
	// The original gateway never picked up the nudge. A fresh socket starts
	// while the key is still young; startup must not replay that input.
	if _, err := f.platform.Exec(ctx, `UPDATE device_sessions SET session_id = 'navigation-replacement', epoch = 2 WHERE device_id = $1`, f.acmeDeviceID); err != nil {
		t.Fatal(err)
	}
	commands, err := f.store.TakeCommands(ctx, f.acmeDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, queued := range commands {
		if queued.ID == commandID {
			t.Fatalf("replacement session took an input intended for the old session: %+v", queued)
		}
	}
}

func TestDisplayModeIsLiveBoundedAndNeverReplayed(t *testing.T) {
	link := newFakeLink()
	f := newAPIFixture(t, link)
	link.online[f.acmeDeviceID] = true
	path := "/v1/devices/" + f.acmeDeviceID + "/commands"
	res := f.acme(t, http.MethodPost, path, `{"name":"display_mode","args":{"action":"test","output":"HDMI-A-1","mode":"720p"},"ttl_s":600}`)
	if res.code != http.StatusAccepted {
		t.Fatalf("mode delivery: %d %s", res.code, res.raw)
	}
	ctx := context.Background()
	history, err := f.store.DeviceCommands(ctx, f.acmeID, f.acmeDeviceID, 10)
	if err != nil || len(history) != 1 {
		t.Fatalf("history: %v %v", history, err)
	}
	if ttl := history[0].ExpiresAt.Sub(history[0].CreatedAt); ttl <= 0 || ttl > 2*time.Second {
		t.Fatalf("mode TTL: %v", ttl)
	}
	legacy, err := f.store.QueueCommand(ctx, f.acmeID, f.acmeDeviceID, "display_mode", []byte(`{"action":"keep","trial_id":"old"}`), time.Minute, "")
	if err != nil {
		t.Fatal(err)
	}
	pending, err := f.store.TakeCommands(ctx, f.acmeDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range pending {
		if command.ID == legacy.ID || command.ID == history[0].ID {
			t.Fatalf("replayed live mode operation: %+v", command)
		}
	}
}
