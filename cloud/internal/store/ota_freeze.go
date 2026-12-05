package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// OTAFreeze is the fleet-wide stop for OS updates, while it is on.
type OTAFreeze struct {
	Reason   string
	FrozenBy string
	FrozenAt time.Time
}

// OTAFrozen returns the freeze, or nil when updates may flow.
func (s *Store) OTAFrozen(ctx context.Context) (*OTAFreeze, error) {
	var f OTAFreeze
	err := s.db.QueryRow(ctx, `SELECT reason, frozen_by, frozen_at FROM ota_freeze`).Scan(&f.Reason, &f.FrozenBy, &f.FrozenAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// FreezeOTA turns the freeze on, or updates its reason when it already is.
// The first freeze's time and author are kept.
func (s *Store) FreezeOTA(ctx context.Context, reason, by string) (*OTAFreeze, error) {
	var f OTAFreeze
	err := s.db.QueryRow(ctx,
		`INSERT INTO ota_freeze (reason, frozen_by) VALUES ($1, $2)
		 ON CONFLICT (singleton) DO UPDATE SET reason = EXCLUDED.reason
		 RETURNING reason, frozen_by, frozen_at`, reason, by).Scan(&f.Reason, &f.FrozenBy, &f.FrozenAt)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// ThawOTA turns the freeze off; ErrNotFound when it wasn't on.
func (s *Store) ThawOTA(ctx context.Context) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM ota_freeze`)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
