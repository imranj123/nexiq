package api_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/nexiq/signage/cloud/internal/store"
	"github.com/nexiq/signage/protocol/devicewire"
)

func TestPlaysReport(t *testing.T) {
	f := newAPIFixture(t, nil)
	ctx := context.Background()
	now := time.Now().UTC()
	if _, err := f.store.RecordPlays(ctx, f.acmeDeviceID, []devicewire.PlayEvent{
		{Seq: 1, StartedAt: now.Add(-2 * time.Hour), DurationMS: 8000, PlaylistID: "pl_a", ItemID: "it_1", Outcome: devicewire.PlayPlayed},
		{Seq: 2, StartedAt: now.Add(-time.Hour), DurationMS: 4500, PlaylistID: "pl_b", ItemID: "it_2", Outcome: devicewire.PlayPlayed},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.RecordPlays(ctx, f.globexDeviceID, []devicewire.PlayEvent{
		{Seq: 1, StartedAt: now, DurationMS: 1000, Outcome: devicewire.PlayPlayed},
	}); err != nil {
		t.Fatal(err)
	}
	res := f.acme(t, http.MethodGet, "/v1/reports/plays", "")
	plays, _ := res.body["plays"].([]any)
	sum, _ := res.body["summary"].(map[string]any)
	if res.code != http.StatusOK || len(plays) != 2 || sum["total_plays"] != float64(2) || sum["coverage_pct"] != float64(100) {
		t.Fatalf("report: %d %s", res.code, res.raw)
	}
	newest, _ := plays[0].(map[string]any)
	if newest["playlist_id"] != "pl_b" || newest["duration_sec"] != 4.5 || newest["device_id"] != f.acmeDeviceID {
		t.Fatalf("newest play: %v", newest)
	}
	res = f.acme(t, http.MethodGet, "/v1/reports/plays?playlist_id=pl_a&limit=1", "")
	if plays, _ := res.body["plays"].([]any); len(plays) != 1 {
		t.Fatalf("by playlist: %s", res.raw)
	}
	from := url.QueryEscape(now.Add(-90 * time.Minute).Format(time.RFC3339))
	res = f.acme(t, http.MethodGet, "/v1/reports/plays?from="+from, "")
	if plays, _ := res.body["plays"].([]any); len(plays) != 1 {
		t.Fatalf("from: %s", res.raw)
	}
	if res := f.acme(t, http.MethodGet, "/v1/reports/plays?from="+from+"&to="+from, ""); res.code != http.StatusBadRequest {
		t.Fatalf("empty period: %d", res.code)
	}
	// A member limited to a workspace with no screens sees none of the plays.
	tok, _, _, _ := scoped(t, f)
	if _, err := f.store.UpdateDevice(ctx, f.acmeID, f.acmeDeviceID, store.DevicePatch{WorkspaceID: store.OptionalID{Set: true}}); err != nil {
		t.Fatal(err)
	}
	res = do(t, f.h, http.MethodGet, "/v1/reports/plays", tok, "acme", "")
	if plays, _ := res.body["plays"].([]any); res.code != http.StatusOK || len(plays) != 0 {
		t.Fatalf("scoped: %d %s", res.code, res.raw)
	}
}
