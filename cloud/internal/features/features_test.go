package features_test

import (
	"slices"
	"testing"

	"github.com/nexiq/signage/cloud/internal/features"
)

func TestOf(t *testing.T) {
	if got := features.Of(nil, nil); len(got) != 0 {
		t.Errorf("features from nowhere: %v", got)
	}
	if got := features.Of([]string{"teleport"}, []string{"mesh", "walls", "mesh", "teleport"}); !slices.Equal(got, []string{"walls", "mesh"}) {
		t.Errorf("turned on: %v", got)
	}
	if !features.Known("walls") || features.Known("teleport") {
		t.Error("Known")
	}
}
