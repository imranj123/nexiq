package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/store/contentdb"
	"github.com/nexiq/signage/protocol/devicewire"
)

// The organization-scoped half of the Store. Each method runs its query in
// a transaction on the tenant pool that can see only orgID's rows (inOrg):
// the SQL filters on org_id itself, and row-level security is the second
// lock behind it. Sign-in, sessions, devices talking to the gateway, the
// inventory and the platform console act across organizations and stay on
// the platform pool.

// orgScoped runs fn under inOrg and returns what it produced.
func orgScoped[T any](ctx context.Context, s *Store, orgID string, fn func(o *Store) (T, error)) (T, error) {
	var out T
	err := s.inOrg(ctx, orgID, func(o *Store) error {
		var err error
		out, err = fn(o)
		return err
	})
	return out, err
}

// ── Screens ─────────────────────────────────────────────────────────

// ListDevices returns the devices of exactly one organization.
func (s *Store) ListDevices(ctx context.Context, orgID string) ([]*Device, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) ([]*Device, error) { return o.listDevices(ctx, orgID) })
}

// DevicesShowing returns orgID's devices that are assigned the playlist or
// layout id. column must be "playlist_id" or "layout_id".
func (s *Store) DevicesShowing(ctx context.Context, orgID, column, id string) ([]*Device, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) ([]*Device, error) {
		return o.devicesShowing(ctx, orgID, column, id)
	})
}

// DeviceByID looks one device up. A non-empty orgID restricts the lookup to
// that organization; an empty orgID is a lookup across all of them (the
// gateway, the inventory).
func (s *Store) DeviceByID(ctx context.Context, orgID, id string) (*Device, error) {
	if orgID == "" {
		return scanDevice(s.db.QueryRow(ctx, `SELECT `+deviceColumns+` FROM devices WHERE id = $1`, id))
	}
	return orgScoped(ctx, s, orgID, func(o *Store) (*Device, error) {
		return scanDevice(o.db.QueryRow(ctx,
			`SELECT `+deviceColumns+` FROM devices WHERE id = $1 AND org_id = $2`, id, orgID))
	})
}

// UpdateDevice applies an operator's edit. The org filter is part of the
// UPDATE, so a cross-org write changes nothing, and every id the patch assigns
// must exist in the same organization or ErrInvalidReference is returned.
func (s *Store) UpdateDevice(ctx context.Context, orgID, id string, p DevicePatch) (*Device, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) (*Device, error) { return o.updateDevice(ctx, orgID, id, p) })
}

// SaveTVHome changes only the live device's already-managed policy. The
// connection epoch fences sockets superseded by a reconnect or transfer.
func (s *Store) SaveTVHome(ctx context.Context, id string, epoch int64, req devicewire.HomePreferencesSet) (int64, error) {
	return orgScoped(ctx, s, req.OrganizationID, func(o *Store) (int64, error) {
		var version int64
		err := o.db.QueryRow(ctx, `UPDATE devices
		    SET home_preferences = $5, home_preferences_version = home_preferences_version + 1
		  WHERE id = $1 AND org_id = $2 AND session_epoch = $3
		    AND home_preferences_version = $4 AND home_preferences IS NOT NULL
		  RETURNING home_preferences_version`,
			id, req.OrganizationID, epoch, req.Version, req.Preferences).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrHomeVersionConflict
		}
		return version, err
	})
}

// UnassignDevice releases a device from its organization and returns it to
// inventory, clearing the credentials the org's copy was using. The row
// leaves the organization, which only a platform connection may write, so
// this stays on the platform pool; its own filter keeps it to orgID.
func (s *Store) UnassignDevice(ctx context.Context, orgID, id string) error {
	return s.unassignDevice(ctx, orgID, id)
}

// DeviceWorkspaces maps each of ids that names a device of orgID to its
// workspace ("" for none); ids of no such device are absent.
func (s *Store) DeviceWorkspaces(ctx context.Context, orgID string, ids []string) (map[string]string, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) (map[string]string, error) { return o.deviceWorkspaces(ctx, orgID, ids) })
}

// DevicePage lists one organization's devices by name, starting after cursor.
func (s *Store) DevicePage(ctx context.Context, orgID string, f DeviceFilter, after *Cursor, limit int) ([]*Device, *Cursor, error) {
	var next *Cursor
	list, err := orgScoped(ctx, s, orgID, func(o *Store) ([]*Device, error) {
		list, n, err := o.devicePage(ctx, orgID, f, after, limit)
		next = n
		return list, err
	})
	return list, next, err
}

// FleetHistory returns orgID's hourly screen counts since since; an empty
// orgID is the whole platform.
func (s *Store) FleetHistory(ctx context.Context, orgID string, since time.Time) ([]FleetPoint, error) {
	if orgID == "" {
		return s.fleetHistory(ctx, orgID, since)
	}
	return orgScoped(ctx, s, orgID, func(o *Store) ([]FleetPoint, error) { return o.fleetHistory(ctx, orgID, since) })
}

// ── Workspaces ──────────────────────────────────────────────────────

// CreateWorkspace adds a workspace to an organization.
func (s *Store) CreateWorkspace(ctx context.Context, orgID, name string) (*Workspace, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) (*Workspace, error) { return o.createWorkspace(ctx, orgID, name) })
}

// ListWorkspaces returns the workspaces of exactly one organization.
func (s *Store) ListWorkspaces(ctx context.Context, orgID string) ([]*Workspace, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) ([]*Workspace, error) { return o.listWorkspaces(ctx, orgID) })
}

// RenameWorkspace renames one of the organization's workspaces.
func (s *Store) RenameWorkspace(ctx context.Context, orgID, id, name string) (*Workspace, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) (*Workspace, error) { return o.renameWorkspace(ctx, orgID, id, name) })
}

// DeleteWorkspace removes an empty workspace, and drops it from the
// workspace scope of every membership that names it. It refuses while
// screens still belong to it.
func (s *Store) DeleteWorkspace(ctx context.Context, orgID, id string) error {
	return s.inOrg(ctx, orgID, func(o *Store) error { return o.deleteWorkspace(ctx, orgID, id) })
}

// WorkspacesExist reports whether every id names a workspace of orgID.
func (s *Store) WorkspacesExist(ctx context.Context, orgID string, ids []string) (bool, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) (bool, error) { return o.workspacesExist(ctx, orgID, ids) })
}

// WorkspacePage lists one organization's workspaces by name.
func (s *Store) WorkspacePage(ctx context.Context, orgID string, after *Cursor, limit int) ([]*Workspace, *Cursor, error) {
	var next *Cursor
	list, err := orgScoped(ctx, s, orgID, func(o *Store) ([]*Workspace, error) {
		list, n, err := o.workspacePage(ctx, orgID, after, limit)
		next = n
		return list, err
	})
	return list, next, err
}

// ── The team ────────────────────────────────────────────────────────

// ListMembers returns an organization's members, owners first.
func (s *Store) ListMembers(ctx context.Context, orgID string) ([]*Member, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) ([]*Member, error) { return o.listMembers(ctx, orgID) })
}

// UpdateMembership changes a member's role and workspace scope, keeping
// at least one owner.
func (s *Store) UpdateMembership(ctx context.Context, orgID, userID, role string, workspaceIDs []string) (*Membership, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) (*Membership, error) {
		return o.updateMembership(ctx, orgID, userID, role, workspaceIDs)
	})
}

// RemoveMembership takes a member out of an organization, keeping at least
// one owner.
func (s *Store) RemoveMembership(ctx context.Context, orgID, userID string) error {
	return s.inOrg(ctx, orgID, func(o *Store) error { return o.removeMembership(ctx, orgID, userID) })
}

// ListInvites returns the open invitations of an organization; an empty
// orgID lists the staff invitations.
func (s *Store) ListInvites(ctx context.Context, orgID string) ([]*Invite, error) {
	if orgID == "" {
		return s.listInvites(ctx, orgID)
	}
	return orgScoped(ctx, s, orgID, func(o *Store) ([]*Invite, error) { return o.listInvites(ctx, orgID) })
}

// RevokeInvite withdraws an open invitation (orgID "" for staff ones).
func (s *Store) RevokeInvite(ctx context.Context, orgID, id string) error {
	if orgID == "" {
		return s.revokeInvite(ctx, orgID, id)
	}
	return s.inOrg(ctx, orgID, func(o *Store) error { return o.revokeInvite(ctx, orgID, id) })
}

// RenewInvite gives an open invitation a new token and expiry, for resending.
func (s *Store) RenewInvite(ctx context.Context, orgID, id string, ttl time.Duration) (string, *Invite, error) {
	if orgID == "" {
		return s.renewInvite(ctx, orgID, id, ttl)
	}
	var token string
	inv, err := orgScoped(ctx, s, orgID, func(o *Store) (*Invite, error) {
		t, inv, err := o.renewInvite(ctx, orgID, id, ttl)
		token = t
		return inv, err
	})
	return token, inv, err
}

// ── Typed content ───────────────────────────────────────────────────

// Content runs fn with the typed content queries (internal/store/contentdb,
// generated by sqlc from sql/queries) in one transaction that sees only
// orgID's rows. fn's error rolls the transaction back.
func (s *Store) Content(ctx context.Context, orgID string, fn func(q *contentdb.Queries) error) error {
	return s.inOrg(ctx, orgID, func(o *Store) error { return fn(contentdb.New(o.db)) })
}

// ContentTx is Content with the transaction's Store as well, for what is
// written with the change (its audit entry).
func (s *Store) ContentTx(ctx context.Context, orgID string, fn func(tx *Store, q *contentdb.Queries) error) error {
	return s.inOrg(ctx, orgID, func(o *Store) error { return fn(o, contentdb.New(o.db)) })
}
