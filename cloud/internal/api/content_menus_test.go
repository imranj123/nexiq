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
	res = f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","photo":"cutout","elements":[{"id":"card","kind":"product","x":8,"y":20,"w":30,"h":40,"product_id":"`+prd+`","photo":"cutout","enter":"pop","duration":500,"ease":"ease-out"}]}}`)
	style, _ = res.body["style"].(map[string]any)
	elements, _ = style["elements"].([]any)
	var card map[string]any
	if len(elements) == 1 {
		card, _ = elements[0].(map[string]any)
	}
	if res.code != http.StatusOK || style["photo"] != "cutout" || card == nil ||
		card["kind"] != "product" || card["product_id"] != prd || card["photo"] != "cutout" ||
		card["duration"] != float64(500) || card["ease"] != "ease-out" {
		t.Fatalf("product card: %d %s", res.code, res.raw)
	}
	res = f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","elements":[{"id":"card","kind":"product","x":8,"y":20,"w":30,"h":40,"product_id":"`+prd+`","parts":[{"id":"pic","kind":"shape","x":10,"y":8,"w":40,"h":36,"shape":"circle","source":"product","fit":"cover"},{"id":"logo","kind":"image","x":70,"y":70,"w":22,"h":22,"source":"media","media_id":"med_logo","fit":"contain"}]}]}}`)
	style, _ = res.body["style"].(map[string]any)
	elements, _ = style["elements"].([]any)
	var parts []any
	if len(elements) == 1 {
		card, _ = elements[0].(map[string]any)
		parts, _ = card["parts"].([]any)
	}
	if res.code != http.StatusOK || len(parts) != 2 || parts[1].(map[string]any)["media_id"] != "med_logo" {
		t.Fatalf("card parts: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","elements":[{"id":"bad","kind":"logo","x":0,"y":0,"w":10,"h":10}]}}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("canvas kind: %d %s", res.code, res.raw)
	}
	wdg := f.made(t, "/v1/widgets", `{"name":"Board","type":"menu","config":{"menu_id":"`+menu+`"}}`)
	if wdg == "" {
		t.Fatal("menu widget")
	}
}

func TestAMenuKeepsDesignerLayerChrome(t *testing.T) {
	f := newAPIFixture(t, nil)
	menu := f.made(t, "/v1/menus", `{"name":"Board"}`)
	res := f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{
		"style":{"preset":"list","elements":[
			{"id":"t","kind":"text","x":6,"y":6,"w":40,"h":12,"text":"Hi","name":"Hero","hidden":true,"locked":true,"rotation":15,"opacity":80,"weight":"bold","align":"center"},
			{"id":"s","kind":"shape","x":10,"y":40,"w":20,"h":20,"shape":"round","color":"#112233","radius":12,"stroke":"#445566","stroke_width":3},
			{"id":"p","kind":"image","x":50,"y":40,"w":20,"h":20,"media_id":"med_logo","fit":"contain"},
			{"id":"l","kind":"line","x":6,"y":80,"w":80,"h":4,"stroke":"#aabbcc","stroke_width":2,"rotation":-10},
			{"id":"c","kind":"product","x":8,"y":20,"w":30,"h":40,"product_id":"prd_x","parts":[
				{"id":"pic","kind":"shape","x":10,"y":8,"w":40,"h":36,"shape":"circle","name":"Photo","hidden":false,"locked":true,"rotation":5,"opacity":90,"radius":8,"stroke":"#000000","stroke_width":1,"weight":"medium"}
			]}
		]}
	}`)
	style, _ := res.body["style"].(map[string]any)
	elements, _ := style["elements"].([]any)
	if res.code != http.StatusOK || len(elements) != 5 {
		t.Fatalf("chrome: %d %s", res.code, res.raw)
	}
	title, _ := elements[0].(map[string]any)
	if title["name"] != "Hero" || title["hidden"] != true || title["locked"] != true ||
		title["rotation"] != float64(15) || title["opacity"] != float64(80) ||
		title["weight"] != "bold" || title["align"] != "center" {
		t.Fatalf("text chrome: %#v", title)
	}
	shape, _ := elements[1].(map[string]any)
	if shape["kind"] != "shape" || shape["shape"] != "round" || shape["radius"] != float64(12) ||
		shape["stroke"] != "#445566" || shape["stroke_width"] != float64(3) {
		t.Fatalf("shape: %#v", shape)
	}
	pic, _ := elements[2].(map[string]any)
	if pic["kind"] != "image" || pic["media_id"] != "med_logo" || pic["fit"] != "contain" {
		t.Fatalf("image: %#v", pic)
	}
	line, _ := elements[3].(map[string]any)
	if line["kind"] != "line" || line["rotation"] != float64(-10) || line["stroke_width"] != float64(2) {
		t.Fatalf("line: %#v", line)
	}
	card, _ := elements[4].(map[string]any)
	parts, _ := card["parts"].([]any)
	part, _ := parts[0].(map[string]any)
	if len(parts) != 1 || part["name"] != "Photo" || part["locked"] != true ||
		part["rotation"] != float64(5) || part["stroke_width"] != float64(1) {
		t.Fatalf("part chrome: %#v", part)
	}

	if res := f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","elements":[{"id":"bad","kind":"shape","x":0,"y":0,"w":10,"h":10,"rotation":200}]}}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("rotation: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","elements":[{"id":"bad","kind":"text","x":0,"y":0,"w":10,"h":10,"opacity":101}]}}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("opacity: %d %s", res.code, res.raw)
	}
	if res := f.acme(t, http.MethodPatch, "/v1/menus/"+menu, `{"style":{"preset":"list","elements":[{"id":"bad","kind":"image","x":0,"y":0,"w":10,"h":10,"media_id":"med_logo"},{"id":"also","kind":"text","x":0,"y":20,"w":10,"h":10,"media_id":"med_logo"}]}}`); res.code != http.StatusUnprocessableEntity {
		t.Fatalf("media on text: %d %s", res.code, res.raw)
	}
}
