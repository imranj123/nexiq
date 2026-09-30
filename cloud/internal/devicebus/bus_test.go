package devicebus

import "testing"

func TestSessionNotices(t *testing.T) {
	dev, ses, epoch, ok := parseSessionNotice(sessionNotice("dev_1", "ses_ab", 7))
	if !ok || dev != "dev_1" || ses != "ses_ab" || epoch != 7 {
		t.Fatalf("round trip: %q %q %d %v", dev, ses, epoch, ok)
	}
	// From a replica of the previous release.
	if dev, ses, epoch, ok := parseSessionNotice("dev_1 ses_ab"); !ok || dev != "dev_1" || ses != "ses_ab" || epoch != -1 {
		t.Fatalf("old notice: %q %q %d %v", dev, ses, epoch, ok)
	}
	for _, bad := range []string{"", "dev_1", "dev_1 ", "dev_1 ses#x", "dev_1 #3"} {
		if _, _, _, ok := parseSessionNotice(bad); ok {
			t.Errorf("parsed %q", bad)
		}
	}
}
