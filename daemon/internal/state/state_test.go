package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenStartsFromDefaultsAndPersists(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Get(); got != Defaults() {
		t.Fatalf("fresh state = %+v", got)
	}
	changed, err := st.Update(func(s *State) { s.Claimed, s.OrgName = true, "Acme" })
	if err != nil || !changed {
		t.Fatalf("update: %v %v", changed, err)
	}
	if changed, _ := st.Update(func(s *State) { s.Claimed = true }); changed {
		t.Fatal("an update that changes nothing reported a change")
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Get(); !got.Claimed || got.OrgName != "Acme" || got.Region != "GB" {
		t.Fatalf("reloaded = %+v", got)
	}
}

func TestUnreadableStateIsMovedAside(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{torn"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := Open(dir)
	if !errors.Is(err, ErrCorrupt) || st == nil {
		t.Fatalf("Open = %v, %v", st, err)
	}
	if st.Get() != Defaults() {
		t.Fatal("a reset state is not the defaults")
	}
	aside, _ := filepath.Glob(filepath.Join(dir, FileName+".unreadable-*"))
	if len(aside) != 1 {
		t.Fatalf("aside = %v", aside)
	}
}

func TestFailedWriteRollsBack(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.path = filepath.Join(dir, "missing", FileName)
	if _, err := st.Update(func(s *State) { s.Name = "Lobby" }); err == nil {
		t.Fatal("a write into a missing directory succeeded")
	}
	if st.Get().Name != Defaults().Name {
		t.Fatal("a failed write kept its change")
	}
}
