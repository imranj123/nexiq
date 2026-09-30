package recovery

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/nexiq/signage/daemon/internal/cloudtest"
	"github.com/nexiq/signage/daemon/internal/identity"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestARecoveryUnitReportsItselfAndRefusesWhatItCannotDo(t *testing.T) {
	cloud := cloudtest.New(t)
	id, err := identity.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{
			URL: cloud.URL(), AllowInsecure: true, Signer: id, BootID: "boot-1",
			Version: "1.2.3", Board: "rpi4_64", Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			MinBackoff: 20 * time.Millisecond, MaxBackoff: 50 * time.Millisecond,
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	s := cloud.Next()
	if s.Hello.Slot != "recovery" || s.Hello.Versions.OS != "recovery" || s.Hello.DeviceID != id.ID() {
		t.Fatalf("hello = %+v", s.Hello)
	}
	var ev devicewire.Event
	s.Expect(devicewire.TypeEvent, &ev)
	if ev.Code != "recovery.entered" || ev.Level != "error" {
		t.Fatalf("event = %+v", ev)
	}

	s.Send(devicewire.TypeCommand, devicewire.Command{CommandID: "cmd_1", Name: "reboot", ExpiresAt: time.Now().Add(time.Minute)})
	var res devicewire.CommandResult
	s.Expect(devicewire.TypeCommandResult, &res)
	if res.CommandID != "cmd_1" || res.Status != devicewire.CommandUnsupported {
		t.Fatalf("command result = %+v", res)
	}

	s.Send(devicewire.TypeOtaOffer, devicewire.OtaOffer{
		OfferID: "ota_1", Version: "2.0.0", Channel: "stable", Compatible: "nexiq-signage-rpi4_64",
		Bundle: devicewire.Bundle{SHA256: "0000000000000000000000000000000000000000000000000000000000000000", Size: 1},
	})
	var st devicewire.OtaState
	s.Expect(devicewire.TypeOtaState, &st)
	if st.OfferID != "ota_1" || st.Phase != "failed" || st.ErrorCode != "unsupported" {
		t.Fatalf("ota state = %+v", st)
	}
}
