package manifest

import (
	"strings"
	"testing"

	"github.com/nexiq/signage/cloud/internal/store/contentdb"
)

func TestEachBoardGetsTheRenditionItDecodes(t *testing.T) {
	sha := func(c string) string { return strings.Repeat(c, 64) }
	orig, h264, hevc := sha("1"), sha("2"), sha("3")
	video := &contentdb.MediaAsset{ID: "med_v", Kind: "video", Name: "Clip", Status: "ready", Sha256: &orig}
	rends := map[string]*contentdb.MediaRendition{
		"original": {Profile: "original", Sha256: orig, Size: 100},
		"h264":     {Profile: "h264", Sha256: h264, Size: 40},
		"hevc":     {Profile: "hevc", Sha256: hevc, Size: 30},
	}
	for board, want := range map[string]string{
		"rpi5_prebuilt": hevc, "rpi5": hevc, "rpi4_64_prebuilt": h264, "rpi3_64": h264, "rpizero2w_64": h264, "": h264,
	} {
		a, ok := deliver(video, rends, board)
		if !ok || a.SHA256 == nil || *a.SHA256 != want || a.URL != AssetPath(want) {
			t.Errorf("%q: %+v", board, a)
		}
	}
	// An image is shown from its image rendition, which may be the original.
	img := &contentdb.MediaAsset{ID: "med_i", Kind: "image", Status: "ready", Sha256: &orig}
	if a, ok := deliver(img, map[string]*contentdb.MediaRendition{"image": {Sha256: orig, Size: 9}}, "rpi5"); !ok || *a.SHA256 != orig || a.Size != 9 {
		t.Errorf("image: %+v", a)
	}
}

func TestOnlyStoredMediaReachesScreens(t *testing.T) {
	for _, status := range []string{"uploading", "importing", "processing", "failed"} {
		m := &contentdb.MediaAsset{Kind: "image", Status: status, Url: "https://cdn.test/a.png"}
		if _, ok := deliver(m, nil, ""); ok {
			t.Errorf("%s media reached a screen", status)
		}
	}
	// From before P8: still shown from its address until imported.
	legacy := &contentdb.MediaAsset{Kind: "image", Status: "ready", Url: "https://cdn.test/a.png", Size: 3}
	if a, ok := deliver(legacy, nil, ""); !ok || a.URL != "https://cdn.test/a.png" || a.SHA256 != nil {
		t.Errorf("legacy media: %+v %v", a, ok)
	}
}
