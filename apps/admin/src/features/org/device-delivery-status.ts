import { client, unwrap } from "@/api/client";
import type { Device } from "./queries";

/** Truthful operator-facing delivery state from Brother device fields (no fake “Live”). */
export type ScreenDeliveryStatus = "offline" | "pending" | "applied" | "partial" | "failed";

export function screenDeliveryStatus(device: Device): {
  status: ScreenDeliveryStatus;
  label: string;
} {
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
    if (device.manifest_status === "applied") {
      return { status: "applied", label: "Applied" };
    }
    if (device.manifest_status === "partial") {
      return { status: "partial", label: "Some media missing" };
    }
    return { status: "failed", label: "Failed" };
  }
  return { status: "pending", label: "Pending" };
}

export async function fetchDevicesById(ids: string[]): Promise<Device[]> {
  const devices: Device[] = [];
  for (const id of ids) {
    devices.push(await unwrap(client.GET("/v1/devices/{id}", { params: { path: { id } } })));
  }
  return devices;
}

function deliverySettled(device: Device): boolean {
  const s = screenDeliveryStatus(device).status;
  return s === "applied" || s === "offline" || s === "failed" || s === "partial";
}

/** Bounded poll after Go Live; stops when manifest state settles or maxMs elapses. */
export async function pollDeviceDelivery(
  deviceIds: string[],
  onUpdate: (devices: Device[]) => void,
  options?: { maxMs?: number; intervalMs?: number },
): Promise<void> {
  if (deviceIds.length === 0) return;
  const maxMs = options?.maxMs ?? 90_000;
  const intervalMs = options?.intervalMs ?? 5_000;
  const deadline = Date.now() + maxMs;

  while (Date.now() < deadline) {
    const devices = await fetchDevicesById(deviceIds);
    onUpdate(devices);
    if (devices.every(deliverySettled)) return;
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
  }
}
