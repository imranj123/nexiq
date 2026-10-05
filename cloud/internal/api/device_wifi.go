package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

type wifiChangeInput struct {
	ID   string `path:"id" maxLength:"128" doc:"The screen's id."`
	Body WifiChange
}

// changeDeviceWifi queues a sealed change of network. The cloud relays the
// sealed string and never logs it; the args are cleared once the command
// is final.
func (s *server) changeDeviceWifi(ctx context.Context, in *wifiChangeInput) (*commandOutput, error) {
	d, err := s.visibleDevice(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if d.SealingKey == "" || !slices.Contains(d.Capabilities, devicewire.CommandWifi) {
		return nil, problem(http.StatusConflict, CodeConflict,
			"This screen can't change Wi-Fi through the cloud; update it, or change it nearby over Bluetooth.")
	}
	args, _ := json.Marshal(map[string]string{"sealed": in.Body.Sealed})
	var by string
	if u := caller(ctx).User(); u != nil {
		by = u.ID
	}
	cmd, err := s.store.QueueCommand(ctx, orgID(ctx), d.ID, devicewire.CommandWifi, args, defaultCommandTTL, by)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The screen")
	}
	if err != nil {
		return nil, err
	}
	if err := s.audit(ctx, "device.wifi_change_requested", "device", d.ID, map[string]any{"ssid": in.Body.SSID}); err != nil {
		return nil, err
	}
	if s.link != nil {
		if err := s.link.Send(ctx, d.ID, devicebus.TypeCommands, nil); err != nil && !errors.Is(err, devicebus.ErrOffline) {
			s.log.WarnContext(ctx, "nudge the screen for its commands", "device_id", d.ID, "err", err)
		}
	}
	return &commandOutput{Body: toDeviceCommand(cmd)}, nil
}
