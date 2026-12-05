import type { UptimeDevice } from "./api";

/** Offline screens first, then the lowest uptime; stable names break ties. */
export function prioritizeUptime(devices: UptimeDevice[]): UptimeDevice[] {
  return [...devices].sort((a, b) => Number(b.online === false) - Number(a.online === false) || a.uptime_pct - b.uptime_pct || (a.name || a.device_id).localeCompare(b.name || b.device_id));
}

export function reportOverview(devices: UptimeDevice[]) {
  const ordered = prioritizeUptime(devices);
  const attention = ordered.filter(device => device.online === false || device.uptime_pct < 99);
  return { charted: ordered.slice(0, 7), attention: attention.slice(0, 5), attentionCount: attention.length };
}
