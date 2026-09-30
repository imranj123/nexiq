package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/protocol/devicewire"
)

// A screen that can update says so in its hello, takes an offer, fetches
// the bundle from the cloud, has it installed and reboots into it, telling
// the cloud each step.
func TestAnOfferedUpdateInstallsAndReboots(t *testing.T) {
	r := &rig{t: t, cloud: cloudtest.New(t), net: fake.NewNet("Venue-WiFi"), power: &fake.Power{Updates: true}, dir: t.TempDir()}
	var err error
	if r.id, err = identity.LoadOrCreate(r.dir); err != nil {
		t.Fatal(err)
	}
	r.cloud.Welcome = claimedWelcome
	r.start(func(o *Options) {
		o.Updater, o.Compatible, o.OTADir, o.Slot = r.power, "nexiq-signage-rpi4_64", t.TempDir(), "A"
	})
	r.cloud.SetManifest(testManifest(r.id.ID()))
	s := r.cloud.Next()
	if !slices.Contains(s.Hello.Capabilities, "ota") || s.Hello.Compatible != "nexiq-signage-rpi4_64" {
		t.Fatalf("hello: capabilities %v, compatible %q", s.Hello.Capabilities, s.Hello.Compatible)
	}
	s.Expect(devicewire.TypeManifestApplied, nil)

	body := make([]byte, 3<<20+5)
	for i := range body {
		body[i] = byte(i)
	}
	sum := sha256.Sum256(body)
	r.cloud.SetBundle("ota_7", body)
	s.Send(devicewire.TypeOtaOffer, devicewire.OtaOffer{
		OfferID: "ota_7", Version: "2026.10.0", Channel: "stable", Compatible: "nexiq-signage-rpi4_64",
		Bundle: devicewire.Bundle{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))},
	})
	var seen []string
	for len(seen) == 0 || seen[len(seen)-1] != "reboot_pending" {
		var st devicewire.OtaState
		s.Expect(devicewire.TypeOtaState, &st)
		if st.OfferID != "ota_7" {
			t.Fatalf("state for %q", st.OfferID)
		}
		if st.Phase == "failed" {
			t.Fatalf("failed: %+v", st)
		}
		if len(seen) == 0 || seen[len(seen)-1] != st.Phase {
			seen = append(seen, st.Phase)
		}
		if st.Phase == "installing" && r.state().OTA == nil {
			t.Fatal("the player is not shown the update")
		}
	}
	for _, want := range []string{"offered", "downloading", "verifying", "installing", "reboot_pending"} {
		if !slices.Contains(seen, want) {
			t.Fatalf("phases %v lack %s", seen, want)
		}
	}
	eventually(t, "the reboot", func() bool { return slices.Contains(r.power.Actions(), "reboot") })
	if got := r.power.Installs(); len(got) != 1 {
		t.Fatalf("installs %v", got)
	}
}
