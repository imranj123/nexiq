import type { Schedule } from "./queries";
import { listNexiqMenuManagedLayoutSchedules } from "./menu-nexiq-schedules";

/** Minutes from midnight for HH:MM (24:00 → 1440). */
export function timeToMinutes(hhmm: string): number | null {
  const m = /^([01]?\d|2[0-3]):([0-5]\d)$/.exec(hhmm.trim());
  if (!m) return null;
  return Number(m[1]) * 60 + Number(m[2]);
}

/** HTML time inputs use HH:MM; Brother schedules use the same. */
export function normalizeTimeInput(value: string): string {
  const [h, min] = value.split(":");
  return `${h.padStart(2, "0")}:${min.padStart(2, "0")}`;
}

export type MenuScheduleDraft = {
  start: string;
  end: string;
  timezone: string;
  days: number[];
};

export type MenuDaypartDraft = MenuScheduleDraft & {
  label: string;
};

export type MenuDaypartPlan = {
  timezone: string;
  days: number[];
  dayparts: MenuDaypartDraft[];
};

export function validateMenuSchedule(draft: MenuScheduleDraft): { ok: true } | { ok: false; reason: string } {
  if (draft.days.length === 0) {
    return { ok: false, reason: "Choose at least one day." };
  }
  if (draft.days.some((d) => d < 0 || d > 6)) {
    return { ok: false, reason: "Days must be Sunday (0) through Saturday (6)." };
  }
  const start = timeToMinutes(draft.start);
  const end = timeToMinutes(draft.end);
  if (start == null || end == null) {
    return { ok: false, reason: "Start and end must be valid times (HH:MM)." };
  }
  if (!draft.timezone.trim()) {
    return { ok: false, reason: "Choose a time zone." };
  }
  return { ok: true };
}

export function validateMenuDaypartPlan(
  plan: MenuDaypartPlan,
): { ok: true } | { ok: false; reason: string } {
  if (plan.dayparts.length === 0) {
    return { ok: false, reason: "Add at least one daypart or choose All the time." };
  }
  const labels = new Set<string>();
  for (const dp of plan.dayparts) {
    const label = dp.label.trim();
    if (!label) return { ok: false, reason: "Each daypart needs a name." };
    const key = label.toLowerCase();
    if (labels.has(key)) {
      return { ok: false, reason: `Duplicate daypart name “${label}”. Use unique names.` };
    }
    labels.add(key);
    const slot = validateMenuSchedule({
      start: dp.start,
      end: dp.end,
      timezone: plan.timezone,
      days: plan.days,
    });
    if (!slot.ok) return slot;
  }
  const overlap = findOverlappingDaypartsInBatch(plan.dayparts, plan.days);
  if (overlap) return { ok: false, reason: overlap };
  return { ok: true };
}

/** Playlist item duration for a scheduled window (Brother overnight: end before start). */
export function scheduleWindowDurationSec(start: string, end: string): number {
  const sm = timeToMinutes(start) ?? 0;
  const em = timeToMinutes(end) ?? 0;
  let minutes = em - sm;
  if (minutes <= 0) minutes += 24 * 60;
  if (sm === em) minutes = 24 * 60;
  return Math.min(Math.max(minutes * 60, 60), 86400);
}

export function spansOverlap(
  a: { days: number[]; start: string; end: string },
  b: { days: number[]; start: string; end: string },
): boolean {
  const shared = a.days.filter((d) => b.days.includes(d));
  if (shared.length === 0) return false;
  const smA = timeToMinutes(a.start)!;
  const emA = timeToMinutes(a.end)!;
  const smB = timeToMinutes(b.start)!;
  const emB = timeToMinutes(b.end)!;

  const ranges = (sm: number, em: number): [number, number][] => {
    if (sm === em) return [[0, 24 * 60]];
    if (em > sm) return [[sm, em]];
    return [
      [sm, 24 * 60],
      [0, em],
    ];
  };

  for (const [a0, a1] of ranges(smA, emA)) {
    for (const [b0, b1] of ranges(smB, emB)) {
      if (a0 < b1 && b0 < a1) return true;
    }
  }
  return false;
}

function findOverlappingDaypartsInBatch(
  dayparts: Pick<MenuDaypartDraft, "label" | "start" | "end">[],
  days: number[],
): string | null {
  for (let i = 0; i < dayparts.length; i++) {
    for (let j = i + 1; j < dayparts.length; j++) {
      const a = dayparts[i]!;
      const b = dayparts[j]!;
      if (
        spansOverlap(
          { days, start: a.start, end: a.end },
          { days, start: b.start, end: b.end },
        )
      ) {
        return `Dayparts “${a.label.trim()}” and “${b.label.trim()}” overlap on the same days. Adjust times so only one plays at once.`;
      }
    }
  }
  return null;
}

/** Warn when new targeting overlaps non-NEXIQ-menu schedules on the same screens (Brother priority rules apply). */
export function findScheduleOverlapWarnings(
  existing: Schedule[],
  draft: MenuScheduleDraft,
  deviceIds: string[],
  ignoreScheduleIds: string[] = [],
): string[] {
  const warnings: string[] = [];
  const ignore = new Set(ignoreScheduleIds);
  const picked = new Set(deviceIds);
  for (const sch of existing) {
    if (ignore.has(sch.id)) continue;
    if (!sch.device_ids.some((id) => picked.has(id))) continue;
    if (
      spansOverlap(
        { days: draft.days, start: draft.start, end: draft.end },
        { days: sch.days, start: sch.start, end: sch.end },
      )
    ) {
      warnings.push(
        `“${sch.name}” also targets one of these screens on overlapping days/times. Brother keeps its existing priority rules (device scope, then latest start).`,
      );
    }
  }
  return warnings;
}

/** Warnings for a full daypart plan vs schedules we are not replacing (managed schedules are ignored). */
export function findDaypartPlanOverlapWarnings(
  existing: Schedule[],
  plan: MenuDaypartPlan,
  deviceIds: string[],
  menuName: string,
): string[] {
  const managed = new Set(
    listNexiqMenuManagedLayoutSchedules(existing, menuName).map((s) => s.id),
  );
  const warnings: string[] = [];
  for (const dp of plan.dayparts) {
    warnings.push(
      ...findScheduleOverlapWarnings(
        existing,
        { ...dp, timezone: plan.timezone, days: plan.days },
        deviceIds,
        [...managed],
      ),
    );
  }
  return [...new Set(warnings)];
}
