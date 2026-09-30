package pop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nexiq/signage/protocol/devicewire"
)

func play(item string) devicewire.PlayEvent {
	return devicewire.PlayEvent{
		StartedAt: time.Date(2026, 9, 26, 12, 0, 0, 0, time.UTC), DurationMS: 10000,
		PlaylistID: "pl_1", ItemID: item, Outcome: devicewire.PlayPlayed,
	}
}

func open(t *testing.T, dir string, limit int64) *Journal {
	t.Helper()
	j, err := Open(dir, limit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = j.Close() })
	return j
}

func TestAppendAckAndReplay(t *testing.T) {
	dir := t.TempDir()
	j := open(t, dir, 0)
	for _, item := range []string{"a", "b", "c"} {
		if _, err := j.Append(play(item)); err != nil {
			t.Fatal(err)
		}
	}
	got := j.Pending(2)
	if len(got) != 2 || got[0].Seq != 1 || got[1].Seq != 2 || got[1].ItemID != "b" {
		t.Fatalf("pending = %+v", got)
	}
	if err := j.Ack(2); err != nil {
		t.Fatal(err)
	}
	if err := j.Ack(1); err != nil { // an old ack changes nothing
		t.Fatal(err)
	}
	if j.Len() != 1 || j.Acked() != 2 {
		t.Fatalf("len %d acked %d", j.Len(), j.Acked())
	}
	_ = j.Close()

	// A restart keeps the unacknowledged play and the numbering.
	again := open(t, dir, 0)
	if p := again.Pending(10); len(p) != 1 || p[0].Seq != 3 || p[0].ItemID != "c" {
		t.Fatalf("after restart: %+v", p)
	}
	e, err := again.Append(play("d"))
	if err != nil || e.Seq != 4 {
		t.Fatalf("next seq = %d, %v", e.Seq, err)
	}
	if err := again.Ack(99); err != nil { // clamps to what exists
		t.Fatal(err)
	}
	if again.Acked() != 4 || again.Len() != 0 {
		t.Fatalf("acked %d len %d", again.Acked(), again.Len())
	}
	if fi, _ := os.Stat(filepath.Join(dir, journalFile)); fi.Size() != 0 {
		t.Fatalf("an all-acked journal keeps %d bytes", fi.Size())
	}
	_ = again.Close()

	// Numbering carries on after the journal was emptied.
	third := open(t, dir, 0)
	if e, _ := third.Append(play("e")); e.Seq != 5 {
		t.Fatalf("seq after compaction = %d", e.Seq)
	}
}

func TestTornLastLineIsDropped(t *testing.T) {
	dir := t.TempDir()
	j := open(t, dir, 0)
	for _, item := range []string{"a", "b"} {
		if _, err := j.Append(play(item)); err != nil {
			t.Fatal(err)
		}
	}
	_ = j.Close()
	f, err := os.OpenFile(filepath.Join(dir, journalFile), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"seq":3,"started_at":"2026-`)
	_ = f.Close()

	again := open(t, dir, 0)
	if again.Len() != 2 {
		t.Fatalf("pending after a torn write = %d", again.Len())
	}
	if e, _ := again.Append(play("c")); e.Seq != 3 {
		t.Fatalf("seq = %d", e.Seq)
	}
	_ = again.Close()
	third := open(t, dir, 0)
	if p := third.Pending(10); len(p) != 3 || p[2].ItemID != "c" {
		t.Fatalf("the torn tail was not cut cleanly: %+v", p)
	}
}

func TestCap(t *testing.T) {
	j := open(t, t.TempDir(), 400)
	var full error
	for i := 0; i < 10 && full == nil; i++ {
		_, full = j.Append(play("x"))
	}
	if !errors.Is(full, ErrFull) {
		t.Fatalf("no ErrFull: %v", full)
	}
	n := j.Len()
	if err := j.Ack(int64(n)); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Append(play("y")); err != nil {
		t.Fatalf("after acking, the journal should have room: %v", err)
	}
}
