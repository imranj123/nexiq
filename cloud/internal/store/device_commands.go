package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/ids"
)

// Command states. A command is queued until the screen's session takes it
// (sent), then the screen answers with its outcome; one nobody answers in
// time expires.
const (
	CommandQueued      = "queued"
	CommandSent        = "sent"
	CommandSucceeded   = "succeeded"
	CommandFailed      = "failed"
	CommandUnsupported = "unsupported"
	CommandExpired     = "expired"
)

// DeviceCommand is one command to one screen.
type DeviceCommand struct {
	ID          string          `json:"id"`
	OrgID       string          `json:"org_id"`
	DeviceID    string          `json:"device_id"`
	Name        string          `json:"name"`
	Args        json.RawMessage `json:"args"`
	Status      string          `json:"status"`
	Error       string          `json:"error,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
	CreatedBy   string          `json:"created_by,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	ExpiresAt   time.Time       `json:"expires_at"`
	SentAt      *time.Time      `json:"sent_at,omitempty"`
	CompletedAt *time.Time      `json:"completed_at,omitempty"`
}

const commandColumns = `id, org_id, device_id, name, args, status, error, result, COALESCE(created_by, ''),
	created_at, expires_at, sent_at, completed_at`

func scanCommand(row pgx.Row) (*DeviceCommand, error) {
	var c DeviceCommand
	err := row.Scan(&c.ID, &c.OrgID, &c.DeviceID, &c.Name, &c.Args, &c.Status, &c.Error, &c.Result, &c.CreatedBy,
		&c.CreatedAt, &c.ExpiresAt, &c.SentAt, &c.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &c, err
}

func collectCommands(rows pgx.Rows, err error) ([]*DeviceCommand, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (*DeviceCommand, error) { return scanCommand(r) })
}

// QueueCommand queues a command for one of orgID's screens.
func (s *Store) QueueCommand(ctx context.Context, orgID, deviceID, name string, args json.RawMessage, ttl time.Duration, createdBy string) (*DeviceCommand, error) {
	return s.createCommand(ctx, orgID, deviceID, name, args, ttl, createdBy, CommandQueued)
}

// CreateLiveCommand records input as sent before dispatch. It never enters
// the durable queue, including when a process dies between insert and send.
func (s *Store) CreateLiveCommand(ctx context.Context, orgID, deviceID, name string, args json.RawMessage, ttl time.Duration, createdBy string) (*DeviceCommand, error) {
	return s.createCommand(ctx, orgID, deviceID, name, args, ttl, createdBy, CommandSent)
}

func (s *Store) createCommand(ctx context.Context, orgID, deviceID, name string, args json.RawMessage, ttl time.Duration, createdBy, status string) (*DeviceCommand, error) {
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	var by *string
	if createdBy != "" {
		by = &createdBy
	}
	return orgScoped(ctx, s, orgID, func(o *Store) (*DeviceCommand, error) {
		c, err := scanCommand(o.db.QueryRow(ctx,
			`INSERT INTO device_commands (org_id, id, device_id, name, args, created_by, expires_at, status, sent_at)
			 VALUES ($1, $2, $3, $4, $5, $6, now() + $7::interval, $8, CASE WHEN $8 = 'sent' THEN now() END)
			 RETURNING `+commandColumns,
			orgID, ids.New("cmd"), deviceID, name, args, by, ttl.String(), status))
		if isForeignKeyViolation(err) {
			return nil, ErrNotFound
		}
		return c, err
	})
}

// DeviceCommands lists a screen's commands, newest first.
func (s *Store) DeviceCommands(ctx context.Context, orgID, deviceID string, limit int) ([]*DeviceCommand, error) {
	return orgScoped(ctx, s, orgID, func(o *Store) ([]*DeviceCommand, error) {
		return collectCommands(o.db.Query(ctx,
			`SELECT `+commandColumns+` FROM device_commands WHERE org_id = $1 AND device_id = $2
			  ORDER BY created_at DESC, id DESC LIMIT $3`, orgID, deviceID, limit))
	})
}

// TakeCommands marks deviceID's waiting commands sent and returns them,
// oldest first: the gateway calls it when a session starts, and when told a
// command was queued.
func (s *Store) TakeCommands(ctx context.Context, deviceID string) ([]*DeviceCommand, error) {
	return collectCommands(s.db.Query(ctx,
		`UPDATE device_commands SET status = 'sent', sent_at = now()
		  WHERE id IN (SELECT id FROM device_commands
		                WHERE device_id = $1 AND status = 'queued' AND name NOT IN ('key', 'display_mode') AND expires_at > now()
		                ORDER BY created_at FOR UPDATE SKIP LOCKED)
		 RETURNING `+commandColumns, deviceID))
}

// CompleteCommand records a screen's answer to one of its own commands.
func (s *Store) CompleteCommand(ctx context.Context, deviceID, commandID, status, errMsg string, result json.RawMessage) error {
	if len(result) == 0 {
		result = nil
	}
	tag, err := s.db.Exec(ctx,
		`UPDATE device_commands SET status = $3, error = $4, result = $5, completed_at = now(),
		   args = CASE WHEN name = 'wifi' THEN '{}' ELSE args END
		  WHERE id = $2 AND device_id = $1 AND status IN ('queued', 'sent')`,
		deviceID, commandID, status, errMsg, result)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ExpireCommands closes commands nobody answered in time.
func (s *Store) ExpireCommands(ctx context.Context) (int64, error) {
	tag, err := s.db.Exec(ctx,
		`UPDATE device_commands SET status = 'expired', completed_at = now(),
		   args = CASE WHEN name = 'wifi' THEN '{}' ELSE args END
		  WHERE status IN ('queued', 'sent') AND expires_at <= now()`)
	return tag.RowsAffected(), err
}

// PurgeCommands deletes finished commands older than before.
func (s *Store) PurgeCommands(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx,
		`DELETE FROM device_commands WHERE status NOT IN ('queued', 'sent') AND created_at < $1`, before)
	return tag.RowsAffected(), err
}
