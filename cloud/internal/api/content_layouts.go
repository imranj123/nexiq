package api

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

func toZone(z *contentdb.LayoutZone) Zone {
	return Zone{
		ID: z.ID, Name: z.Name, X: z.X, Y: z.Y, W: z.W, H: z.H, ZoneType: z.ZoneType, FitMode: z.FitMode,
		PlaylistID: z.PlaylistID, MediaID: z.MediaID, WidgetID: z.WidgetID,
		BackgroundColor: z.BackgroundColor, ZIndex: int(z.ZIndex),
	}
}

func toLayout(l *contentdb.Layout, zones []*contentdb.LayoutZone) Layout {
	out := Layout{
		ID: l.ID, Name: l.Name, Template: l.Template, IsTemplate: l.IsTemplate, Status: l.Status,
		Zones:                 make([]Zone, 0, len(zones)),
		HasUnpublishedChanges: l.PublishedVersion != nil && *l.PublishedVersion != l.Version,
		PublishedAt:           optTime(l.PublishedAt),
		Version:               l.Version, CreatedAt: rfc3339(l.CreatedAt), UpdatedAt: rfc3339(l.UpdatedAt),
	}
	for _, z := range zones {
		out.Zones = append(out.Zones, toZone(z))
	}
	return out
}

func layoutZones(ctx context.Context, q *contentdb.Queries, org string, layoutIDs ...string) (map[string][]*contentdb.LayoutZone, error) {
	rows, err := q.ListLayoutZones(ctx, contentdb.ListLayoutZonesParams{OrgID: org, LayoutIds: layoutIDs})
	if err != nil {
		return nil, err
	}
	by := map[string][]*contentdb.LayoutZone{}
	for _, r := range rows {
		by[r.LayoutID] = append(by[r.LayoutID], r)
	}
	return by, nil
}

// writeZones replaces a layout's zones. A zone naming a playlist, media or
// widget that is not this organization's is refused by the database.
func writeZones(ctx context.Context, q *contentdb.Queries, org, layoutID string, zones []Zone) error {
	if err := q.DeleteLayoutZones(ctx, contentdb.DeleteLayoutZonesParams{OrgID: org, LayoutID: layoutID}); err != nil {
		return err
	}
	if len(zones) == 0 {
		return nil
	}
	p := contentdb.InsertLayoutZonesParams{OrgID: org, LayoutID: layoutID}
	for i, z := range zones {
		zoneType, fit := z.ZoneType, z.FitMode
		if zoneType == "" {
			zoneType = "content"
		}
		if fit == "" {
			fit = "contain"
		}
		p.Ids = append(p.Ids, z.ID)
		p.Positions = append(p.Positions, int32(i)) //nolint:gosec // G115: at most 32 zones
		p.Names = append(p.Names, z.Name)
		p.Xs, p.Ys, p.Ws, p.Hs = append(p.Xs, z.X), append(p.Ys, z.Y), append(p.Ws, z.W), append(p.Hs, z.H)
		p.ZoneTypes = append(p.ZoneTypes, zoneType)
		p.FitModes = append(p.FitModes, fit)
		p.PlaylistIds = append(p.PlaylistIds, deref(z.PlaylistID))
		p.MediaIds = append(p.MediaIds, deref(z.MediaID))
		p.WidgetIds = append(p.WidgetIds, deref(z.WidgetID))
		p.BackgroundColors = append(p.BackgroundColors, z.BackgroundColor)
		p.ZIndexes = append(p.ZIndexes, int32(z.ZIndex)) //nolint:gosec // G115: 0..1000
	}
	return q.InsertLayoutZones(ctx, p)
}

// layoutSnapshot is what a screen is sent for a published layout: its
// zones, each naming what it shows. The Pusher expands them (widgets and
// media live, playlists as published). Migration 00012 builds the same
// shape.
type layoutSnapshot struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Zones []Zone `json:"zones"`
}

// publishLayout copies a layout's working copy into the snapshot screens
// show. The row must be locked.
func publishLayout(ctx context.Context, q *contentdb.Queries, org string, cur *contentdb.Layout) (*contentdb.Layout, error) {
	if cur.IsTemplate {
		return nil, errTemplateReadOnly
	}
	by, err := layoutZones(ctx, q, org, cur.ID)
	if err != nil {
		return nil, err
	}
	snap := layoutSnapshot{ID: cur.ID, Name: cur.Name, Zones: make([]Zone, 0, len(by[cur.ID]))}
	for _, z := range by[cur.ID] {
		snap.Zones = append(snap.Zones, toZone(z))
	}
	body, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	return q.PublishLayout(ctx, contentdb.PublishLayoutParams{OrgID: org, ID: cur.ID, Published: body})
}

// The built-in starting points an organization's layout list begins with.
var layoutTemplates = []struct {
	id, name, template string
	zones              []Zone
}{
	{"tpl_fullscreen", "Fullscreen", "fullscreen", []Zone{
		{ID: "z-full-1", Name: "Main", ZoneType: "content", FitMode: "contain", W: 100, H: 100},
	}},
	{"tpl_split", "Split", "split", []Zone{
		{ID: "z-split-1", Name: "Left", ZoneType: "content", FitMode: "contain", W: 50, H: 100},
		{ID: "z-split-2", Name: "Right", ZoneType: "content", FitMode: "contain", X: 50, W: 50, H: 100},
	}},
}

// ensureLayoutTemplates gives an organization with no layouts the built-in
// templates, so the layout picker is never empty.
func ensureLayoutTemplates(ctx context.Context, q *contentdb.Queries, org string) error {
	n, err := q.CountLayouts(ctx, contentdb.CountLayoutsParams{OrgID: org})
	if err != nil || n > 0 {
		return err
	}
	for _, t := range layoutTemplates {
		if _, err := q.InsertLayout(ctx, contentdb.InsertLayoutParams{OrgID: org, ID: t.id, Name: t.name, Template: t.template, IsTemplate: true}); err != nil {
			return err
		}
		if err := writeZones(ctx, q, org, t.id, t.zones); err != nil {
			return err
		}
	}
	return nil
}

func (s *server) listLayouts(ctx context.Context, in *PageParams) (*PageOutput[Layout], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var out []Layout
	var next *store.Cursor
	err = s.content(ctx, func(q *contentdb.Queries) error {
		if in.Cursor == "" {
			if err := ensureLayoutTemplates(ctx, q, orgID(ctx)); err != nil {
				return err
			}
		}
		rows, err := q.ListLayouts(ctx, contentdb.ListLayoutsParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		if err != nil {
			return err
		}
		rows, next = pageRows(rows, limit, func(r *contentdb.Layout) (time.Time, string) { return r.UpdatedAt, r.ID })
		idList := make([]string, len(rows))
		for i, r := range rows {
			idList[i] = r.ID
		}
		by, err := layoutZones(ctx, q, orgID(ctx), idList...)
		if err != nil {
			return err
		}
		out = make([]Layout, len(rows))
		for i, r := range rows {
			out[i] = toLayout(r, by[r.ID])
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pageOf(out, next), nil
}

func loadLayout(ctx context.Context, q *contentdb.Queries, org, id string, lock bool) (*contentdb.Layout, []*contentdb.LayoutZone, error) {
	var l *contentdb.Layout
	var err error
	if lock {
		l, err = q.LockLayout(ctx, contentdb.LockLayoutParams{OrgID: org, ID: id})
	} else {
		l, err = q.GetLayout(ctx, contentdb.GetLayoutParams{OrgID: org, ID: id})
	}
	if err != nil {
		return nil, nil, found(err, "The layout")
	}
	by, err := layoutZones(ctx, q, org, id)
	return l, by[id], err
}

func (s *server) getLayout(ctx context.Context, in *idInput) (*bodyOut[Layout], error) {
	var out Layout
	err := s.content(ctx, func(q *contentdb.Queries) error {
		l, zones, err := loadLayout(ctx, q, orgID(ctx), in.ID, false)
		if err == nil {
			out = toLayout(l, zones)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func (s *server) createLayout(ctx context.Context, in *createIn[LayoutCreate]) (*bodyOut[Layout], error) {
	template := in.Body.Template
	if template == "" {
		template = "custom"
	}
	var out Layout
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		l, err := q.InsertLayout(ctx, contentdb.InsertLayoutParams{OrgID: orgID(ctx), ID: ids.New("lay"), Name: strings.TrimSpace(in.Body.Name), Template: template})
		if err != nil {
			return err
		}
		if err := writeZones(ctx, q, orgID(ctx), l.ID, in.Body.Zones); err != nil {
			return err
		}
		_, zones, err := loadLayout(ctx, q, orgID(ctx), l.ID, false)
		if err != nil {
			return err
		}
		out = toLayout(l, zones)
		return s.auditIn(ctx, tx, orgID(ctx), "layout.created", "layout", l.ID, map[string]any{"name": l.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

// updateLayout changes the working copy; screens keep the published one.
func (s *server) updateLayout(ctx context.Context, in *patchIn[LayoutPatch]) (*bodyOut[Layout], error) {
	var out Layout
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, _, err := loadLayout(ctx, q, orgID(ctx), in.ID, true)
		if err != nil {
			return err
		}
		if cur.IsTemplate {
			return errTemplateReadOnly
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		p := contentdb.UpdateLayoutParams{OrgID: orgID(ctx), ID: in.ID, Name: cur.Name, Template: cur.Template}
		if in.Body.Name != nil {
			p.Name = strings.TrimSpace(*in.Body.Name)
		}
		if in.Body.Template != nil {
			p.Template = *in.Body.Template
		}
		l, err := q.UpdateLayout(ctx, p)
		if err != nil {
			return err
		}
		if in.Body.Zones != nil {
			if err := writeZones(ctx, q, orgID(ctx), in.ID, *in.Body.Zones); err != nil {
				return err
			}
		}
		_, zones, err := loadLayout(ctx, q, orgID(ctx), in.ID, false)
		if err != nil {
			return err
		}
		out = toLayout(l, zones)
		return s.auditIn(ctx, tx, orgID(ctx), "layout.updated", "layout", l.ID, map[string]any{"name": l.Name, "version": l.Version})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func (s *server) publishLayoutOp(ctx context.Context, in *idMatchInput) (*bodyOut[Layout], error) {
	var out Layout
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockLayout(ctx, contentdb.LockLayoutParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The layout")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		l, err := publishLayout(ctx, q, orgID(ctx), cur)
		if err != nil {
			return err
		}
		_, zones, err := loadLayout(ctx, q, orgID(ctx), in.ID, false)
		if err != nil {
			return err
		}
		out = toLayout(l, zones)
		return s.auditIn(ctx, tx, orgID(ctx), "layout.published", "layout", l.ID, map[string]any{"name": l.Name, "version": l.Version})
	})
	if err != nil {
		return nil, err
	}
	s.push.PushShowing(ctx, orgID(ctx), "layout_id", in.ID)
	s.push.PushLayoutScheduleTargets(ctx, orgID(ctx), in.ID)
	return withETag(out, out.Version), nil
}

// duplicateLayout copies a layout (a template, typically) into an
// editable draft.
func (s *server) duplicateLayout(ctx context.Context, in *idInput) (*bodyOut[Layout], error) {
	var out Layout
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		src, zones, err := loadLayout(ctx, q, orgID(ctx), in.ID, false)
		if err != nil {
			return err
		}
		name := src.Name + " copy"
		if len(name) > 200 {
			name = name[:200]
		}
		l, err := q.InsertLayout(ctx, contentdb.InsertLayoutParams{OrgID: orgID(ctx), ID: ids.New("lay"), Name: name, Template: src.Template})
		if err != nil {
			return err
		}
		copied := make([]Zone, len(zones))
		for i, z := range zones {
			copied[i] = toZone(z)
		}
		if err := writeZones(ctx, q, orgID(ctx), l.ID, copied); err != nil {
			return err
		}
		_, newZones, err := loadLayout(ctx, q, orgID(ctx), l.ID, false)
		if err != nil {
			return err
		}
		out = toLayout(l, newZones)
		return s.auditIn(ctx, tx, orgID(ctx), "layout.created", "layout", l.ID, map[string]any{"name": l.Name, "from": src.ID})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

// deleteLayout removes a layout no screen shows; templates stay.
func (s *server) deleteLayout(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockLayout(ctx, contentdb.LockLayoutParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The layout")
		}
		if cur.IsTemplate {
			return errTemplateReadOnly
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		devices, err := tx.DevicesShowing(ctx, orgID(ctx), "layout_id", in.ID)
		if err != nil {
			return err
		}
		if len(devices) > 0 {
			return inUse("Screens are showing it. Remove it from there first.")
		}
		if err := gone("The layout")(q.DeleteLayout(ctx, contentdb.DeleteLayoutParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "layout.deleted", "layout", in.ID, map[string]any{"name": cur.Name})
	})
}
