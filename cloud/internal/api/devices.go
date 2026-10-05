package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nexiq/signage/cloud/internal/billing"
	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/ota"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

// Pairing attempts allowed per minute.
const (
	claimsPerUser = 10
	claimsPerOrg  = 30
)

type deviceIDPath struct {
	ID string `path:"id" maxLength:"128" doc:"The screen's id."`
}

type deviceOutput struct{ Body Device }

type claimInput struct{ Body ClaimRequest }

type devicePatchInput struct {
	ID   string `path:"id" maxLength:"128" doc:"The screen's id."`
	Body DevicePatch
}

type commandInput struct {
	ID   string `path:"id" maxLength:"128" doc:"The screen's id."`
	Body CommandCreate
}

type commandOutput struct{ Body DeviceCommand }

type commandsOutput struct {
	Body struct {
		Items []DeviceCommand `json:"items"`
	}
}

func (s *server) registerDevices(api huma.API) {
	huma.Register(api, operation("list-devices", http.MethodGet, "/v1/devices",
		"List screens", "devices"), s.listDevices)
	huma.Register(api, operation("claim-device", http.MethodPost, "/v1/devices/claim",
		"Claim a screen by its pairing code or claim link", "devices",
		withErrors(http.StatusNotFound, http.StatusTooManyRequests)), s.claimDevice)
	huma.Register(api, operation("get-device", http.MethodGet, "/v1/devices/{id}",
		"Get a screen", "devices", withErrors(http.StatusNotFound)), s.getDevice)
	huma.Register(api, operation("update-device", http.MethodPatch, "/v1/devices/{id}",
		"Change a screen", "devices", withErrors(http.StatusNotFound)), s.updateDevice)
	huma.Register(api, operation("delete-device", http.MethodDelete, "/v1/devices/{id}",
		"Return a screen to inventory", "devices",
		withStatus(http.StatusNoContent), withErrors(http.StatusNotFound)), s.deleteDevice)
	huma.Register(api, operation("reboot-device", http.MethodPost, "/v1/devices/{id}/reboot",
		"Restart a screen", "devices", withStatus(http.StatusAccepted),
		withErrors(http.StatusNotFound)), s.rebootDevice)
	huma.Register(api, operation("command-device", http.MethodPost, "/v1/devices/{id}/commands",
		"Send a screen a command", "devices", withStatus(http.StatusAccepted),
		withErrors(http.StatusNotFound)), s.commandDevice)
	huma.Register(api, operation("change-device-wifi", http.MethodPost, "/v1/devices/{id}/wifi",
		"Move a screen to another Wi-Fi network", "devices", withStatus(http.StatusAccepted),
		withErrors(http.StatusNotFound, http.StatusConflict),
		withDescription("The screen tries the new network beside its current one and keeps it only if it reaches the cloud on it; "+
			"otherwise it goes back. Follow it in telemetry.status.net.wifi_change. 409 when the screen can't change Wi-Fi through the cloud.")),
		s.changeDeviceWifi)
	huma.Register(api, operation("list-device-commands", http.MethodGet, "/v1/devices/{id}/commands",
		"List the commands sent to a screen", "devices", withErrors(http.StatusNotFound)), s.listDeviceCommands)
	huma.Register(api, operation("clear-device-clone-suspicion", http.MethodDelete, "/v1/devices/{id}/clone-suspicion",
		"Clear a screen's clone suspicion", "devices", withErrors(http.StatusNotFound)), s.clearCloneSuspicion)
}

// clearCloneSuspicion is an operator's all-clear: they checked the unit and
// only one presents the screen's key (or the extra one is gone).
func (s *server) clearCloneSuspicion(ctx context.Context, in *deviceIDPath) (*deviceOutput, error) {
	if _, err := s.visibleDevice(ctx, in.ID); err != nil {
		return nil, err
	}
	if err := s.store.ClearCloneSuspicion(ctx, in.ID); err != nil {
		return nil, err
	}
	if err := s.auditIn(ctx, s.store, orgID(ctx), "device.clone_cleared", "device", in.ID, nil); err != nil {
		return nil, err
	}
	d, err := s.visibleDevice(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return &deviceOutput{Body: toDevice(d)}, nil
}

func (s *server) listDevices(ctx context.Context, in *DeviceListParams) (*PageOutput[Device], error) {
	after, err := in.after()
	if err != nil {
		return nil, err
	}
	f := store.DeviceFilter{WorkspaceID: in.WorkspaceID, Workspaces: caller(ctx).Workspaces()}
	if in.Online != "" {
		online := in.Online == "true"
		f.Online = &online
	}
	list, next, err := s.store.DevicePage(ctx, orgID(ctx), f, after, in.limit())
	if err != nil {
		return nil, err
	}
	newer, err := s.updatesFor(ctx, list)
	if err != nil {
		return nil, err
	}
	out := make([]Device, len(list))
	for i, d := range list {
		out[i] = toDevice(d)
		out[i].UpdateAvailable = newer[d.ID]
	}
	return pageOf(out, next), nil
}

// updatesFor is the newer OS version each screen could move to on the
// organization's channel, by device id: one release lookup per board family,
// not one per screen.
func (s *server) updatesFor(ctx context.Context, list []*store.Device) (map[string]string, error) {
	out := map[string]string{}
	if len(list) == 0 {
		return out, nil
	}
	p, err := s.store.UpdatePolicyOf(ctx, orgID(ctx))
	if err != nil {
		return nil, err
	}
	latest := map[string]*store.Release{}
	for _, d := range list {
		if d.Compatible == "" {
			continue
		}
		rel, seen := latest[d.Compatible]
		if !seen {
			rel, err = s.store.LatestRelease(ctx, d.Compatible, p.Channel)
			if errors.Is(err, store.ErrNotFound) {
				rel, err = nil, nil
			}
			if err != nil {
				return nil, err
			}
			latest[d.Compatible] = rel
		}
		if rel != nil && ota.Compare(osVersion(d), rel.Version) < 0 {
			out[d.ID] = rel.Version
		}
	}
	return out, nil
}

// claimDevice pairs a screen into the caller's organization, by the code
// it shows or the link in its QR code. A claim changes only the database:
// the screen learns of it at once if it is connected, else when it next
// connects. Nothing secret goes to the screen or back to the caller.
func (s *server) claimDevice(ctx context.Context, in *claimInput) (*deviceOutput, error) {
	b := in.Body
	code, token := strings.TrimSpace(b.PairingCode), strings.TrimSpace(b.ClaimToken)
	if (code == "") == (token == "") {
		return nil, problem(http.StatusBadRequest, CodeBadRequest, "Give either the pairing code or the claim link's token.")
	}
	// Pairing codes are short: limit guesses per user and per organization.
	p := caller(ctx)
	for _, lim := range []struct {
		key string
		max int
	}{{"claim-user:" + p.User().ID, claimsPerUser}, {"claim-org:" + p.Org().ID, claimsPerOrg}} {
		ok, wait, err := s.store.Hit(ctx, lim.key, lim.max, time.Minute)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, retryAfter(problem(http.StatusTooManyRequests, CodeRateLimited,
				"Too many pairing attempts. Wait a minute and try again."), wait)
		}
	}
	if !inScope(ctx, b.WorkspaceID) {
		return nil, outOfScope()
	}
	name := strings.TrimSpace(b.Name)
	var (
		dev *store.Device
		err error
	)
	if code != "" {
		dev, err = s.store.ClaimByCode(ctx, orgID(ctx), b.WorkspaceID, code, name)
	} else {
		dev, err = s.store.ClaimByLink(ctx, orgID(ctx), b.WorkspaceID, token, name)
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, problem(http.StatusNotFound, CodePairingCode,
			"No screen is showing that code. Codes last 15 minutes: check the screen for its current one.")
	case errors.Is(err, store.ErrInvalidReference):
		return nil, problem(http.StatusBadRequest, CodeInvalidReference, "That workspace does not exist in this organization.")
	case limitProblem(err) != nil:
		return nil, limitProblem(err)
	case err != nil:
		return nil, err
	}
	s.billingChanged(ctx, orgID(ctx))
	if s.link != nil {
		org := p.Org()
		if err := s.link.Send(ctx, dev.ID, devicewire.TypeClaimed, devicewire.Claimed{
			Org: devicewire.Org{ID: org.ID, Name: org.Name}, DeviceName: dev.Name,
		}); err != nil && !errors.Is(err, devicebus.ErrOffline) {
			s.log.WarnContext(ctx, "tell the screen it was claimed", "device_id", dev.ID, "err", err)
		}
	}
	return &deviceOutput{Body: toDevice(dev)}, nil
}

// inScope reports whether the caller may see screens in workspace ws ("" for
// none): a member limited to some workspaces sees only the screens in them.
func inScope(ctx context.Context, ws string) bool {
	scope := caller(ctx).Workspaces()
	return scope == nil || (ws != "" && slices.Contains(scope, ws))
}

func outOfScope() error {
	return problem(http.StatusBadRequest, CodeInvalidReference, "Choose one of the workspaces you can manage.")
}

// visibleDevice looks up one of the organization's screens that the caller
// may see; one outside their workspaces is not found.
func (s *server) visibleDevice(ctx context.Context, id string) (*store.Device, error) {
	dev, err := s.store.DeviceByID(ctx, orgID(ctx), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !inScope(ctx, dev.WorkspaceID)) {
		return nil, notFound("The screen")
	}
	return dev, err
}

func (s *server) getDevice(ctx context.Context, in *deviceIDPath) (*deviceOutput, error) {
	dev, err := s.visibleDevice(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return &deviceOutput{Body: toDevice(dev)}, nil
}

func (s *server) updateDevice(ctx context.Context, in *devicePatchInput) (*deviceOutput, error) {
	b := in.Body
	if b.Name != nil {
		name := strings.TrimSpace(*b.Name)
		if name == "" {
			return nil, huma.Error422UnprocessableEntity("validation failed",
				&huma.ErrorDetail{Message: "must not be blank", Location: "body.name", Value: *b.Name})
		}
		b.Name = &name
	}
	if b.Tags != nil {
		for i, tag := range *b.Tags {
			if tag == "" || utf8.RuneCountInString(tag) > 64 {
				return nil, huma.Error422UnprocessableEntity("validation failed",
					&huma.ErrorDetail{Message: "tags are 1 to 64 characters", Location: "body.tags[" + strconv.Itoa(i) + "]", Value: tag})
			}
		}
	}
	if _, err := s.visibleDevice(ctx, in.ID); err != nil {
		return nil, err
	}
	if b.WorkspaceID.Set && !inScope(ctx, b.WorkspaceID.Value) {
		return nil, outOfScope()
	}
	dev, err := s.store.UpdateDevice(ctx, orgID(ctx), in.ID, store.DevicePatch{
		Name:        b.Name,
		WorkspaceID: optionalID(b.WorkspaceID),
		PlaylistID:  optionalID(b.PlaylistID),
		LayoutID:    optionalID(b.LayoutID),
		GroupID:     optionalID(b.GroupID),
		Tags:        b.Tags,
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, notFound("The screen")
	case errors.Is(err, store.ErrInvalidReference):
		return nil, problem(http.StatusBadRequest, CodeInvalidReference,
			"A workspace, playlist, layout or group it names does not exist in this organization.")
	case err != nil:
		return nil, err
	}
	// Its name, what it shows and its group (whose schedules reach it) are
	// all in its manifest.
	if b.Name != nil || b.PlaylistID.Set || b.LayoutID.Set || b.GroupID.Set {
		s.push.PushAssignment(ctx, dev)
	}
	return &deviceOutput{Body: toDevice(dev)}, nil
}

// deleteDevice returns a screen to inventory. It is told it was released
// and its socket is closed; it comes back unclaimed, showing a new code.
func (s *server) deleteDevice(ctx context.Context, in *deviceIDPath) (*struct{}, error) {
	if _, err := s.visibleDevice(ctx, in.ID); err != nil {
		return nil, err
	}
	err := s.store.UnassignDevice(ctx, orgID(ctx), in.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The screen")
	}
	if err != nil {
		return nil, err
	}
	s.billingChanged(ctx, orgID(ctx))
	if s.link != nil {
		if err := s.link.Release(ctx, in.ID); err != nil {
			s.log.WarnContext(ctx, "close released device's socket", "device_id", in.ID, "err", err)
		}
	}
	return nil, nil
}

func (s *server) rebootDevice(ctx context.Context, in *deviceIDPath) (*commandOutput, error) {
	return s.command(ctx, in.ID, CommandCreate{Name: devicewire.CommandReboot})
}

func (s *server) commandDevice(ctx context.Context, in *commandInput) (*commandOutput, error) {
	return s.command(ctx, in.ID, in.Body)
}

// defaultCommandTTL is how long a command waits for an offline screen.
const defaultCommandTTL = 5 * time.Minute

// command queues one allowed command for a screen and nudges it. Operators
// never write arbitrary messages to a device: content and credentials only
// ever come from the server. 202 means queued: the screen takes it now if
// it is connected, else when it connects before the command expires.
func (s *server) command(ctx context.Context, id string, c CommandCreate) (*commandOutput, error) {
	if _, err := s.visibleDevice(ctx, id); err != nil {
		return nil, err
	}
	// Frozen for non-payment: a screen can still be rebooted or found.
	if d := caller(ctx).Dunning(); d >= billing.Frozen &&
		c.Name != devicewire.CommandReboot && c.Name != devicewire.CommandIdentify {
		return nil, problem(http.StatusPaymentRequired, CodePaymentRequired, unpaidDetail(d))
	}
	var args []byte
	switch c.Name {
	case devicewire.CommandDisplayPower:
		if c.Args == nil || c.Args.On == nil {
			return nil, huma.Error422UnprocessableEntity("validation failed",
				&huma.ErrorDetail{Message: "display_power needs args.on", Location: "body.args.on"})
		}
		args, _ = json.Marshal(map[string]bool{"on": *c.Args.On})
	case devicewire.CommandIdentify:
		secs := 4
		if c.Args != nil && c.Args.Seconds > 0 {
			secs = c.Args.Seconds
		}
		args, _ = json.Marshal(map[string]int{"seconds": secs})
	case devicewire.CommandKey:
		key := ""
		if c.Args != nil {
			key = c.Args.Key
		}
		switch key {
		case "up", "down", "left", "right", "ok", "back", "home", "settings":
		default:
			return nil, huma.Error422UnprocessableEntity("validation failed",
				&huma.ErrorDetail{Message: "key needs args.key", Location: "body.args.key"})
		}
		args, _ = json.Marshal(map[string]string{"key": key})
	}
	ttl := defaultCommandTTL
	if c.TTLSeconds > 0 {
		ttl = time.Duration(c.TTLSeconds) * time.Second
	}
	var by string
	if u := caller(ctx).User(); u != nil {
		by = u.ID
	}
	cmd, err := s.store.QueueCommand(ctx, orgID(ctx), id, c.Name, args, ttl, by)
	if errors.Is(err, store.ErrNotFound) {
		return nil, notFound("The screen")
	}
	if err != nil {
		return nil, err
	}
	if s.link != nil {
		if err := s.link.Send(ctx, id, devicebus.TypeCommands, nil); err != nil && !errors.Is(err, devicebus.ErrOffline) {
			s.log.WarnContext(ctx, "nudge the screen for its commands", "device_id", id, "err", err)
		}
	}
	return &commandOutput{Body: toDeviceCommand(cmd)}, nil
}

func (s *server) listDeviceCommands(ctx context.Context, in *deviceIDPath) (*commandsOutput, error) {
	if _, err := s.visibleDevice(ctx, in.ID); err != nil {
		return nil, err
	}
	list, err := s.store.DeviceCommands(ctx, orgID(ctx), in.ID, 50)
	if err != nil {
		return nil, err
	}
	out := &commandsOutput{}
	out.Body.Items = make([]DeviceCommand, len(list))
	for i, c := range list {
		out.Body.Items[i] = toDeviceCommand(c)
	}
	return out, nil
}

func toDeviceCommand(c *store.DeviceCommand) DeviceCommand {
	args := c.Args
	if string(args) == "{}" || c.Name == devicewire.CommandWifi {
		args = nil // sealed credentials stay between the phone and the screen
	}
	return DeviceCommand{
		ID: c.ID, DeviceID: c.DeviceID, Name: c.Name, Args: args, Status: c.Status, Error: c.Error,
		CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt, SentAt: c.SentAt, CompletedAt: c.CompletedAt,
	}
}

func optionalID(n Nullable[string]) store.OptionalID {
	if !n.Set || n.Null {
		return store.OptionalID{Set: n.Set}
	}
	return store.OptionalID{Set: true, Value: n.Value}
}

func toDevice(d *store.Device) Device {
	out := Device{
		ID:           d.ID,
		Name:         d.Name,
		Model:        d.Model,
		Serial:       d.Serial,
		Status:       d.Status,
		Online:       d.Online,
		WorkspaceID:  nonEmpty(d.WorkspaceID),
		PlaylistID:   nonEmpty(d.PlaylistID),
		LayoutID:     nonEmpty(d.LayoutID),
		GroupID:      nonEmpty(d.GroupID),
		Tags:         d.Tags,
		Capabilities: d.Capabilities,
		Telemetry:    d.Telemetry,
		CreatedAt:    d.CreatedAt.UTC().Format(time.RFC3339),

		Board: d.Board, ManifestVersion: d.ManifestVersion, SealingKey: d.SealingKey,
		AppliedManifestVersion: d.AppliedManifestVersion, ManifestStatus: d.ManifestStatus,
	}
	if len(d.Versions) > 0 {
		out.Versions = d.Versions
	}
	if d.CloneSuspectedAt != nil {
		t := d.CloneSuspectedAt.UTC().Format(time.RFC3339)
		out.CloneSuspectedAt = &t
	}
	if d.LastSeen != nil {
		t := d.LastSeen.UTC().Format(time.RFC3339)
		out.LastSeen = &t
	}
	if out.Tags == nil {
		out.Tags = []string{}
	}
	if out.Capabilities == nil {
		out.Capabilities = []string{}
	}
	if out.Telemetry == nil {
		out.Telemetry = map[string]any{}
	}
	return out
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
