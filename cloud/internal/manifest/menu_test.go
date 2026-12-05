package manifest

import (
	"testing"

	"github.com/nexiq/signage/protocol/devicewire"
)

func TestMenuSnapshotNamesItsPictures(t *testing.T) {
	snap := map[string]any{
		"sections": []any{
			map[string]any{
				"items": []any{
					map[string]any{"media_id": "med_1", "motion_id": "med_2"},
				},
			},
		},
		"style": map[string]any{
			"elements": []any{
				map[string]any{
					"media_id": "med_board",
					"parts": []any{
						map[string]any{"media_id": "med_logo"},
					},
				},
			},
		},
	}
	if got := menuMediaIDs(snap); len(got) != 4 || got[0] != "med_1" || got[1] != "med_2" || got[2] != "med_board" || got[3] != "med_logo" {
		t.Fatalf("media ids: %v", got)
	}
	sha, motion := "abc", "def"
	assets := map[string]devicewire.ManifestAsset{
		"med_1": {SHA256: &sha},
		"med_2": {SHA256: &motion},
	}
	stampMenuChecksums(snap, assets)
	item := snap["sections"].([]any)[0].(map[string]any)["items"].([]any)[0].(map[string]any)
	if item["image_sha256"] != "abc" || item["motion_sha256"] != "def" {
		t.Fatalf("checksums: %#v", item)
	}
}
