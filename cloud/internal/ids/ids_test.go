package ids

import (
	"regexp"
	"testing"
)

var orgIDPattern = regexp.MustCompile(`^org_[0-9a-f]{12}$`)

func TestNewHasPrefixAndHexSuffix(t *testing.T) {
	got := New("org")
	if !orgIDPattern.MatchString(got) {
		t.Fatalf("New(org) = %q, want match %s", got, orgIDPattern)
	}
}

func TestNewIsUnique(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for i := 0; i < 1000; i++ {
		id := New("user")
		if seen[id] {
			t.Fatalf("New returned duplicate id %q after %d calls", id, i)
		}
		seen[id] = true
	}
}
