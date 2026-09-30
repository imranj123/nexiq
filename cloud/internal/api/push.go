package api

import (
	"context"
	"errors"
	"log/slog"

	"github.com/nexiq/signage/cloud/internal/devicebus"
	"github.com/nexiq/signage/cloud/internal/manifest"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

// DeviceLink reaches devices. *devicebus.Bus implements it across processes;
// tests use a fake.
type DeviceLink interface {
	// Send queues a message without waiting (content pushes).
	Send(ctx context.Context, deviceID, typ string, payload any) error
	// Deliver waits until the message is on the device's socket; on
	// devicebus.ErrOffline it was not delivered and never will be.
	Deliver(ctx context.Context, deviceID, typ string, payload any) error
	// Online reports whether the device holds a live socket.
	Online(ctx context.Context, deviceID string) (bool, error)
	// Release closes the device's socket after its credential was revoked.
	Release(ctx context.Context, deviceID string) error
}

// Pusher tells screens when what they should play changed. It never sends
// content: it rebuilds a connected screen's manifest (internal/manifest)
// and, when the manifest's etag changed, sends manifest_available so the
// screen fetches it. Screens that are offline catch up when they connect
// (the gateway compares versions then). Pushes are best effort.
type Pusher struct {
	store *store.Store
	link  DeviceLink
	log   *slog.Logger
}

// NewPusher returns a Pusher. link may be nil, in which case nothing is sent.
func NewPusher(s *store.Store, link DeviceLink) *Pusher {
	return &Pusher{store: s, link: link, log: slog.Default()}
}

// notify rebuilds one screen's manifest and tells it if it changed.
func (p *Pusher) notify(ctx context.Context, deviceID string) {
	if p == nil || p.link == nil {
		return
	}
	if online, err := p.link.Online(ctx, deviceID); err != nil || !online {
		return
	}
	m, err := manifest.Build(ctx, p.store, deviceID)
	if errors.Is(err, manifest.ErrUnclaimed) || errors.Is(err, store.ErrNotFound) {
		return
	}
	if err != nil {
		p.log.WarnContext(ctx, "build manifest", "device_id", deviceID, "err", err)
		return
	}
	version, changed, err := p.store.RecordManifest(ctx, deviceID, m.ETag)
	if err != nil {
		p.log.WarnContext(ctx, "record manifest", "device_id", deviceID, "err", err)
		return
	}
	if !changed {
		return
	}
	err = p.link.Send(ctx, deviceID, devicewire.TypeManifestAvailable, devicewire.ManifestAvailable{Version: version, ETag: m.ETag})
	if err != nil && !errors.Is(err, devicebus.ErrOffline) {
		p.log.WarnContext(ctx, "tell the screen its manifest changed", "device_id", deviceID, "err", err)
	}
}

// PushAssignment tells a screen whose own settings changed (its name,
// playlist, layout or group).
func (p *Pusher) PushAssignment(ctx context.Context, d *store.Device) {
	if d == nil || d.OrgID == "" {
		return
	}
	p.notify(ctx, d.ID)
}

// PushShowing tells every screen of orgID assigned the playlist or layout
// id. column is "playlist_id" or "layout_id".
func (p *Pusher) PushShowing(ctx context.Context, orgID, column, id string) {
	if p == nil || p.link == nil {
		return
	}
	devices, err := p.store.DevicesShowing(ctx, orgID, column, id)
	if err != nil {
		p.log.Warn("list devices to push failed", "org_id", orgID, "err", err)
		return
	}
	for _, d := range devices {
		p.notify(ctx, d.ID)
	}
}

// PushPlaylist tells the screens a playlist just published may reach:
// those showing it, and those showing a published layout that plays it.
// Screens that reach it only through a schedule are covered by PushOrg.
func (p *Pusher) PushPlaylist(ctx context.Context, orgID, id string) {
	p.PushOrg(ctx, orgID)
}

// PushLayoutsUsing tells the screens showing a published layout of orgID
// with a zone showing id as field ("widget_id", "media_id" or
// "playlist_id").
func (p *Pusher) PushLayoutsUsing(ctx context.Context, orgID, field, id string) {
	if p == nil || p.link == nil {
		return
	}
	var layouts []string
	err := p.store.Content(ctx, orgID, func(q *contentdb.Queries) (err error) {
		layouts, err = q.PublishedLayoutsShowing(ctx, contentdb.PublishedLayoutsShowingParams{OrgID: orgID, Field: field, Ref: id})
		return err
	})
	if err != nil {
		p.log.Warn("list layouts to push failed", "org_id", orgID, "err", err)
		return
	}
	for _, l := range layouts {
		p.PushShowing(ctx, orgID, "layout_id", l)
	}
}

// PushLayoutScheduleTargets tells screens that reach layoutID through a
// schedule (not only through device.layout_id).
func (p *Pusher) PushLayoutScheduleTargets(ctx context.Context, orgID, layoutID string) {
	if p == nil || p.link == nil {
		return
	}
	var ids []string
	err := p.store.Content(ctx, orgID, func(q *contentdb.Queries) (err error) {
		ids, err = q.DevicesForLayoutSchedule(ctx, contentdb.DevicesForLayoutScheduleParams{OrgID: &orgID, LayoutID: &layoutID})
		return err
	})
	if err != nil {
		p.log.Warn("list schedule layout devices to push failed", "org_id", orgID, "err", err)
		return
	}
	for _, id := range ids {
		p.notify(ctx, id)
	}
}

// PushOrg rebuilds every connected screen of orgID: for changes whose reach
// is wide or indirect (schedules, groups, a playlist a schedule may play,
// media a playlist may show). Screens whose manifest did not change are not
// told.
func (p *Pusher) PushOrg(ctx context.Context, orgID string) {
	if p == nil || p.link == nil {
		return
	}
	devices, err := p.store.ListDevices(ctx, orgID)
	if err != nil {
		p.log.Warn("list devices to push failed", "org_id", orgID, "err", err)
		return
	}
	for _, d := range devices {
		p.notify(ctx, d.ID) // asks the link whether it is connected
	}
}
