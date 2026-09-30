package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nexiq/signage/daemon/internal/sysinfo"
	"github.com/nexiq/signage/protocol/devicewire"
)

func videoManifest(id string) *devicewire.Manifest {
	m := testManifest(id)
	m.Assets["med_01"] = devicewire.ManifestAsset{Kind: "video", Name: "clip", URL: "data:video/mp4;base64,aGVsbG8=", Size: 5}
	m.Playlists["pl_lobby"].Items[0].Kind = "video"
	return m
}

// A board without the decoder its video needs says so, once.
func TestVideoWithoutAHardwareDecoderIsReported(t *testing.T) {
	r := newRig(t, "Venue", nil) // no /sys/class/video4linux in its root
	s := r.cloud.Next()
	r.cloud.SetManifest(videoManifest(r.id.ID()))
	s.Send(devicewire.TypeClaimed, devicewire.Claimed{Org: devicewire.Org{ID: "org_1", Name: "Acme"}, DeviceName: "Lobby"})
	var ev devicewire.Event
	for ev.Code != "playback.software_decode" {
		s.Expect(devicewire.TypeEvent, &ev)
	}
	if ev.Level != devicewire.LevelWarn || ev.Ctx["codec"] != "h264" || ev.Ctx["board"] != "rpi4_64" {
		t.Fatalf("event = %+v", ev)
	}
}

func TestAPi4WithItsDecoderSaysNothing(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sys/class/video4linux/video10")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "name"), []byte("bcm2835-codec-decode\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newRig(t, "Venue", func(o *Options) { o.Sys = &sysinfo.Reader{Root: root} })
	s := r.cloud.Next()
	r.cloud.SetManifest(videoManifest(r.id.ID()))
	s.Send(devicewire.TypeClaimed, devicewire.Claimed{Org: devicewire.Org{ID: "org_1", Name: "Acme"}, DeviceName: "Lobby"})
	s.Expect(devicewire.TypeManifestApplied, nil)
	r.agent.mu.Lock()
	checked := r.agent.decodersChecked
	r.agent.mu.Unlock()
	if !checked {
		t.Fatal("the decoders were not looked at")
	}
}
