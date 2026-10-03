import type { MediaAsset, Playlist, Widget, Zone } from "./queries";

/** What the portal shows when assigning zone content (maps to existing Zone fields). */
export type ZoneContentKind = "menu" | "media" | "promo";

export function menuWidgets(widgets: Widget[]): Widget[] {
  return widgets.filter((w) => w.type === "menu");
}

export function mediaForVideosAndGraphics(assets: MediaAsset[]): MediaAsset[] {
  return assets.filter((m) => m.status === "ready" && (m.kind === "video" || m.kind === "image"));
}

/** Promotional stills: images only (videos belong under Videos & Graphics). */
export function mediaForPromo(assets: MediaAsset[]): MediaAsset[] {
  return assets.filter((m) => m.status === "ready" && m.kind === "image");
}

/** Infer the selector from a saved zone (backward compatible with old layouts). */
export function inferZoneContentKind(
  zone: Zone,
  widgets: Widget[],
  media: MediaAsset[] = [],
): ZoneContentKind {
  if (zone.zone_type === "widget" && zone.widget_id) {
    const w = widgets.find((x) => x.id === zone.widget_id);
    if (w?.type === "menu") return "menu";
  }
  if (zone.media_id) {
    const asset = media.find((m) => m.id === zone.media_id);
    if (asset?.kind === "video") return "media";
    return "promo";
  }
  if (zone.playlist_id) {
    return "media";
  }
  if (zone.zone_type === "widget") return "menu";
  return "media";
}

export function patchForContentKind(
  kind: ZoneContentKind,
  widgets: Widget[],
): Partial<Zone> {
  switch (kind) {
    case "menu": {
      const first = menuWidgets(widgets)[0]?.id ?? null;
      return {
        zone_type: "widget",
        widget_id: first,
        playlist_id: null,
        media_id: null,
      };
    }
    case "promo":
      return {
        zone_type: "content",
        widget_id: null,
        playlist_id: null,
        media_id: null,
      };
    case "media":
    default:
      return {
        zone_type: "content",
        widget_id: null,
        playlist_id: null,
        media_id: null,
      };
  }
}

export function zoneContentLabel(
  zone: Zone,
  widgets: Widget[],
  playlists: Playlist[],
  media: MediaAsset[],
): string {
  const kind = inferZoneContentKind(zone, widgets);
  if (kind === "menu") {
    const w = widgets.find((x) => x.id === zone.widget_id);
    return w?.name ?? "Menu";
  }
  if (zone.media_id) {
    return media.find((m) => m.id === zone.media_id)?.name ?? "Media";
  }
  if (zone.playlist_id) {
    return playlists.find((p) => p.id === zone.playlist_id)?.name ?? "Playlist";
  }
  return kind === "promo" ? "Promotional" : "Empty";
}
