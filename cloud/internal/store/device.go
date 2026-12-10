package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/protocol/devicewire"
)

// Device lifecycle statuses.
const (
	DeviceUnassigned = "unassigned"
	DeviceShipped    = "shipped"
	DevicePairing    = "pairing"
	DeviceActive     = "active"
	DeviceRetired    = "retired"
)

// Device is one screen. OrgID is empty while the device sits in inventory.
type Device struct {
	ID           string         `json:"id"`
	OrgID        string         `json:"org_id,omitempty"`
	WorkspaceID  string         `json:"workspace_id,omitempty"`
	Serial       string         `json:"serial"`
	Model        string         `json:"model"`
	Name         string         `json:"name"`
	Status       string         `json:"status"`
	GroupID      string         `json:"group_id,omitempty"`
	PlaylistID   string         `json:"playlist_id,omitempty"`
	LayoutID     string         `json:"layout_id,omitempty"`
	Tags         []string       `json:"tags"`
	Capabilities []string       `json:"capabilities"`
	Telemetry    map[string]any `json:"telemetry"`
	Online       bool           `json:"online"`
	LastSeen     *time.Time     `json:"last_seen,omitempty"`
	RegisteredBy string         `json:"registered_by,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`

	// What the screen reported in its last hello (protocol v1).
	Board    string         `json:"board,omitempty"`
	Versions map[string]any `json:"versions,omitempty"`
	// The manifest the cloud has for it, and the one it last applied.
	ManifestVersion        int64  `json:"manifest_version"`
	AppliedManifestVersion int64  `json:"applied_manifest_version"`
	ManifestStatus         string `json:"manifest_status,omitempty"`
	// CloneSuspectedAt is set when two units presented its key.
	CloneSuspectedAt *time.Time `json:"clone_suspected_at,omitempty"`
	// Slot is the A/B slot it booted; Compatible which update bundles fit.
	Slot       string `json:"slot,omitempty"`
	Compatible string `json:"compatible,omitempty"`
	// SealingKey is what Wi-Fi credentials for it are sealed to (base64
	// DER SPKI, protocol/wifi-seal.md); "" before P14.
	SealingKey               string                       `json:"sealing_key,omitempty"`
	HomePreferences          *devicewire.HomePreferences  `json:"home_preferences,omitempty"`
	HomePreferencesVersion   int64                        `json:"home_preferences_version"`
	OutputAssignments        devicewire.OutputAssignments `json:"output_assignments,omitempty"`
	OutputAssignmentsVersion int64                        `json:"output_assignments_version"`
}

// deviceColumns is the column list every device query selects, in scan order.
// Presence comes from the gateway's session table (device_online), not from a
// flag a crashed gateway could leave behind.
const deviceColumns = `id, org_id, workspace_id, serial, model, name, status,
	group_id, playlist_id, layout_id, tags, capabilities,
	telemetry, device_online(id), last_seen, registered_by, created_at,
	board, versions, manifest_version, applied_manifest_version, manifest_status, clone_suspected_at, slot, compatible,
	sealing_key, home_preferences, home_preferences_version, output_assignments, output_assignments_version`

func scanDevice(row rowScanner) (*Device, error) {
	d := &Device{}
	var orgID, workspaceID, groupID, playlistID, layoutID, registeredBy *string
	err := row.Scan(&d.ID, &orgID, &workspaceID, &d.Serial, &d.Model, &d.Name, &d.Status,
		&groupID, &playlistID, &layoutID, &d.Tags, &d.Capabilities,
		&d.Telemetry, &d.Online, &d.LastSeen, &registeredBy, &d.CreatedAt,
		&d.Board, &d.Versions, &d.ManifestVersion, &d.AppliedManifestVersion, &d.ManifestStatus, &d.CloneSuspectedAt,
		&d.Slot, &d.Compatible, &d.SealingKey,
		&d.HomePreferences, &d.HomePreferencesVersion, &d.OutputAssignments, &d.OutputAssignmentsVersion)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	for dst, src := range map[*string]*string{
		&d.OrgID:        orgID,
		&d.WorkspaceID:  workspaceID,
		&d.GroupID:      groupID,
		&d.PlaylistID:   playlistID,
		&d.LayoutID:     layoutID,
		&d.RegisteredBy: registeredBy,
	} {
		if src != nil {
			*dst = *src
		}
	}
	return d, nil
}

// listDevices returns the devices of exactly one organization.
func (s *Store) listDevices(ctx context.Context, orgID string) ([]*Device, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE org_id = $1 ORDER BY name`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// devicesShowing returns orgID's devices that are assigned the playlist or
// layout id. column must be "playlist_id" or "layout_id".
func (s *Store) devicesShowing(ctx context.Context, orgID, column, id string) ([]*Device, error) {
	if column != "playlist_id" && column != "layout_id" {
		return nil, errors.New("store: DevicesShowing: unsupported column " + column)
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+deviceColumns+` FROM devices WHERE org_id = $1 AND
		   (`+column+` = $2 OR EXISTS (SELECT 1 FROM jsonb_each(output_assignments) AS assignment(port, target)
		     WHERE target->>'ref' = $2 AND target->>'kind' = $3))`, orgID, id, strings.TrimSuffix(column, "_id"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Device
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// OptionalID is a nullable id field in a PATCH body. Set reports whether the
// request mentioned the field at all; an empty Value clears it.
type OptionalID struct {
	Set   bool
	Value string
}

// DevicePatch is an operator's edit to one device. Unset fields are left alone.
type DevicePatch struct {
	Name            *string
	WorkspaceID     OptionalID
	PlaylistID      OptionalID
	LayoutID        OptionalID
	GroupID         OptionalID
	Tags            *[]string
	HomeSet         bool
	HomePreferences *devicewire.HomePreferences
	HomeExpected    *int64
	OutputsSet      bool
	Outputs         devicewire.OutputAssignments
	OutputsExpected *int64
}

var (
	ErrHomeVersionConflict    = errors.New("home preferences changed")
	ErrOutputsVersionConflict = errors.New("output assignments changed")
)

// updateDevice applies an operator's edit. The org filter is part of the
// UPDATE, so a cross-org write changes nothing, and every id the patch assigns
// must exist in the same organization or ErrInvalidReference is returned.
func (s *Store) updateDevice(ctx context.Context, orgID, id string, p DevicePatch) (*Device, error) {
	tx := s.db // the tenant transaction UpdateDevice runs this in
	if p.HomeExpected != nil {
		var current int64
		err := tx.QueryRow(ctx, `SELECT home_preferences_version FROM devices WHERE id = $1 AND org_id = $2 FOR UPDATE`, id, orgID).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		if current != *p.HomeExpected {
			return nil, ErrHomeVersionConflict
		}
	}

	if p.WorkspaceID.Set && p.WorkspaceID.Value != "" {
		var ok bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = $1 AND org_id = $2)`,
			p.WorkspaceID.Value, orgID).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrInvalidReference
		}
	}
	// The composite foreign keys refuse these too; checking first names the
	// problem (ErrInvalidReference) instead of failing the statement.
	for table, ref := range map[string]OptionalID{"playlists": p.PlaylistID, "layouts": p.LayoutID, "device_groups": p.GroupID} {
		if !ref.Set || ref.Value == "" {
			continue
		}
		var ok bool
		err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM `+table+` WHERE org_id = $1 AND id = $2)`, orgID, ref.Value).Scan(&ok)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, ErrInvalidReference
		}
	}
	if p.OutputsSet {
		if !p.Outputs.Valid() {
			return nil, ErrInvalidReference
		}
		for _, target := range p.Outputs {
			var table string
			switch target.Kind {
			case devicewire.TargetPlaylist:
				table = "playlists"
			case devicewire.TargetLayout:
				table = "layouts"
			default:
				continue
			}
			var found int
			err := tx.QueryRow(ctx, `SELECT 1 FROM `+table+` WHERE org_id = $1 AND id = $2 AND published IS NOT NULL FOR SHARE`,
				orgID, target.Ref).Scan(&found)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrInvalidReference
			}
			if err != nil {
				return nil, err
			}
		}
	}

	var tags []string
	if p.Tags != nil {
		tags = *p.Tags
		if tags == nil {
			tags = []string{}
		}
	}
	var outputs any
	if len(p.Outputs) > 0 {
		outputs = p.Outputs
	}
	d, err := scanDevice(tx.QueryRow(ctx,
		`UPDATE devices SET
		   name         = COALESCE($3::text, name),
		   workspace_id = CASE WHEN $4::bool THEN NULLIF($5::text, '') ELSE workspace_id END,
		   playlist_id  = CASE WHEN $6::bool THEN NULLIF($7::text, '') ELSE playlist_id END,
		   layout_id    = CASE WHEN $8::bool THEN NULLIF($9::text, '') ELSE layout_id END,
		   group_id     = CASE WHEN $10::bool THEN NULLIF($11::text, '') ELSE group_id END,
		   tags         = CASE WHEN $12::bool THEN $13::text[] ELSE tags END,
		   home_preferences = CASE WHEN $14::bool THEN $15::jsonb ELSE home_preferences END,
		   home_preferences_version = home_preferences_version + CASE WHEN $14::bool THEN 1 ELSE 0 END,
		   output_assignments = CASE WHEN $16::bool THEN $17::jsonb ELSE output_assignments END,
		   output_assignments_version = output_assignments_version + CASE WHEN $16::bool THEN 1 ELSE 0 END
		 WHERE id = $1 AND org_id = $2 AND ($18::bigint IS NULL OR output_assignments_version = $18)
		 RETURNING `+deviceColumns,
		id, orgID, p.Name,
		p.WorkspaceID.Set, p.WorkspaceID.Value,
		p.PlaylistID.Set, p.PlaylistID.Value,
		p.LayoutID.Set, p.LayoutID.Value,
		p.GroupID.Set, p.GroupID.Value,
		p.Tags != nil, tags, p.HomeSet, p.HomePreferences, p.OutputsSet, outputs, p.OutputsExpected))
	if p.OutputsExpected != nil && errors.Is(err, ErrNotFound) {
		return nil, ErrOutputsVersionConflict
	}
	if err != nil {
		return nil, err
	}
	return d, nil
}

// unassignDevice releases a device from its organization and returns it to
// inventory, clearing the credentials the org's copy was using.
func (s *Store) unassignDevice(ctx context.Context, orgID, id string) error {
	tag, err := s.db.Exec(ctx,
		`UPDATE devices SET
		   org_id = NULL, workspace_id = NULL, group_id = NULL,
		   playlist_id = NULL, layout_id = NULL, home_preferences = NULL, output_assignments = NULL,
		   output_assignments_version = output_assignments_version + 1,
		   home_preferences_version = home_preferences_version + 1,
		   status = $3, activated_at = NULL
		 WHERE id = $1 AND org_id = $2`,
		id, orgID, DeviceUnassigned)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
