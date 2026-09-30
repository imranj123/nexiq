import type { Schedule } from "./queries";

/** Prefix for schedules created by NEXIQ menu → screens Go Live. */
export const NEXIQ_SCHEDULE_PREFIX = "NEXIQ · ";

/** Legacy Task 4 playlist schedule (not deleted automatically). */
export function nexiqLegacyPlaylistScheduleName(menuName: string): string {
  return `NEXIQ · Schedule · ${menuName}`;
}

/** Legacy Task 6 single layout schedule name (no daypart segment). */
export function nexiqLegacySingleLayoutScheduleName(menuName: string): string {
  return `${NEXIQ_SCHEDULE_PREFIX}${menuName}`;
}

export function normalizeDaypartLabel(label: string): string {
  const t = label.trim();
  if (!t) throw new Error("Each daypart needs a name (for example Lunch or Dinner).");
  if (t.includes("·")) {
    throw new Error("Daypart names cannot contain the · character.");
  }
  if (t.length > 80) throw new Error("Daypart name is too long (max 80 characters).");
  return t;
}

/** Deterministic Brother schedule name for one menu daypart. */
export function nexiqDaypartScheduleName(menuName: string, daypartLabel: string): string {
  return `${NEXIQ_SCHEDULE_PREFIX}${menuName} · ${normalizeDaypartLabel(daypartLabel)}`;
}

/** @deprecated Use nexiqDaypartScheduleName with an explicit daypart label. */
export function nexiqScheduleName(menuName: string): string {
  return nexiqLegacySingleLayoutScheduleName(menuName);
}

export function parseNexiqDaypartLabel(scheduleName: string, menuName: string): string | null {
  const prefix = `${NEXIQ_SCHEDULE_PREFIX}${menuName} · `;
  if (scheduleName.startsWith(prefix)) return scheduleName.slice(prefix.length);
  if (scheduleName === nexiqLegacySingleLayoutScheduleName(menuName)) return null;
  return null;
}

/** Layout schedules owned by NEXIQ menu Go Live for this menu (not generic Brother, not legacy playlist). */
export function isNexiqMenuManagedLayoutSchedule(schedule: Schedule, menuName: string): boolean {
  if (!schedule.layout_id) return false;
  const legacy = nexiqLegacySingleLayoutScheduleName(menuName);
  if (schedule.name === legacy) return true;
  return schedule.name.startsWith(`${NEXIQ_SCHEDULE_PREFIX}${menuName} · `);
}

export function listNexiqMenuManagedLayoutSchedules(
  schedules: Schedule[],
  menuName: string,
): Schedule[] {
  return schedules.filter((s) => isNexiqMenuManagedLayoutSchedule(s, menuName));
}

export function desiredNexiqDaypartScheduleNames(
  menuName: string,
  daypartLabels: string[],
): Set<string> {
  return new Set(daypartLabels.map((label) => nexiqDaypartScheduleName(menuName, label)));
}
