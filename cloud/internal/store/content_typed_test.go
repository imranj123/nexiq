package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// pgCode is the SQLSTATE of err, or "".
func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

type contentFixture struct {
	s          *store.Store
	org, other string
	device     string
}

func newContentFixture(t *testing.T) *contentFixture {
	t.Helper()
	ctx := context.Background()
	s := store.New(testdb.NewPools(t))
	a, err := s.CreateOrg(ctx, "A", "org-a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateOrg(ctx, "B", "org-b")
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.RegisterDevice(ctx, "SN-C", "pi", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AssignDevice(ctx, d.ID, a.ID, "", false); err != nil {
		t.Fatal(err)
	}
	return &contentFixture{s: s, org: a.ID, other: b.ID, device: d.ID}
}

func (f *contentFixture) do(t *testing.T, orgID string, fn func(q *contentdb.Queries) error) error {
	t.Helper()
	return f.s.Content(context.Background(), orgID, fn)
}

func (f *contentFixture) must(t *testing.T, fn func(q *contentdb.Queries) error) {
	t.Helper()
	if err := f.do(t, f.org, fn); err != nil {
		t.Fatal(err)
	}
}

// A playlist and its items round-trip; its media cannot be deleted while
// it is in the playlist, and nothing reaches across organizations.
func TestTypedPlaylistsKeepTheirReferences(t *testing.T) {
	f := newContentFixture(t)
	ctx := context.Background()
	f.must(t, func(q *contentdb.Queries) error {
		if _, err := q.InsertMedia(ctx, contentdb.InsertMediaParams{
			Status: "ready",
			OrgID:  f.org, ID: "med_1", Name: "Menu",
			Kind: "image", Url: "https://cdn.test/menu.png", Tags: []string{},
		}); err != nil {
			return err
		}
		if _, err := q.InsertPlaylist(ctx, contentdb.InsertPlaylistParams{OrgID: f.org, ID: "pl_1", Name: "Lunch"}); err != nil {
			return err
		}
		return q.InsertPlaylistItems(ctx, contentdb.InsertPlaylistItemsParams{
			OrgID: f.org, PlaylistID: "pl_1",
			Positions: []int32{0, 1}, ItemIds: []string{"i1", "i2"}, AssetIds: []string{"med_1", ""},
			Durations: []float64{8, 5}, Kinds: []string{"image", "layout"},
			Layouts: []json.RawMessage{json.RawMessage("null"), json.RawMessage(`{"title":"Hi"}`)},
		})
	})
	f.must(t, func(q *contentdb.Queries) error {
		items, err := q.ListPlaylistItems(ctx, contentdb.ListPlaylistItemsParams{OrgID: f.org, PlaylistIds: []string{"pl_1"}})
		if err != nil {
			return err
		}
		if len(items) != 2 || items[0].AssetID == nil || *items[0].AssetID != "med_1" || items[1].AssetID != nil ||
			items[0].Layout != nil || string(items[1].Layout) != `{"title": "Hi"}` {
			t.Errorf("items: %+v", items)
		}
		return nil
	})

	// In use: refused.
	err := f.do(t, f.org, func(q *contentdb.Queries) error {
		_, err := q.DeleteMedia(ctx, contentdb.DeleteMediaParams{OrgID: f.org, ID: "med_1"})
		return err
	})
	if pgCode(err) != "23503" {
		t.Errorf("deleting media a playlist shows: %v, want a foreign-key violation", err)
	}

	// Another organization cannot see it, or point at it.
	if err := f.do(t, f.other, func(q *contentdb.Queries) error {
		if _, err := q.GetPlaylist(ctx, contentdb.GetPlaylistParams{OrgID: f.other, ID: "pl_1"}); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("other org got the playlist: %v", err)
		}
		if _, err := q.GetPlaylist(ctx, contentdb.GetPlaylistParams{OrgID: f.org, ID: "pl_1"}); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("other org read org A's playlist by naming org A: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	err = f.do(t, f.other, func(q *contentdb.Queries) error {
		if _, err := q.InsertPlaylist(ctx, contentdb.InsertPlaylistParams{OrgID: f.other, ID: "pl_b", Name: "B"}); err != nil {
			return err
		}
		return q.InsertPlaylistItems(ctx, contentdb.InsertPlaylistItemsParams{
			OrgID: f.other, PlaylistID: "pl_b", Positions: []int32{0}, ItemIds: []string{""},
			AssetIds: []string{"med_1"}, Durations: []float64{5}, Kinds: []string{"image"},
			Layouts: []json.RawMessage{json.RawMessage("null")},
		})
	})
	if pgCode(err) != "23503" {
		t.Errorf("a playlist of org B naming org A's media: %v, want a foreign-key violation", err)
	}

	// Publishing snapshots without changing the version; the snapshot is
	// found by what it shows.
	f.must(t, func(q *contentdb.Queries) error {
		p, err := q.PublishPlaylist(ctx, contentdb.PublishPlaylistParams{
			OrgID: f.org, ID: "pl_1",
			Published: json.RawMessage(`{"id":"pl_1","items":[{"asset_id":"med_1"}]}`),
		})
		if err != nil {
			return err
		}
		if p.Status != "published" || p.Version != 1 || p.PublishedVersion == nil || *p.PublishedVersion != 1 {
			t.Errorf("published: %+v", p)
		}
		names, err := q.PublishedPlaylistsUsingMedia(ctx, contentdb.PublishedPlaylistsUsingMediaParams{OrgID: f.org, MediaID: "med_1"})
		if err != nil || len(names) != 1 || names[0] != "Lunch" {
			t.Errorf("published playlists using med_1: %v %v", names, err)
		}
		return nil
	})
}

// Layout zones point at content of the same organization only; published
// layouts are found by what their zones show.
func TestTypedLayoutZones(t *testing.T) {
	f := newContentFixture(t)
	ctx := context.Background()
	f.must(t, func(q *contentdb.Queries) error {
		if _, err := q.InsertWidget(ctx, contentdb.InsertWidgetParams{
			OrgID: f.org, ID: "wdg_1", Name: "Clock",
			Type: "clock", Config: json.RawMessage(`{}`),
		}); err != nil {
			return err
		}
		if _, err := q.InsertLayout(ctx, contentdb.InsertLayoutParams{
			OrgID: f.org, ID: "lay_1", Name: "Split",
			Template: "split",
		}); err != nil {
			return err
		}
		if err := q.InsertLayoutZones(ctx, contentdb.InsertLayoutZonesParams{
			OrgID: f.org, LayoutID: "lay_1", Ids: []string{"z1", "z2"}, Positions: []int32{0, 1},
			Names: []string{"Left", "Right"}, Xs: []float64{0, 50}, Ys: []float64{0, 0}, Ws: []float64{50, 50},
			Hs: []float64{100, 100}, ZoneTypes: []string{"widget", "content"}, FitModes: []string{"contain", "cover"},
			PlaylistIds: []string{"", ""}, MediaIds: []string{"", ""}, WidgetIds: []string{"wdg_1", ""},
			BackgroundColors: []string{"", "#000"}, ZIndexes: []int32{0, 1},
		}); err != nil {
			return err
		}
		zones, err := q.ListLayoutZones(ctx, contentdb.ListLayoutZonesParams{OrgID: f.org, LayoutIds: []string{"lay_1"}})
		if err != nil || len(zones) != 2 || zones[0].WidgetID == nil || zones[1].WidgetID != nil {
			t.Errorf("zones: %+v %v", zones, err)
		}
		if _, err := q.PublishLayout(ctx, contentdb.PublishLayoutParams{
			OrgID: f.org, ID: "lay_1",
			Published: json.RawMessage(`{"zones":[{"id":"z1","widget_id":"wdg_1"}]}`),
		}); err != nil {
			return err
		}
		ids, err := q.PublishedLayoutsShowing(ctx, contentdb.PublishedLayoutsShowingParams{OrgID: f.org, Field: "widget_id", Ref: "wdg_1"})
		if err != nil || len(ids) != 1 || ids[0] != "lay_1" {
			t.Errorf("layouts showing wdg_1: %v %v", ids, err)
		}
		return nil
	})
	err := f.do(t, f.org, func(q *contentdb.Queries) error {
		_, err := q.DeleteWidget(ctx, contentdb.DeleteWidgetParams{OrgID: f.org, ID: "wdg_1"})
		return err
	})
	if pgCode(err) != "23503" {
		t.Errorf("deleting a widget a zone shows: %v, want a foreign-key violation", err)
	}
}

// Groups are derived from devices.group_id; schedules and walls follow a
// screen out of its organization.
func TestTypedGroupsSchedulesAndWalls(t *testing.T) {
	f := newContentFixture(t)
	ctx := context.Background()
	f.must(t, func(q *contentdb.Queries) error {
		if _, err := q.InsertGroup(ctx, contentdb.InsertGroupParams{OrgID: f.org, ID: "grp_1", Name: "Lobby"}); err != nil {
			return err
		}
		if err := q.SetGroupDevices(ctx, contentdb.SetGroupDevicesParams{OrgID: f.org, GroupID: "grp_1", DeviceIds: []string{f.device}}); err != nil {
			return err
		}
		ids, err := q.GroupDeviceIDs(ctx, contentdb.GroupDeviceIDsParams{OrgID: f.org, GroupID: "grp_1"})
		if err != nil || len(ids) != 1 {
			t.Errorf("group screens: %v %v", ids, err)
		}
		if _, err := q.InsertPlaylist(ctx, contentdb.InsertPlaylistParams{OrgID: f.org, ID: "pl_1", Name: "P"}); err != nil {
			return err
		}
		pl1 := "pl_1"
		if _, err := q.InsertSchedule(ctx, contentdb.InsertScheduleParams{
			OrgID: f.org, ID: "sch_1", Name: "Mornings",
			PlaylistID: &pl1, Days: []int16{1, 2}, StartTime: "08:00", EndTime: "11:00",
		}); err != nil {
			return err
		}
		if err := q.SetScheduleDevices(ctx, contentdb.SetScheduleDevicesParams{OrgID: f.org, ScheduleID: "sch_1", DeviceIds: []string{f.device}}); err != nil {
			return err
		}
		if err := q.SetScheduleGroups(ctx, contentdb.SetScheduleGroupsParams{OrgID: f.org, ScheduleID: "sch_1", GroupIds: []string{"grp_1"}}); err != nil {
			return err
		}
		if _, err := q.InsertWall(ctx, contentdb.InsertWallParams{OrgID: f.org, ID: "wall_1", Name: "W", Rows: 1, Cols: 2}); err != nil {
			return err
		}
		return q.InsertWallPanels(ctx, contentdb.InsertWallPanelsParams{
			OrgID: f.org, WallID: "wall_1",
			Rows: []int32{0, 0}, Cols: []int32{0, 1}, DeviceIds: []string{f.device, ""},
		})
	})

	// The playlist a schedule shows cannot be deleted from under it.
	err := f.do(t, f.org, func(q *contentdb.Queries) error {
		_, err := q.DeletePlaylist(ctx, contentdb.DeletePlaylistParams{OrgID: f.org, ID: "pl_1"})
		return err
	})
	if pgCode(err) != "23503" {
		t.Errorf("deleting a scheduled playlist: %v, want a foreign-key violation", err)
	}

	// The screen goes back to inventory: it leaves the group, the schedule
	// and the wall.
	if _, err := f.s.ReturnToInventory(ctx, f.device); err != nil {
		t.Fatal(err)
	}
	f.must(t, func(q *contentdb.Queries) error {
		sd, err := q.ListScheduleDevices(ctx, contentdb.ListScheduleDevicesParams{OrgID: f.org, ScheduleIds: []string{"sch_1"}})
		if err != nil || len(sd) != 0 {
			t.Errorf("schedule screens after the screen left: %v %v", sd, err)
		}
		panels, err := q.ListWallPanels(ctx, contentdb.ListWallPanelsParams{OrgID: f.org, WallIds: []string{"wall_1"}})
		if err != nil || len(panels) != 2 || panels[0].DeviceID != nil {
			t.Errorf("wall panels after the screen left: %+v %v", panels, err)
		}
		groups, err := q.ListGroups(ctx, contentdb.ListGroupsParams{OrgID: f.org, Lim: 10})
		if err != nil || len(groups) != 1 || len(groups[0].DeviceIds) != 0 {
			t.Errorf("groups after the screen left: %+v %v", groups, err)
		}
		return nil
	})
}

// One open approval per playlist or layout; a decided one stays decided.
func TestTypedApprovals(t *testing.T) {
	f := newContentFixture(t)
	ctx := context.Background()
	pl := "pl_1"
	f.must(t, func(q *contentdb.Queries) error {
		if _, err := q.InsertPlaylist(ctx, contentdb.InsertPlaylistParams{OrgID: f.org, ID: pl, Name: "P"}); err != nil {
			return err
		}
		_, err := q.InsertApproval(ctx, contentdb.InsertApprovalParams{
			OrgID: f.org, ID: "apr_1", ResourceType: "playlist",
			PlaylistID: &pl, ResourceVersion: 1, Requester: "ed@a.test",
		})
		return err
	})
	err := f.do(t, f.org, func(q *contentdb.Queries) error {
		_, err := q.InsertApproval(ctx, contentdb.InsertApprovalParams{
			OrgID: f.org, ID: "apr_2", ResourceType: "playlist",
			PlaylistID: &pl, ResourceVersion: 1, Requester: "ed@a.test",
		})
		return err
	})
	if pgCode(err) != "23505" {
		t.Errorf("a second open approval: %v, want a unique violation", err)
	}
	f.must(t, func(q *contentdb.Queries) error {
		a, err := q.DecideApproval(ctx, contentdb.DecideApprovalParams{OrgID: f.org, ID: "apr_1", Status: "approved", Reviewer: "pub@a.test"})
		if err != nil || a.DecidedAt == nil {
			t.Errorf("decide: %+v %v", a, err)
		}
		if _, err := q.DecideApproval(ctx, contentdb.DecideApprovalParams{OrgID: f.org, ID: "apr_1", Status: "rejected"}); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("deciding again: %v, want no row", err)
		}
		got, err := q.GetApproval(ctx, contentdb.GetApprovalParams{OrgID: f.org, ID: "apr_1"})
		if err != nil || got.ResourceName != "P" || got.Approval.Status != "approved" {
			t.Errorf("get approval: %+v %v", got, err)
		}
		// Decided, the playlist may be asked about again.
		_, err = q.InsertApproval(ctx, contentdb.InsertApprovalParams{
			OrgID: f.org, ID: "apr_3", ResourceType: "playlist",
			PlaylistID: &pl, ResourceVersion: 1, Requester: "ed@a.test",
		})
		return err
	})
}
