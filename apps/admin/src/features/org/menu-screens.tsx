import { CalendarClock, Monitor } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";
import { ApiError } from "@/api/client";
import { NotFound } from "@/components/errors";
import { PageHeader } from "@/components/page-header";
import { OnlineBadge, StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { DAY_LABELS } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { fetchDevicesById, pollDeviceDelivery, screenDeliveryStatus } from "./device-delivery-status";
import { goLiveMenuToScreens, type MenuPlayMode } from "./menu-go-live";
import { menuReadyForScreens, type ScreenAssignOutcome } from "./menu-screen-assignment";
import {
  normalizeTimeInput,
  validateMenuDaypartPlan,
  type MenuDaypartDraft,
} from "./menu-schedule-validation";
import { PublishState } from "./publish-state";
import { useDevices, useMenu, useWorkspaces } from "./queries";
import { useWorkspace } from "./workspace";

const ALL_WORKSPACES = "__all__";
const WEEK = [1, 2, 3, 4, 5, 6, 0];

function timeZones(): string[] {
  try {
    return (Intl as unknown as { supportedValuesOf(k: string): string[] }).supportedValuesOf(
      "timeZone",
    );
  } catch {
    return ["UTC", "Asia/Colombo"];
  }
}

export function MenuScreensPage() {
  const { id = "" } = useParams();
  const { data: me } = useMe();
  const menu = useMenu(id);
  const { workspaceId: globalWorkspace } = useWorkspace();
  const workspaces = useWorkspaces();
  const [workspaceFilter, setWorkspaceFilter] = useState<string>(
    () => globalWorkspace ?? ALL_WORKSPACES,
  );
  const scopedWorkspace = workspaceFilter === ALL_WORKSPACES ? null : workspaceFilter;
  const devices = useDevices(scopedWorkspace);
  const publisher = can(me, "publisher");
  const zones = useMemo(() => timeZones(), []);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [outcomes, setOutcomes] = useState<ScreenAssignOutcome[] | null>(null);
  const [pending, setPending] = useState(false);
  const [polling, setPolling] = useState(false);
  const [error, setError] = useState("");
  const [warnings, setWarnings] = useState<string[]>([]);
  const [mode, setMode] = useState<MenuPlayMode>("always");
  const [days, setDays] = useState<number[]>(() => [1, 2, 3, 4, 5]);
  const [timezone, setTimezone] = useState(
    () => Intl.DateTimeFormat().resolvedOptions().timeZone || "Asia/Colombo",
  );
  const [dayparts, setDayparts] = useState<MenuDaypartDraft[]>(() => [
    { label: "Lunch", start: "11:00", end: "15:00", timezone: "", days: [] },
  ]);
  const pollAbort = useRef(0);

  const board = menu.data;
  const ready = board ? menuReadyForScreens(board) : null;

  const rows = useMemo(() => devices.data ?? [], [devices.data]);

  const daypartPlan = useMemo(
    () => ({
      timezone,
      days,
      dayparts: dayparts.map((d) => ({
        label: d.label,
        start: normalizeTimeInput(d.start),
        end: normalizeTimeInput(d.end),
        timezone,
        days,
      })),
    }),
    [dayparts, timezone, days],
  );

  const scheduleValid = mode !== "scheduled" || validateMenuDaypartPlan(daypartPlan).ok;

  const toggle = (deviceId: string, on: boolean) => {
    setSelected((cur) => {
      const next = new Set(cur);
      if (on) next.add(deviceId);
      else next.delete(deviceId);
      return next;
    });
  };

  useEffect(() => {
    return () => {
      pollAbort.current += 1;
    };
  }, []);

  const applyDeliveryUpdate = (deviceList: import("./queries").Device[]) => {
    setOutcomes((cur) => {
      const byId = new Map(deviceList.map((d) => [d.id, d]));
      if (!cur?.length) {
        return deviceList.map((d) => ({
          deviceId: d.id,
          deviceName: d.name || d.id,
          ok: true,
          device: d,
        }));
      }
      return cur.map((o) => {
        const fresh = byId.get(o.deviceId);
        if (!fresh) return o;
        return { ...o, device: fresh };
      });
    });
  };

  const goLive = async () => {
    if (!board) return;
    setError("");
    setWarnings([]);
    setOutcomes(null);
    setPending(true);
    const token = ++pollAbort.current;
    try {
      const picked = rows.filter((d) => selected.has(d.id));
      const result = await goLiveMenuToScreens(
        board,
        picked,
        mode,
        mode === "scheduled" ? daypartPlan : undefined,
      );
      setWarnings(result.warnings);

      let initial = result.outcomes;
      if (mode === "scheduled") {
        const fresh = await fetchDevicesById(picked.map((d) => d.id));
        initial = result.outcomes.map((o) => ({
          ...o,
          device: fresh.find((d) => d.id === o.deviceId),
        }));
      }
      setOutcomes(initial);

      const ids = picked.map((d) => d.id);
      setPolling(true);
      await pollDeviceDelivery(ids, (devices) => {
        if (pollAbort.current !== token) return;
        applyDeliveryUpdate(devices);
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not go live");
    } finally {
      setPending(false);
      setPolling(false);
    }
  };

  if (menu.isPending) return <Skeleton className="h-96" />;
  if (menu.error instanceof ApiError && menu.error.status === 404) return <NotFound />;
  if (!board) return null;

  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-3">
            Show on screens
            <PublishState item={board} dirty={false} />
          </span>
        }
        description={
          <>
            Choose screens, when this menu should play, then go live. Configuration saves only when
            validation passes; delivery status reflects each screen&apos;s manifest, not the API
            alone.
          </>
        }
        actions={
          <Button variant="outline" asChild>
            <Link to={`/menu/${board.id}`}>Back to menu</Link>
          </Button>
        }
      />

      {ready && !ready.ok && (
        <Alert variant="destructive">
          <AlertTitle>Not ready for screens</AlertTitle>
          <AlertDescription>
            {ready.reason}{" "}
            <Link className="underline" to={`/menu/${board.id}`}>
              Open the menu board
            </Link>{" "}
            to publish.
          </AlertDescription>
        </Alert>
      )}

      {warnings.length > 0 && (
        <Alert>
          <AlertTitle>Schedule overlap</AlertTitle>
          <AlertDescription>
            <ul className="list-disc pl-5">
              {warnings.map((w) => (
                <li key={w}>{w}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}

      <div className="grid gap-6 lg:grid-cols-2">
        <div className="grid gap-6">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Monitor className="size-4" /> Screens
              </CardTitle>
              <CardDescription>Select screens in your allowed workspaces.</CardDescription>
            </CardHeader>
            <CardContent className="grid gap-4">
              <div className="grid gap-2">
                <Label htmlFor="workspace-filter">Workspace</Label>
                <Select value={workspaceFilter} onValueChange={setWorkspaceFilter}>
                  <SelectTrigger id="workspace-filter">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value={ALL_WORKSPACES}>All workspaces you can access</SelectItem>
                    {(workspaces.data ?? []).map((w) => (
                      <SelectItem key={w.id} value={w.id}>
                        {w.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>

              {devices.isPending ? (
                <Skeleton className="h-40" />
              ) : rows.length === 0 ? (
                <p className="text-sm text-muted-foreground">No screens in this workspace.</p>
              ) : (
                <ul className="grid gap-2">
                  {rows.map((d) => (
                    <li
                      key={d.id}
                      className="flex items-center gap-3 rounded-xl border px-3 py-2"
                    >
                      <Checkbox
                        id={`screen-${d.id}`}
                        checked={selected.has(d.id)}
                        disabled={!publisher || !(ready?.ok ?? false)}
                        onCheckedChange={(v) => toggle(d.id, v === true)}
                      />
                      <label
                        htmlFor={`screen-${d.id}`}
                        className="flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-2"
                      >
                        <span className="truncate font-medium">{d.name || d.id}</span>
                        <OnlineBadge online={d.online} />
                      </label>
                    </li>
                  ))}
                </ul>
              )}
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <CalendarClock className="size-4" /> When should it play?
              </CardTitle>
              <CardDescription>
                All the time sets this menu as the default on selected screens. Dayparts add timed
                windows that play the same published menu layout; outside those windows the default
                layout on the screen applies.
              </CardDescription>
            </CardHeader>
            <CardContent className="grid gap-4">
              <ToggleGroup
                type="single"
                value={mode}
                onValueChange={(v) => v && setMode(v as MenuPlayMode)}
                className="justify-start"
              >
                <ToggleGroupItem value="always">All the time</ToggleGroupItem>
                <ToggleGroupItem value="scheduled">Schedule</ToggleGroupItem>
              </ToggleGroup>

              {mode === "scheduled" && (
                <>
                  <fieldset className="grid gap-2">
                    <legend className="text-sm font-medium">Days (all dayparts)</legend>
                    <ToggleGroup
                      type="multiple"
                      value={days.map(String)}
                      onValueChange={(v) => setDays(v.map(Number))}
                      className="flex-wrap"
                    >
                      {WEEK.map((d) => (
                        <ToggleGroupItem key={d} value={String(d)}>
                          {DAY_LABELS[d]}
                        </ToggleGroupItem>
                      ))}
                    </ToggleGroup>
                  </fieldset>
                  <div className="grid gap-2">
                    <Label htmlFor="tz">Time zone</Label>
                    <Select value={timezone} onValueChange={setTimezone}>
                      <SelectTrigger id="tz">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {zones.map((z) => (
                          <SelectItem key={z} value={z}>
                            {z}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="grid gap-3">
                    <div className="flex items-center justify-between gap-2">
                      <p className="text-sm font-medium">Dayparts</p>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          setDayparts((cur) => [
                            ...cur,
                            {
                              label: "",
                              start: "18:00",
                              end: "22:00",
                              timezone: "",
                              days: [],
                            },
                          ])
                        }
                      >
                        Add daypart
                      </Button>
                    </div>
                    {dayparts.map((dp, idx) => (
                      <div
                        key={idx}
                        className="grid gap-3 rounded-xl border p-3 sm:grid-cols-2 sm:grid-cols-[1fr_auto_auto_auto]"
                      >
                        <div className="grid gap-2 sm:col-span-2">
                          <Label htmlFor={`dp-name-${idx}`}>Name</Label>
                          <Input
                            id={`dp-name-${idx}`}
                            value={dp.label}
                            placeholder="Lunch"
                            maxLength={80}
                            onChange={(e) =>
                              setDayparts((cur) =>
                                cur.map((row, i) =>
                                  i === idx ? { ...row, label: e.target.value } : row,
                                ),
                              )
                            }
                          />
                        </div>
                        <div className="grid gap-2">
                          <Label htmlFor={`dp-start-${idx}`}>Start</Label>
                          <Input
                            id={`dp-start-${idx}`}
                            type="time"
                            value={dp.start}
                            onChange={(e) =>
                              setDayparts((cur) =>
                                cur.map((row, i) =>
                                  i === idx ? { ...row, start: e.target.value } : row,
                                ),
                              )
                            }
                          />
                        </div>
                        <div className="grid gap-2">
                          <Label htmlFor={`dp-end-${idx}`}>End</Label>
                          <Input
                            id={`dp-end-${idx}`}
                            type="time"
                            value={dp.end}
                            onChange={(e) =>
                              setDayparts((cur) =>
                                cur.map((row, i) =>
                                  i === idx ? { ...row, end: e.target.value } : row,
                                ),
                              )
                            }
                          />
                        </div>
                        <div className="flex items-end">
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            disabled={dayparts.length <= 1}
                            onClick={() => setDayparts((cur) => cur.filter((_, i) => i !== idx))}
                          >
                            Remove
                          </Button>
                        </div>
                      </div>
                    ))}
                  </div>
                </>
              )}

              <div className="rounded-xl bg-muted/40 p-3 text-sm">
                <p className="font-medium">Menu</p>
                <p className="text-muted-foreground">{board.name}</p>
              </div>

              {error && (
                <Alert variant="destructive">
                  <AlertDescription>{error}</AlertDescription>
                </Alert>
              )}

              {publisher ? (
                <Button
                  disabled={
                    pending ||
                    polling ||
                    selected.size === 0 ||
                    !(ready?.ok ?? false) ||
                    devices.isPending ||
                    !scheduleValid
                  }
                  onClick={() => void goLive()}
                >
                  {pending ? "Going live…" : polling ? "Checking delivery…" : "Go live"}
                </Button>
              ) : (
                <p className="text-sm text-muted-foreground">
                  You need publisher access to go live on screens.
                </p>
              )}
            </CardContent>
          </Card>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>Delivery status</CardTitle>
            <CardDescription>
              Configuration accepted is not the same as applied on the screen. Offline screens stay
              offline until they connect.
            </CardDescription>
          </CardHeader>
          <CardContent>
            {!outcomes?.length ? (
              <p className="text-sm text-muted-foreground">
                Go live to see status here. Successful saves do not mean a screen has applied the
                manifest until it reports back.
              </p>
            ) : (
              <ul className="grid gap-3">
                {outcomes.map((o) => {
                  const delivery = o.device ? screenDeliveryStatus(o.device) : null;
                  return (
                    <li
                      key={o.deviceId}
                      className="flex flex-wrap items-center justify-between gap-2 rounded-xl border px-3 py-2"
                    >
                      <span className="font-medium">{o.deviceName}</span>
                      <span className="flex flex-wrap items-center gap-2">
                        {!o.ok ? (
                          <StatusBadge status="failed" label="Not updated" />
                        ) : delivery ? (
                          <StatusBadge
                            status={
                              delivery.status === "applied"
                                ? "applied"
                                : delivery.status === "offline"
                                  ? "offline"
                                  : delivery.status === "failed"
                                    ? "failed"
                                    : delivery.status === "partial"
                                      ? "partial"
                                      : "pending"
                            }
                            label={delivery.label}
                          />
                        ) : (
                          <StatusBadge status="pending" label="Pending" />
                        )}
                      </span>
                    </li>
                  );
                })}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </>
  );
}
