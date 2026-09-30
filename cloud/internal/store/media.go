package store

import (
	"context"

	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

// StorageQuota is how much an organization may keep in storage, from its
// entitlements; -1 is unlimited.
func (s *Store) StorageQuota(ctx context.Context, orgID string) (int64, error) {
	var quota *int64
	if err := s.db.QueryRow(ctx, `SELECT storage_quota_bytes FROM organizations WHERE id = $1`, orgID).
		Scan(&quota); err != nil {
		return 0, err
	}
	if quota == nil {
		return -1, nil
	}
	return *quota, nil
}

// PlatformContent runs fn with the typed queries on the platform pool,
// which sees every organization: for the media worker's sweeps.
func (s *Store) PlatformContent(ctx context.Context, fn func(q *contentdb.Queries) error) error {
	return fn(contentdb.New(s.db))
}
