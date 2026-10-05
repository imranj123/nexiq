import { describe, expect, it } from "@jest/globals";
import { relativeTime } from "../relative-time";

const now = Date.parse("2026-10-05T12:00:00Z");
const before = (ms: number) => new Date(now - ms).toISOString();
const MIN = 60_000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

describe("relativeTime", () => {
  it("says how long ago, in the largest whole unit", () => {
    expect(relativeTime(before(20_000), now)).toBe("Just now");
    expect(relativeTime(before(MIN), now)).toBe("1 min ago");
    expect(relativeTime(before(2 * MIN), now)).toBe("2 mins ago");
    expect(relativeTime(before(59 * MIN), now)).toBe("59 mins ago");
    expect(relativeTime(before(HOUR), now)).toBe("1 hour ago");
    expect(relativeTime(before(2 * HOUR + 30 * MIN), now)).toBe("2 hours ago");
    expect(relativeTime(before(DAY), now)).toBe("1 day ago");
    expect(relativeTime(before(6 * DAY), now)).toBe("6 days ago");
    expect(relativeTime(before(7 * DAY), now)).toBe("1 week ago");
    expect(relativeTime(before(15 * DAY), now)).toBe("2 weeks ago");
    expect(relativeTime(before(30 * DAY), now)).toBe("1 month ago");
    expect(relativeTime(before(200 * DAY), now)).toBe("6 months ago");
    expect(relativeTime(before(365 * DAY), now)).toBe("1 year ago");
    expect(relativeTime(before(800 * DAY), now)).toBe("2 years ago");
  });

  it("handles no time, a bad one, and a clock slightly ahead", () => {
    expect(relativeTime(null, now)).toBe("never");
    expect(relativeTime("not a date", now)).toBe("not a date");
    expect(relativeTime(new Date(now + 5000).toISOString(), now)).toBe("Just now");
  });
});
