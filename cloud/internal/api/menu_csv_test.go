package api_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestMenuCSVImportDryRun(t *testing.T) {
	f := newAPIFixture(t, nil)
	menu := f.made(t, "/v1/menus", `{"name":"Import test"}`)
	csv := "Category,Item Name,Price\nMains,Burger,12.50\n"
	body, _ := json.Marshal(map[string]any{"csv": csv, "dry_run": true})
	res := f.acme(t, http.MethodPost, "/v1/menus/"+menu+"/import-csv", string(body))
	if res.code != http.StatusOK {
		t.Fatalf("dry run: %d %s", res.code, res.raw)
	}
	if res.body["ok"] != true {
		t.Fatalf("expected ok: %s", res.raw)
	}
}

func TestMenuCSVImportApply(t *testing.T) {
	f := newAPIFixture(t, nil)
	menu := f.made(t, "/v1/menus", `{"name":"Import apply"}`)
	csv := "Category,Item Name,Description,Price\nStarters,Soup,Warm,6.00\n"
	body, _ := json.Marshal(map[string]any{"csv": csv, "currency": "GBP"})
	res := f.acme(t, http.MethodPost, "/v1/menus/"+menu+"/import-csv", string(body))
	if res.code != http.StatusOK {
		t.Fatalf("import: %d %s", res.code, res.raw)
	}
	menuObj, _ := res.body["menu"].(map[string]any)
	if menuObj == nil {
		t.Fatalf("missing menu: %s", res.raw)
	}
}

func TestMenuCSVImportRejectsBadRow(t *testing.T) {
	f := newAPIFixture(t, nil)
	menu := f.made(t, "/v1/menus", `{"name":"Bad csv"}`)
	body, _ := json.Marshal(map[string]any{"csv": "Name,Price\nOnly,1\n", "dry_run": true})
	res := f.acme(t, http.MethodPost, "/v1/menus/"+menu+"/import-csv", string(body))
	if res.code != http.StatusOK || res.body["ok"] != false {
		t.Fatalf("expected validation failure: %d %s", res.code, res.raw)
	}
}
