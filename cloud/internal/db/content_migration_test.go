package db_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nexiq/signage/cloud/internal/db"
	"github.com/nexiq/signage/cloud/internal/testdb"
)

// Content written as JSON documents by the releases before P5 moves into
// the typed tables: good values as they were, bad ones repaired or
// dropped, nothing pointing across organizations or at what is gone, and
// screens showing what they showed.
func TestContentMovesOutOfRecords(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, testdb.NewEmpty(t), db.Options{Platform: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.MigrateUpTo(ctx, pool, 11); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO organizations (id, name, slug) VALUES ('org_a', 'A', 'org-a'), ('org_b', 'B', 'org-b')`,
		`INSERT INTO users (id, email, password_hash) VALUES ('usr_ed', 'ed@a.test', 'h')`,
		`INSERT INTO devices (id, org_id, name, playlist_id, layout_id, group_id) VALUES
			('dev_1', 'org_a', 'Lobby', 'pl_live', NULL, 'grp_gone'),
			('dev_2', 'org_a', 'Bar', 'pl_gone', 'lay_1', NULL),
			('dev_b', 'org_b', 'Theirs', NULL, NULL, NULL)`,
	} {
		mustExec(t, pool, q)
	}
	rec := func(org, kind, id, body string) {
		t.Helper()
		mustExec(t, pool, `INSERT INTO records (org_id, kind, id, body) VALUES ('`+org+`', '`+kind+`', '`+id+`', '`+body+`')`)
	}
	rec("org_a", "folder", "fld_1", `{"id":"fld_1","name":"Menus","created_at":"2026-01-02T03:04:05Z"}`)
	rec("org_b", "folder", "fld_b", `{"id":"fld_b","name":"Theirs"}`)
	rec("org_a", "media", "med_1", `{"id":"med_1","name":"Burger","url":"https://cdn.test/b.png","kind":"image","size":1200,"tags":["food"],"folder_id":"fld_1"}`)
	rec("org_a", "media", "med_vid", `{"id":"med_vid","name":"","url":"https://cdn.test/v.MP4?x=1","size":"big","folder_id":"fld_b","created_at":"not a time"}`)
	rec("org_b", "media", "med_b", `{"id":"med_b","name":"B","url":"https://cdn.test/theirs.png"}`)
	rec("org_a", "widget", "wdg_1", `{"id":"wdg_1","name":"Clock","type":"clock","config":{"timezone":"Europe/London"}}`)
	rec("org_a", "widget", "wdg_odd", `{"id":"wdg_odd","name":"Odd","type":"marquee","config":[1,2]}`)
	rec("org_a", "playlist", "pl_live", `{"id":"pl_live","name":"Lunch","status":"published","items":[
		{"id":"i1","asset_id":"med_1","duration_sec":7.6,"kind":"image"},
		{"asset_id":"med_b","duration_sec":5},
		{"asset_id":"med_missing","duration_sec":5},
		{"kind":"layout","duration_sec":99999,"layout":{"title":"Hi"}},
		"garbage"]}`)
	rec("org_a", "playlist", "pl_draft", `{"id":"pl_draft","name":"Draft","status":"draft","items":{"not":"a list"}}`)
	rec("org_a", "layout", "lay_1", `{"id":"lay_1","name":"Split","template":"split","zones":[
		{"id":"z","name":"Left","x":0,"y":0,"w":50,"h":100,"playlist_id":"pl_live"},
		{"id":"z","name":"Right","x":150,"y":-3,"w":50,"h":100,"widget_id":"wdg_1","media_id":"med_b","fit_mode":"stretch"}]}`)
	rec("org_a", "layout", "tpl_fullscreen", `{"id":"tpl_fullscreen","name":"Fullscreen","template":"fullscreen","is_template":true,"zones":[{"id":"z-full-1","w":100,"h":100}]}`)
	rec("org_a", "group", "grp_1", `{"id":"grp_1","name":"Front","device_ids":["dev_1","dev_b"]}`)
	rec("org_a", "schedule", "sch_1", `{"id":"sch_1","name":"Mornings","playlist_id":"pl_live","device_ids":["dev_1","dev_b"],"group_ids":["grp_1","grp_nope"],"days":[1,2,9,"x",2],"start":"08:00","end":"25:00","timezone":"Europe/London"}`)
	rec("org_a", "schedule", "sch_orphan", `{"id":"sch_orphan","name":"Orphan","playlist_id":"pl_gone","days":[1],"start":"08:00","end":"09:00"}`)
	rec("org_a", "schedule", "sch_nodays", `{"id":"sch_nodays","name":"Never","playlist_id":"pl_live","days":[],"start":"08:00","end":"09:00"}`)
	rec("org_a", "approval", "apr_old", `{"id":"apr_old","resource_type":"playlist","resource_id":"pl_draft","status":"pending","requester":"ED@a.test","note":"first"}`)
	rec("org_a", "approval", "apr_new", `{"id":"apr_new","resource_type":"playlist","resource_id":"pl_draft","status":"pending","requester":"ed@a.test","note":"second"}`)
	rec("org_a", "approval", "apr_done", `{"id":"apr_done","resource_type":"layout","resource_id":"lay_1","status":"approved","reviewer":"boss@a.test","decided_at":"2026-02-02T00:00:00Z"}`)
	rec("org_a", "approval", "apr_gone", `{"id":"apr_gone","resource_type":"playlist","resource_id":"pl_gone","status":"pending"}`)
	rec("org_a", "wall", "wall_1", `{"id":"wall_1","name":"Wall","rows":1,"cols":3,"bezel_mm":3.5,"device_ids":["dev_1","dev_b","dev_1"]}`)
	rec("org_a", "mesh_server", "mesh_1", `{"id":"mesh_1","name":"Hub","role":"hub","status":"weird","consent":true}`)
	rec("org_a", "activity", "evt_1", `{"id":"evt_1","action":"x"}`)
	// Records updated later sort first: make apr_new the newer request.
	mustExec(t, pool, `UPDATE records SET updated_at = now() + interval '1 minute' WHERE id = 'apr_new'`)

	if err := db.Migrate(ctx, pool, quiet); err != nil {
		t.Fatal(err)
	}

	var exists bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('records') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("records still exists (%v)", err)
	}

	// Media: kept as it was; repaired where it could not stay.
	type media struct {
		name, kind, url, folder string
		size                    int64
		tags                    []string
	}
	got := map[string]media{}
	rows, err := pool.Query(ctx, `SELECT id, name, kind, url, coalesce(folder_id, ''), size, tags FROM media_assets`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		var m media
		if err := rows.Scan(&id, &m.name, &m.kind, &m.url, &m.folder, &m.size, &m.tags); err != nil {
			t.Fatal(err)
		}
		got[id] = m
	}
	rows.Close()
	if m := got["med_1"]; m.name != "Burger" || m.kind != "image" || m.folder != "fld_1" || m.size != 1200 || len(m.tags) != 1 {
		t.Errorf("med_1: %+v", m)
	}
	if m := got["med_vid"]; m.name != "Untitled" || m.kind != "video" || m.folder != "" || m.size != 0 {
		t.Errorf("med_vid (another org's folder, a video by its URL): %+v", m)
	}
	if len(got) != 3 {
		t.Errorf("media: %d rows, want 3", len(got))
	}

	// Playlist items: the other org's and missing media are dropped, the
	// rest renumbered; the published snapshot resolves media URLs.
	var items int
	var positions []int32
	if err := pool.QueryRow(ctx, `SELECT count(*), array_agg(position ORDER BY position) FROM playlist_items WHERE playlist_id = 'pl_live'`).Scan(&items, &positions); err != nil {
		t.Fatal(err)
	}
	if items != 2 || positions[0] != 0 || positions[1] != 1 {
		t.Errorf("pl_live items: %d at %v, want 2 at 0,1", items, positions)
	}
	var status string
	var published []byte
	if err := pool.QueryRow(ctx, `SELECT status, published FROM playlists WHERE id = 'pl_live'`).Scan(&status, &published); err != nil {
		t.Fatal(err)
	}
	var snap struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(published, &snap); err != nil {
		t.Fatal(err)
	}
	if status != "published" || len(snap.Items) != 2 || snap.Items[0]["url"] != "https://cdn.test/b.png" ||
		snap.Items[0]["duration_sec"] != float64(8) || snap.Items[1]["duration_sec"] != float64(86400) ||
		snap.Items[1]["kind"] != "layout" {
		t.Errorf("pl_live: %s %s", status, published)
	}
	var draftStatus string
	var draftPublished []byte
	if err := pool.QueryRow(ctx, `SELECT status, published FROM playlists WHERE id = 'pl_draft'`).Scan(&draftStatus, &draftPublished); err != nil || draftStatus != "draft" || draftPublished != nil {
		t.Errorf("pl_draft: %s %s %v", draftStatus, draftPublished, err)
	}

	// Layout zones: unique ids, clamped geometry, only this org's content.
	type zone struct {
		id, fit          string
		x, y             float64
		playlist, widget *string
		media            *string
	}
	var zones []zone
	rows, err = pool.Query(ctx, `SELECT id, fit_mode, x, y, playlist_id, widget_id, media_id FROM layout_zones WHERE layout_id = 'lay_1' ORDER BY position`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var z zone
		if err := rows.Scan(&z.id, &z.fit, &z.x, &z.y, &z.playlist, &z.widget, &z.media); err != nil {
			t.Fatal(err)
		}
		zones = append(zones, z)
	}
	rows.Close()
	if len(zones) != 2 || zones[0].id == zones[1].id || zones[1].x != 100 || zones[1].y != 0 ||
		zones[1].fit != "contain" || zones[0].playlist == nil || zones[1].widget == nil || zones[1].media != nil {
		t.Errorf("lay_1 zones: %+v", zones)
	}
	var layStatus, tplStatus string
	if err := pool.QueryRow(ctx, `SELECT (SELECT status FROM layouts WHERE id = 'lay_1'), (SELECT status FROM layouts WHERE id = 'tpl_fullscreen')`).Scan(&layStatus, &tplStatus); err != nil ||
		layStatus != "published" || tplStatus != "draft" {
		t.Errorf("layout status: lay_1 %s, template %s (%v)", layStatus, tplStatus, err)
	}

	// Screens: dangling references cleared, groups from group documents.
	type dev struct{ playlist, layout, group *string }
	devs := map[string]dev{}
	rows, err = pool.Query(ctx, `SELECT id, playlist_id, layout_id, group_id FROM devices`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		var d dev
		if err := rows.Scan(&id, &d.playlist, &d.layout, &d.group); err != nil {
			t.Fatal(err)
		}
		devs[id] = d
	}
	rows.Close()
	if d := devs["dev_1"]; d.playlist == nil || *d.playlist != "pl_live" || d.group == nil || *d.group != "grp_1" {
		t.Errorf("dev_1: %+v", d)
	}
	if d := devs["dev_2"]; d.playlist != nil || d.layout == nil {
		t.Errorf("dev_2 (a missing playlist): %+v", d)
	}
	if d := devs["dev_b"]; d.group != nil {
		t.Errorf("dev_b joined org_a's group: %+v", d)
	}

	// Schedules: only valid ones, with this org's targets and real days.
	var scheduleIDs []string
	if err := pool.QueryRow(ctx, `SELECT array_agg(id ORDER BY id) FROM schedules`).Scan(&scheduleIDs); err != nil || len(scheduleIDs) != 1 || scheduleIDs[0] != "sch_1" {
		t.Errorf("schedules: %v %v", scheduleIDs, err)
	}
	var days []int16
	var end string
	var targetDevices, targetGroups int
	if err := pool.QueryRow(ctx, `SELECT days, end_time,
		(SELECT count(*) FROM schedule_devices WHERE schedule_id = 'sch_1'),
		(SELECT count(*) FROM schedule_groups WHERE schedule_id = 'sch_1')
		FROM schedules WHERE id = 'sch_1'`).Scan(&days, &end, &targetDevices, &targetGroups); err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 || days[0] != 1 || days[1] != 2 || end != "23:59" || targetDevices != 1 || targetGroups != 1 {
		t.Errorf("sch_1: days %v end %s devices %d groups %d", days, end, targetDevices, targetGroups)
	}

	// Approvals: one open per resource (the newest), requester linked to
	// the account, decided ones keep their decision.
	apr := map[string][2]string{}
	rows, err = pool.Query(ctx, `SELECT id, status, coalesce(requester_id, '') FROM approvals`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id, st, req string
		if err := rows.Scan(&id, &st, &req); err != nil {
			t.Fatal(err)
		}
		apr[id] = [2]string{st, req}
	}
	rows.Close()
	if apr["apr_new"] != [2]string{"pending", "usr_ed"} || apr["apr_old"][0] != "rejected" ||
		apr["apr_done"][0] != "approved" || len(apr) != 3 {
		t.Errorf("approvals: %v", apr)
	}

	// Walls: a panel per grid cell; this org's screens, each once.
	var panels, placed int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(device_id) FROM wall_panels WHERE wall_id = 'wall_1'`).Scan(&panels, &placed); err != nil ||
		panels != 3 || placed != 1 {
		t.Errorf("wall panels: %d, %d placed (%v)", panels, placed, err)
	}

	// Mesh and widgets: unknown values take the defaults.
	var meshStatus, widgetType string
	var consent bool
	var cfg []byte
	if err := pool.QueryRow(ctx, `SELECT (SELECT status FROM mesh_servers WHERE id = 'mesh_1'), (SELECT consent FROM mesh_servers WHERE id = 'mesh_1'),
		(SELECT type FROM widgets WHERE id = 'wdg_odd'), (SELECT config FROM widgets WHERE id = 'wdg_odd')`).Scan(&meshStatus, &consent, &widgetType, &cfg); err != nil ||
		meshStatus != "pending" || !consent || widgetType != "text" || string(cfg) != "{}" {
		t.Errorf("mesh %s %v, widget %s %s (%v)", meshStatus, consent, widgetType, cfg, err)
	}
}
