package api_test

import (
	"net/http"
	"testing"
)

// Features still being built reach only the organizations a platform
// administrator turned them on for.
func TestUnfinishedFeaturesArePerOrganization(t *testing.T) {
	f := newAPIFixture(t, nil)
	globex := mobileSession(t, f.store, "owner@globex.test", "globex")
	as := func(method, path, body string) response { return do(t, f.h, method, path, globex, "globex", body) }

	if res := as(http.MethodGet, "/v1/walls", ""); res.code != http.StatusForbidden || res.problem(t) != "feature_disabled" {
		t.Fatalf("walls without the feature: %d %s", res.code, res.raw)
	}
	if res := as(http.MethodPost, "/v1/mesh/servers", `{"name":"hub","role":"hub"}`); res.code != http.StatusForbidden || res.problem(t) != "feature_disabled" {
		t.Fatalf("mesh without the feature: %d %s", res.code, res.raw)
	}
	me := as(http.MethodGet, "/v1/me", "")
	if feats, _ := me.body["features"].([]any); me.code != http.StatusOK || len(feats) != 0 {
		t.Fatalf("me.features: %s", me.raw)
	}

	// The platform turns walls on for globex.
	boss := func(method, path, body string) response { return do(t, f.h, method, path, f.masterToken, "", body) }
	id := globexID(t, f)
	if res := boss(http.MethodPatch, "/v1/platform/orgs/"+id, `{"features":["teleport"]}`); res.code != http.StatusBadRequest {
		t.Fatalf("unknown feature: %d %s", res.code, res.raw)
	}
	res := boss(http.MethodPatch, "/v1/platform/orgs/"+id, `{"features":["walls"]}`)
	if eff, _ := res.body["features_in_effect"].([]any); res.code != http.StatusOK || len(eff) != 1 || eff[0] != "walls" {
		t.Fatalf("turn walls on: %d %s", res.code, res.raw)
	}
	if res := as(http.MethodGet, "/v1/walls", ""); res.code != http.StatusOK {
		t.Fatalf("walls with the feature: %d %s", res.code, res.raw)
	}
	if res := as(http.MethodGet, "/v1/mesh/servers", ""); res.code != http.StatusForbidden {
		t.Fatalf("mesh still off: %d", res.code)
	}
	if feats, _ := as(http.MethodGet, "/v1/me", "").body["features"].([]any); len(feats) != 1 {
		t.Fatalf("me.features after: %v", feats)
	}
}
