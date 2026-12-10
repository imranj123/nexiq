package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/protocol/devicewire"
)

// RegisterDevice records a new unit of hardware in the company-wide inventory.
// It belongs to no organization until it is assigned.
func (s *Store) RegisterDevice(ctx context.Context, serial, model, registeredBy string) (*Device, error) {
	var by *string
	if registeredBy != "" {
		by = &registeredBy
	}
	d, err := scanDevice(s.db.QueryRow(ctx,
		`INSERT INTO devices (id, serial, model, status, registered_by)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+deviceColumns,
		ids.New("dev"), serial, model, DeviceUnassigned, by))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return nil, ErrSerialTaken
	}
	return d, err
}

// ErrKeyTaken: another unit has this public key.
var ErrKeyTaken = errors.New("store: a unit with this key exists")

// RegisterDeviceKey records a unit by the public key its daemon generated
// (read at the factory with `nexiqd identity --json`): its id derives from
// the key, so only that unit can ever connect as it. With allowlist
// enrollment, only units registered this way are admitted.
func (s *Store) RegisterDeviceKey(ctx context.Context, publicKey []byte, serial, model, registeredBy string) (*Device, error) {
	if _, err := devicewire.ParsePublicKey(publicKey); err != nil {
		return nil, err
	}
	var by *string
	if registeredBy != "" {
		by = &registeredBy
	}
	d, err := scanDevice(s.db.QueryRow(ctx,
		`INSERT INTO devices (id, public_key, serial, model, status, registered_by)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING `+deviceColumns,
		devicewire.DeviceID(publicKey), publicKey, serial, model, DeviceUnassigned, by))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		if pgErr.ConstraintName == "devices_serial_unique" {
			return nil, ErrSerialTaken
		}
		return nil, ErrKeyTaken
	}
	return d, err
}

// ListInventory returns every device across every organization. A non-empty
// status narrows the list to that lifecycle stage.
func (s *Store) ListInventory(ctx context.Context, status string) ([]*Device, error) {
	sql := `SELECT ` + deviceColumns + ` FROM devices`
	args := []any{}
	if status != "" {
		sql += ` WHERE status = $1`
		args = append(args, status)
	}
	sql += ` ORDER BY created_at DESC`

	rows, err := s.db.Query(ctx, sql, args...)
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

// AssignDevice hands a device to an organization. With ship set the device is
// parked at "shipped" and completes the pairing-code claim in the field; with
// ship false it is bound and active straight away.
func (s *Store) AssignDevice(ctx context.Context, deviceID, orgID, workspaceID string, ship bool) (*Device, error) {
	status := DeviceActive
	if ship {
		status = DeviceShipped
	}
	var ws *string
	if workspaceID != "" {
		ws = &workspaceID
	}
	// What the device showed belongs to the organization it leaves, so a
	// move to another one clears it.
	return scanDevice(s.db.QueryRow(ctx,
		`UPDATE devices SET org_id = $2, workspace_id = $3, status = $4,
		   activated_at = CASE WHEN $4 = 'active' THEN now() END,
		   group_id    = CASE WHEN org_id IS DISTINCT FROM $2 THEN NULL ELSE group_id END,
		   playlist_id = CASE WHEN org_id IS DISTINCT FROM $2 THEN NULL ELSE playlist_id END,
		   layout_id   = CASE WHEN org_id IS DISTINCT FROM $2 THEN NULL ELSE layout_id END,
		   home_preferences = CASE WHEN org_id IS DISTINCT FROM $2 THEN NULL ELSE home_preferences END,
		   output_assignments = CASE WHEN org_id IS DISTINCT FROM $2 THEN NULL ELSE output_assignments END,
		   output_assignments_version = output_assignments_version + CASE WHEN org_id IS DISTINCT FROM $2 THEN 1 ELSE 0 END,
		   home_preferences_version = home_preferences_version + CASE WHEN org_id IS DISTINCT FROM $2 THEN 1 ELSE 0 END
		 WHERE id = $1
		 RETURNING `+deviceColumns,
		deviceID, orgID, ws, status))
}

// RetireDevice takes a device out of service for good: its key is refused
// when it connects (4403), and it can't be claimed.
func (s *Store) RetireDevice(ctx context.Context, id string) (*Device, error) {
	return scanDevice(s.db.QueryRow(ctx,
		`UPDATE devices SET status = $2, activated_at = NULL
		 WHERE id = $1
		 RETURNING `+deviceColumns,
		id, DeviceRetired))
}

// InventoryDevice looks up any device, whichever organization holds it.
func (s *Store) InventoryDevice(ctx context.Context, id string) (*Device, error) {
	return scanDevice(s.db.QueryRow(ctx, `SELECT `+deviceColumns+` FROM devices WHERE id = $1`, id))
}

// ReturnToInventory takes a device back from whichever organization holds it,
// as UnassignDevice does for one organization.
func (s *Store) ReturnToInventory(ctx context.Context, id string) (*Device, error) {
	return scanDevice(s.db.QueryRow(ctx,
		`UPDATE devices SET
		   org_id = NULL, workspace_id = NULL, group_id = NULL,
		   playlist_id = NULL, layout_id = NULL, home_preferences = NULL, output_assignments = NULL,
		   output_assignments_version = output_assignments_version + 1,
		   home_preferences_version = home_preferences_version + 1,
		   status = $2, activated_at = NULL
		 WHERE id = $1 AND status <> $3
		 RETURNING `+deviceColumns,
		id, DeviceUnassigned, DeviceRetired))
}
