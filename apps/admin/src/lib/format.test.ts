import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  formatBytes,
  formatLimit,
  formatMoney,
  formatDuration,
  formatPairingCode,
  formatRelative,
  formatStorage,
  formatUptime,
  formatWifi,
} from "./format";

describe("formatRelative", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-09-25T12:00:00Z"));
  });
  afterEach(() => vi.useRealTimers());

  it.each([
    ["2026-09-25T11:59:30Z", "just now"],
    ["2026-09-25T11:55:00Z", "5m ago"],
    ["2026-09-25T09:00:00Z", "3h ago"],
    ["2026-09-20T12:00:00Z", "5d ago"],
  ])("%s → %s", (iso, want) => {
    expect(formatRelative(iso)).toBe(want);
  });

  it("returns unparseable input unchanged", () => {
    expect(formatRelative("not a date")).toBe("not a date");
  });
});

describe("formatUptime", () => {
  it.each([
    [undefined, "—"],
    [0, "—"],
    [59, "0m"],
    [3_660, "1h 1m"],
    [90_000, "1d 1h"],
  ])("%s → %s", (sec, want) => {
    expect(formatUptime(sec)).toBe(want);
  });
});

describe("formatStorage and formatWifi", () => {
  it("formats storage in MB and GB", () => {
    expect(formatStorage(undefined)).toBe("—");
    expect(formatStorage(512)).toBe("512 MB free");
    expect(formatStorage(2500)).toBe("2.5 GB free");
  });
  it("formats signal strength", () => {
    expect(formatWifi(undefined)).toBe("—");
    expect(formatWifi(-61)).toBe("-61 dBm");
  });
});

describe("formatRelative without a time", () => {
  it("shows a dash", () => {
    expect(formatRelative(null)).toBe("—");
    expect(formatRelative(undefined)).toBe("—");
  });
});

describe("formatPairingCode", () => {
  it("shows a code as XXXX-XXXX however it is typed", () => {
    expect(formatPairingCode("7kq4m2xp")).toBe("7KQ4-M2XP");
    expect(formatPairingCode("7KQ4 - M2XP")).toBe("7KQ4-M2XP");
    expect(formatPairingCode("7kq")).toBe("7KQ");
    expect(formatPairingCode("7KQ4M2XPEXTRA")).toBe("7KQ4-M2XP");
  });
});

describe("formatBytes and formatDuration", () => {
  it("reads like people write them", () => {
    expect(formatBytes(512)).toBe("512 B");
    expect(formatBytes(1_400_000_000)).toBe("1.4 GB");
    expect(formatBytes(820_000)).toBe("820 KB");
    expect(formatBytes(1000)).toBe("1 KB");
    expect(formatBytes(undefined)).toBe("—");
    expect(formatDuration(42_000)).toBe("0:42");
    expect(formatDuration(725_000)).toBe("12:05");
    expect(formatDuration(3_729_000)).toBe("1:02:09");
  });
});

describe("formatMoney and formatLimit", () => {
  it("shows whole amounts without cents", () => {
    expect(formatMoney(2000, "usd")).toMatch(/^\$20$/);
    expect(formatMoney(2050, "usd")).toMatch(/20\.50/);
    expect(formatMoney(undefined)).toBe("—");
  });
  it("says unlimited for no limit", () => {
    expect(formatLimit(null)).toBe("Unlimited");
    expect(formatLimit(3)).toBe("3");
    expect(formatLimit(2048, (n) => `${n} B`)).toBe("2048 B");
  });
});
