package recovery

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/hal/fake"
	"github.com/nexiq/signage/daemon/internal/setup"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestPublicRecoveryDownloadsOnlyFirmwareWithoutIdentity(t *testing.T) {
	body := []byte("signed rescue fixture")
	sum := sha256.Sum256(body)
	offer := devicewire.OtaOffer{Recovery: true, OfferID: "rel_1", Compatible: "nexiq-signage-rpi3_64", Channel: "stable", Version: "2.0.0", Bundle: devicewire.Bundle{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("anonymous recovery sent identity credentials")
		}
		switch r.URL.Path {
		case "/v1/rescue/nexiq-signage-rpi3_64/stable/offer":
			_ = json.NewEncoder(w).Encode(offer)
		case "/v1/rescue/releases/rel_1/bundle":
			_, _ = w.Write(body)
		default:
			t.Errorf("requested non-firmware path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	power := &fake.Power{Updates: true}
	done := make(chan error, 1)
	go func() {
		done <- Public(ctx, Options{URL: server.URL, AllowInsecure: true, Compatible: offer.Compatible, Dir: t.TempDir(), Updater: power, Poll: time.Millisecond, Reboot: func() error { cancel(); return nil }}, "stable")
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("repair stalled")
	}
	if len(power.Installs()) != 1 {
		t.Fatalf("installs %v", power.Installs())
	}
	if err := Public(context.Background(), Options{URL: server.URL}, "stable"); err == nil {
		t.Fatal("insecure recovery origin accepted")
	}
}

func TestRecoveryNetworkCannotClaimOrRecreateData(t *testing.T) {
	b := &NetworkSetup{Context: context.Background(), Net: fake.NewNet("Venue")}
	for _, req := range []setup.Request{{ClaimIntent: "claim"}, {Name: "name"}, {Timezone: "UTC"}, {Wifi: &setup.Wifi{SSID: "Venue"}, ClaimIntent: "claim"}} {
		if err := b.Provision(req); err == nil {
			t.Fatal("accepted non-network recovery operation")
		}
	}
	if !b.Info().Recovery {
		t.Fatal("phone cannot distinguish recovery")
	}
	if err := b.Provision(setup.Request{Wifi: &setup.Wifi{SSID: "Venue"}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for b.Status().State == setup.StateConnecting && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if b.Status().State != setup.StateOnline {
		t.Fatalf("network state %+v", b.Status())
	}
}
