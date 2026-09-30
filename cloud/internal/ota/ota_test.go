package ota_test

import (
	"fmt"
	"testing"

	"github.com/nexiq/signage/cloud/internal/ota"
)

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"2026.10.2", "2026.10.10", -1},
		{"1.2", "1.2.1", -1},
		{"1.2.0-rc1", "1.2.0", -1},
		{"1.2.0-rc2", "1.2.0-rc10", -1},
		{"2026.11.0", "2026.10.9", 1},
		{"v1.0", "v1.0", 0},
		{"", "0.0.1", -1},
		{"1.2.3", "1.2.x", 1},
		{"2026.10.1+g1a2b3c", "2026.10.1+g1a2b3c", 0},
	} {
		if got := ota.Compare(c.a, c.b); sign(got) != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := ota.Compare(c.b, c.a); sign(got) != -c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.b, c.a, got, -c.want)
		}
	}
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}

// Stages reach about their share of a fleet, each stage includes the
// last, and different rollouts pick different first screens.
func TestCohorts(t *testing.T) {
	const n = 20000
	inOne := 0
	for i := range n {
		id := fmt.Sprintf("dev_%d", i)
		one, ten := ota.InStage("rol_a", id, 1), ota.InStage("rol_a", id, 10)
		if one && !ten {
			t.Fatalf("%s is in the 1%% stage but not the 10%% one", id)
		}
		if one {
			inOne++
		}
		if !ota.InStage("rol_a", id, 100) {
			t.Fatal("100% left a screen out")
		}
	}
	if inOne < n/200 || inOne > n*2/100 {
		t.Fatalf("1%% stage reached %d of %d", inOne, n)
	}
	same := 0
	for i := range 1000 {
		id := fmt.Sprintf("dev_%d", i)
		if ota.Bucket("rol_a", id) == ota.Bucket("rol_b", id) {
			same++
		}
	}
	if same > 10 {
		t.Fatalf("rollouts share buckets: %d of 1000", same)
	}
}

func TestHaltReason(t *testing.T) {
	th := ota.Thresholds{MaxFailureRate: 0.05, MaxRollbackRate: 0.02, MinSample: 5}
	if r := ota.HaltReason(ota.Health{Failed: 3}, th); r != "" {
		t.Fatalf("halted on too small a sample: %s", r)
	}
	if r := ota.HaltReason(ota.Health{Succeeded: 99, Failed: 1}, th); r != "" {
		t.Fatalf("halted at 1%% failures: %s", r)
	}
	if r := ota.HaltReason(ota.Health{Succeeded: 90, Failed: 10}, th); r != "failure rate 10.0% is over 5.0%" {
		t.Fatalf("failures: %q", r)
	}
	if r := ota.HaltReason(ota.Health{Succeeded: 3, RolledBack: 2}, th); r != "rollback rate 40.0% is over 2.0%" {
		t.Fatalf("rollbacks: %q", r)
	}
}

func TestValidStages(t *testing.T) {
	for stages, want := range map[string]bool{
		"1,10,50,100": true, "100": true, "10,5,100": false, "1,50": false, "0,100": false, "": false,
	} {
		var s []int32
		for _, p := range splitInts(stages) {
			s = append(s, int32(p))
		}
		if got := ota.ValidStages(s); got != want {
			t.Errorf("%q: %v", stages, got)
		}
	}
}

func splitInts(s string) []int {
	var out []int
	n, have := 0, false
	for _, r := range s + "," {
		if r == ',' {
			if have {
				out = append(out, n)
			}
			n, have = 0, false
			continue
		}
		n, have = n*10+int(r-'0'), true
	}
	return out
}
