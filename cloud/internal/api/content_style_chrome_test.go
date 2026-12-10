package api

import (
	"encoding/json"
	"testing"
)

func TestCleanStyleKeepsDesignerLayerChrome(t *testing.T) {
	raw, err := cleanStyle(MenuStyle{
		Preset: "list",
		Elements: []MenuElement{
			{
				ID: "t", Kind: "text", X: 6, Y: 6, W: 40, H: 12, Text: "Hi",
				Name: "Hero", Hidden: true, Locked: true, Rotation: 15, Opacity: 80,
				Weight: "bold", Align: "center",
				FillTo: "#334455", FillAngle: 90,
				Shadow: &LayerShadow{X: 4, Y: 8, Blur: 12, Color: "#00000080"},
			},
			{
				ID: "s", Kind: "shape", X: 10, Y: 40, W: 20, H: 20, Shape: "round",
				Color: "#112233", Radius: 12, Stroke: "#445566", StrokeWidth: 3,
			},
			{ID: "p", Kind: "image", X: 50, Y: 40, W: 20, H: 20, MediaID: "med_logo", Fit: "contain"},
			{ID: "l", Kind: "line", X: 6, Y: 80, W: 80, H: 4, Stroke: "#aabbcc", StrokeWidth: 2, Rotation: -10},
			{
				ID: "c", Kind: "product", X: 8, Y: 20, W: 30, H: 40, ProductID: "prd_x",
				Parts: []CardPart{{
					ID: "pic", Kind: "shape", X: 10, Y: 8, W: 40, H: 36, Shape: "circle",
					Name: "Photo", Locked: true, Rotation: 5, Opacity: 90, Radius: 8,
					Stroke: "#000000", StrokeWidth: 1, Weight: "medium",
				}},
			},
		},
	})
	if err != nil {
		t.Fatalf("clean: %v", err)
	}
	var out MenuStyle
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Elements) != 5 {
		t.Fatalf("elements: %d", len(out.Elements))
	}
	title := out.Elements[0]
	if title.Name != "Hero" || !title.Hidden || !title.Locked || title.Rotation != 15 ||
		title.Opacity != 80 || title.Weight != "bold" || title.Align != "center" {
		t.Fatalf("text chrome: %+v", title)
	}
	if title.FillTo != "#334455" || title.FillAngle != 90 || title.Shadow == nil ||
		title.Shadow.X != 4 || title.Shadow.Y != 8 || title.Shadow.Blur != 12 || title.Shadow.Color != "#00000080" {
		t.Fatalf("text paint: %+v", title)
	}
	shape := out.Elements[1]
	if shape.Kind != "shape" || shape.Shape != "round" || shape.Radius != 12 ||
		shape.Stroke != "#445566" || shape.StrokeWidth != 3 {
		t.Fatalf("shape: %+v", shape)
	}
	pic := out.Elements[2]
	if pic.Kind != "image" || pic.MediaID != "med_logo" || pic.Fit != "contain" {
		t.Fatalf("image: %+v", pic)
	}
	line := out.Elements[3]
	if line.Kind != "line" || line.Rotation != -10 || line.StrokeWidth != 2 {
		t.Fatalf("line: %+v", line)
	}
	part := out.Elements[4].Parts[0]
	if part.Name != "Photo" || !part.Locked || part.Rotation != 5 || part.StrokeWidth != 1 {
		t.Fatalf("part chrome: %+v", part)
	}

	if _, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "bad", Kind: "shape", X: 0, Y: 0, W: 10, H: 10, Rotation: 200},
	}}); err == nil {
		t.Fatal("wanted rotation rejected")
	}
	if _, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "bad", Kind: "text", X: 0, Y: 0, W: 10, H: 10, Opacity: 101},
	}}); err == nil {
		t.Fatal("wanted opacity rejected")
	}
	if _, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "pic", Kind: "image", X: 0, Y: 0, W: 10, H: 10, MediaID: "med_logo"},
		{ID: "also", Kind: "text", X: 0, Y: 20, W: 10, H: 10, MediaID: "med_logo"},
	}}); err == nil {
		t.Fatal("wanted media on text rejected")
	}
	if _, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "bad", Kind: "logo", X: 0, Y: 0, W: 10, H: 10},
	}}); err == nil {
		t.Fatal("wanted unknown kind rejected")
	}
	if _, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "bad", Kind: "shape", X: 0, Y: 0, W: 10, H: 10, FillAngle: 361, FillTo: "#112233"},
	}}); err == nil {
		t.Fatal("wanted fill angle rejected")
	}
	if _, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "bad", Kind: "shape", X: 0, Y: 0, W: 10, H: 10, Shadow: &LayerShadow{Blur: 25, Color: "#000000"}},
	}}); err == nil {
		t.Fatal("wanted shadow blur rejected")
	}
	if _, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "bad", Kind: "shape", X: 0, Y: 0, W: 10, H: 10, FillTo: "red"},
	}}); err == nil {
		t.Fatal("wanted junk fill_to rejected")
	}
	cleared, err := cleanStyle(MenuStyle{Preset: "list", Elements: []MenuElement{
		{ID: "glow", Kind: "shape", X: 0, Y: 0, W: 10, H: 10, Shadow: &LayerShadow{Color: "#000000"}},
	}})
	if err != nil {
		t.Fatalf("zero shadow: %v", err)
	}
	var dropped MenuStyle
	if err := json.Unmarshal(cleared, &dropped); err != nil {
		t.Fatal(err)
	}
	if dropped.Elements[0].Shadow != nil {
		t.Fatalf("wanted zero shadow dropped, got %+v", dropped.Elements[0].Shadow)
	}
}
