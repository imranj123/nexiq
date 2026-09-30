export function formatRelative(iso: string | null | undefined): string {
  if (!iso) return "—";
  try {
    const then = new Date(iso).getTime();
    const diff = Date.now() - then;
    if (Number.isNaN(diff)) return iso;
    const sec = Math.floor(diff / 1000);
    if (sec < 60) return "just now";
    const min = Math.floor(sec / 60);
    if (min < 60) return `${min}m ago`;
    const hr = Math.floor(min / 60);
    if (hr < 24) return `${hr}h ago`;
    const days = Math.floor(hr / 24);
    if (days < 30) return `${days}d ago`;
    return new Date(iso).toLocaleDateString();
  } catch {
    return iso;
  }
}

export function formatUptime(sec?: number): string {
  if (sec == null || sec <= 0) return "—";
  const d = Math.floor(sec / 86400);
  const h = Math.floor((sec % 86400) / 3600);
  const m = Math.floor((sec % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

export function formatStorage(mb?: number): string {
  if (mb == null) return "—";
  if (mb >= 1000) return `${(mb / 1000).toFixed(1)} GB free`;
  return `${mb} MB free`;
}

export function formatWifi(rssi?: number): string {
  if (rssi == null) return "—";
  return `${rssi} dBm`;
}

export const DAY_LABELS = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleDateString(undefined, { dateStyle: "medium" });
}

export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? iso
    : d.toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });
}

export function formatNumber(n: number | undefined): string {
  return n == null ? "—" : n.toLocaleString();
}

/** "3 of 4" style share as a percentage, or "—" with nothing to divide. */
export function formatShare(part: number, whole: number): string {
  return whole > 0 ? `${Math.round((part / whole) * 100)}%` : "—";
}

/**
 * A pairing code as it is typed: 8 characters of Crockford base32 shown as
 * XXXX-XXXX. The cloud also forgives I/L for 1 and O for 0.
 */
export function formatPairingCode(raw: string): string {
  const chars = raw
    .toUpperCase()
    .replace(/[^0-9A-Z]/g, "")
    .slice(0, 8);
  return chars.length > 4 ? `${chars.slice(0, 4)}-${chars.slice(4)}` : chars;
}

/** Bytes as people read them: 1.4 GB, 820 KB. */
export function formatBytes(n?: number): string {
  if (n == null) return "—";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = n;
  let u = 0;
  while (v >= 1000 && u < units.length - 1) {
    v /= 1000;
    u++;
  }
  return `${u === 0 || v >= 10 ? Math.round(v) : Number(v.toFixed(1))} ${units[u]}`;
}

/** A video's length: 0:42, 12:05, 1:02:09. */
export function formatDuration(ms?: number): string {
  if (ms == null) return "—";
  const s = Math.round(ms / 1000);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${ss}` : `${m}:${ss}`;
}

/** An amount in a currency's minor unit (cents), as people read it: $20, $1,080. */
export function formatMoney(cents: number | undefined, currency = "usd"): string {
  if (cents == null) return "—";
  const whole = cents % 100 === 0;
  return new Intl.NumberFormat(undefined, {
    style: "currency",
    currency: currency.toUpperCase(),
    minimumFractionDigits: whole ? 0 : 2,
    maximumFractionDigits: 2,
  }).format(cents / 100);
}

/** A limit: the number, or "Unlimited" for none. */
export function formatLimit(n: number | null | undefined, unit?: (n: number) => string): string {
  if (n == null) return "Unlimited";
  return unit ? unit(n) : n.toLocaleString();
}
