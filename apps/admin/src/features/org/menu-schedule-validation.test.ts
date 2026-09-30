import { describe, expect, it } from "vitest";
import {
  findScheduleOverlapWarnings,
  scheduleWindowDurationSec,
  timeToMinutes,
  validateMenuDaypartPlan,
  validateMenuSchedule,
} from "./menu-schedule-validation";

describe("validateMenuSchedule", () => {
  it("rejects empty days", () => {
    expect(
      validateMenuSchedule({ start: "11:00", end: "15:00", timezone: "Asia/Colombo", days: [] }).ok,
    ).toBe(false);
  });

  it("accepts Asia/Colombo window", () => {
    expect(
      validateMenuSchedule({
        start: "11:00",
        end: "15:00",
        timezone: "Asia/Colombo",
        days: [1, 2, 3, 4, 5],
      }).ok,
    ).toBe(true);
  });

  it("treats equal start/end as all-day duration helper input", () => {
    expect(scheduleWindowDurationSec("09:00", "09:00")).toBe(86400);
  });

  it("handles overnight duration", () => {
    expect(scheduleWindowDurationSec("22:00", "02:00")).toBe(4 * 3600);
  });
});

describe("validateMenuDaypartPlan", () => {
  it("rejects overlapping dayparts", () => {
    const result = validateMenuDaypartPlan({
      timezone: "Asia/Colombo",
      days: [1],
      dayparts: [
        { label: "Lunch", start: "11:00", end: "15:00", timezone: "Asia/Colombo", days: [1] },
        { label: "Snack", start: "14:00", end: "18:00", timezone: "Asia/Colombo", days: [1] },
      ],
    });
    expect(result.ok).toBe(false);
  });
});

describe("findScheduleOverlapWarnings", () => {
  it("warns when schedules share a screen and overlapping minutes", () => {
    const warnings = findScheduleOverlapWarnings(
      [
        {
          id: "sch_other",
          name: "Dinner",
          playlist_id: "pl_1",
          device_ids: ["dev_a"],
          group_ids: [],
          days: [1, 2, 3],
          start: "15:00",
          end: "22:00",
          timezone: "Asia/Colombo",
          version: 1,
        },
      ],
      { start: "11:00", end: "16:00", timezone: "Asia/Colombo", days: [1] },
      ["dev_a"],
    );
    expect(warnings.length).toBe(1);
  });

  it("ignores different devices", () => {
    expect(
      findScheduleOverlapWarnings(
        [
          {
            id: "sch_other",
            name: "Dinner",
            playlist_id: "pl_1",
            device_ids: ["dev_b"],
            group_ids: [],
            days: [1],
            start: "15:00",
            end: "22:00",
            timezone: "Asia/Colombo",
            version: 1,
          },
        ],
        { start: "11:00", end: "16:00", timezone: "Asia/Colombo", days: [1] },
        ["dev_a"],
      ),
    ).toHaveLength(0);
  });
});

describe("timeToMinutes", () => {
  it("parses HH:MM", () => {
    expect(timeToMinutes("11:30")).toBe(11 * 60 + 30);
  });
});
