import type { Device } from "@/lib/api";

/** Truthful delivery state from Brother device fields (matches Admin). */
export type ScreenDeliveryStatus = "offline" | "pending" | "applied" | "partial" | "failed";

export function screenDeliveryStatus(device: Device): { status: ScreenDeliveryStatus; label: string } {
  if (!device.online) {
    return { status: "offline", label: "Offline" };
  }
  if (device.manifest_version === 0) {
    return { status: "pending", label: "Pending" };
  }
  if (
    device.applied_manifest_version === device.manifest_version &&
    device.manifest_status
  ) {
    if (device.manifest_status === "applied") return { status: "applied", label: "Applied" };
    if (device.manifest_status === "partial") {
      return { status: "partial", label: "Some media missing" };
    }
    return { status: "failed", label: "Failed" };
  }
  return { status: "pending", label: "Pending" };
}

/** Screens that need operator attention on the fleet tab. */
export function fleetAttentionCount(devices: Device[]): number {
  return devices.filter((d) => {
    const s = screenDeliveryStatus(d).status;
    return s === "offline" || s === "pending" || s === "failed" || s === "partial";
  }).length;
}
