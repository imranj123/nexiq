import { describe, expect, it } from "vitest";
import {
  isNexiqMenuManagedLayoutSchedule,
  nexiqDaypartScheduleName,
  nexiqLegacyPlaylistScheduleName,
} from "./menu-nexiq-schedules";
import type { Schedule } from "./queries";

const sch = (partial: Partial<Schedule> & Pick<Schedule, "name">): Schedule => ({
  id: "sch_x",
  device_ids: [],
  group_ids: [],
  days: [1],
  start: "09:00",
  end: "10:00",
  timezone: "UTC",
  version: 1,
  ...partial,
});

describe("nexiqDaypartScheduleName", () => {
  it("is deterministic and human-readable", () => {
    expect(nexiqDaypartScheduleName("Main Menu", "Lunch")).toBe("NEXIQ · Main Menu · Lunch");
  });
});

describe("isNexiqMenuManagedLayoutSchedule", () => {
  it("matches daypart and legacy single layout schedules", () => {
    expect(
      isNexiqMenuManagedLayoutSchedule(
        sch({ name: "NEXIQ · Main Menu · Dinner", layout_id: "lay_1" }),
        "Main Menu",
      ),
    ).toBe(true);
    expect(
      isNexiqMenuManagedLayoutSchedule(
        sch({ name: "NEXIQ · Main Menu", layout_id: "lay_1" }),
        "Main Menu",
      ),
    ).toBe(true);
  });

  it("ignores playlist and other menus", () => {
    expect(
      isNexiqMenuManagedLayoutSchedule(
        sch({ name: nexiqLegacyPlaylistScheduleName("Main Menu"), playlist_id: "pl_1" }),
        "Main Menu",
      ),
    ).toBe(false);
    expect(
      isNexiqMenuManagedLayoutSchedule(
        sch({ name: "NEXIQ · Other · Lunch", layout_id: "lay_1" }),
        "Main Menu",
      ),
    ).toBe(false);
  });
});
