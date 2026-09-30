import { newIdempotencyKey, type Playlist, type PlaylistItem } from "@/lib/api";

/** How long an item shows when it doesn't say, as the cloud and the web assume. */
export const DEFAULT_ITEM_SEC = 10;

/** A copy with the item at `index` moved one place (`by` -1 or 1), or the same array at either end. */
export function moveItem<T>(items: T[], index: number, by: -1 | 1): T[] {
  const to = index + by;
  if (index < 0 || index >= items.length || to < 0 || to >= items.length) return items;
  const next = [...items];
  [next[index], next[to]] = [next[to], next[index]];
  return next;
}

/** One loop of the playlist, in seconds. */
export function loopSeconds(items: Pick<PlaylistItem, "duration_sec">[]): number {
  return items.reduce((sum, item) => sum + (item.duration_sec ?? DEFAULT_ITEM_SEC), 0);
}

/** "45 s", "1 min 30 s", "1 h 2 min". */
export function formatLoop(sec: number): string {
  const s = Math.round(sec);
  if (s < 60) return `${s} s`;
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  if (h > 0) return m ? `${h} h ${m} min` : `${h} h`;
  const rest = s % 60;
  return rest ? `${m} min ${rest} s` : `${m} min`;
}

type Published = Pick<Playlist, "status" | "has_unpublished_changes">;

/** Draft, Published, or Unpublished changes (`dirty`: edits not yet saved). */
export function stateLabel(p: Published, dirty = false): string {
  if (p.status === "draft") return "Draft";
  return dirty || p.has_unpublished_changes ? "Unpublished changes" : "Published";
}

/** Whether publishing would change what screens show, as the web decides. */
export function publishable(p: Published, dirty: boolean): boolean {
  return dirty || p.status === "draft" || p.has_unpublished_changes;
}

const ROLES = ["viewer", "editor", "publisher", "admin", "owner"] as const;
type Role = (typeof ROLES)[number];

/** Whether `role` is `min` or above, in the order the cloud enforces. */
export function atLeast(role: string | undefined, min: Role): boolean {
  const at = ROLES.indexOf(role as Role);
  return at >= 0 && at >= ROLES.indexOf(min);
}

/** A new item for a library asset: videos show 30 s, images 10 s. */
export function itemFromMedia(asset: { id: string; kind: string }): PlaylistItem {
  const video = asset.kind === "video";
  return { id: newIdempotencyKey(), kind: video ? "video" : "image", asset_id: asset.id, duration_sec: video ? 30 : DEFAULT_ITEM_SEC };
}

/** A new text slide. */
export function textSlide(title: string, subtitle = ""): PlaylistItem {
  return { id: newIdempotencyKey(), kind: "layout", duration_sec: DEFAULT_ITEM_SEC, layout: { title, subtitle } };
}
