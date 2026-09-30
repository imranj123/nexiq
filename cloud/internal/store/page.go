package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrBadCursor means a pagination cursor does not belong to this listing.
var ErrBadCursor = errors.New("store: invalid cursor")

// Cursor is a keyset pagination position: the sort key and id of the last
// row of the previous page. The API encodes it opaquely.
type Cursor struct {
	Key string `json:"k"`
	ID  string `json:"i"`
}

// page trims a limit+1 result to limit and derives the next cursor.
func page[T any](items []T, limit int, cursorOf func(T) Cursor) ([]T, *Cursor) {
	if len(items) <= limit {
		return items, nil
	}
	items = items[:limit]
	c := cursorOf(items[limit-1])
	return items, &c
}

// DeviceFilter narrows a device listing.
type DeviceFilter struct {
	WorkspaceID string
	// Workspaces, when not nil, limits the listing to screens in them.
	Workspaces []string
	Online     *bool
}

// devicePage lists one organization's devices by name, starting after cursor.
func (s *Store) devicePage(ctx context.Context, orgID string, f DeviceFilter, after *Cursor, limit int) ([]*Device, *Cursor, error) {
	args := []any{orgID}
	where := `org_id = $1`
	if f.WorkspaceID != "" {
		args = append(args, f.WorkspaceID)
		where += fmt.Sprintf(` AND workspace_id = $%d`, len(args))
	}
	if f.Workspaces != nil {
		args = append(args, f.Workspaces)
		where += fmt.Sprintf(` AND workspace_id = ANY($%d::text[])`, len(args))
	}
	if f.Online != nil {
		args = append(args, *f.Online)
		where += fmt.Sprintf(` AND device_online(id) = $%d`, len(args))
	}
	if after != nil {
		args = append(args, after.Key, after.ID)
		where += fmt.Sprintf(` AND (name, id) > ($%d, $%d)`, len(args)-1, len(args))
	}
	args = append(args, limit+1)
	rows, err := s.db.Query(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE `+where+
			fmt.Sprintf(` ORDER BY name, id LIMIT $%d`, len(args)), args...)
	if err != nil {
		return nil, nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Device, error) { return scanDevice(r) })
	if err != nil {
		return nil, nil, err
	}
	all, next := page(all, limit, func(d *Device) Cursor { return Cursor{Key: d.Name, ID: d.ID} })
	return all, next, nil
}

// InventoryFilter narrows the inventory list.
type InventoryFilter struct {
	Status string
	OrgID  string
	// Query matches the serial, name, model or id.
	Query string
}

// containing is an ILIKE pattern matching text anywhere, with the pattern's
// own wildcards taken literally.
func containing(text string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(text) + "%"
}

// InventoryPage lists the whole fleet, newest first, narrowed by f.
func (s *Store) InventoryPage(ctx context.Context, f InventoryFilter, after *Cursor, limit int) ([]*Device, *Cursor, error) {
	args := []any{}
	where := `TRUE`
	if f.Status != "" {
		args = append(args, f.Status)
		where += fmt.Sprintf(` AND status = $%d`, len(args))
	}
	if f.OrgID != "" {
		args = append(args, f.OrgID)
		where += fmt.Sprintf(` AND org_id = $%d`, len(args))
	}
	if f.Query != "" {
		args = append(args, containing(f.Query))
		where += fmt.Sprintf(` AND (serial ILIKE $%[1]d OR name ILIKE $%[1]d OR model ILIKE $%[1]d OR id ILIKE $%[1]d)`, len(args))
	}
	if after != nil {
		ts, err := time.Parse(time.RFC3339Nano, after.Key)
		if err != nil {
			return nil, nil, ErrBadCursor
		}
		args = append(args, ts, after.ID)
		where += fmt.Sprintf(` AND (created_at, id) < ($%d, $%d)`, len(args)-1, len(args))
	}
	args = append(args, limit+1)
	rows, err := s.db.Query(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE `+where+
			fmt.Sprintf(` ORDER BY created_at DESC, id DESC LIMIT $%d`, len(args)), args...)
	if err != nil {
		return nil, nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Device, error) { return scanDevice(r) })
	if err != nil {
		return nil, nil, err
	}
	all, next := page(all, limit, func(d *Device) Cursor {
		return Cursor{Key: d.CreatedAt.UTC().Format(time.RFC3339Nano), ID: d.ID}
	})
	return all, next, nil
}

// workspacePage lists one organization's workspaces by name.
func (s *Store) workspacePage(ctx context.Context, orgID string, after *Cursor, limit int) ([]*Workspace, *Cursor, error) {
	var rows pgx.Rows
	var err error
	if after == nil {
		rows, err = s.db.Query(ctx,
			`SELECT id, org_id, name, created_at FROM workspaces WHERE org_id = $1
			 ORDER BY name, id LIMIT $2`, orgID, limit+1)
	} else {
		rows, err = s.db.Query(ctx,
			`SELECT id, org_id, name, created_at FROM workspaces WHERE org_id = $1
			   AND (name, id) > ($2, $3)
			 ORDER BY name, id LIMIT $4`, orgID, after.Key, after.ID, limit+1)
	}
	if err != nil {
		return nil, nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Workspace, error) {
		w := &Workspace{}
		err := r.Scan(&w.ID, &w.OrgID, &w.Name, &w.CreatedAt)
		return w, err
	})
	if err != nil {
		return nil, nil, err
	}
	all, next := page(all, limit, func(w *Workspace) Cursor { return Cursor{Key: w.Name, ID: w.ID} })
	return all, next, nil
}

// OrgPage lists organizations, newest first, starting after cursor.
func (s *Store) OrgPage(ctx context.Context, f OrgFilter, after *Cursor, limit int) ([]*Organization, *Cursor, error) {
	where := `deleted_at IS NULL`
	switch f.Status {
	case "active", "suspended":
		where += ` AND status = '` + f.Status + `'`
	case "deleted":
		where = `deleted_at IS NOT NULL`
	case "":
	default:
		return nil, nil, fmt.Errorf("store: unknown organization status %q", f.Status)
	}
	args := []any{containing(f.Query), limit + 1}
	where += ` AND ($1 = '%%' OR name ILIKE $1 OR slug ILIKE $1)`
	if after != nil {
		ts, err := time.Parse(time.RFC3339Nano, after.Key)
		if err != nil {
			return nil, nil, ErrBadCursor
		}
		args = append(args, ts, after.ID)
		where += ` AND (created_at, id) < ($3, $4)`
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+orgColumns+` FROM organizations WHERE `+where+` ORDER BY created_at DESC, id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, nil, err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Organization, error) { return scanOrg(r) })
	if err != nil {
		return nil, nil, err
	}
	all, next := page(all, limit, func(o *Organization) Cursor {
		return Cursor{Key: o.CreatedAt.UTC().Format(time.RFC3339Nano), ID: o.ID}
	})
	return all, next, nil
}
