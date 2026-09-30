import type { Menu } from "@/lib/api";

type PublishedMenu = Pick<Menu, "status" | "has_unpublished_changes">;

export function menuStateLabel(menu: PublishedMenu, dirty = false): string {
  if (menu.status === "draft") return "Draft";
  return dirty || menu.has_unpublished_changes ? "Unpublished changes" : "Published";
}

export function menuPublishable(menu: PublishedMenu, dirty: boolean): boolean {
  return dirty || menu.status === "draft" || menu.has_unpublished_changes;
}

export function menuReadyForScreens(menu: Menu): { ok: true } | { ok: false; reason: string } {
  if (menu.status !== "published") {
    return { ok: false, reason: "Publish this menu before showing it on screens." };
  }
  if (menu.has_unpublished_changes) {
    return { ok: false, reason: "Publish your latest edits before going live." };
  }
  return { ok: true };
}
