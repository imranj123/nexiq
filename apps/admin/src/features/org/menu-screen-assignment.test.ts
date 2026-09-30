import { describe, expect, it } from "vitest";
import { screenDeliveryStatus } from "./device-delivery-status";
import type { Device } from "./queries";
import {
  assertMenuLiveForScreens,
  assignMenuToScreens,
  findMenuLayout,
  findMenuWidget,
  menuReadyForScreens,
  MenuNotLiveError,
  nexiqLayoutName,
} from "./menu-screen-assignment";
import { api, server } from "@/test/server";

const baseDevice = {
  id: "dev_1",
  name: "Colombo TV 1",
  model: "rpi",
  status: "active" as const,
  online: true,
  last_seen: null,
  workspace_id: "ws_a",
  playlist_id: null,
  layout_id: null,
  group_id: null,
  tags: [],
  capabilities: [],
  telemetry: {},
  created_at: "2026-01-01T00:00:00Z",
  manifest_version: 2,
  applied_manifest_version: 2,
  manifest_status: "applied" as const,
};

describe("menuReadyForScreens", () => {
  it("rejects draft menus", () => {
    const menu = {
      id: "m1",
      name: "Main",
      status: "draft" as const,
      has_unpublished_changes: false,
      sections: [],
      style: {},
      version: 1,
    };
    const r = menuReadyForScreens(menu);
    expect(r.ok).toBe(false);
    expect(() => assertMenuLiveForScreens(menu)).toThrow(MenuNotLiveError);
  });

  it("rejects published menus with unpublished edits", () => {
    expect(
      menuReadyForScreens({
        id: "m1",
        name: "Main",
        status: "published",
        has_unpublished_changes: true,
        sections: [],
        style: {},
        version: 2,
      }).ok,
    ).toBe(false);
  });

  it("accepts a clean published menu", () => {
    expect(
      menuReadyForScreens({
        id: "m1",
        name: "Main",
        status: "published",
        has_unpublished_changes: false,
        sections: [],
        style: {},
        version: 2,
      }).ok,
    ).toBe(true);
  });
});

describe("widget and layout discovery", () => {
  it("finds menu widget by menu_id", () => {
    const w = findMenuWidget(
      [
        {
          id: "w1",
          name: "Menu · Main",
          type: "menu",
          config: { menu_id: "m1" },
          version: 1,
        },
      ],
      "m1",
    );
    expect(w?.id).toBe("w1");
  });

  it("finds layout by NEXIQ name and widget zone", () => {
    const layout = findMenuLayout(
      [
        {
          id: "lay_1",
          name: nexiqLayoutName("Main Menu"),
          status: "published",
          has_unpublished_changes: false,
          is_template: false,
          template: "fullscreen",
          version: 3,
          zones: [
            {
              id: "z1",
              name: "Main",
              zone_type: "content",
              x: 0,
              y: 0,
              w: 100,
              h: 100,
              fit_mode: "contain",
              widget_id: "w1",
              playlist_id: null,
              media_id: null,
            },
          ],
        },
      ],
      "w1",
      "Main Menu",
    );
    expect(layout?.id).toBe("lay_1");
  });
});

describe("screenDeliveryStatus", () => {
  it("shows offline when the screen is not connected", () => {
    expect(screenDeliveryStatus({ ...baseDevice, online: false }).label).toBe("Offline");
  });

  it("shows pending when manifest versions differ", () => {
    expect(
      screenDeliveryStatus({ ...baseDevice, applied_manifest_version: 1 }).label,
    ).toBe("Pending");
  });

  it("shows applied when manifest is applied and versions match", () => {
    expect(screenDeliveryStatus(baseDevice as Device).label).toBe("Applied");
  });

  it("does not show applied when manifest_status is failed", () => {
    expect(
      screenDeliveryStatus({ ...baseDevice, manifest_status: "failed" } as Device).label,
    ).toBe("Failed");
  });

  it("shows pending when applied version lags manifest version", () => {
    expect(
      screenDeliveryStatus({
        ...baseDevice,
        manifest_version: 5,
        applied_manifest_version: 4,
      } as Device).label,
    ).toBe("Pending");
  });
});

const liveMenu = {
  id: "menu_main",
  name: "Main Menu",
  status: "published" as const,
  has_unpublished_changes: false,
  sections: [],
  style: {},
  version: 4,
};

describe("assignMenuToScreens", () => {
  it("refuses unpublished menus before calling the API", async () => {
    await expect(
      assignMenuToScreens(
        { ...liveMenu, has_unpublished_changes: true },
        [{ ...baseDevice, id: "dev_a" } as Device],
      ),
    ).rejects.toThrow(MenuNotLiveError);
  });

  it("creates widget and layout, publishes layout, and sets device.layout_id", async () => {
    const layoutPublishMatch: string[] = [];
    const devicePatches: { id: string; layout_id: string }[] = [];

    server.use(
      api("get", "/v1/widgets", { items: [] }),
      api("post", "/v1/widgets", {
        id: "wdg_menu",
        name: "Menu · Main Menu",
        type: "menu",
        config: { menu_id: "menu_main" },
        version: 1,
      }),
      api("get", "/v1/layouts", { items: [] }),
      api("post", "/v1/layouts", {
        id: "lay_nexiq",
        name: nexiqLayoutName("Main Menu"),
        status: "draft" as const,
        has_unpublished_changes: false,
        is_template: false,
        template: "fullscreen",
        version: 1,
        zones: [
          {
            id: "z1",
            name: "Main",
            zone_type: "content" as const,
            x: 0,
            y: 0,
            w: 100,
            h: 100,
            fit_mode: "contain" as const,
            widget_id: "wdg_menu",
            playlist_id: null,
            media_id: null,
          },
        ],
      }),
      api("post", "/v1/layouts/{id}/publish", async (req) => {
        layoutPublishMatch.push(req.headers.get("If-Match") ?? "");
        return {
          id: "lay_nexiq",
          name: nexiqLayoutName("Main Menu"),
          status: "published" as const,
          has_unpublished_changes: false,
          is_template: false,
          template: "fullscreen",
          version: 2,
          zones: [
            {
              id: "z1",
              name: "Main",
              zone_type: "content" as const,
              x: 0,
              y: 0,
              w: 100,
              h: 100,
              fit_mode: "contain" as const,
              widget_id: "wdg_menu",
              playlist_id: null,
              media_id: null,
            },
          ],
        };
      }),
      api("patch", "/v1/devices/{id}", async (req, params) => {
        const body = (await req.json()) as { layout_id?: string };
        devicePatches.push({ id: params.id, layout_id: body.layout_id ?? "" });
        return {
          ...baseDevice,
          id: params.id,
          name: params.id === "dev_1" ? "Colombo TV 1" : "Colombo TV 2",
          layout_id: body.layout_id ?? null,
          manifest_version: 3,
          applied_manifest_version: 2,
          manifest_status: "applied" as const,
        };
      }),
    );

    const result = await assignMenuToScreens(liveMenu, [
      { ...baseDevice, id: "dev_1" } as Device,
      { ...baseDevice, id: "dev_2", name: "Colombo TV 2" } as Device,
    ]);

    expect(result.layoutId).toBe("lay_nexiq");
    expect(layoutPublishMatch).toEqual(['"1"']);
    expect(devicePatches).toEqual([
      { id: "dev_1", layout_id: "lay_nexiq" },
      { id: "dev_2", layout_id: "lay_nexiq" },
    ]);
    expect(result.outcomes).toHaveLength(2);
    expect(result.outcomes.every((o) => o.ok)).toBe(true);
    expect(result.outcomes[0]?.device?.layout_id).toBe("lay_nexiq");
  });

  it("reuses an existing menu widget and published layout without republishing", async () => {
    let publishCalls = 0;
    server.use(
      api("get", "/v1/widgets", {
        items: [
          {
            id: "wdg_existing",
            name: "Menu · Main Menu",
            type: "menu",
            config: { menu_id: "menu_main" },
            version: 2,
          },
        ],
      }),
      api("get", "/v1/layouts", {
        items: [
          {
            id: "lay_existing",
            name: nexiqLayoutName("Main Menu"),
            status: "published" as const,
            has_unpublished_changes: false,
            is_template: false,
            template: "fullscreen",
            version: 5,
            zones: [
              {
                id: "z1",
                name: "Main",
                zone_type: "content" as const,
                x: 0,
                y: 0,
                w: 100,
                h: 100,
                fit_mode: "contain" as const,
                widget_id: "wdg_existing",
                playlist_id: null,
                media_id: null,
              },
            ],
          },
        ],
      }),
      api("post", "/v1/layouts/{id}/publish", () => {
        publishCalls++;
        return {
          id: "lay_existing",
          name: nexiqLayoutName("Main Menu"),
          status: "published" as const,
          has_unpublished_changes: false,
          is_template: false,
          template: "fullscreen",
          version: 5,
          zones: [],
        };
      }),
      api("patch", "/v1/devices/{id}", async (_req, params) => ({
        ...baseDevice,
        id: params.id,
        layout_id: "lay_existing",
      })),
    );

    const result = await assignMenuToScreens(liveMenu, [{ ...baseDevice, id: "dev_1" } as Device]);
    expect(publishCalls).toBe(0);
    expect(result.layoutId).toBe("lay_existing");
  });

  it("marks failed device updates without pretending delivery succeeded", async () => {
    server.use(
      api("get", "/v1/widgets", {
        items: [
          {
            id: "wdg_existing",
            name: "Menu · Main Menu",
            type: "menu",
            config: { menu_id: "menu_main" },
            version: 2,
          },
        ],
      }),
      api("get", "/v1/layouts", {
        items: [
          {
            id: "lay_existing",
            name: nexiqLayoutName("Main Menu"),
            status: "published" as const,
            has_unpublished_changes: false,
            is_template: false,
            template: "fullscreen",
            version: 5,
            zones: [
              {
                id: "z1",
                name: "Main",
                zone_type: "content" as const,
                x: 0,
                y: 0,
                w: 100,
                h: 100,
                fit_mode: "contain" as const,
                widget_id: "wdg_existing",
                playlist_id: null,
                media_id: null,
              },
            ],
          },
        ],
      }),
      api("patch", "/v1/devices/{id}", (_req, params) =>
        params.id === "dev_bad"
          ? new Response(null, { status: 403 })
          : { ...baseDevice, id: params.id, layout_id: "lay_existing" },
      ),
    );

    const result = await assignMenuToScreens(liveMenu, [
      { ...baseDevice, id: "dev_ok" } as Device,
      { ...baseDevice, id: "dev_bad", name: "Blocked TV" } as Device,
    ]);

    const okRow = result.outcomes.find((o) => o.deviceId === "dev_ok");
    const badRow = result.outcomes.find((o) => o.deviceId === "dev_bad");
    expect(okRow?.ok).toBe(true);
    expect(badRow?.ok).toBe(false);
    expect(badRow?.device).toBeUndefined();
  });
});
