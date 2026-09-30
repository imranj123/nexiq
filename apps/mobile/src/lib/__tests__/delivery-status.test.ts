import { describe, expect, it } from "@jest/globals";
import type { Device } from "@/lib/api";
import { fleetAttentionCount, screenDeliveryStatus } from "@/lib/delivery-status";

function device(partial: Partial<Device> & Pick<Device, "id">): Device {
  return {
    name: partial.name ?? "Screen",
    online: partial.online ?? true,
    manifest_version: partial.manifest_version ?? 0,
    applied_manifest_version: partial.applied_manifest_version ?? 0,
    manifest_status: partial.manifest_status,
    last_seen: partial.last_seen ?? null,
    playlist_id: partial.playlist_id ?? null,
    layout_id: partial.layout_id ?? null,
    workspace_id: partial.workspace_id ?? null,
    ...partial,
  } as Device;
}

describe("screenDeliveryStatus", () => {
  it("marks offline screens", () => {
    expect(screenDeliveryStatus(device({ id: "1", online: false }))).toEqual({
      status: "offline",
      label: "Offline",
    });
  });

  it("marks pending when manifest not yet applied", () => {
    expect(
      screenDeliveryStatus(
        device({ id: "1", manifest_version: 2, applied_manifest_version: 1, manifest_status: "applied" }),
      ).status,
    ).toBe("pending");
  });

  it("marks applied when versions match", () => {
    expect(
      screenDeliveryStatus(
        device({ id: "1", manifest_version: 3, applied_manifest_version: 3, manifest_status: "applied" }),
      ),
    ).toEqual({ status: "applied", label: "Applied" });
  });

  it("marks failed delivery", () => {
    expect(
      screenDeliveryStatus(
        device({ id: "1", manifest_version: 2, applied_manifest_version: 2, manifest_status: "failed" }),
      ).status,
    ).toBe("failed");
  });
});

describe("fleetAttentionCount", () => {
  it("counts screens needing attention", () => {
    const devices = [
      device({ id: "a", online: false }),
      device({ id: "b", manifest_version: 2, applied_manifest_version: 2, manifest_status: "applied" }),
      device({ id: "c", manifest_version: 1, applied_manifest_version: 0 }),
    ];
    expect(fleetAttentionCount(devices)).toBe(2);
  });
});
