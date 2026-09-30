package api_test

import (
	"net/http"
	"testing"
)

func TestAMenuPublishesTheProductTheScreenShows(t *testing.T) {
	f := newAPIFixture(t, nil)
	prd := f.made(t, "/v1/products", `{"name":"Burger","price_cents":899,"currency":"GBP","calories":540,"allergens":["gluten"]}`)
	menu := f.made(t, "/v1/menus", `{"name":"Lunch","sections":[{"name":"Mains","items":[{"product_id":"`+prd+`"}]}]}`)

	res := f.acme(t, http.MethodPost, "/v1/menus/"+menu+"/publish", "")
	if res.code != http.StatusOK || res.body["status"] != "published" {
		t.Fatalf("publish: %d %s", res.code, res.raw)
	}

	res = f.acme(t, http.MethodPatch, "/v1/products/"+prd, `{"sold_out":true}`)
	if res.code != http.StatusOK || res.body["sold_out"] != true {
		t.Fatalf("sold out: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodGet, "/v1/menus/"+menu, "")
	sections, _ := res.body["sections"].([]any)
	if res.code != http.StatusOK || len(sections) != 1 {
		t.Fatalf("menu: %d %s", res.code, res.raw)
	}
	items, _ := sections[0].(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["sold_out"] != true {
		t.Fatalf("item: %s", res.raw)
	}

	res = f.acme(t, http.MethodPut, "/v1/products/"+prd+"/offer", `{"label":"Lunch","kind":"percent","amount":20}`)
	offer, _ := res.body["offer"].(map[string]any)
	if res.code != http.StatusOK || offer["label"] != "Lunch" || offer["amount"] != float64(20) {
		t.Fatalf("offer: %d %s", res.code, res.raw)
	}

	if res := f.acme(t, http.MethodPut, "/v1/catalog/shopify", `{"domain":"evil.example","token":"shpat_x"}`); res.code != http.StatusUnprocessableEntity && res.code != http.StatusBadRequest {
		t.Fatalf("shopify domain: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","elements":[{"id":"title","kind":"text","x":6,"y":6,"w":70,"h":20,"text":"Today's menu","enter":"rise","delay":0}]}}`)
	style, _ := res.body["style"].(map[string]any)
	elements, _ := style["elements"].([]any)
	if res.code != http.StatusOK || len(elements) != 1 {
		t.Fatalf("canvas: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","elements":[{"id":"bad","kind":"logo","x":0,"y":0,"w":10,"h":10}]}}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("canvas kind: %d %s", res.code, res.raw)
	}
	wdg := f.made(t, "/v1/widgets", `{"name":"Board","type":"menu","config":{"menu_id":"`+menu+`"}}`)
	if wdg == "" {
		t.Fatal("menu widget")
	}
}
