const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const WEEK = 7 * DAY;
const MONTH = 30 * DAY;
const YEAR = 365 * DAY;

function ago(n: number, unit: string): string {
  return `${n} ${unit}${n === 1 ? "" : "s"} ago`;
}

/**
 * How long ago a moment was, in the largest whole unit: "Just now",
 * "2 mins ago", "3 hours ago", "1 day ago", "2 weeks ago", "1 month ago",
 * "1 year ago". Short enough for a row, where a date and time wrapped.
 */
export function relativeTime(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return "never";
  const at = new Date(iso).getTime();
  if (Number.isNaN(at)) return iso;
  const diff = Math.max(0, now - at);
  if (diff < MINUTE) return "Just now";
  if (diff < HOUR) return ago(Math.floor(diff / MINUTE), "min");
  if (diff < DAY) return ago(Math.floor(diff / HOUR), "hour");
  if (diff < WEEK) return ago(Math.floor(diff / DAY), "day");
  if (diff < MONTH) return ago(Math.floor(diff / WEEK), "week");
  if (diff < YEAR) return ago(Math.floor(diff / MONTH), "month");
  return ago(Math.floor(diff / YEAR), "year");
}
