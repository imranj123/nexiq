package ota

import "testing"

func TestOlderThanRunningFollowsRAUCsFloor(t *testing.T) {
	for _, c := range []struct {
		offered, running string
		older            bool
	}{
		{"1.4.0", "1.4.1", true},
		{"1.4.1", "1.4.1", false}, // a reinstall of the same version is allowed
		{"1.5.0", "1.4.1", false},
		{"1.10.0", "1.9.9", false},
		{"2026.9.0", "2026.10.0", true},
		{"1.4.0-rc.1", "1.4.0", true},
		{"1.4.0", "1.4.0-rc.1", false},
		{"1.4.0-rc.2", "1.4.0-rc.10", true},
		{"1.4.0-alpha", "1.4.0-1", false}, // words sort above numbers
		{"1.4.0-rc.1", "1.4.0-rc.1.1", true},
		{"1.4.0+build.7", "1.4.0", false},
		{"0.0.1", "0.0.0-dev", false}, // a 0.0.0 pre-release sets no floor
		{"0.0.0-nightly.1", "0.0.0-nightly.2", false},
		{"0.9.0", "0.10.0", true},
		{"weekly", "1.0.0", false}, // not semantic: RAUC decides
		{"1.0", "1.0.1", false},
		{"1.0.0", "", false},
	} {
		if got := olderThanRunning(c.offered, c.running); got != c.older {
			t.Errorf("olderThanRunning(%q, %q) = %v, want %v", c.offered, c.running, got, c.older)
		}
	}
}
