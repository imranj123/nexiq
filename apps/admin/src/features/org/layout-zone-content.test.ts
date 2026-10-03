import { describe, expect, it } from "vitest";
import {
  inferZoneContentKind,
  mediaForPromo,
  mediaForVideosAndGraphics,
  menuWidgets,
  patchForContentKind,
} from "./layout-zone-content";
import type { MediaAsset, Widget, Zone } from "./queries";

const zone = (patch: Partial<Zone>): Zone => ({
  id: "z1",
  name: "Main",
  x: 0,
  y: 0,
  w: 100,
  h: 100,
  zone_type: "content",
  playlist_id: null,
  media_id: null,
  widget_id: null,
  ...patch,
});

describe("layout zone content", () => {
  it("finds menu widgets", () => {
    const widgets = [
      { id: "w1", type: "menu", name: "Lunch" },
      { id: "w2", type: "clock", name: "Clock" },
    ] as Widget[];
    expect(menuWidgets(widgets).map((w) => w.id)).toEqual(["w1"]);
  });

  it("infers menu vs media vs promo from zone fields", () => {
    const widgets = [{ id: "w1", type: "menu", name: "M" }] as Widget[];
    expect(inferZoneContentKind(zone({ zone_type: "widget", widget_id: "w1" }), widgets)).toBe(
      "menu",
    );
    expect(inferZoneContentKind(zone({ playlist_id: "pl_1" }), widgets)).toBe("media");
    expect(inferZoneContentKind(zone({ media_id: "med_1" }), widgets)).toBe("promo");
    const media = [{ id: "med_v", kind: "video", status: "ready" }] as MediaAsset[];
    expect(inferZoneContentKind(zone({ media_id: "med_v" }), widgets, media)).toBe("media");
  });

  it("filters media by kind for selectors", () => {
    const assets = [
      { id: "1", kind: "video", status: "ready" },
      { id: "2", kind: "image", status: "ready" },
      { id: "3", kind: "image", status: "uploading" },
    ] as MediaAsset[];
    expect(mediaForVideosAndGraphics(assets).map((a) => a.id)).toEqual(["1", "2"]);
    expect(mediaForPromo(assets).map((a) => a.id)).toEqual(["2"]);
  });

  it("patchForContentKind clears conflicting assignments", () => {
    const widgets = [{ id: "w1", type: "menu", name: "M" }] as Widget[];
    expect(patchForContentKind("menu", widgets)).toMatchObject({
      zone_type: "widget",
      widget_id: "w1",
      playlist_id: null,
      media_id: null,
    });
    expect(patchForContentKind("promo", widgets).zone_type).toBe("content");
    expect(patchForContentKind("promo", widgets).widget_id).toBeNull();
  });
});
