package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

func play(seq int64, at time.Time, playlist string) devicewire.PlayEvent {
	return devicewire.PlayEvent{Seq: seq, StartedAt: at, DurationMS: 8000, PlaylistID: playlist, ItemID: "it", Outcome: devicewire.PlayPlayed}
}

func TestPlaysAreStoredOnceAndAcknowledged(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	d, _ := f.enroll(t)
	p, _ := f.s.IssuePairing(ctx, d.ID)
	if _, err := f.s.ClaimByCode(ctx, f.org.ID, "", p.Code, "Lobby"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	batch := []devicewire.PlayEvent{
		play(1, now.Add(-time.Hour), "pl_a"),
		play(2, now.Add(-30*time.Minute), "pl_b"),
		play(3, now.Add(-60*24*time.Hour), "pl_a"), // a journal from two months ago
		play(4, now.Add(48*time.Hour), "pl_a"),     // a clock two days ahead
	}
	r, err := f.s.RecordPlays(ctx, d.ID, batch)
	if err != nil || r.AckedSeq != 4 || r.Stored != 2 || r.Skipped != 2 {
		t.Fatalf("record: %+v %v", r, err)
	}
	// Sent again (the ack was lost): nothing new.
	if r, err := f.s.RecordPlays(ctx, d.ID, batch[:2]); err != nil || r.Stored != 0 || r.AckedSeq != 2 {
		t.Fatalf("resend: %+v %v", r, err)
	}
	tr, _ := f.s.DeviceTrustByID(ctx, d.ID)
	if tr.PopAckedSeq != 4 {
		t.Fatalf("pop_acked_seq %d", tr.PopAckedSeq)
	}

	window := store.PlayFilter{From: now.Add(-24 * time.Hour), To: now.Add(time.Minute)}
	plays, sum, err := f.s.Plays(ctx, f.org.ID, window, 10)
	if err != nil || len(plays) != 2 || plays[0].Seq != 2 || plays[0].DeviceName != "Lobby" || sum.Plays != 2 || sum.Devices != 1 || sum.Screens != 1 {
		t.Fatalf("report: %+v %+v %v", plays, sum, err)
	}
	only := window
	only.PlaylistID = "pl_a"
	if plays, sum, _ := f.s.Plays(ctx, f.org.ID, only, 10); len(plays) != 1 || sum.Plays != 1 {
		t.Fatalf("by playlist: %+v", plays)
	}
	none := window
	none.Devices = []string{}
	if plays, sum, _ := f.s.Plays(ctx, f.org.ID, none, 10); len(plays) != 0 || sum.Screens != 0 {
		t.Fatalf("no visible screens: %+v %+v", plays, sum)
	}
	if plays, _, _ := f.s.Plays(ctx, f.other.ID, window, 10); len(plays) != 0 {
		t.Fatalf("another org sees %d plays", len(plays))
	}
}

func TestAnUnclaimedDevicesPlaysAreAcknowledgedAndDropped(t *testing.T) {
	f := newTrust(t)
	d, _ := f.enroll(t)
	r, err := f.s.RecordPlays(context.Background(), d.ID, []devicewire.PlayEvent{play(7, time.Now(), "pl")})
	if err != nil || r.AckedSeq != 7 || r.Stored != 0 || r.Skipped != 1 {
		t.Fatalf("unclaimed: %+v %v", r, err)
	}
}

func TestPlayPartitionsComeAndGo(t *testing.T) {
	f := newTrust(t)
	ctx := context.Background()
	parts := func() int {
		var n int
		if err := f.platform.QueryRow(ctx,
			`SELECT count(*) FROM pg_inherits WHERE inhparent = 'play_events'::regclass`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := parts()
	// An old month, as if the table had been running for two years.
	if _, err := f.platform.Exec(ctx, `SELECT play_events_ensure_partitions(-24, -23)`); err != nil {
		t.Fatal(err)
	}
	if parts() != before+2 {
		t.Fatalf("partitions %d, want %d", parts(), before+2)
	}
	created, dropped, err := f.s.MaintainPlayPartitions(ctx, time.Now())
	if err != nil || dropped != 2 || created != 0 {
		t.Fatalf("maintain: created %d dropped %d %v", created, dropped, err)
	}
	if parts() != before {
		t.Fatalf("partitions %d, want %d", parts(), before)
	}
}
