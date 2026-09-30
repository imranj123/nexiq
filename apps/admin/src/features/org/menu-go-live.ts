import { all, client, unwrap } from "@/api/client";
import type { Device, Menu, Schedule } from "./queries";
import { byVersion } from "./queries";
import {
  assertMenuLiveForScreens,
  assignMenuToScreens,
  ensurePublishedMenuLayout,
  type ScreenAssignOutcome,
} from "./menu-screen-assignment";
import {
  desiredNexiqDaypartScheduleNames,
  listNexiqMenuManagedLayoutSchedules,
  nexiqDaypartScheduleName,
  normalizeDaypartLabel,
} from "./menu-nexiq-schedules";
import {
  findDaypartPlanOverlapWarnings,
  normalizeTimeInput,
  validateMenuDaypartPlan,
  type MenuDaypartPlan,
} from "./menu-schedule-validation";

export type MenuPlayMode = "always" | "scheduled";

export type GoLiveResult = {
  mode: MenuPlayMode;
  layoutId?: string;
  scheduleId?: string;
  scheduleIds?: string[];
  outcomes: ScreenAssignOutcome[];
  warnings: string[];
};

export { nexiqDaypartScheduleName, nexiqScheduleName } from "./menu-nexiq-schedules";

async function loadAllSchedules(): Promise<Schedule[]> {
  return all<Schedule>((cursor) =>
    client.GET("/v1/schedules", { params: { query: { cursor, limit: 200 } } }),
  );
}

async function upsertDaypartSchedule(
  menu: Menu,
  layoutId: string,
  deviceIds: string[],
  plan: Pick<MenuDaypartPlan, "days" | "timezone">,
  daypart: MenuDaypartPlan["dayparts"][number],
  existingByName: Map<string, Schedule>,
): Promise<Schedule> {
  const name = nexiqDaypartScheduleName(menu.name, daypart.label);
  const body = {
    name,
    layout_id: layoutId,
    device_ids: deviceIds,
    group_ids: [] as string[],
    days: plan.days,
    start: normalizeTimeInput(daypart.start),
    end: normalizeTimeInput(daypart.end),
    timezone: plan.timezone,
  };

  const existing = existingByName.get(name);
  if (!existing) {
    return unwrap(client.POST("/v1/schedules", { body }));
  }

  return unwrap(
    client.PATCH("/v1/schedules/{id}", {
      ...byVersion({ id: existing.id, version: existing.version }),
      body,
    }),
  );
}

async function removeStaleNexiqMenuSchedules(
  keepNames: Set<string>,
  managed: Schedule[],
): Promise<void> {
  for (const sch of managed) {
    if (keepNames.has(sch.name)) continue;
    await unwrap(client.DELETE("/v1/schedules/{id}", byVersion(sch)));
  }
}

async function removeAllNexiqMenuLayoutSchedules(menu: Menu, schedules: Schedule[]): Promise<void> {
  const managed = listNexiqMenuManagedLayoutSchedules(schedules, menu.name);
  for (const sch of managed) {
    await unwrap(client.DELETE("/v1/schedules/{id}", byVersion(sch)));
  }
}

/**
 * NEXIQ Go Live: published menu → screens, optionally with named dayparts.
 * Scheduled mode sets device.layout_id (default/fallback) plus layout_id schedules per daypart.
 */
export async function goLiveMenuToScreens(
  menu: Menu,
  devices: Device[],
  mode: MenuPlayMode,
  plan?: MenuDaypartPlan,
): Promise<GoLiveResult> {
  assertMenuLiveForScreens(menu);
  if (devices.length === 0) throw new Error("Select at least one screen.");

  const deviceIds = devices.map((d) => d.id);
  const warnings: string[] = [];

  if (mode === "scheduled") {
    if (!plan) throw new Error("Add at least one daypart or choose All the time.");
    for (const dp of plan.dayparts) {
      normalizeDaypartLabel(dp.label);
    }
    const valid = validateMenuDaypartPlan(plan);
    if (!valid.ok) throw new Error(valid.reason);

    const schedules = await loadAllSchedules();
    warnings.push(...findDaypartPlanOverlapWarnings(schedules, plan, deviceIds, menu.name));

    const layout = await ensurePublishedMenuLayout(menu);
    const { outcomes } = await assignMenuToScreens(menu, devices);

    const managed = listNexiqMenuManagedLayoutSchedules(schedules, menu.name);
    const existingByName = new Map(managed.map((s) => [s.name, s]));
    const keepNames = desiredNexiqDaypartScheduleNames(
      menu.name,
      plan.dayparts.map((d) => d.label),
    );

    const saved: Schedule[] = [];
    for (const dp of plan.dayparts) {
      saved.push(
        await upsertDaypartSchedule(menu, layout.id, deviceIds, plan, dp, existingByName),
      );
    }

    await removeStaleNexiqMenuSchedules(keepNames, managed);

    return {
      mode,
      layoutId: layout.id,
      scheduleId: saved[0]?.id,
      scheduleIds: saved.map((s) => s.id),
      outcomes,
      warnings,
    };
  }

  const schedules = await loadAllSchedules();
  await removeAllNexiqMenuLayoutSchedules(menu, schedules);

  const { layoutId, outcomes } = await assignMenuToScreens(menu, devices);
  return { mode, layoutId, outcomes, warnings };
}
