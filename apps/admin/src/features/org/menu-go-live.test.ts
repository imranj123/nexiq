import { describe, expect, it } from "vitest";
import { MenuNotLiveError } from "./menu-screen-assignment";
import { goLiveMenuToScreens, nexiqDaypartScheduleName } from "./menu-go-live";
import { validateMenuDaypartPlan } from "./menu-schedule-validation";
import type { Device } from "./queries";
import { api, server } from "@/test/server";

const liveMenu = {
  id: "menu_main",
  name: "Lunch Menu",
  status: "published" as const,
  has_unpublished_changes: false,
  sections: [],
  style: {},
  version: 2,
};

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
  manifest_version: 1,
  applied_manifest_version: 0,
  manifest_status: "applied" as const,
} satisfies Device;

const layoutHandlers = () => [
  api("get", "/v1/widgets", { items: [] }),
  api("post", "/v1/widgets", {
    id: "wdg_1",
    name: "Menu · Lunch Menu",
    type: "menu",
    config: { menu_id: "menu_main" },
    version: 1,
  }),
  api("get", "/v1/layouts", { items: [] }),
  api("post", "/v1/layouts", {
    id: "lay_1",
    name: "NEXIQ · Lunch Menu",
    status: "published" as const,
    has_unpublished_changes: false,
    is_template: false,
    template: "fullscreen",
    version: 1,
    zones: [],
  }),
  api("patch", "/v1/devices/{id}", (_req, params) => ({
    ...baseDevice,
    id: params.id,
    layout_id: "lay_1",
    manifest_version: 2,
  })),
];

describe("goLiveMenuToScreens", () => {
  it("refuses draft menus", async () => {
    await expect(
      goLiveMenuToScreens({ ...liveMenu, status: "draft" }, [baseDevice], "always"),
    ).rejects.toThrow(MenuNotLiveError);
  });

  it("rejects overlapping dayparts in one plan", () => {
    const result = validateMenuDaypartPlan({
      timezone: "Asia/Colombo",
      days: [1, 2, 3, 4, 5],
      dayparts: [
        {
          label: "Lunch",
          start: "11:00",
          end: "15:00",
          timezone: "Asia/Colombo",
          days: [1],
        },
        {
          label: "Snack",
          start: "14:00",
          end: "18:00",
          timezone: "Asia/Colombo",
          days: [1],
        },
      ],
    });
    expect(result.ok).toBe(false);
  });

  it("goes live all the time and removes managed daypart schedules", async () => {
    const deleted: string[] = [];
    server.use(
      ...layoutHandlers(),
      api("post", "/v1/layouts/{id}/publish", {
        id: "lay_1",
        name: "NEXIQ · Lunch Menu",
        status: "published" as const,
        has_unpublished_changes: false,
        is_template: false,
        template: "fullscreen",
        version: 2,
        zones: [],
      }),
      api("get", "/v1/schedules", {
        items: [
          {
            id: "sch_old",
            name: nexiqDaypartScheduleName("Lunch Menu", "Lunch"),
            layout_id: "lay_1",
            device_ids: ["dev_1"],
            group_ids: [],
            days: [1],
            start: "11:00",
            end: "15:00",
            timezone: "Asia/Colombo",
            version: 2,
          },
        ],
      }),
      api("delete", "/v1/schedules/{id}", (_req, params) => {
        deleted.push(params.id);
        return {};
      }),
    );

    await goLiveMenuToScreens(liveMenu, [baseDevice], "always");
    expect(deleted).toEqual(["sch_old"]);
  });

  it("creates two layout schedules and assigns default layout", async () => {
    const names: string[] = [];
    server.use(
      ...layoutHandlers(),
      api("get", "/v1/schedules", { items: [] }),
      api("post", "/v1/schedules", async (req) => {
        const body = (await req.json()) as { name: string; layout_id?: string };
        names.push(body.name);
        return {
          id: `sch_${names.length}`,
          name: body.name,
          layout_id: body.layout_id,
          device_ids: ["dev_1"],
          group_ids: [],
          days: [1, 2, 3, 4, 5],
          start: "11:00",
          end: "15:00",
          timezone: "Asia/Colombo",
          version: 1,
        };
      }),
    );

    const result = await goLiveMenuToScreens(liveMenu, [baseDevice], "scheduled", {
      timezone: "Asia/Colombo",
      days: [1, 2, 3, 4, 5],
      dayparts: [
        {
          label: "Lunch",
          start: "11:00",
          end: "15:00",
          timezone: "Asia/Colombo",
          days: [1, 2, 3, 4, 5],
        },
        {
          label: "Dinner",
          start: "18:00",
          end: "22:00",
          timezone: "Asia/Colombo",
          days: [1, 2, 3, 4, 5],
        },
      ],
    });

    expect(names).toEqual([
      nexiqDaypartScheduleName("Lunch Menu", "Lunch"),
      nexiqDaypartScheduleName("Lunch Menu", "Dinner"),
    ]);
    expect(result.scheduleIds).toHaveLength(2);
    expect(result.layoutId).toBe("lay_1");
  });

  it("updates existing daypart and deletes removed ones", async () => {
    let patchCalls = 0;
    const deleted: string[] = [];
    server.use(
      ...layoutHandlers(),
      api("get", "/v1/schedules", {
        items: [
          {
            id: "sch_lunch",
            name: nexiqDaypartScheduleName("Lunch Menu", "Lunch"),
            layout_id: "lay_1",
            device_ids: ["dev_1"],
            group_ids: [],
            days: [1],
            start: "09:00",
            end: "10:00",
            timezone: "UTC",
            version: 2,
          },
          {
            id: "sch_dinner",
            name: nexiqDaypartScheduleName("Lunch Menu", "Dinner"),
            layout_id: "lay_1",
            device_ids: ["dev_1"],
            group_ids: [],
            days: [1],
            start: "18:00",
            end: "22:00",
            timezone: "UTC",
            version: 1,
          },
        ],
      }),
      api("patch", "/v1/schedules/{id}", () => {
        patchCalls++;
        return {
          id: "sch_lunch",
          name: nexiqDaypartScheduleName("Lunch Menu", "Lunch"),
          layout_id: "lay_1",
          device_ids: ["dev_1"],
          group_ids: [],
          days: [1, 2, 3, 4, 5],
          start: "12:00",
          end: "16:00",
          timezone: "Asia/Colombo",
          version: 3,
        };
      }),
      api("delete", "/v1/schedules/{id}", (_req, params) => {
        deleted.push(params.id);
        return {};
      }),
    );

    await goLiveMenuToScreens(liveMenu, [baseDevice], "scheduled", {
      timezone: "Asia/Colombo",
      days: [1, 2, 3, 4, 5],
      dayparts: [
        {
          label: "Lunch",
          start: "12:00",
          end: "16:00",
          timezone: "Asia/Colombo",
          days: [1, 2, 3, 4, 5],
        },
      ],
    });

    expect(patchCalls).toBe(1);
    expect(deleted).toEqual(["sch_dinner"]);
  });

  it("rejects overlapping dayparts at go live", async () => {
    server.use(...layoutHandlers());
    await expect(
      goLiveMenuToScreens(liveMenu, [baseDevice], "scheduled", {
        timezone: "Asia/Colombo",
        days: [1],
        dayparts: [
          {
            label: "A",
            start: "11:00",
            end: "15:00",
            timezone: "Asia/Colombo",
            days: [1],
          },
          {
            label: "B",
            start: "14:00",
            end: "18:00",
            timezone: "Asia/Colombo",
            days: [1],
          },
        ],
      }),
    ).rejects.toThrow(/overlap/i);
  });
});
