package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestScreensPairPlayAndReport(t *testing.T) {
	cloud := cloudtest.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, options{
			cloud: cloud.URL(), n: 2, dataDir: t.TempDir(), status: "127.0.0.1:0",
			insecure: true, playEach: 20 * time.Millisecond,
		}, ready)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	addr := <-ready

	a, b := cloud.Next(), cloud.Next()
	if a.Hello.DeviceID == b.Hello.DeviceID {
		t.Fatal("two screens share a key")
	}
	expires := time.Now().Add(15 * time.Minute).UTC()
	a.Send(devicewire.TypePairingCode, devicewire.PairingCode{Code: "ABCD-EFGH", ClaimURL: "https://app.example/claim?c=tok", ExpiresAt: expires})

	var list []deviceStatus
	deadline := time.Now().Add(5 * time.Second)
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/devices", nil)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		list = nil
		_ = json.NewDecoder(res.Body).Decode(&list)
		_ = res.Body.Close()
		// Both screens welcomed (each marks itself online when its welcome
		// lands, which can trail the other's code), and the code shown.
		if len(list) == 2 && list[0].Online && list[1].Online &&
			(list[0].PairingCode != "" || list[1].PairingCode != "") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("status never showed both screens online with the code: %+v", list)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Claimed, with a playlist: the screen plays it and reports the plays.
	cloud.SetManifest(&devicewire.Manifest{
		V: 1, Version: 1, Device: devicewire.ManifestDevice{ID: a.Hello.DeviceID, Name: "Lobby"},
		Default:   devicewire.Target{Kind: devicewire.TargetPlaylist, Ref: "pl_1"},
		Schedules: []devicewire.Schedule{},
		Playlists: map[string]devicewire.ManifestPlaylist{"pl_1": {Version: 1, Name: "Menu", Items: []devicewire.PlaylistItem{
			{ItemID: "it_1", Kind: "layout", Slide: map[string]any{"title": "Hi"}, DurationMS: 5000},
		}}},
		Layouts: map[string]devicewire.ManifestLayout{}, Widgets: map[string]devicewire.ManifestWidget{},
		Assets: map[string]devicewire.ManifestAsset{}, Config: devicewire.DeviceConfig{MetricsIntervalS: 60, Pop: true},
	})
	a.Send(devicewire.TypeClaimed, devicewire.Claimed{Org: devicewire.Org{ID: "org_1", Name: "Acme"}, DeviceName: "Lobby"})
	var batch devicewire.PopBatch
	a.Expect(devicewire.TypePopBatch, &batch)
	if batch.Events[0].PlaylistID != "pl_1" || batch.Events[0].ItemID != "it_1" {
		t.Fatalf("batch = %+v", batch)
	}
}
