package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// Widgets, groups and schedules: what shows on screens besides playlists
// and layouts, and which screens it shows on.

// ── Widgets ──────────────────────────────────────────────────────────

func toWidget(w *contentdb.Widget) Widget {
	out := Widget{
		ID: w.ID, Name: w.Name, Type: w.Type, Config: map[string]any{}, Version: w.Version,
		CreatedAt: rfc3339(w.CreatedAt), UpdatedAt: rfc3339(w.UpdatedAt),
	}
	_ = json.Unmarshal(w.Config, &out.Config)
	if out.Config == nil {
		out.Config = map[string]any{}
	}
	return out
}

func widgetConfig(c map[string]any) (json.RawMessage, error) {
	if c == nil {
		c = map[string]any{}
	}
	return json.Marshal(c)
}

func (s *server) listWidgets(ctx context.Context, in *PageParams) (*PageOutput[Widget], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var rows []*contentdb.Widget
	err = s.content(ctx, func(q *contentdb.Queries) (err error) {
		rows, err = q.ListWidgets(ctx, contentdb.ListWidgetsParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, next := pageRows(rows, limit, func(r *contentdb.Widget) (time.Time, string) { return r.UpdatedAt, r.ID })
	out := make([]Widget, len(rows))
	for i, r := range rows {
		out[i] = toWidget(r)
	}
	return pageOf(out, next), nil
}

func (s *server) getWidget(ctx context.Context, in *idInput) (*bodyOut[Widget], error) {
	var w *contentdb.Widget
	err := s.content(ctx, func(q *contentdb.Queries) (err error) {
		w, err = q.GetWidget(ctx, contentdb.GetWidgetParams{OrgID: orgID(ctx), ID: in.ID})
		return found(err, "The widget")
	})
	if err != nil {
		return nil, err
	}
	return withETag(toWidget(w), w.Version), nil
}

func (s *server) createWidget(ctx context.Context, in *createIn[WidgetCreate]) (*bodyOut[Widget], error) {
	cfg, err := widgetConfig(in.Body.Config)
	if err != nil {
		return nil, err
	}
	var w *contentdb.Widget
	err = s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) (err error) {
		w, err = q.InsertWidget(ctx, contentdb.InsertWidgetParams{
			OrgID: orgID(ctx), ID: ids.New("wdg"),
			Name: strings.TrimSpace(in.Body.Name), Type: in.Body.Type, Config: cfg,
		})
		if err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "widget.created", "widget", w.ID, map[string]any{"name": w.Name, "type": w.Type})
	})
	if err != nil {
		return nil, err
	}
	return withETag(toWidget(w), w.Version), nil
}

// updateWidget changes a widget; published layouts showing it are pushed
// again, since a zone shows its widget live.
func (s *server) updateWidget(ctx context.Context, in *patchIn[WidgetPatch]) (*bodyOut[Widget], error) {
	var w *contentdb.Widget
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockWidget(ctx, contentdb.LockWidgetParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The widget")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		p := contentdb.UpdateWidgetParams{OrgID: orgID(ctx), ID: in.ID, Name: cur.Name, Type: cur.Type, Config: cur.Config}
		if in.Body.Name != nil {
			p.Name = strings.TrimSpace(*in.Body.Name)
		}
		if in.Body.Type != nil {
			p.Type = *in.Body.Type
		}
		if in.Body.Config != nil {
			if p.Config, err = widgetConfig(*in.Body.Config); err != nil {
				return err
			}
		}
		if w, err = q.UpdateWidget(ctx, p); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "widget.updated", "widget", w.ID, map[string]any{"name": w.Name})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushLayoutsUsing(ctx, orgID(ctx), "widget_id", in.ID)
	return withETag(toWidget(w), w.Version), nil
}

func (s *server) deleteWidget(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockWidget(ctx, contentdb.LockWidgetParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The widget")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		names, err := q.PublishedLayoutsUsingWidget(ctx, contentdb.PublishedLayoutsUsingWidgetParams{OrgID: orgID(ctx), WidgetID: in.ID})
		if err != nil {
			return err
		}
		if len(names) > 0 {
			return inUse("The published layout " + quoteList(names) + " shows it. Publish it without this first.")
		}
		if err := gone("The widget")(q.DeleteWidget(ctx, contentdb.DeleteWidgetParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "widget.deleted", "widget", in.ID, map[string]any{"name": cur.Name})
	})
}

// ── Screens the caller may target ────────────────────────────────────

// targetDevices checks the screens a group, schedule or wall is to target
// and returns the list to store. Every id must name a screen of the
// caller's organization; one the target does not already have (current)
// must be in the caller's workspaces. A member limited to some workspaces
// cannot see the others' screens, so when keep is set the target's current
// screens outside their workspaces stay, whatever the request lists.
func (s *server) targetDevices(ctx context.Context, tx *store.Store, deviceIDs, current []string, keep bool) ([]string, error) {
	all := append(slices.Clone(deviceIDs), current...)
	where, err := tx.DeviceWorkspaces(ctx, orgID(ctx), all)
	if err != nil {
		return nil, err
	}
	out := nonNil(slices.Clone(deviceIDs))
	for _, id := range deviceIDs {
		ws, ok := where[id]
		if !ok || (!slices.Contains(current, id) && !inScope(ctx, ws)) {
			return nil, problem(http.StatusBadRequest, CodeInvalidReference, "A referenced screen does not exist in this organization.")
		}
	}
	if keep {
		for _, id := range current {
			if ws, ok := where[id]; ok && !inScope(ctx, ws) && !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	return out, nil
}

func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// ── Groups ───────────────────────────────────────────────────────────

func toGroup(g *contentdb.DeviceGroup, deviceIDs []string) Group {
	return Group{
		ID: g.ID, Name: g.Name, DeviceIDs: nonNil(deviceIDs), Version: g.Version,
		CreatedAt: rfc3339(g.CreatedAt), UpdatedAt: rfc3339(g.UpdatedAt),
	}
}

func (s *server) listGroups(ctx context.Context, in *PageParams) (*PageOutput[Group], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var rows []*contentdb.ListGroupsRow
	err = s.content(ctx, func(q *contentdb.Queries) (err error) {
		rows, err = q.ListGroups(ctx, contentdb.ListGroupsParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, next := pageRows(rows, limit, func(r *contentdb.ListGroupsRow) (time.Time, string) {
		return r.DeviceGroup.UpdatedAt, r.DeviceGroup.ID
	})
	out := make([]Group, len(rows))
	for i, r := range rows {
		out[i] = toGroup(&r.DeviceGroup, r.DeviceIds)
	}
	return pageOf(out, next), nil
}

// setGroupDevices makes deviceIDs the group's screens (keeping those the
// caller cannot see).
func (s *server) setGroupDevices(ctx context.Context, tx *store.Store, q *contentdb.Queries, groupID string, deviceIDs []string) error {
	current, err := q.GroupDeviceIDs(ctx, contentdb.GroupDeviceIDsParams{OrgID: orgID(ctx), GroupID: groupID})
	if err != nil {
		return err
	}
	if deviceIDs, err = s.targetDevices(ctx, tx, deviceIDs, current, true); err != nil {
		return err
	}
	return q.SetGroupDevices(ctx, contentdb.SetGroupDevicesParams{OrgID: orgID(ctx), GroupID: groupID, DeviceIds: deviceIDs})
}

func (s *server) createGroup(ctx context.Context, in *createIn[GroupCreate]) (*bodyOut[Group], error) {
	var out Group
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		g, err := q.InsertGroup(ctx, contentdb.InsertGroupParams{OrgID: orgID(ctx), ID: ids.New("grp"), Name: strings.TrimSpace(in.Body.Name)})
		if err != nil {
			return err
		}
		if err := s.setGroupDevices(ctx, tx, q, g.ID, in.Body.DeviceIDs); err != nil {
			return err
		}
		devices, err := q.GroupDeviceIDs(ctx, contentdb.GroupDeviceIDsParams{OrgID: orgID(ctx), GroupID: g.ID})
		if err != nil {
			return err
		}
		out = toGroup(g, devices)
		return s.auditIn(ctx, tx, orgID(ctx), "group.created", "group", g.ID, map[string]any{"name": g.Name})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func (s *server) updateGroup(ctx context.Context, in *patchIn[GroupPatch]) (*bodyOut[Group], error) {
	var out Group
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockGroup(ctx, contentdb.LockGroupParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The group")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		name := cur.Name
		if in.Body.Name != nil {
			name = strings.TrimSpace(*in.Body.Name)
		}
		g, err := q.UpdateGroup(ctx, contentdb.UpdateGroupParams{OrgID: orgID(ctx), ID: in.ID, Name: name})
		if err != nil {
			return err
		}
		if in.Body.DeviceIDs != nil {
			if err := s.setGroupDevices(ctx, tx, q, in.ID, *in.Body.DeviceIDs); err != nil {
				return err
			}
		}
		devices, err := q.GroupDeviceIDs(ctx, contentdb.GroupDeviceIDsParams{OrgID: orgID(ctx), GroupID: in.ID})
		if err != nil {
			return err
		}
		out = toGroup(g, devices)
		return s.auditIn(ctx, tx, orgID(ctx), "group.updated", "group", g.ID, map[string]any{"name": g.Name})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

// deleteGroup removes a group: its screens stay, in no group, and schedules
// no longer target it.
func (s *server) deleteGroup(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockGroup(ctx, contentdb.LockGroupParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The group")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if err := gone("The group")(q.DeleteGroup(ctx, contentdb.DeleteGroupParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "group.deleted", "group", in.ID, map[string]any{"name": cur.Name})
	})
	if err == nil {
		s.push.PushOrg(ctx, orgID(ctx))
	}
	return nil, err
}

// ── Schedules ────────────────────────────────────────────────────────

func toSchedule(sc *contentdb.Schedule, deviceIDs, groupIDs []string) Schedule {
	days := make([]int, len(sc.Days))
	for i, d := range sc.Days {
		days[i] = int(d)
	}
	return Schedule{
		ID: sc.ID, Name: sc.Name, PlaylistID: sc.PlaylistID, LayoutID: sc.LayoutID,
		DeviceIDs: nonNil(deviceIDs), GroupIDs: nonNil(groupIDs),
		Days: days, Start: sc.StartTime, End: sc.EndTime, Timezone: sc.Timezone, Version: sc.Version,
		CreatedAt: rfc3339(sc.CreatedAt), UpdatedAt: rfc3339(sc.UpdatedAt),
	}
}

func scheduleTargetSet(playlistID, layoutID *string) (hasPl, hasLay bool, pl, lay string) {
	if playlistID != nil && strings.TrimSpace(*playlistID) != "" {
		hasPl, pl = true, strings.TrimSpace(*playlistID)
	}
	if layoutID != nil && strings.TrimSpace(*layoutID) != "" {
		hasLay, lay = true, strings.TrimSpace(*layoutID)
	}
	return hasPl, hasLay, pl, lay
}

func scheduleTargetFields(playlistID, layoutID *string) (*string, *string, error) {
	hasPl, hasLay, pl, lay := scheduleTargetSet(playlistID, layoutID)
	switch {
	case hasPl && hasLay:
		return nil, nil, problem(http.StatusBadRequest, CodeValidation, "Set playlist_id or layout_id, not both.")
	case !hasPl && !hasLay:
		return nil, nil, problem(http.StatusBadRequest, CodeValidation, "Set playlist_id or layout_id.")
	}
	if hasPl {
		return &pl, nil, nil
	}
	return nil, &lay, nil
}

func (s *server) validateScheduleTarget(ctx context.Context, q *contentdb.Queries, playlistID, layoutID *string) error {
	pl, lay, err := scheduleTargetFields(playlistID, layoutID)
	if err != nil {
		return err
	}
	org := orgID(ctx)
	if pl != nil {
		if _, err := q.GetPlaylist(ctx, contentdb.GetPlaylistParams{OrgID: org, ID: *pl}); err != nil {
			return found(err, "The playlist")
		}
		return nil
	}
	layRow, err := q.GetLayout(ctx, contentdb.GetLayoutParams{OrgID: org, ID: *lay})
	if err != nil {
		return found(err, "The layout")
	}
	if layRow.Published == nil || len(layRow.Published) == 0 {
		return problem(http.StatusConflict, CodeConflict, "Publish the layout before scheduling it.")
	}
	return nil
}

func mergeScheduleTarget(cur *contentdb.Schedule, patchPlaylist, patchLayout *string) (playlistID, layoutID *string, err error) {
	pl, lay := cur.PlaylistID, cur.LayoutID
	if patchPlaylist != nil {
		pl, lay = nil, nil
		if strings.TrimSpace(*patchPlaylist) != "" {
			v := strings.TrimSpace(*patchPlaylist)
			pl = &v
		}
	}
	if patchLayout != nil {
		pl, lay = nil, nil
		if strings.TrimSpace(*patchLayout) != "" {
			v := strings.TrimSpace(*patchLayout)
			lay = &v
		}
	}
	if patchPlaylist == nil && patchLayout == nil {
		return pl, lay, nil
	}
	return scheduleTargetFields(pl, lay)
}

func days16(days []int) []int16 {
	out := make([]int16, len(days))
	for i, d := range days {
		out[i] = int16(d) //nolint:gosec // G115: validated 0..6
	}
	return out
}

// scheduleTargets loads the screens and groups the given schedules target.
func scheduleTargets(ctx context.Context, q *contentdb.Queries, org string, scheduleIDs ...string) (devices, groups map[string][]string, err error) {
	sd, err := q.ListScheduleDevices(ctx, contentdb.ListScheduleDevicesParams{OrgID: org, ScheduleIds: scheduleIDs})
	if err != nil {
		return nil, nil, err
	}
	sg, err := q.ListScheduleGroups(ctx, contentdb.ListScheduleGroupsParams{OrgID: org, ScheduleIds: scheduleIDs})
	if err != nil {
		return nil, nil, err
	}
	devices, groups = map[string][]string{}, map[string][]string{}
	for _, r := range sd {
		devices[r.ScheduleID] = append(devices[r.ScheduleID], r.DeviceID)
	}
	for _, r := range sg {
		groups[r.ScheduleID] = append(groups[r.ScheduleID], r.GroupID)
	}
	return devices, groups, nil
}

func (s *server) listSchedules(ctx context.Context, in *PageParams) (*PageOutput[Schedule], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var out []Schedule
	var next *store.Cursor
	err = s.content(ctx, func(q *contentdb.Queries) error {
		rows, err := q.ListSchedules(ctx, contentdb.ListSchedulesParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		if err != nil {
			return err
		}
		rows, next = pageRows(rows, limit, func(r *contentdb.Schedule) (time.Time, string) { return r.UpdatedAt, r.ID })
		idList := make([]string, len(rows))
		for i, r := range rows {
			idList[i] = r.ID
		}
		devices, groups, err := scheduleTargets(ctx, q, orgID(ctx), idList...)
		if err != nil {
			return err
		}
		out = make([]Schedule, len(rows))
		for i, r := range rows {
			out[i] = toSchedule(r, devices[r.ID], groups[r.ID])
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pageOf(out, next), nil
}

// setScheduleTargets replaces the screens and/or groups a schedule targets
// (nil leaves one alone). Targets outside the organization are refused;
// screens the caller cannot see stay targeted.
func (s *server) setScheduleTargets(ctx context.Context, tx *store.Store, q *contentdb.Queries, id string, deviceIDs, groupIDs *[]string) error {
	if deviceIDs != nil {
		current, _, err := scheduleTargets(ctx, q, orgID(ctx), id)
		if err != nil {
			return err
		}
		devices, err := s.targetDevices(ctx, tx, *deviceIDs, current[id], true)
		if err != nil {
			return err
		}
		if err := q.SetScheduleDevices(ctx, contentdb.SetScheduleDevicesParams{OrgID: orgID(ctx), ScheduleID: id, DeviceIds: devices}); err != nil {
			return err
		}
	}
	if groupIDs != nil {
		if err := q.SetScheduleGroups(ctx, contentdb.SetScheduleGroupsParams{OrgID: orgID(ctx), ScheduleID: id, GroupIds: nonNil(*groupIDs)}); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) loadSchedule(ctx context.Context, q *contentdb.Queries, sc *contentdb.Schedule) (Schedule, error) {
	devices, groups, err := scheduleTargets(ctx, q, orgID(ctx), sc.ID)
	if err != nil {
		return Schedule{}, err
	}
	return toSchedule(sc, devices[sc.ID], groups[sc.ID]), nil
}

func (s *server) createSchedule(ctx context.Context, in *createIn[ScheduleCreate]) (*bodyOut[Schedule], error) {
	b := in.Body
	var out Schedule
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		pl, lay, err := scheduleTargetFields(b.PlaylistID, b.LayoutID)
		if err != nil {
			return err
		}
		if err := s.validateScheduleTarget(ctx, q, pl, lay); err != nil {
			return err
		}
		sc, err := q.InsertSchedule(ctx, contentdb.InsertScheduleParams{
			OrgID: orgID(ctx), ID: ids.New("sch"), Name: strings.TrimSpace(b.Name), PlaylistID: pl, LayoutID: lay,
			Days: days16(b.Days), StartTime: b.Start, EndTime: b.End, Timezone: b.Timezone,
		})
		if err != nil {
			return err
		}
		if err := s.setScheduleTargets(ctx, tx, q, sc.ID, &b.DeviceIDs, &b.GroupIDs); err != nil {
			return err
		}
		if out, err = s.loadSchedule(ctx, q, sc); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "schedule.created", "schedule", sc.ID, map[string]any{"name": sc.Name})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func (s *server) updateSchedule(ctx context.Context, in *patchIn[SchedulePatch]) (*bodyOut[Schedule], error) {
	b := in.Body
	var out Schedule
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockSchedule(ctx, contentdb.LockScheduleParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The schedule")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		pl, lay, err := mergeScheduleTarget(cur, b.PlaylistID, b.LayoutID)
		if err != nil {
			return err
		}
		if b.PlaylistID != nil || b.LayoutID != nil {
			if err := s.validateScheduleTarget(ctx, q, pl, lay); err != nil {
				return err
			}
		}
		p := contentdb.UpdateScheduleParams{
			OrgID: orgID(ctx), ID: in.ID, Name: cur.Name, PlaylistID: pl, LayoutID: lay,
			Days: cur.Days, StartTime: cur.StartTime, EndTime: cur.EndTime, Timezone: cur.Timezone,
		}
		if b.Name != nil {
			p.Name = strings.TrimSpace(*b.Name)
		}
		if b.Days != nil {
			p.Days = days16(*b.Days)
		}
		if b.Start != nil {
			p.StartTime = *b.Start
		}
		if b.End != nil {
			p.EndTime = *b.End
		}
		if b.Timezone != nil {
			p.Timezone = *b.Timezone
		}
		sc, err := q.UpdateSchedule(ctx, p)
		if err != nil {
			return err
		}
		if err := s.setScheduleTargets(ctx, tx, q, sc.ID, b.DeviceIDs, b.GroupIDs); err != nil {
			return err
		}
		if out, err = s.loadSchedule(ctx, q, sc); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "schedule.updated", "schedule", sc.ID, map[string]any{"name": sc.Name})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushOrg(ctx, orgID(ctx))
	return withETag(out, out.Version), nil
}

func (s *server) deleteSchedule(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockSchedule(ctx, contentdb.LockScheduleParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The schedule")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if err := gone("The schedule")(q.DeleteSchedule(ctx, contentdb.DeleteScheduleParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "schedule.deleted", "schedule", in.ID, map[string]any{"name": cur.Name})
	})
	if err == nil {
		s.push.PushOrg(ctx, orgID(ctx))
	}
	return nil, err
}
