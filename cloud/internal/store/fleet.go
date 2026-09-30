package store

import (
	"context"
	"time"
)

// SnapshotFleet records how many screens are claimed and online right now,
// per organization and for the whole platform, stamped at (truncated to
// the hour, so a second run in the same hour replaces nothing).
func (s *Store) SnapshotFleet(ctx context.Context, at time.Time) error {
	at = at.UTC().Truncate(time.Hour)
	_, err := s.db.Exec(ctx,
		`INSERT INTO fleet_snapshots (at, org_id, claimed, online)
		 SELECT $1::timestamptz, org_id, count(*), count(*) FILTER (WHERE device_online(id))
		   FROM devices WHERE org_id IS NOT NULL AND status <> 'retired'
		  GROUP BY org_id
		 UNION ALL
		 SELECT $1::timestamptz, NULL, count(*) FILTER (WHERE org_id IS NOT NULL),
		        count(*) FILTER (WHERE org_id IS NOT NULL AND device_online(id))
		   FROM devices WHERE status <> 'retired'
		 ON CONFLICT (at, COALESCE(org_id, '')) DO NOTHING`, at)
	return err
}

// PurgeFleetSnapshots deletes snapshots older than before.
func (s *Store) PurgeFleetSnapshots(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM fleet_snapshots WHERE at < $1`, before)
	return tag.RowsAffected(), err
}

// FleetPoint is the fleet at one hour.
type FleetPoint struct {
	At      time.Time `json:"at"`
	Claimed int       `json:"claimed"`
	Online  int       `json:"online"`
}

// DayCount is a count for one UTC day.
type DayCount struct {
	Day   string `json:"day"` // YYYY-MM-DD
	Count int    `json:"count"`
}

// fleetHistory returns the hourly snapshots since since, oldest first: for
// one organization, or the whole platform when orgID is "".
func (s *Store) fleetHistory(ctx context.Context, orgID string, since time.Time) ([]FleetPoint, error) {
	rows, err := s.db.Query(ctx,
		`SELECT at, claimed, online FROM fleet_snapshots
		  WHERE COALESCE(org_id, '') = $1 AND at >= $2 ORDER BY at`, orgID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FleetPoint{}
	for rows.Next() {
		var p FleetPoint
		if err := rows.Scan(&p.At, &p.Claimed, &p.Online); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// dailyCounts counts rows of query (which selects one timestamptz per row,
// with $1 the start) per UTC day from since to today, zero-filled.
func (s *Store) dailyCounts(ctx context.Context, query string, since time.Time) ([]DayCount, error) {
	rows, err := s.db.Query(ctx,
		`SELECT to_char(d, 'YYYY-MM-DD'), count(t.ts)
		   FROM generate_series(date_trunc('day', $1::timestamptz AT TIME ZONE 'UTC'),
		                        date_trunc('day', now() AT TIME ZONE 'UTC'), interval '1 day') d
		   LEFT JOIN (`+query+`) t(ts) ON date_trunc('day', t.ts AT TIME ZONE 'UTC') = d
		  GROUP BY d ORDER BY d`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DayCount{}
	for rows.Next() {
		var c DayCount
		if err := rows.Scan(&c.Day, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// NewOrgsPerDay counts organizations created per day since since.
func (s *Store) NewOrgsPerDay(ctx context.Context, since time.Time) ([]DayCount, error) {
	return s.dailyCounts(ctx, `SELECT created_at FROM organizations WHERE created_at >= $1`, since)
}

// ActivationsPerDay counts screens that went into service per day since
// since, across the platform.
func (s *Store) ActivationsPerDay(ctx context.Context, since time.Time) ([]DayCount, error) {
	return s.dailyCounts(ctx, `SELECT activated_at FROM devices WHERE activated_at >= $1`, since)
}
