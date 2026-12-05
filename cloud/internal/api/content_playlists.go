package api

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

func toPlaylist(p *contentdb.Playlist, items []*contentdb.PlaylistItem) Playlist {
	out := Playlist{
		ID: p.ID, Name: p.Name, Status: p.Status, Items: make([]PlaylistItem, 0, len(items)),
		HasUnpublishedChanges: p.PublishedVersion != nil && *p.PublishedVersion != p.Version,
		PublishedAt:           optTime(p.PublishedAt),
		Version:               p.Version, CreatedAt: rfc3339(p.CreatedAt), UpdatedAt: rfc3339(p.UpdatedAt),
	}
	for _, it := range items {
		item := PlaylistItem{ID: it.ItemID, AssetID: deref(it.AssetID), DurationSec: it.DurationSec, Kind: it.Kind}
		if len(it.Layout) > 0 {
			_ = json.Unmarshal(it.Layout, &item.Layout)
		}
		out.Items = append(out.Items, item)
	}
	return out
}

// playlistItems loads the items of the given playlists, by playlist.
func playlistItems(ctx context.Context, q *contentdb.Queries, org string, playlistIDs ...string) (map[string][]*contentdb.PlaylistItem, error) {
	rows, err := q.ListPlaylistItems(ctx, contentdb.ListPlaylistItemsParams{OrgID: org, PlaylistIds: playlistIDs})
	if err != nil {
		return nil, err
	}
	by := map[string][]*contentdb.PlaylistItem{}
	for _, r := range rows {
		by[r.PlaylistID] = append(by[r.PlaylistID], r)
	}
	return by, nil
}

// writeItems replaces a playlist's items. An item naming media that is not
// this organization's is refused by the database (invalid_reference).
func writeItems(ctx context.Context, q *contentdb.Queries, org, playlistID string, items []PlaylistItem) error {
	if err := q.DeletePlaylistItems(ctx, contentdb.DeletePlaylistItemsParams{OrgID: org, PlaylistID: playlistID}); err != nil {
		return err
	}
	if len(items) == 0 {
		return nil
	}
	p := contentdb.InsertPlaylistItemsParams{OrgID: org, PlaylistID: playlistID}
	for i, it := range items {
		layout := json.RawMessage("null")
		if it.Layout != nil {
			b, err := json.Marshal(it.Layout)
			if err != nil {
				return err
			}
			layout = b
		}
		p.Positions = append(p.Positions, int32(i)) //nolint:gosec // G115: at most 500 items
		p.ItemIds = append(p.ItemIds, it.ID)
		p.AssetIds = append(p.AssetIds, it.AssetID)
		p.Durations = append(p.Durations, it.DurationSec)
		p.Kinds = append(p.Kinds, it.Kind)
		p.Layouts = append(p.Layouts, layout)
	}
	return q.InsertPlaylistItems(ctx, p)
}

// snapshotItem is one item as a screen plays it (nexiqd's cache.PlaylistItem):
// the media's URL resolved, a whole number of seconds. Migration 00012
// builds the same shape for playlists published before P5.
type snapshotItem struct {
	ID          string         `json:"id,omitempty"`
	AssetID     string         `json:"asset_id,omitempty"`
	DurationSec int            `json:"duration_sec"`
	Kind        string         `json:"kind"`
	URL         string         `json:"url,omitempty"`
	Layout      map[string]any `json:"layout,omitempty"`
}

type playlistSnapshot struct {
	ID    string         `json:"id"`
	Name  string         `json:"name"`
	Items []snapshotItem `json:"items"`
}

// snapshotDuration is how long a screen shows an item: whole seconds, at
// least one; an item without a duration shows for ten.
func snapshotDuration(sec float64) int {
	if sec <= 0 {
		return 10
	}
	return max(int(math.Round(sec)), 1)
}

// publishPlaylist copies a playlist's working copy into the snapshot
// screens show. With version set it publishes only that version (an
// approval publishes what was reviewed). The row must be locked.
func publishPlaylist(ctx context.Context, q *contentdb.Queries, org string, cur *contentdb.Playlist) (*contentdb.Playlist, error) {
	by, err := playlistItems(ctx, q, org, cur.ID)
	if err != nil {
		return nil, err
	}
	items := by[cur.ID]
	var assetIDs []string
	for _, it := range items {
		if it.AssetID != nil {
			assetIDs = append(assetIDs, *it.AssetID)
		}
	}
	media := map[string]*contentdb.MediaAsset{}
	if len(assetIDs) > 0 {
		rows, err := q.MediaByIDs(ctx, contentdb.MediaByIDsParams{OrgID: org, Ids: assetIDs})
		if err != nil {
			return nil, err
		}
		for _, m := range rows {
			media[m.ID] = m
		}
	}
	snap := playlistSnapshot{ID: cur.ID, Name: cur.Name, Items: make([]snapshotItem, 0, len(items))}
	for _, it := range items {
		si := snapshotItem{ID: it.ItemID, DurationSec: snapshotDuration(it.DurationSec), Kind: it.Kind}
		if it.AssetID != nil {
			si.AssetID = *it.AssetID
			if m := media[*it.AssetID]; m != nil {
				si.URL = m.Url
				if si.Kind == "" {
					si.Kind = m.Kind
				}
			}
		}
		if si.Kind == "" {
			si.Kind = "layout"
		}
		if len(it.Layout) > 0 {
			_ = json.Unmarshal(it.Layout, &si.Layout)
		}
		snap.Items = append(snap.Items, si)
	}
	body, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	return q.PublishPlaylist(ctx, contentdb.PublishPlaylistParams{OrgID: org, ID: cur.ID, Published: body})
}

func (s *server) listPlaylists(ctx context.Context, in *PageParams) (*PageOutput[Playlist], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var out []Playlist
	var next *store.Cursor
	err = s.content(ctx, func(q *contentdb.Queries) error {
		rows, err := q.ListPlaylists(ctx, contentdb.ListPlaylistsParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		if err != nil {
			return err
		}
		rows, next = pageRows(rows, limit, func(r *contentdb.Playlist) (time.Time, string) { return r.UpdatedAt, r.ID })
		idList := make([]string, len(rows))
		for i, r := range rows {
			idList[i] = r.ID
		}
		by, err := playlistItems(ctx, q, orgID(ctx), idList...)
		if err != nil {
			return err
		}
		out = make([]Playlist, len(rows))
		for i, r := range rows {
			out[i] = toPlaylist(r, by[r.ID])
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pageOf(out, next), nil
}

// loadPlaylist reads one playlist with its items; lock takes the row for an
// update.
func loadPlaylist(ctx context.Context, q *contentdb.Queries, org, id string, lock bool) (*contentdb.Playlist, []*contentdb.PlaylistItem, error) {
	var p *contentdb.Playlist
	var err error
	if lock {
		p, err = q.LockPlaylist(ctx, contentdb.LockPlaylistParams{OrgID: org, ID: id})
	} else {
		p, err = q.GetPlaylist(ctx, contentdb.GetPlaylistParams{OrgID: org, ID: id})
	}
	if err != nil {
		return nil, nil, found(err, "The playlist")
	}
	by, err := playlistItems(ctx, q, org, id)
	return p, by[id], err
}

func (s *server) getPlaylist(ctx context.Context, in *idInput) (*bodyOut[Playlist], error) {
	var out Playlist
	err := s.content(ctx, func(q *contentdb.Queries) error {
		p, items, err := loadPlaylist(ctx, q, orgID(ctx), in.ID, false)
		if err == nil {
			out = toPlaylist(p, items)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

// createPlaylist makes a draft: nothing plays it until it is published.
func (s *server) createPlaylist(ctx context.Context, in *createIn[PlaylistCreate]) (*bodyOut[Playlist], error) {
	var out Playlist
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		p, err := q.InsertPlaylist(ctx, contentdb.InsertPlaylistParams{OrgID: orgID(ctx), ID: ids.New("pl"), Name: strings.TrimSpace(in.Body.Name)})
		if err != nil {
			return err
		}
		if err := writeItems(ctx, q, orgID(ctx), p.ID, in.Body.Items); err != nil {
			return err
		}
		_, items, err := loadPlaylist(ctx, q, orgID(ctx), p.ID, false)
		if err != nil {
			return err
		}
		out = toPlaylist(p, items)
		return s.auditIn(ctx, tx, orgID(ctx), "playlist.created", "playlist", p.ID, map[string]any{"name": p.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

// updatePlaylist changes the working copy. Screens keep showing the
// published snapshot until it is published again.
func (s *server) updatePlaylist(ctx context.Context, in *patchIn[PlaylistPatch]) (*bodyOut[Playlist], error) {
	var out Playlist
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, _, err := loadPlaylist(ctx, q, orgID(ctx), in.ID, true)
		if err != nil {
			return err
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		name := cur.Name
		if in.Body.Name != nil {
			name = strings.TrimSpace(*in.Body.Name)
		}
		p, err := q.UpdatePlaylist(ctx, contentdb.UpdatePlaylistParams{OrgID: orgID(ctx), ID: in.ID, Name: name})
		if err != nil {
			return err
		}
		if in.Body.Items != nil {
			if err := writeItems(ctx, q, orgID(ctx), in.ID, *in.Body.Items); err != nil {
				return err
			}
		}
		_, items, err := loadPlaylist(ctx, q, orgID(ctx), in.ID, false)
		if err != nil {
			return err
		}
		out = toPlaylist(p, items)
		return s.auditIn(ctx, tx, orgID(ctx), "playlist.updated", "playlist", p.ID, map[string]any{"name": p.Name, "version": p.Version})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

// publishPlaylistOp publishes the working copy (If-Match: only the version
// the publisher looked at) and pushes it to the screens showing it.
func (s *server) publishPlaylistOp(ctx context.Context, in *idMatchInput) (*bodyOut[Playlist], error) {
	var out Playlist
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockPlaylist(ctx, contentdb.LockPlaylistParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The playlist")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		p, err := publishPlaylist(ctx, q, orgID(ctx), cur)
		if err != nil {
			return err
		}
		_, items, err := loadPlaylist(ctx, q, orgID(ctx), p.ID, false)
		if err != nil {
			return err
		}
		out = toPlaylist(p, items)
		return s.auditIn(ctx, tx, orgID(ctx), "playlist.published", "playlist", p.ID, map[string]any{"name": p.Name, "version": p.Version})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushPlaylist(ctx, orgID(ctx), in.ID)
	return withETag(out, out.Version), nil
}

// deletePlaylist removes a playlist nothing shows: no screen, schedule or
// layout (working copy or published).
func (s *server) deletePlaylist(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockPlaylist(ctx, contentdb.LockPlaylistParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The playlist")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		names, err := q.PublishedLayoutsUsingPlaylist(ctx, contentdb.PublishedLayoutsUsingPlaylistParams{OrgID: orgID(ctx), PlaylistID: in.ID})
		if err != nil {
			return err
		}
		if len(names) > 0 {
			return inUse("The published layout " + quoteList(names) + " shows it. Publish it without this first.")
		}
		devices, err := tx.DevicesShowing(ctx, orgID(ctx), "playlist_id", in.ID)
		if err != nil {
			return err
		}
		if len(devices) > 0 {
			return inUse("Screens are showing it. Remove it from there first.")
		}
		if err := gone("The playlist")(q.DeletePlaylist(ctx, contentdb.DeletePlaylistParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "playlist.deleted", "playlist", in.ID, map[string]any{"name": cur.Name})
	})
}
