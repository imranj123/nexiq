package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nexiq/signage/protocol/devicewire"
)

// Proof of play (migration 00016).

// PlayWindow is how far back and ahead of now a play event may have
// started to be stored. A screen journals plays while offline and sends
// them later; events outside the window (a clock that was badly wrong, a
// journal older than a month) are acknowledged but not stored.
var PlayWindow = struct{ Back, Ahead time.Duration }{35 * 24 * time.Hour, 24 * time.Hour}

// PlayRetention is how long play events are kept.
const PlayRetention = 13 * 30 * 24 * time.Hour

// PlayBatchResult is what RecordPlays did with a batch.
type PlayBatchResult struct {
	// AckedSeq is the highest sequence number now stored or discarded for
	// good: the device may drop everything up to it.
	AckedSeq int64
	Stored   int
	Skipped  int
}

// RecordPlays stores a batch of a device's play events for its current
// organization. Resending a batch stores nothing twice. Events from a device
// in no organization, or outside PlayWindow, are acknowledged and dropped.
func (s *Store) RecordPlays(ctx context.Context, deviceID string, events []devicewire.PlayEvent) (*PlayBatchResult, error) {
	out := &PlayBatchResult{}
	for _, e := range events {
		out.AckedSeq = max(out.AckedSeq, e.Seq)
	}
	var orgID *string
	err := s.db.QueryRow(ctx, `SELECT org_id FROM devices WHERE id = $1`, deviceID).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var (
		seqs, durations                                  []int64
		starts                                           []time.Time
		playlists, items, layouts, zones, assets, hashes []*string
		outcomes                                         []string
		unsynced                                         []bool
	)
	opt := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	for _, e := range events {
		if orgID == nil || e.StartedAt.Before(now.Add(-PlayWindow.Back)) || e.StartedAt.After(now.Add(PlayWindow.Ahead)) {
			out.Skipped++
			continue
		}
		seqs = append(seqs, e.Seq)
		starts = append(starts, e.StartedAt)
		durations = append(durations, e.DurationMS)
		playlists = append(playlists, opt(e.PlaylistID))
		items = append(items, opt(e.ItemID))
		layouts = append(layouts, opt(e.LayoutID))
		zones = append(zones, opt(e.ZoneID))
		assets = append(assets, opt(e.AssetID))
		hashes = append(hashes, opt(e.AssetSHA256))
		outcomes = append(outcomes, e.Outcome)
		unsynced = append(unsynced, e.ClockUnsynced)
	}
	err = s.InTx(ctx, func(tx *Store) error {
		if len(seqs) > 0 {
			tag, err := tx.db.Exec(ctx,
				`INSERT INTO play_events (org_id, device_id, seq, started_at, duration_ms, playlist_id, item_id,
				                          layout_id, zone_id, asset_id, asset_sha256, outcome, clock_unsynced)
				 SELECT $1, $2, e.seq, e.started_at, e.duration_ms, e.playlist_id, e.item_id,
				        e.layout_id, e.zone_id, e.asset_id, e.asset_sha256, e.outcome, e.clock_unsynced
				   FROM unnest($3::bigint[], $4::timestamptz[], $5::bigint[], $6::text[], $7::text[],
				               $8::text[], $9::text[], $10::text[], $11::text[], $12::text[], $13::bool[])
				        AS e(seq, started_at, duration_ms, playlist_id, item_id, layout_id, zone_id,
				             asset_id, asset_sha256, outcome, clock_unsynced)
				 ON CONFLICT DO NOTHING`,
				*orgID, deviceID, seqs, starts, durations, playlists, items, layouts, zones, assets, hashes, outcomes, unsynced)
			if err != nil {
				return err
			}
			out.Stored = int(tag.RowsAffected())
		}
		_, err := tx.db.Exec(ctx,
			`UPDATE devices SET pop_acked_seq = GREATEST(pop_acked_seq, $2) WHERE id = $1`, deviceID, out.AckedSeq)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PlayFilter narrows the plays report.
type PlayFilter struct {
	From, To   time.Time
	DeviceID   string
	PlaylistID string
	// Devices, when not nil, limits plays to these screens (a member limited
	// to some workspaces).
	Devices []string
}

// Play is one stored play event.
type Play struct {
	DeviceID   string
	DeviceName string
	Seq        int64
	StartedAt  time.Time
	DurationMS int64
	PlaylistID string
	ItemID     string
	LayoutID   string
	Outcome    string
}

// PlaysSummary totals a report's plays.
type PlaysSummary struct {
	Plays   int
	Devices int
	// Screens is how many screens the organization (or the caller's scope)
	// has, for coverage.
	Screens int
}

// Plays returns orgID's newest plays matching f (at most limit), and totals
// over all of them.
func (s *Store) Plays(ctx context.Context, orgID string, f PlayFilter, limit int) ([]*Play, *PlaysSummary, error) {
	var (
		out []*Play
		sum PlaysSummary
	)
	err := s.inOrg(ctx, orgID, func(o *Store) error {
		where := `p.org_id = $1 AND p.started_at >= $2 AND p.started_at < $3
		   AND ($4 = '' OR p.device_id = $4) AND ($5 = '' OR p.playlist_id = $5)
		   AND ($6::text[] IS NULL OR p.device_id = ANY($6))`
		args := []any{orgID, f.From, f.To, f.DeviceID, f.PlaylistID, f.Devices}
		rows, err := o.db.Query(ctx,
			`SELECT p.device_id, COALESCE(d.name, ''), p.seq, p.started_at, p.duration_ms,
			        COALESCE(p.playlist_id, ''), COALESCE(p.item_id, ''), COALESCE(p.layout_id, ''), p.outcome
			   FROM play_events p LEFT JOIN devices d ON d.id = p.device_id AND d.org_id = p.org_id
			  WHERE `+where+`
			  ORDER BY p.started_at DESC, p.device_id, p.seq DESC LIMIT $7`, append(args, limit)...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (*Play, error) {
			var p Play
			err := r.Scan(&p.DeviceID, &p.DeviceName, &p.Seq, &p.StartedAt, &p.DurationMS, &p.PlaylistID, &p.ItemID, &p.LayoutID, &p.Outcome)
			return &p, err
		})
		if err != nil {
			return err
		}
		return o.db.QueryRow(ctx,
			`SELECT (SELECT count(*) FROM play_events p WHERE `+where+`),
			        (SELECT count(DISTINCT p.device_id) FROM play_events p WHERE `+where+`),
			        (SELECT count(*) FROM devices WHERE org_id = $1 AND status = 'active'
			            AND ($6::text[] IS NULL OR id = ANY($6)))`, args...).Scan(&sum.Plays, &sum.Devices, &sum.Screens)
	})
	return out, &sum, err
}

// MaintainPlayPartitions makes sure the next months have partitions and
// drops those past retention. It returns how many were created and dropped.
func (s *Store) MaintainPlayPartitions(ctx context.Context, now time.Time) (created, dropped int, err error) {
	if err := s.db.QueryRow(ctx, `SELECT play_events_ensure_partitions(0, 3)`).Scan(&created); err != nil {
		return 0, 0, err
	}
	err = s.db.QueryRow(ctx, `SELECT play_events_drop_before($1)`, now.Add(-PlayRetention)).Scan(&dropped)
	return created, dropped, err
}
