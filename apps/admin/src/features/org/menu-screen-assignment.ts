import { all, client, unwrap } from "@/api/client";
import type { Device, Layout, Menu, Widget } from "./queries";
import { byVersion } from "./queries";

export class MenuNotLiveError extends Error {
  readonly code: "draft" | "unpublished_changes";

  constructor(code: "draft" | "unpublished_changes") {
    super(
      code === "draft"
        ? "Publish this menu before it can be default content on screens."
        : "Publish your latest menu changes before assigning them to screens.",
    );
    this.code = code;
  }
}

/** Whether the menu version screens would receive is the published one. */
export function menuReadyForScreens(menu: Menu): { ok: true } | { ok: false; reason: string } {
  if (menu.status !== "published") {
    return { ok: false, reason: "This menu is still a draft. Screens only show published menus." };
  }
  if (menu.has_unpublished_changes) {
    return {
      ok: false,
      reason:
        "This menu has unpublished edits. Publish first so screens get the version you expect.",
    };
  }
  return { ok: true };
}

export function assertMenuLiveForScreens(menu: Menu): void {
  if (menu.status !== "published") throw new MenuNotLiveError("draft");
  if (menu.has_unpublished_changes) throw new MenuNotLiveError("unpublished_changes");
}

export function nexiqLayoutName(menuName: string): string {
  return `NEXIQ · ${menuName}`;
}

export function findMenuWidget(widgets: Widget[], menuId: string): Widget | undefined {
  return widgets.find((w) => {
    if (w.type !== "menu") return false;
    const menu_id = (w.config as Record<string, unknown> | undefined)?.menu_id;
    return menu_id === menuId;
  });
}

export function findMenuLayout(
  layouts: Layout[],
  widgetId: string,
  menuName: string,
): Layout | undefined {
  const named = layouts.find((l) => !l.is_template && l.name === nexiqLayoutName(menuName));
  if (named?.zones.some((z) => z.widget_id === widgetId)) return named;
  return layouts.find(
    (l) => !l.is_template && l.zones.some((z) => z.widget_id === widgetId),
  );
}

function newZoneId(): string {
  return `zn_${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
}

export type ScreenAssignOutcome = {
  deviceId: string;
  deviceName: string;
  ok: boolean;
  error?: string;
  device?: Device;
};

/** Published menu → menu widget → published layout (reused by Go Live and assignment). */
export async function ensurePublishedMenuLayout(menu: Menu): Promise<Layout> {
  assertMenuLiveForScreens(menu);

  const widgets = await all<Widget>((cursor) =>
    client.GET("/v1/widgets", { params: { query: { cursor, limit: 200 } } }),
  );
  let widget = findMenuWidget(widgets, menu.id);
  if (!widget) {
    widget = await unwrap(
      client.POST("/v1/widgets", {
        body: {
          name: `Menu · ${menu.name}`,
          type: "menu",
          config: { menu_id: menu.id },
        },
      }),
    );
  }

  const layouts = await all<Layout>((cursor) =>
    client.GET("/v1/layouts", { params: { query: { cursor, limit: 200 } } }),
  );
  let layout = findMenuLayout(layouts, widget.id, menu.name);
  let layoutVersion = layout?.version ?? 0;

  if (!layout) {
    layout = await unwrap(
      client.POST("/v1/layouts", {
        body: {
          name: nexiqLayoutName(menu.name),
          template: "fullscreen",
          zones: [
            {
              id: newZoneId(),
              name: "Main",
              zone_type: "content",
              x: 0,
              y: 0,
              w: 100,
              h: 100,
              fit_mode: "contain",
              widget_id: widget.id,
              playlist_id: null,
              media_id: null,
            },
          ],
        },
      }),
    );
    layoutVersion = layout.version;
  } else if (!layout.zones.some((z) => z.widget_id === widget.id)) {
    const primary =
      layout.zones.find((z) => z.w >= 99 && z.h >= 99) ?? layout.zones[0];
    if (!primary) throw new Error("Layout has no zones.");
    const zones = layout.zones.map((z) =>
      z.id === primary.id
        ? { ...z, widget_id: widget!.id, playlist_id: null, media_id: null }
        : z,
    );
    layout = await unwrap(
      client.PATCH("/v1/layouts/{id}", {
        ...byVersion({ id: layout.id, version: layout.version }),
        body: { name: layout.name, zones },
      }),
    );
    layoutVersion = layout.version;
  }

  if (layout.status === "draft" || layout.has_unpublished_changes) {
    layout = await unwrap(
      client.POST("/v1/layouts/{id}/publish", byVersion({ id: layout.id, version: layoutVersion })),
    );
  }

  return layout;
}

/**
 * NEXIQ operator path: published menu → menu widget → layout → device.layout_id.
 * Creates or reuses Brother widgets/layouts; does not add catalog_id or new schema.
 */
export async function assignMenuToScreens(
  menu: Menu,
  devices: Device[],
): Promise<{ layoutId: string; outcomes: ScreenAssignOutcome[] }> {
  if (devices.length === 0) throw new Error("Select at least one screen.");

  const layout = await ensurePublishedMenuLayout(menu);

  const outcomes: ScreenAssignOutcome[] = [];
  for (const d of devices) {
    try {
      const updated = await unwrap(
        client.PATCH("/v1/devices/{id}", {
          params: { path: { id: d.id } },
          body: { layout_id: layout.id },
        }),
      );
      outcomes.push({
        deviceId: d.id,
        deviceName: d.name || d.id,
        ok: true,
        device: updated,
      });
    } catch (err) {
      outcomes.push({
        deviceId: d.id,
        deviceName: d.name || d.id,
        ok: false,
        error: err instanceof Error ? err.message : "Could not update screen",
      });
    }
  }

  return { layoutId: layout.id, outcomes };
}
