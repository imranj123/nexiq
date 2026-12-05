package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/cloud/internal/ids"
	"github.com/nexiq/signage/cloud/internal/ota"
)

// ApproveRescue never turns an unverified or withdrawn release into rescue.
func (s *Store) ApproveRescue(ctx context.Context, id, by string, approved bool) (*Release, error) {
	return scanRelease(s.db.QueryRow(ctx, `UPDATE os_releases SET
        rescue_approved_at = CASE WHEN $3 THEN now() ELSE NULL END,
        rescue_approved_by = CASE WHEN $3 THEN $2 ELSE NULL END
        WHERE id=$1 AND (NOT $3 OR (status='ready' AND NOT EXISTS
          (SELECT 1 FROM ota_rollouts WHERE release_id=$1 AND status='halted')))
        RETURNING `+releaseColumns, id, nullable(by), approved))
}

// RescueRelease selects only the exact channel, never an unapproved fallback.
// A halted rollout disqualifies a release even if it was approved earlier.
func (s *Store) RescueRelease(ctx context.Context, compatible, channel string) (*Release, error) {
	rows, err := s.db.Query(ctx, `SELECT `+releaseColumns+` FROM os_releases
      WHERE compatible=$1 AND channel=$2 AND status='ready' AND rescue_approved_at IS NOT NULL
        AND NOT EXISTS (SELECT 1 FROM ota_rollouts WHERE release_id=os_releases.id AND status='halted')`, compatible, channel)
	if err != nil {
		return nil, err
	}
	releases, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Release, error) { return scanRelease(r) })
	if err != nil {
		return nil, err
	}
	var latest *Release
	for _, release := range releases {
		if latest == nil || ota.Compare(release.Version, latest.Version) > 0 {
			latest = release
		}
	}
	if latest == nil {
		return nil, ErrNotFound
	}
	return latest, nil
}

// RescueOffer authorizes discovery by current registered identity. Inventory
// units use stable firmware only. No org settings/credentials leave this API.
func (s *Store) RescueOffer(ctx context.Context, deviceID string) (*Attempt, *Release, error) {
	var attempt *Attempt
	var release *Release
	err := s.InTx(ctx, func(tx *Store) error {
		if _, err := tx.db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('ota:' || $1))`, deviceID); err != nil {
			return err
		}
		var compatible, channel, org string
		err := tx.db.QueryRow(ctx, `SELECT d.compatible,COALESCE(o.update_channel,'stable'),COALESCE(d.org_id,'')
          FROM devices d LEFT JOIN organizations o ON o.id=d.org_id
          WHERE d.id=$1 AND d.slot='recovery' AND d.status <> 'retired'`, deviceID).Scan(&compatible, &channel, &org)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		release, err = tx.RescueRelease(ctx, compatible, channel)
		if err != nil {
			return err
		}
		// Resume the same offer after download interruption. An old rollout
		// cannot occupy the recovery worker or bypass rescue approval.
		attempt, err = scanAttempt(tx.db.QueryRow(ctx, `SELECT `+attemptColumns+` FROM ota_attempts
          WHERE device_id=$1 AND finished_at IS NULL AND rescue AND release_id=$2`, deviceID, release.ID))
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if _, err = tx.db.Exec(ctx, `UPDATE ota_attempts SET phase='cancelled',finished_at=now(),updated_at=now()
          WHERE device_id=$1 AND finished_at IS NULL`, deviceID); err != nil {
			return err
		}
		attempt, err = scanAttempt(tx.db.QueryRow(ctx, `INSERT INTO ota_attempts
          (offer_id,release_id,device_id,org_id,from_version,rescue) VALUES ($1,$2,$3,$4,'recovery',true)
          RETURNING `+attemptColumns, ids.New("ota"), release.ID, deviceID, nullable(org)))
		return err
	})
	return attempt, release, err
}

// RescueEligible is rechecked at each resumed bundle request, so revocation
// of approval or a halted rollout stops future downloads too.
func (s *Store) RescueEligible(ctx context.Context, id string) (bool, error) {
	var eligible bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM os_releases WHERE id=$1 AND status='ready'
       AND rescue_approved_at IS NOT NULL AND NOT EXISTS
       (SELECT 1 FROM ota_rollouts WHERE release_id=$1 AND status='halted'))`, id).Scan(&eligible)
	return eligible, err
}
