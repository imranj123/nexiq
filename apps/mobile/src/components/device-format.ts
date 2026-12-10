import type { DeviceUpdate, UpdateAttempt } from "@/lib/api";
import { notesLines, outcome, updateSteps, type UpdateStep } from "@/lib/update-steps";

/** Display formats for a screen's telemetry, shared by every platform's view. */

export function formatStorage(mb?: number): string {
  if (mb == null) return "—";
  return mb >= 1024 ? `${(mb / 1024).toFixed(1)} GB` : `${mb} MB`;
}

export function formatUptime(sec?: number): string {
  if (sec == null) return "—";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (h > 24) return `${Math.floor(h / 24)}d ${h % 24}h`;
  return `${h}h ${m}m`;
}

/** Signal quality for an RSSI in dBm, in the words a person would use. */
export function describeSignal(rssi?: number): string {
  if (rssi == null) return "No signal data";
  if (rssi >= -55) return "Excellent";
  if (rssi >= -65) return "Good";
  if (rssi >= -75) return "Fair";
  return "Weak";
}

/** Signal quality for nexiqd's 0–100 signal, in the same words. */
function describeQuality(pct: number): string {
  if (pct >= 75) return "Excellent";
  if (pct >= 50) return "Good";
  if (pct >= 25) return "Fair";
  return "Weak";
}

/** What a screen last reported, ready to show. */
export interface DeviceHealth {
  uptimeSec?: number;
  freeMB?: number;
  ssid?: string;
  address?: string;
  activeHDMI: string[];
  hdmi: { port: string; primary: boolean; active: boolean; presenting: boolean }[];
  signal: { value: string; unit?: string; caption: string };
  /** The last Wi-Fi change the screen reports (`net.wifi_change`, P14), for 10 minutes after. */
  wifiChange?: WifiChange;
}

/** A Wi-Fi change, as the screen reports it. */
export interface WifiChange {
  state: "joining" | "checking" | "joined" | "failed";
  ssid: string;
  /** join_failed, no_internet or timeout. */
  error?: string;
  /** The network it went back to; "" when it fell back to its setup network. */
  restored?: string;
  /** When it happened, in ms. */
  at: number;
}

/**
 * Reads a screen's telemetry: nexiqd's status and metrics messages
 * (`status.net`, `status.storage`, `metrics.uptime_s`), with the old flat keys
 * (`uptime_sec`, `wifi_rssi`, …) the simulator still sends as a fallback. The
 * admin web reads it the same way (`screen-detail.tsx`).
 */
export function deviceHealth(
  telemetry: Record<string, unknown> | undefined,
): DeviceHealth {
  const t = telemetry ?? {};
  const obj = (v: unknown) =>
    v && typeof v === "object" ? (v as Record<string, unknown>) : {};
  const num = (...vs: unknown[]) =>
    vs.find((v): v is number => typeof v === "number");
  const str = (...vs: unknown[]) =>
    vs.find((v): v is string => typeof v === "string" && v !== "");
  const status = obj(t.status);
  const metrics = obj(t.metrics);
  const net = obj(status.net);
  const storage = obj(status.storage);
  const outputs = obj(status.display).outputs;
  const hdmi = Array.isArray(outputs)
    ? outputs.flatMap((value: unknown) => {
        const port = obj(value);
        return typeof port.port === "string" && /^HDMI-A-[1-9][0-9]*$/.test(port.port)
          ? [{
              port: port.port,
              primary: port.primary === true,
              active: port.connected === true && !!str(port.active_mode),
              presenting: port.worker === "presenting",
            }]
          : [];
      })
    : [];
  const pct = num(net.signal);
  const change = obj(net.wifi_change);
  const changeState = str(change.state);
  const changeAt = str(change.at);
  const rssi = num(t.wifi_rssi);
  return {
    uptimeSec: num(metrics.uptime_s, t.uptime_sec),
    freeMB: num(storage.free_mb, t.storage_free_mb),
    ssid: str(net.ssid),
    address: str(net.ip, t.lan_ip),
    wifiChange:
      changeState && changeAt && ["joining", "checking", "joined", "failed"].includes(changeState)
        ? {
            state: changeState as WifiChange["state"],
            ssid: str(change.ssid) ?? "",
            error: str(change.error),
            restored: typeof change.restored === "string" ? change.restored : undefined,
            at: Date.parse(changeAt),
          }
        : undefined,
    activeHDMI: hdmi.filter(({ active }) => active).map(({ port }) => port),
    hdmi,
    signal:
      pct != null
        ? { value: String(pct), unit: "%", caption: describeQuality(pct) }
        : rssi != null
          ? { value: String(rssi), unit: "dBm", caption: describeSignal(rssi) }
          : { value: "—", caption: describeSignal(undefined) },
  };
}

/** A screen's software, as one card says it on every platform. */
export interface UpdateSummary {
  title: string;
  caption: string;
  /** The first line of what's new, while a newer version is available. */
  teaser?: string;
  /** While an update runs: its steps, the running one with its progress. */
  steps?: UpdateStep[];
  /** How the last update ended, for a day after. */
  outcome?: NonNullable<ReturnType<typeof outcome>>;
  /** A newer release exists and nothing is running. */
  available: boolean;
  /** "Update now" goes through the cloud, so the screen must be connected. */
  canUpdateNow: boolean;
  /** The phone can fetch the bundle and carry it over the setup network. */
  canSideload: boolean;
}

/** How long a finished update's outcome stays on the card. */
const OUTCOME_MS = 24 * 3600 * 1000;

/** "122 MB", "1.2 GB". */
export function formatBytes(bytes: number): string {
  const mb = bytes / (1024 * 1024);
  return mb >= 1024 ? `${(mb / 1024).toFixed(1)} GB` : `${Math.round(mb)} MB`;
}

/**
 * `null` when neither update support nor a release is reported. `last` is its most
 * recent update attempt (the history's first), for how it ended.
 */
export function describeUpdate(
  update: DeviceUpdate | null | undefined,
  online: boolean,
  last?: UpdateAttempt | null,
  now: number = Date.now(),
): UpdateSummary | null {
  if (!update || (!update.can_update && !update.available && !update.in_progress)) return null;
  const runs = update.version ? `Runs ${update.version}` : "Version not reported yet";
  const running = update.in_progress;
  if (running) {
    return {
      title: `Updating to ${running.version}`,
      caption: running.phase === "deferred" ? "Waiting for its install window" : runs,
      steps: updateSteps(running.phase, running.progress),
      available: false,
      canUpdateNow: false,
      canSideload: false,
    };
  }
  const ended = last?.finished_at ? Date.parse(last.finished_at) : NaN;
  const recent = last && now - ended < OUTCOME_MS ? outcome(last) : null;
  if (update.available) {
    const rel = update.available;
    return {
      title: `${rel.version} available`,
      caption: rel.size ? `${runs} · ${formatBytes(rel.size)}` : runs,
      teaser: notesLines(rel.notes)[0],
      ...(recent && recent.tone !== "positive" ? { outcome: recent } : {}),
      available: true,
      canUpdateNow: update.can_update && online,
      canSideload: !!update.download_url,
    };
  }
  return {
    title: "Up to date",
    caption: runs,
    ...(recent ? { outcome: recent } : {}),
    available: false,
    canUpdateNow: false,
    canSideload: false,
  };
}
