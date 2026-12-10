import type { Device } from "@/lib/api";
const object = (value: unknown): Record<string, unknown> =>
  value && typeof value === "object" ? (value as Record<string, unknown>) : {};
export function os1Status(device: Device) {
  const status = object(device.telemetry.status);
  const system = object(status.system);
  const display = object(status.display);
  const outputs = Array.isArray(display.outputs)
    ? display.outputs.flatMap((value: unknown) => {
        const item = object(value);
        if (
          typeof item.port !== "string" ||
          !/^HDMI-A-[1-9][0-9]*$/.test(item.port)
        )
          return [];
        return [
          {
            port: item.port,
            primary: item.primary === true,
            connected: item.connected === true,
            mode: typeof item.active_mode === "string" ? item.active_mode : "",
            modes: Array.isArray(item.modes)
              ? item.modes.filter(
                  (mode): mode is string => typeof mode === "string",
                )
              : [],
            control: item.mode_control === true,
            playback:
              typeof item.playback === "string"
                ? item.playback
                : "Not reported",
            trial: typeof item.trial_id === "string" ? item.trial_id : "",
            state:
              typeof item.trial_state === "string" ? item.trial_state : "idle",
            seconds:
              typeof item.trial_seconds === "number"
                ? Math.max(0, Math.min(15, item.trial_seconds))
                : 0,
          },
        ];
      })
    : [];
  return {
    outputs,
    unlocked: system.management_unlocked === true,
    recovery: system.can_boot_recovery === true,
    reset: system.can_factory_reset === true,
    power: typeof system.power === "string" ? system.power : "",
    homeVersion:
      typeof system.home_version === "number" ? system.home_version : undefined,
  };
}
export function homeDelivery(device: Device): string {
  const actual = os1Status(device).homeVersion;
  const wanted = device.home_preferences_version;
  if (actual !== undefined && wanted !== undefined && actual >= wanted)
    return "Applied on the display";
  if (
    actual === undefined &&
    device.manifest_version > 0 &&
    device.applied_manifest_version >= device.manifest_version &&
    device.manifest_status === "applied"
  )
    return "Applied on the display";
  return device.online
    ? "Saved in the cloud · waiting for the display"
    : "Saved in the cloud · display offline";
}
