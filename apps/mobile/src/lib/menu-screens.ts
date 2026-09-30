import {
  createLayout,
  createWidget,
  listLayouts,
  listWidgets,
  publishLayoutOp,
  updateDevice,
  updateLayout,
  type Device,
  type Layout,
  type Menu,
  type Widget,
} from "@/lib/api";
import { menuReadyForScreens } from "@/lib/menu-state";

export type ScreenAssignOutcome = {
  deviceId: string;
  deviceName: string;
  ok: boolean;
  error?: string;
  device?: Device;
};

function nexiqLayoutName(menuName: string): string {
  return `NEXIQ · ${menuName}`;
}

function findMenuWidget(widgets: Widget[], menuId: string): Widget | undefined {
  return widgets.find((w) => {
    if (w.type !== "menu") return false;
    const menu_id = (w.config as Record<string, unknown> | undefined)?.menu_id;
    return menu_id === menuId;
  });
}

function findMenuLayout(layouts: Layout[], widgetId: string, menuName: string): Layout | undefined {
  const named = layouts.find((l) => !l.is_template && l.name === nexiqLayoutName(menuName));
  if (named?.zones.some((z) => z.widget_id === widgetId)) return named;
  return layouts.find((l) => !l.is_template && l.zones.some((z) => z.widget_id === widgetId));
}

function newZoneId(): string {
  return `zn_${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
}

export async function ensurePublishedMenuLayout(menu: Menu): Promise<Layout> {
  const ready = menuReadyForScreens(menu);
  if (!ready.ok) throw new Error(ready.reason);

  const widgets = await listWidgets();
  let widget = findMenuWidget(widgets, menu.id);
  if (!widget) {
    widget = await createWidget({
      name: `Menu · ${menu.name}`,
      type: "menu",
      config: { menu_id: menu.id },
    });
  }

  const layouts = await listLayouts();
  let layout = findMenuLayout(layouts, widget.id, menu.name);
  let layoutVersion = layout?.version ?? 0;

  if (!layout) {
    layout = await createLayout({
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
    });
    layoutVersion = layout.version;
  } else if (!layout.zones.some((z) => z.widget_id === widget!.id)) {
    const primary = layout.zones.find((z) => z.w >= 99 && z.h >= 99) ?? layout.zones[0];
    if (!primary) throw new Error("Layout has no zones.");
    const zones = layout.zones.map((z) =>
      z.id === primary.id
        ? { ...z, widget_id: widget!.id, playlist_id: null, media_id: null }
        : z,
    );
    layout = await updateLayout(layout.id, { name: layout.name, zones }, layout.version);
    layoutVersion = layout.version;
  }

  if (layout.status === "draft" || layout.has_unpublished_changes) {
    layout = await publishLayoutOp(layout.id, layoutVersion);
  }

  return layout;
}

/** All-the-time Go Live: published menu layout → selected screens (Cloud API only). */
export async function assignMenuToScreens(
  menu: Menu,
  devices: Device[],
): Promise<{ layoutId: string; outcomes: ScreenAssignOutcome[] }> {
  if (devices.length === 0) throw new Error("Select at least one screen.");
  const layout = await ensurePublishedMenuLayout(menu);
  const outcomes: ScreenAssignOutcome[] = [];
  for (const d of devices) {
    try {
      const updated = await updateDevice(d.id, { layout_id: layout.id });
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
