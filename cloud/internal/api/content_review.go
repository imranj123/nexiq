package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/authz"
	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// ── Approvals ────────────────────────────────────────────────────────
//
// An editor asks for a playlist or layout to be published, as it is now
// (resource_version). A publisher approves — publishing exactly that
// version — or rejects; the requester may withdraw (reject) their own but
// never approve it. One request is open per playlist or layout, and a
// decided one stays decided.

func toApproval(a *contentdb.Approval, resourceName string) Approval {
	id := deref(a.PlaylistID)
	if a.LayoutID != nil {
		id = *a.LayoutID
	}
	return Approval{
		ID: a.ID, ResourceType: a.ResourceType, ResourceID: id, ResourceName: resourceName,
		ResourceVersion: a.ResourceVersion, Status: a.Status, Requester: a.Requester, Reviewer: a.Reviewer,
		Note: a.Note, ReviewNote: a.ReviewNote, DecidedAt: optTime(a.DecidedAt), Version: a.Version,
		CreatedAt: rfc3339(a.CreatedAt), UpdatedAt: rfc3339(a.UpdatedAt),
	}
}

func (s *server) listApprovals(ctx context.Context, in *PageParams) (*PageOutput[Approval], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var rows []*contentdb.ListApprovalsRow
	err = s.content(ctx, func(q *contentdb.Queries) (err error) {
		rows, err = q.ListApprovals(ctx, contentdb.ListApprovalsParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, next := pageRows(rows, limit, func(r *contentdb.ListApprovalsRow) (time.Time, string) {
		return r.Approval.UpdatedAt, r.Approval.ID
	})
	out := make([]Approval, len(rows))
	for i, r := range rows {
		out[i] = toApproval(&r.Approval, r.ResourceName)
	}
	return pageOf(out, next), nil
}

// lockResource locks the playlist or layout an approval is about and
// returns its version.
func lockResource(ctx context.Context, q *contentdb.Queries, org, kind, id string) (int64, error) {
	switch kind {
	case "playlist":
		p, err := q.LockPlaylist(ctx, contentdb.LockPlaylistParams{OrgID: org, ID: id})
		if err != nil {
			return 0, err
		}
		return p.Version, nil
	default:
		l, err := q.LockLayout(ctx, contentdb.LockLayoutParams{OrgID: org, ID: id})
		if err != nil {
			return 0, err
		}
		if l.IsTemplate {
			return 0, errTemplateReadOnly
		}
		return l.Version, nil
	}
}

func (s *server) createApproval(ctx context.Context, in *createIn[ApprovalCreate]) (*bodyOut[Approval], error) {
	b := in.Body
	u := caller(ctx).User()
	var out Approval
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		version, err := lockResource(ctx, q, orgID(ctx), b.ResourceType, b.ResourceID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) { // no such playlist or layout here
				return problem(http.StatusBadRequest, CodeInvalidReference,
					"A referenced "+b.ResourceType+" does not exist in this organization.")
			}
			return err
		}
		p := contentdb.InsertApprovalParams{
			OrgID: orgID(ctx), ID: ids.New("apr"), ResourceType: b.ResourceType, ResourceVersion: version,
			RequesterID: &u.ID, Requester: u.Email, Note: strings.TrimSpace(b.Note),
		}
		if b.ResourceType == "playlist" {
			p.PlaylistID = &b.ResourceID
		} else {
			p.LayoutID = &b.ResourceID
		}
		a, err := q.InsertApproval(ctx, p)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return errAlreadyPending
		}
		if err != nil {
			return err
		}
		row, err := q.GetApproval(ctx, contentdb.GetApprovalParams{OrgID: orgID(ctx), ID: a.ID})
		if err != nil {
			return err
		}
		out = toApproval(&row.Approval, row.ResourceName)
		return s.auditIn(ctx, tx, orgID(ctx), "approval.requested", "approval", a.ID,
			map[string]any{"resource_type": b.ResourceType, "resource_id": b.ResourceID, "version": version})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

// decideApproval approves (publishing the requested version) or rejects.
func (s *server) decideApproval(ctx context.Context, id, status, note string) (*bodyOut[Approval], error) {
	u := caller(ctx).User()
	var out Approval
	var published *contentdb.Approval
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		a, err := q.LockApproval(ctx, contentdb.LockApprovalParams{OrgID: orgID(ctx), ID: id})
		if err != nil {
			return found(err, "The approval")
		}
		if a.Status != "pending" {
			return errAlreadyDecided
		}
		own := (a.RequesterID != nil && *a.RequesterID == u.ID) || (a.RequesterID == nil && strings.EqualFold(a.Requester, u.Email))
		if status == "rejected" && !own && !authz.AtLeast(caller(ctx).Authz().OrgRole, store.RolePublisher) {
			return problem(http.StatusForbidden, CodeInsufficientRole, "Only a publisher may reject someone else's request.")
		}
		if status == "approved" {
			if own {
				return errSelfApproval
			}
			if err := s.publishApproved(ctx, q, a); err != nil {
				return err
			}
			published = a
		}
		d, err := q.DecideApproval(ctx, contentdb.DecideApprovalParams{
			OrgID: orgID(ctx), ID: id, Status: status,
			Reviewer: u.Email, ReviewNote: strings.TrimSpace(note),
		})
		if err != nil {
			return err
		}
		row, err := q.GetApproval(ctx, contentdb.GetApprovalParams{OrgID: orgID(ctx), ID: d.ID})
		if err != nil {
			return err
		}
		out = toApproval(&row.Approval, row.ResourceName)
		return s.auditIn(ctx, tx, orgID(ctx), "approval."+status, "approval", id,
			map[string]any{"resource_type": a.ResourceType, "resource_id": out.ResourceID, "version": a.ResourceVersion})
	})
	if err != nil {
		return nil, err
	}
	if published != nil {
		if published.PlaylistID != nil {
			s.push.PushPlaylist(ctx, orgID(ctx), *published.PlaylistID)
		} else if published.LayoutID != nil {
			s.push.PushShowing(ctx, orgID(ctx), "layout_id", *published.LayoutID)
		}
	}
	return withETag(out, out.Version), nil
}

// publishApproved publishes the version an approval asked for, refusing if
// the resource changed since.
func (s *server) publishApproved(ctx context.Context, q *contentdb.Queries, a *contentdb.Approval) error {
	if a.PlaylistID != nil {
		cur, err := q.LockPlaylist(ctx, contentdb.LockPlaylistParams{OrgID: orgID(ctx), ID: *a.PlaylistID})
		if err != nil {
			return err
		}
		if cur.Version != a.ResourceVersion {
			return errChangedSinceRequest
		}
		_, err = publishPlaylist(ctx, q, orgID(ctx), cur)
		return err
	}
	cur, err := q.LockLayout(ctx, contentdb.LockLayoutParams{OrgID: orgID(ctx), ID: deref(a.LayoutID)})
	if err != nil {
		return err
	}
	if cur.Version != a.ResourceVersion {
		return errChangedSinceRequest
	}
	_, err = publishLayout(ctx, q, orgID(ctx), cur)
	return err
}

// ── Walls (labs) ─────────────────────────────────────────────────────

func toWall(w *contentdb.Wall, panels []*contentdb.WallPanel) Wall {
	out := Wall{
		ID: w.ID, Name: w.Name, Rows: int(w.Rows), Cols: int(w.Cols), BezelMM: w.BezelMm,
		Panels: make([]WallPanel, 0, len(panels)), Version: w.Version,
		CreatedAt: rfc3339(w.CreatedAt), UpdatedAt: rfc3339(w.UpdatedAt),
	}
	for _, p := range panels {
		out.Panels = append(out.Panels, WallPanel{Row: int(p.Row), Col: int(p.Col), DeviceID: p.DeviceID})
		if p.DeviceID != nil {
			out.DeviceIDs = append(out.DeviceIDs, *p.DeviceID)
		}
	}
	return out
}

func wallPanels(ctx context.Context, q *contentdb.Queries, org string, wallIDs ...string) (map[string][]*contentdb.WallPanel, error) {
	rows, err := q.ListWallPanels(ctx, contentdb.ListWallPanelsParams{OrgID: org, WallIds: wallIDs})
	if err != nil {
		return nil, err
	}
	by := map[string][]*contentdb.WallPanel{}
	for _, r := range rows {
		by[r.WallID] = append(by[r.WallID], r)
	}
	return by, nil
}

// writePanels gives a wall one panel per grid cell, with the screen placed
// on it (placed[row*cols+col], "" for none).
func writePanels(ctx context.Context, q *contentdb.Queries, org, wallID string, rows, cols int, placed []string) error {
	if err := q.DeleteWallPanels(ctx, contentdb.DeleteWallPanelsParams{OrgID: org, WallID: wallID}); err != nil {
		return err
	}
	p := contentdb.InsertWallPanelsParams{OrgID: org, WallID: wallID}
	for r := range rows {
		for c := range cols {
			device := ""
			if i := r*cols + c; i < len(placed) {
				device = placed[i]
			}
			p.Rows = append(p.Rows, int32(r)) //nolint:gosec // G115: at most 32
			p.Cols = append(p.Cols, int32(c)) //nolint:gosec // G115: at most 32
			p.DeviceIds = append(p.DeviceIds, device)
		}
	}
	return q.InsertWallPanels(ctx, p)
}

func (s *server) listWalls(ctx context.Context, in *PageParams) (*PageOutput[Wall], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var out []Wall
	var next *store.Cursor
	err = s.content(ctx, func(q *contentdb.Queries) error {
		rows, err := q.ListWalls(ctx, contentdb.ListWallsParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		if err != nil {
			return err
		}
		rows, next = pageRows(rows, limit, func(r *contentdb.Wall) (time.Time, string) { return r.UpdatedAt, r.ID })
		idList := make([]string, len(rows))
		for i, r := range rows {
			idList[i] = r.ID
		}
		by, err := wallPanels(ctx, q, orgID(ctx), idList...)
		if err != nil {
			return err
		}
		out = make([]Wall, len(rows))
		for i, r := range rows {
			out[i] = toWall(r, by[r.ID])
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pageOf(out, next), nil
}

func (s *server) loadWall(ctx context.Context, q *contentdb.Queries, id string) (Wall, error) {
	w, err := q.GetWall(ctx, contentdb.GetWallParams{OrgID: orgID(ctx), ID: id})
	if err != nil {
		return Wall{}, found(err, "The wall")
	}
	by, err := wallPanels(ctx, q, orgID(ctx), id)
	return toWall(w, by[id]), err
}

func (s *server) getWall(ctx context.Context, in *idInput) (*bodyOut[Wall], error) {
	var out Wall
	err := s.content(ctx, func(q *contentdb.Queries) (err error) {
		out, err = s.loadWall(ctx, q, in.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func tooManyScreens(rows, cols int) error {
	return problem(http.StatusBadRequest, CodeBadRequest,
		fmt.Sprintf("More screens than panels: a %d×%d wall holds %d.", rows, cols, rows*cols))
}

func (s *server) createWall(ctx context.Context, in *createIn[WallCreate]) (*bodyOut[Wall], error) {
	b := in.Body
	if len(b.DeviceIDs) > b.Rows*b.Cols {
		return nil, tooManyScreens(b.Rows, b.Cols)
	}
	var out Wall
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		if _, err := s.targetDevices(ctx, tx, b.DeviceIDs, nil, false); err != nil {
			return err
		}
		rows, cols := int32(b.Rows), int32(b.Cols) //nolint:gosec // G115: validated 1..32
		w, err := q.InsertWall(ctx, contentdb.InsertWallParams{
			OrgID: orgID(ctx), ID: ids.New("wall"),
			Name: strings.TrimSpace(b.Name), Rows: rows, Cols: cols, BezelMm: b.BezelMM,
		})
		if err != nil {
			return err
		}
		if err := writePanels(ctx, q, orgID(ctx), w.ID, b.Rows, b.Cols, b.DeviceIDs); err != nil {
			return err
		}
		if out, err = s.loadWall(ctx, q, w.ID); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "wall.created", "wall", w.ID, map[string]any{"name": w.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func (s *server) updateWall(ctx context.Context, in *patchIn[WallPatch]) (*bodyOut[Wall], error) {
	b := in.Body
	var out Wall
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockWall(ctx, contentdb.LockWallParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The wall")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		p := contentdb.UpdateWallParams{OrgID: orgID(ctx), ID: in.ID, Name: cur.Name, Rows: cur.Rows, Cols: cur.Cols, BezelMm: cur.BezelMm}
		if b.Name != nil {
			p.Name = strings.TrimSpace(*b.Name)
		}
		if b.Rows != nil {
			p.Rows = int32(*b.Rows) //nolint:gosec // G115: 1..32
		}
		if b.Cols != nil {
			p.Cols = int32(*b.Cols) //nolint:gosec // G115: 1..32
		}
		if b.BezelMM != nil {
			p.BezelMm = *b.BezelMM
		}
		rows, cols := int(p.Rows), int(p.Cols)
		by, err := wallPanels(ctx, q, orgID(ctx), in.ID)
		if err != nil {
			return err
		}
		var current []string
		for _, pn := range by[in.ID] {
			if d := deref(pn.DeviceID); d != "" {
				current = append(current, d)
			}
		}
		// Where each screen goes: as the request places them, else where
		// they were (those still inside the grid).
		placed := make([]string, rows*cols)
		switch {
		case b.Panels != nil:
			for _, pn := range *b.Panels {
				if pn.Row >= rows || pn.Col >= cols {
					return problem(http.StatusBadRequest, CodeBadRequest,
						fmt.Sprintf("Panel %d,%d is outside the %d×%d grid.", pn.Row, pn.Col, rows, cols))
				}
				placed[pn.Row*cols+pn.Col] = deref(pn.DeviceID)
			}
		case b.DeviceIDs != nil:
			if len(*b.DeviceIDs) > rows*cols {
				return tooManyScreens(rows, cols)
			}
			copy(placed, *b.DeviceIDs)
		default:
			for _, pn := range by[in.ID] {
				if int(pn.Row) < rows && int(pn.Col) < cols {
					placed[int(pn.Row)*cols+int(pn.Col)] = deref(pn.DeviceID)
				}
			}
		}
		var devices []string
		for _, d := range placed {
			if d != "" {
				devices = append(devices, d)
			}
		}
		if _, err := s.targetDevices(ctx, tx, devices, current, false); err != nil {
			return err
		}
		w, err := q.UpdateWall(ctx, p)
		if err != nil {
			return err
		}
		if err := writePanels(ctx, q, orgID(ctx), w.ID, rows, cols, placed); err != nil {
			return err
		}
		if out, err = s.loadWall(ctx, q, w.ID); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "wall.updated", "wall", w.ID, map[string]any{"name": w.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(out, out.Version), nil
}

func (s *server) deleteWall(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockWall(ctx, contentdb.LockWallParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The wall")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if err := gone("The wall")(q.DeleteWall(ctx, contentdb.DeleteWallParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "wall.deleted", "wall", in.ID, map[string]any{"name": cur.Name})
	})
}

// ── Mesh servers (labs) ──────────────────────────────────────────────

func toMesh(m *contentdb.MeshServer) MeshServer {
	return MeshServer{
		ID: m.ID, Name: m.Name, Role: m.Role, URL: m.Url, Status: m.Status, Consent: m.Consent,
		Version: m.Version, CreatedAt: rfc3339(m.CreatedAt), UpdatedAt: rfc3339(m.UpdatedAt),
	}
}

func (s *server) listMesh(ctx context.Context, in *PageParams) (*PageOutput[MeshServer], error) {
	at, after, limit, err := timeCursor(*in)
	if err != nil {
		return nil, err
	}
	var rows []*contentdb.MeshServer
	err = s.content(ctx, func(q *contentdb.Queries) (err error) {
		rows, err = q.ListMeshServers(ctx, contentdb.ListMeshServersParams{OrgID: orgID(ctx), AfterAt: at, AfterID: after, Lim: int32(limit + 1)}) //nolint:gosec // G115: limit ≤ 500
		return err
	})
	if err != nil {
		return nil, err
	}
	rows, next := pageRows(rows, limit, func(r *contentdb.MeshServer) (time.Time, string) { return r.UpdatedAt, r.ID })
	out := make([]MeshServer, len(rows))
	for i, r := range rows {
		out[i] = toMesh(r)
	}
	return pageOf(out, next), nil
}

// createMesh registers a server; consent starts off.
func (s *server) createMesh(ctx context.Context, in *createIn[MeshServerCreate]) (*bodyOut[MeshServer], error) {
	status := in.Body.Status
	if status == "" {
		status = "pending"
	}
	var m *contentdb.MeshServer
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) (err error) {
		m, err = q.InsertMeshServer(ctx, contentdb.InsertMeshServerParams{
			OrgID: orgID(ctx), ID: ids.New("mesh"),
			Name: strings.TrimSpace(in.Body.Name), Role: in.Body.Role, Url: in.Body.URL, Status: status,
		})
		if err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "mesh_server.created", "mesh_server", m.ID, map[string]any{"name": m.Name})
	})
	if err != nil {
		return nil, err
	}
	return withETag(toMesh(m), m.Version), nil
}

func (s *server) setMeshConsent(ctx context.Context, id string, grant bool) (*bodyOut[MeshServer], error) {
	var m *contentdb.MeshServer
	err := s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		if _, err := q.LockMeshServer(ctx, contentdb.LockMeshServerParams{OrgID: orgID(ctx), ID: id}); err != nil {
			return found(err, "The server")
		}
		var err error
		if m, err = q.SetMeshConsent(ctx, contentdb.SetMeshConsentParams{OrgID: orgID(ctx), ID: id, Consent: grant}); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "mesh_server.consent", "mesh_server", id, map[string]any{"grant": grant})
	})
	if err != nil {
		return nil, err
	}
	return withETag(toMesh(m), m.Version), nil
}

func (s *server) deleteMesh(ctx context.Context, in *idMatchInput) (*struct{}, error) {
	return nil, s.contentTx(ctx, func(tx *store.Store, q *contentdb.Queries) error {
		cur, err := q.LockMeshServer(ctx, contentdb.LockMeshServerParams{OrgID: orgID(ctx), ID: in.ID})
		if err != nil {
			return found(err, "The server")
		}
		if err := in.check(cur.Version); err != nil {
			return err
		}
		if err := gone("The server")(q.DeleteMeshServer(ctx, contentdb.DeleteMeshServerParams{OrgID: orgID(ctx), ID: in.ID})); err != nil {
			return err
		}
		return s.auditIn(ctx, tx, orgID(ctx), "mesh_server.deleted", "mesh_server", in.ID, map[string]any{"name": cur.Name})
	})
}

// ── Activity ─────────────────────────────────────────────────────────

// contentTargets are the audit entries the activity feed shows: changes to
// content, by anyone in the organization (or NEXIQ support).
var contentTargets = []string{
	"playlist", "media", "folder", "layout", "widget", "group", "schedule",
	"approval", "wall", "mesh_server",
}

func (s *server) listActivity(ctx context.Context, in *PageParams) (*PageOutput[ActivityEvent], error) {
	after, err := in.after()
	if err != nil {
		return nil, err
	}
	entries, next, err := s.store.AuditPage(ctx, store.AuditFilter{OrgID: orgID(ctx), TargetTypes: contentTargets}, after, in.limit())
	if errors.Is(err, store.ErrBadCursor) {
		return nil, badCursor()
	}
	if err != nil {
		return nil, err
	}
	out := make([]ActivityEvent, len(entries))
	for i, e := range entries {
		out[i] = toActivity(e)
	}
	return pageOf(out, next), nil
}

func toActivity(e *store.AuditEntry) ActivityEvent {
	actor := e.ActorEmail
	if e.SupportSessionID != "" {
		actor += " (NEXIQ support)"
	}
	target := e.TargetType
	if name, _ := e.Details["name"].(string); name != "" {
		target += " “" + name + "”"
	} else if e.TargetID != "" {
		target += " " + e.TargetID
	}
	detail := ""
	if v, ok := e.Details["version"].(float64); ok {
		detail = "version " + strconv.FormatInt(int64(v), 10)
	}
	return ActivityEvent{
		ID: strconv.FormatInt(e.ID, 10), At: rfc3339(e.At), Actor: actor, Action: e.Action,
		Target: target, Detail: detail,
	}
}
