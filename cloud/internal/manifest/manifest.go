// Package manifest builds a device's manifest: everything it needs to play
// on its own, from its default target, the schedules that reach it and the
// published content they name (protocol/devicewire, manifest.schema.json).
//
// Playlists and layouts appear as published; widgets and media as they are
// now (they are components, and published content names them by id). Media
// appears once stored and processed, as the file made for the device's
// board, named by checksum; until then (uploading, processing, failed) it is
// left out like content that is gone.
// Content that was never published is left out, and whatever named it falls
// back: a schedule of an unpublished playlist is dropped, a default target
// that is not published becomes none, a zone showing one shows nothing.
package manifest

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

// ErrUnclaimed: the device belongs to no organization, so it has nothing
// to play.
var ErrUnclaimed = errors.New("manifest: the device is not claimed")

// Config is what every manifest tells its device.
var Config = devicewire.DeviceConfig{MetricsIntervalS: 60, Pop: true}

// The published snapshots, as internal/api writes them.
type playlistSnapshot struct {
	Items []struct {
		ID          string         `json:"id"`
		AssetID     string         `json:"asset_id"`
		DurationSec int            `json:"duration_sec"`
		Kind        string         `json:"kind"`
		Layout      map[string]any `json:"layout"`
	} `json:"items"`
}

type layoutSnapshot struct {
	Zones []struct {
		ID              string  `json:"id"`
		Name            string  `json:"name"`
		X               float64 `json:"x"`
		Y               float64 `json:"y"`
		W               float64 `json:"w"`
		H               float64 `json:"h"`
		ZIndex          int     `json:"z_index"`
		FitMode         string  `json:"fit_mode"`
		BackgroundColor string  `json:"background_color"`
		PlaylistID      *string `json:"playlist_id"`
		MediaID         *string `json:"media_id"`
		WidgetID        *string `json:"widget_id"`
	} `json:"zones"`
}

// Build returns the manifest for deviceID, with its etag set and its
// version as the device record holds it (see store.RecordManifest).
func Build(ctx context.Context, s *store.Store, deviceID string) (*devicewire.Manifest, error) {
	d, err := s.DeviceByID(ctx, "", deviceID)
	if err != nil {
		return nil, err
	}
	if d.OrgID == "" || d.Status != store.DeviceActive {
		return nil, ErrUnclaimed
	}
	tz, err := s.DeviceTimezone(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	m := &devicewire.Manifest{
		V:         devicewire.Version,
		Device:    devicewire.ManifestDevice{ID: d.ID, Name: d.Name, Timezone: tz},
		Default:   devicewire.Target{Kind: devicewire.TargetNone},
		Schedules: []devicewire.Schedule{},
		Playlists: map[string]devicewire.ManifestPlaylist{},
		Layouts:   map[string]devicewire.ManifestLayout{},
		Widgets:   map[string]devicewire.ManifestWidget{},
		Assets:    map[string]devicewire.ManifestAsset{},
		Config:    Config,
	}
	m.Config.Home = d.HomePreferences
	if d.HomePreferencesVersion > 0 {
		m.Config.HomeVersion = &d.HomePreferencesVersion
	}
	err = s.Content(ctx, d.OrgID, func(q *contentdb.Queries) error {
		return build(ctx, q, d, m)
	})
	if err != nil {
		return nil, err
	}
	if m.ETag, err = m.ContentETag(); err != nil {
		return nil, err
	}
	m.GeneratedAt = time.Now().UTC().Truncate(time.Millisecond)
	return m, nil
}

func build(ctx context.Context, q *contentdb.Queries, d *store.Device, m *devicewire.Manifest) error {
	org := d.OrgID
	var group *string
	if d.GroupID != "" {
		group = &d.GroupID
	}
	schedules, err := q.DeviceSchedules(ctx, contentdb.DeviceSchedulesParams{OrgID: org, DeviceID: d.ID, GroupID: group})
	if err != nil {
		return err
	}

	// The layout (if any), then every playlist anything names.
	var layoutIDs, playlistIDs []string
	if d.LayoutID != "" {
		layoutIDs = append(layoutIDs, d.LayoutID)
	}
	if d.PlaylistID != "" {
		playlistIDs = append(playlistIDs, d.PlaylistID)
	}
	for _, sc := range schedules {
		if sc.PlaylistID != nil && *sc.PlaylistID != "" {
			playlistIDs = append(playlistIDs, *sc.PlaylistID)
		}
		if sc.LayoutID != nil && *sc.LayoutID != "" {
			layoutIDs = append(layoutIDs, *sc.LayoutID)
		}
	}
	for _, target := range d.OutputAssignments {
		switch target.Kind {
		case devicewire.TargetPlaylist:
			playlistIDs = append(playlistIDs, target.Ref)
		case devicewire.TargetLayout:
			layoutIDs = append(layoutIDs, target.Ref)
		}
	}
	layouts, err := q.PublishedLayoutsByIDs(ctx, contentdb.PublishedLayoutsByIDsParams{OrgID: org, Ids: layoutIDs})
	if err != nil {
		return err
	}
	snaps := map[string]layoutSnapshot{}
	var widgetIDs, mediaIDs []string
	for _, l := range layouts {
		var snap layoutSnapshot
		if err := json.Unmarshal(l.Published, &snap); err != nil {
			return err
		}
		snaps[l.ID] = snap
		for _, z := range snap.Zones {
			switch {
			case z.WidgetID != nil:
				widgetIDs = append(widgetIDs, *z.WidgetID)
			case z.MediaID != nil:
				mediaIDs = append(mediaIDs, *z.MediaID)
			case z.PlaylistID != nil:
				playlistIDs = append(playlistIDs, *z.PlaylistID)
			}
		}
	}
	playlists, err := q.PublishedPlaylistsByIDs(ctx, contentdb.PublishedPlaylistsByIDsParams{OrgID: org, Ids: dedupe(playlistIDs)})
	if err != nil {
		return err
	}
	plSnaps := map[string]playlistSnapshot{}
	for _, p := range playlists {
		var snap playlistSnapshot
		if err := json.Unmarshal(p.Published, &snap); err != nil {
			return err
		}
		plSnaps[p.ID] = snap
		for _, it := range snap.Items {
			if it.AssetID != "" {
				mediaIDs = append(mediaIDs, it.AssetID)
			}
		}
	}

	// Components, live. A menu widget carries the published board, and the
	// photos it names are fetched with the other media.
	if ids := dedupe(widgetIDs); len(ids) > 0 {
		rows, err := q.WidgetsByIDs(ctx, contentdb.WidgetsByIDsParams{OrgID: org, Ids: ids})
		if err != nil {
			return err
		}
		var menuIDs []string
		configs := map[string]map[string]any{}
		for _, w := range rows {
			cfg := map[string]any{}
			_ = json.Unmarshal(w.Config, &cfg)
			configs[w.ID] = cfg
			if w.Type == "menu" {
				if id, ok := cfg["menu_id"].(string); ok && id != "" {
					menuIDs = append(menuIDs, id)
				}
			}
		}
		published := map[string]json.RawMessage{}
		if len(menuIDs) > 0 {
			menus, err := q.MenusByIDs(ctx, contentdb.MenusByIDsParams{OrgID: org, Ids: dedupe(menuIDs)})
			if err != nil {
				return err
			}
			for _, menu := range menus {
				if menu.Status == "published" && len(menu.Published) > 0 {
					published[menu.ID] = menu.Published
				}
			}
		}
		for _, w := range rows {
			cfg := configs[w.ID]
			if w.Type == "menu" {
				if id, ok := cfg["menu_id"].(string); ok {
					if raw, ok := published[id]; ok {
						var snap map[string]any
						if err := json.Unmarshal(raw, &snap); err != nil {
							return err
						}
						cfg["menu"] = snap
						mediaIDs = append(mediaIDs, menuMediaIDs(snap)...)
					}
				}
			}
			m.Widgets[w.ID] = devicewire.ManifestWidget{Name: w.Name, Type: w.Type, Config: cfg}
		}
	}
	if ids := dedupe(mediaIDs); len(ids) > 0 {
		rows, err := q.MediaByIDs(ctx, contentdb.MediaByIDsParams{OrgID: org, Ids: ids})
		if err != nil {
			return err
		}
		rends, err := q.RenditionsForMedia(ctx, contentdb.RenditionsForMediaParams{OrgID: org, MediaIds: ids})
		if err != nil {
			return err
		}
		byMedia := map[string]map[string]*contentdb.MediaRendition{}
		for _, r := range rends {
			if byMedia[r.MediaID] == nil {
				byMedia[r.MediaID] = map[string]*contentdb.MediaRendition{}
			}
			byMedia[r.MediaID][r.Profile] = r
		}
		for _, a := range rows {
			if asset, ok := deliver(a, byMedia[a.ID], d.Board); ok {
				m.Assets[a.ID] = asset
			}
		}
	}

	// A menu item's picture is named by the checksum the screen caches.
	for id, w := range m.Widgets {
		snap, ok := w.Config["menu"].(map[string]any)
		if !ok {
			continue
		}
		stampMenuChecksums(snap, m.Assets)
		w.Config["menu"] = snap
		m.Widgets[id] = w
	}

	// Playlists: items whose asset is gone are left out.
	for _, p := range playlists {
		out := devicewire.ManifestPlaylist{Version: p.PublishedVersion, Name: p.Name, Items: []devicewire.PlaylistItem{}}
		for i, it := range plSnaps[p.ID].Items {
			item := devicewire.PlaylistItem{
				ItemID: it.ID, Kind: it.Kind, DurationMS: max(int64(it.DurationSec), 1) * 1000,
			}
			if item.ItemID == "" {
				item.ItemID = "item-" + strconv.Itoa(i)
			}
			switch {
			case it.AssetID != "":
				a, ok := m.Assets[it.AssetID]
				if !ok {
					continue
				}
				item.Asset, item.Kind = it.AssetID, a.Kind
			default:
				item.Kind = devicewire.TargetLayout
				item.Slide = it.Layout
			}
			out.Items = append(out.Items, item)
		}
		m.Playlists[p.ID] = out
	}

	for _, l := range layouts {
		out := devicewire.ManifestLayout{Version: l.PublishedVersion, Name: l.Name, Template: l.Template, Zones: []devicewire.Zone{}}
		for _, z := range snaps[l.ID].Zones {
			zone := devicewire.Zone{
				ID: z.ID, Name: z.Name, X: z.X, Y: z.Y, W: z.W, H: z.H, Z: z.ZIndex,
				Fit: z.FitMode, Background: z.BackgroundColor,
				Content: devicewire.ZoneContent{Kind: devicewire.ContentNone},
			}
			switch {
			case z.WidgetID != nil:
				if _, ok := m.Widgets[*z.WidgetID]; ok {
					zone.Content = devicewire.ZoneContent{Kind: devicewire.ContentWidget, Ref: *z.WidgetID}
				}
			case z.MediaID != nil:
				if _, ok := m.Assets[*z.MediaID]; ok {
					zone.Content = devicewire.ZoneContent{Kind: devicewire.ContentMedia, Ref: *z.MediaID}
				}
			case z.PlaylistID != nil:
				if _, ok := m.Playlists[*z.PlaylistID]; ok {
					zone.Content = devicewire.ZoneContent{Kind: devicewire.ContentPlaylist, Ref: *z.PlaylistID}
				}
			}
			out.Zones = append(out.Zones, zone)
		}
		m.Layouts[l.ID] = out
	}

	// What plays: a layout, else a playlist, if published.
	switch {
	case d.LayoutID != "":
		if _, ok := m.Layouts[d.LayoutID]; ok {
			m.Default = devicewire.Target{Kind: devicewire.TargetLayout, Ref: d.LayoutID}
		}
	case d.PlaylistID != "":
		if _, ok := m.Playlists[d.PlaylistID]; ok {
			m.Default = devicewire.Target{Kind: devicewire.TargetPlaylist, Ref: d.PlaylistID}
		}
	}
	if len(d.OutputAssignments) > 0 {
		m.Outputs = make(devicewire.OutputAssignments, len(d.OutputAssignments))
		for port, target := range d.OutputAssignments {
			_, hasPlaylist := m.Playlists[target.Ref]
			_, hasLayout := m.Layouts[target.Ref]
			if (target.Kind == devicewire.TargetPlaylist && !hasPlaylist) ||
				(target.Kind == devicewire.TargetLayout && !hasLayout) {
				target = devicewire.Target{Kind: devicewire.TargetNone}
			}
			m.Outputs[port] = target
		}
	}
	for _, sc := range schedules {
		var target devicewire.Target
		switch {
		case sc.LayoutID != nil && *sc.LayoutID != "":
			if _, ok := m.Layouts[*sc.LayoutID]; !ok {
				continue
			}
			target = devicewire.Target{Kind: devicewire.TargetLayout, Ref: *sc.LayoutID}
		case sc.PlaylistID != nil && *sc.PlaylistID != "":
			if _, ok := m.Playlists[*sc.PlaylistID]; !ok {
				continue
			}
			target = devicewire.Target{Kind: devicewire.TargetPlaylist, Ref: *sc.PlaylistID}
		default:
			continue
		}
		days := make([]int, len(sc.Days))
		for i, v := range sc.Days {
			days[i] = int(v)
		}
		slices.Sort(days)
		scope := devicewire.ScopeGroup
		if sc.Direct {
			scope = devicewire.ScopeDevice
		}
		m.Schedules = append(m.Schedules, devicewire.Schedule{
			ID: sc.ID, Days: days, Start: sc.StartTime, End: sc.EndTime, Timezone: sc.Timezone,
			Target: target, Scope: scope,
		})
	}
	return nil
}

func menuMediaIDs(snap map[string]any) []string {
	var ids []string
	walkMenuItems(snap, func(item map[string]any) {
		for _, key := range []string{"media_id", "motion_id"} {
			if id, ok := item[key].(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
	})
	walkCardParts(snap, func(part map[string]any) {
		if id, ok := part["media_id"].(string); ok && id != "" {
			ids = append(ids, id)
		}
	})
	return ids
}

func stampMenuChecksums(snap map[string]any, assets map[string]devicewire.ManifestAsset) {
	walkMenuItems(snap, func(item map[string]any) {
		if id, ok := item["media_id"].(string); ok {
			if a, ok := assets[id]; ok && a.SHA256 != nil {
				item["image_sha256"] = *a.SHA256
			}
		}
		if id, ok := item["motion_id"].(string); ok {
			if a, ok := assets[id]; ok && a.SHA256 != nil {
				item["motion_sha256"] = *a.SHA256
			}
		}
	})
}

func walkCardParts(snap map[string]any, fn func(map[string]any)) {
	style, _ := snap["style"].(map[string]any)
	elements, _ := style["elements"].([]any)
	for _, raw := range elements {
		el, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		fn(el)
		parts, _ := el["parts"].([]any)
		for _, raw := range parts {
			if part, ok := raw.(map[string]any); ok {
				fn(part)
			}
		}
	}
}

func walkMenuItems(snap map[string]any, fn func(map[string]any)) {
	sections, _ := snap["sections"].([]any)
	for _, raw := range sections {
		sec, _ := raw.(map[string]any)
		items, _ := sec["items"].([]any)
		for _, raw := range items {
			if item, ok := raw.(map[string]any); ok {
				fn(item)
			}
		}
	}
}

func dedupe(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// AssetPath is where a device fetches a stored file: relative to the cloud
// it connects to, with its access token (devicegw.ServeAsset), so the URL
// in the manifest never changes with a host or a signature.
func AssetPath(sha256 string) string { return "/v1/device/assets/" + sha256 }

// deliver is the asset a device on board gets for a media item, if it has
// one yet.
func deliver(a *contentdb.MediaAsset, rends map[string]*contentdb.MediaRendition, board string) (devicewire.ManifestAsset, bool) {
	if a.Status == "ready" && a.Sha256 == nil && a.Url != "" {
		// From before P8, until the media worker has imported it.
		return devicewire.ManifestAsset{Kind: a.Kind, Name: a.Name, URL: a.Url, Size: a.Size}, true
	}
	if a.Status != "ready" {
		return devicewire.ManifestAsset{}, false
	}
	var want []string
	switch a.Kind {
	case "video":
		want = []string{VideoProfile(board), "h264", "h264-720", "original"}
	default:
		want = []string{"image", "original"}
	}
	for _, p := range want {
		if r := rends[p]; r != nil {
			sha := r.Sha256
			return devicewire.ManifestAsset{Kind: a.Kind, Name: a.Name, URL: AssetPath(sha), Size: r.Size, SHA256: &sha}, true
		}
	}
	return devicewire.ManifestAsset{}, false
}

// VideoProfile matches the decoder and the playback budget of the board.
func VideoProfile(board string) string {
	if strings.HasPrefix(board, "rpi3_") || strings.HasPrefix(board, "rpizero2w_") {
		return "h264-720"
	}
	if strings.HasPrefix(board, "rpi5") {
		return "hevc"
	}
	return "h264"
}
