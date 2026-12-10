import { describe, expect, it } from "@jest/globals";
import { describeUpdate, deviceHealth } from "../device-format";

describe("deviceHealth", () => {
  it("offers Identify only for active physical HDMI outputs", () => {
    const h = deviceHealth({ status: { display: { outputs: [
      { port: "HDMI-A-1", connected: true, active_mode: "1920 × 1080 · 60 Hz" },
      { port: "HDMI-A-2", connected: true },
      { port: "HDMI-A-3", connected: false, active_mode: "1920 × 1080 · 60 Hz" },
      { port: "virtual", connected: true, active_mode: "1920 × 1080 · 60 Hz" },
    ] } } });
    expect(h.activeHDMI).toEqual(["HDMI-A-1"]);
  });
  it("reads what a screen reports: its status and metrics messages", () => {
    // The shape a Pi 3 sent the cloud (nexiqd's status and metrics).
    const h = deviceHealth({
      status: {
        net: { ssid: "SLT-Fiber-2.4G", signal: 78, ip: "192.168.1.8" },
        storage: { free_mb: 12465, total_mb: 12491 },
      },
      metrics: { uptime_s: 329, cpu_pct: 0.9, temp_c: 42.9 },
    });
    expect(h).toMatchObject({
      uptimeSec: 329,
      freeMB: 12465,
      ssid: "SLT-Fiber-2.4G",
      address: "192.168.1.8",
    });
    expect(h.signal).toEqual({ value: "78", unit: "%", caption: "Excellent" });
  });

  it("falls back to the old flat keys", () => {
    const h = deviceHealth({
      uptime_sec: 60,
      storage_free_mb: 900,
      wifi_rssi: -70,
      lan_ip: "10.0.0.2",
    });
    expect(h).toMatchObject({
      uptimeSec: 60,
      freeMB: 900,
      address: "10.0.0.2",
    });
    expect(h.signal).toEqual({ value: "-70", unit: "dBm", caption: "Fair" });
  });

  it("says so when nothing was reported", () => {
    const h = deviceHealth(undefined);
    expect(h).toMatchObject({
      uptimeSec: undefined,
      freeMB: undefined,
      address: undefined,
    });
    expect(h.signal).toEqual({
      value: "—",
      unit: undefined,
      caption: "No signal data",
    });
    expect(
      deviceHealth({ status: "garbage", metrics: 3 }).uptimeSec,
    ).toBeUndefined();
  });
});

describe("describeUpdate", () => {
  const release = { id: "rel_1", version: "0.0.5", notes: "RAUC mounts on /run; Faster boot", size: 127591741, channel: "stable", compatible: "c", status: "ready", created_at: "2026-09-29T00:00:00Z" };
  const now = Date.parse("2026-09-29T12:00:00Z");

  it("offers what's new, with its size", () => {
    const s = describeUpdate({ can_update: true, version: "0.0.4", available: release as never, download_url: "https://x" }, true, null, now);
    expect(s).toMatchObject({ title: "0.0.5 available", caption: "Runs 0.0.4 · 122 MB", teaser: "RAUC mounts on /run", available: true, canUpdateNow: true });
    expect(s?.steps).toBeUndefined();
  });

  it("shows the steps while an update runs", () => {
    const s = describeUpdate(
      { can_update: true, version: "0.0.4", in_progress: { offer_id: "o", phase: "installing", progress: 0.5, version: "0.0.5", offered_at: "", updated_at: "" } },
      true, null, now,
    );
    expect(s?.title).toBe("Updating to 0.0.5");
    expect(s?.steps?.find((x) => x.state === "active")).toMatchObject({ label: "Installing", progress: 0.5 });
  });

  it("says how the last update ended, for a day", () => {
    const failed = { offer_id: "o", phase: "failed", version: "0.0.5", error_code: "install_failed", error: "Read-only file system", offered_at: "", updated_at: "", finished_at: "2026-09-29T11:00:00Z" };
    const s = describeUpdate({ can_update: true, version: "0.0.4", available: release as never }, true, failed, now);
    expect(s?.outcome).toMatchObject({ tone: "error", title: "0.0.5 couldn't be installed", detail: "Read-only file system" });
    const old = describeUpdate({ can_update: true, version: "0.0.4" }, true, { ...failed, finished_at: "2026-09-27T11:00:00Z" }, now);
    expect(old?.outcome).toBeUndefined();
    const done = describeUpdate({ can_update: true, version: "0.0.5" }, true, { ...failed, phase: "succeeded" }, now);
    expect(done).toMatchObject({ title: "Up to date", outcome: { tone: "positive", title: "Updated to 0.0.5" } });
  });
});

it("describes a phone-carried release without enabling cloud installation", () => {
  const summary = describeUpdate({ can_update: false, version: "1.0", available: { id: "r", version: "2.0", channel: "stable", compatible: "pi", created_at: "2026-09-30", notes: "Fixes", size: 100, status: "ready" }, download_url: "https://example.test/bundle" }, true);
  expect(summary).toMatchObject({ title: "2.0 available", available: true, canUpdateNow: false, canSideload: true });
});
