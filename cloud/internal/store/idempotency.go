package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// IdempotentResponse is what a POST with an Idempotency-Key answered.
type IdempotentResponse struct {
	Method, Path string
	RequestHash  []byte
	// Status is 0 while the first request is still running.
	Status      int
	ContentType string
	ETag        string
	Body        []byte
}

// ClaimIdempotencyKey records that principal is sending a request under
// key. It returns nil when this is the first time, or what the earlier use
// of the key recorded (still running, or its response).
func (s *Store) ClaimIdempotencyKey(ctx context.Context, principal, key, method, path string, hash []byte) (*IdempotentResponse, error) {
	tag, err := s.db.Exec(ctx,
		`INSERT INTO idempotency_keys (principal, key, method, path, request_hash) VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT DO NOTHING`, principal, key, method, path, hash)
	if err != nil || tag.RowsAffected() == 1 {
		return nil, err
	}
	r := &IdempotentResponse{}
	var status *int
	err = s.db.QueryRow(ctx,
		`SELECT method, path, request_hash, status, content_type, etag, coalesce(body, '')
		   FROM idempotency_keys WHERE principal = $1 AND key = $2`, principal, key,
	).Scan(&r.Method, &r.Path, &r.RequestHash, &status, &r.ContentType, &r.ETag, &r.Body)
	if errors.Is(err, pgx.ErrNoRows) {
		// Purged or released between the two statements: try again.
		return s.ClaimIdempotencyKey(ctx, principal, key, method, path, hash)
	}
	if status != nil {
		r.Status = *status
	}
	return r, err
}

// CompleteIdempotencyKey stores the response to replay.
func (s *Store) CompleteIdempotencyKey(ctx context.Context, principal, key string, r IdempotentResponse) error {
	_, err := s.db.Exec(ctx,
		`UPDATE idempotency_keys SET status = $3, content_type = $4, etag = $5, body = $6
		  WHERE principal = $1 AND key = $2`, principal, key, r.Status, r.ContentType, r.ETag, r.Body)
	return err
}

// ReleaseIdempotencyKey forgets a key whose request failed on our side, so
// a retry runs again.
func (s *Store) ReleaseIdempotencyKey(ctx context.Context, principal, key string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM idempotency_keys WHERE principal = $1 AND key = $2`, principal, key)
	return err
}

// PurgeIdempotencyKeys deletes keys older than keep.
func (s *Store) PurgeIdempotencyKeys(ctx context.Context, keep time.Duration) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM idempotency_keys WHERE created_at < now() - make_interval(secs => $1)`, keep.Seconds())
	return tag.RowsAffected(), err
}
