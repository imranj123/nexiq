package store

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
)

// Hit counts one event against key in a fixed window of the given length. It
// reports whether the event is within limit and, when it is not, how long
// until the window resets. The database's clock decides, so replicas agree.
func (s *Store) Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	var hits int
	var retry float64
	err := s.db.QueryRow(ctx,
		`INSERT INTO rate_limits AS r (key) VALUES ($1)
		 ON CONFLICT (key) DO UPDATE SET
		   hits = CASE WHEN r.window_start <= now() - make_interval(secs => $2) THEN 1 ELSE r.hits + 1 END,
		   window_start = CASE WHEN r.window_start <= now() - make_interval(secs => $2) THEN now() ELSE r.window_start END
		 RETURNING hits, GREATEST(0, EXTRACT(EPOCH FROM (window_start + make_interval(secs => $2) - now())))::float8`,
		key, window.Seconds()).Scan(&hits, &retry)
	if err != nil {
		return false, 0, err
	}
	if hits <= limit {
		return true, 0, nil
	}
	return false, seconds(retry), nil
}

// Blocked reports, without counting, whether key has used up its limit in
// the current window, and how long until it resets.
func (s *Store) Blocked(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	var hits int
	var retry float64
	err := s.db.QueryRow(ctx,
		`SELECT hits, GREATEST(0, EXTRACT(EPOCH FROM (window_start + make_interval(secs => $2) - now())))::float8
		 FROM rate_limits WHERE key = $1 AND window_start > now() - make_interval(secs => $2)`,
		key, window.Seconds()).Scan(&hits, &retry)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	if hits < limit {
		return false, 0, nil
	}
	return true, seconds(retry), nil
}

// ResetLimit forgets key's count (after a successful sign-in, say).
func (s *Store) ResetLimit(ctx context.Context, key string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM rate_limits WHERE key = $1`, key)
	return err
}

// PurgeRateLimits deletes windows that ended more than maxWindow ago.
func (s *Store) PurgeRateLimits(ctx context.Context, maxWindow time.Duration) (int64, error) {
	tag, err := s.db.Exec(ctx,
		`DELETE FROM rate_limits WHERE window_start < now() - make_interval(secs => $1)`, maxWindow.Seconds())
	return tag.RowsAffected(), err
}

func seconds(s float64) time.Duration {
	return time.Duration(math.Ceil(s)) * time.Second
}
