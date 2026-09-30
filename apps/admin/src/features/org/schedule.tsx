import type { ColumnDef } from "@tanstack/react-table";
import {
  CalendarClock,
  CalendarDays,
  List,
  MoreHorizontal,
  Pencil,
  Plus,
  Trash2,
  Users,
} from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";
import { client, unwrap } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { DAY_LABELS } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { cn } from "@/lib/utils";
import {
  ok,
  useDevices,
  useGroups,
  useLayouts,
  usePlaylists,
  useSchedules,
  useWrite,
  type Group,
  type Schedule,
  byVersion,
  type Versioned,
} from "./queries";

// Monday first, as most venues plan their week. The API numbers days from
// Sunday (0).
const WEEK = [1, 2, 3, 4, 5, 6, 0];
const COLORS = ["bg-chart-1", "bg-chart-2", "bg-chart-3", "bg-chart-4", "bg-chart-5"];

function minutes(hhmm: string): number {
  const [h, m] = hhmm.split(":").map(Number);
  return (h || 0) * 60 + (m || 0);
}

function daysLabel(days: number[]): string {
  const s = [...days].sort();
  if (s.length === 7) return "Every day";
  if (s.join() === "1,2,3,4,5") return "Weekdays";
  if (s.join() === "0,6") return "Weekends";
  return WEEK.filter((d) => days.includes(d))
    .map((d) => DAY_LABELS[d])
    .join(", ");
}

function scheduleTargetLabel(
  s: Schedule,
  playlistName: Map<string, string>,
  layoutName: Map<string, string>,
): string {
  if (s.playlist_id) return playlistName.get(s.playlist_id) ?? s.playlist_id;
  if (s.layout_id) return layoutName.get(s.layout_id) ?? s.layout_id;
  return "";
}

function timeZones(): string[] {
  try {
    return (Intl as unknown as { supportedValuesOf(k: string): string[] }).supportedValuesOf(
      "timeZone",
    );
  } catch {
    return ["UTC"];
  }
}

function Targets({
  label,
  items,
  chosen,
  onChange,
}: {
  label: string;
  items: { id: string; name: string }[];
  chosen: string[];
  onChange: (ids: string[]) => void;
}) {
  return (
    <fieldset className="grid gap-2">
      <legend className="text-sm font-medium">{label}</legend>
      {items.length === 0 ? (
        <p className="text-sm text-muted-foreground">None yet.</p>
      ) : (
        <ul className="grid max-h-36 gap-1 overflow-y-auto rounded-xl border p-2">
          {items.map((it) => (
            <li key={it.id}>
              <Label className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 font-normal hover:bg-muted">
                <Checkbox
                  checked={chosen.includes(it.id)}
                  onCheckedChange={(v) =>
                    onChange(v ? [...chosen, it.id] : chosen.filter((x) => x !== it.id))
                  }
                />
                {it.name}
              </Label>
            </li>
          ))}
        </ul>
      )}
    </fieldset>
  );
}

function ScheduleDialog({
  schedule,
  open,
  onOpenChange,
}: {
  schedule?: Schedule;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const playlists = usePlaylists();
  const devices = useDevices();
  const groups = useGroups();
  const zones = useMemo(() => timeZones(), []);
  const [name, setName] = useState(schedule?.name ?? "");
  const [playlist, setPlaylist] = useState(schedule?.playlist_id ?? "");
  const [days, setDays] = useState<number[]>(schedule?.days ?? [1, 2, 3, 4, 5]);
  const [start, setStart] = useState(schedule?.start ?? "09:00");
  const [end, setEnd] = useState(schedule?.end ?? "17:00");
  const [tz, setTz] = useState(
    schedule?.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC",
  );
  const [deviceIds, setDeviceIds] = useState<string[]>(schedule?.device_ids ?? []);
  const [groupIds, setGroupIds] = useState<string[]>(schedule?.group_ids ?? []);
  const body = {
    name: name.trim(),
    playlist_id: playlist,
    days,
    start,
    end,
    timezone: tz,
    device_ids: deviceIds,
    group_ids: groupIds,
  };
  const save = useWrite(
    () =>
      schedule
        ? unwrap(client.PATCH("/v1/schedules/{id}", { ...byVersion(schedule), body }))
        : unwrap(client.POST("/v1/schedules", { body })),
    [ok.schedules],
    schedule ? "Saved" : "Scheduled",
  );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate(undefined, { onSuccess: () => onOpenChange(false) });
  };
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-xl">
        <form className="grid gap-4" onSubmit={submit}>
          <DialogHeader>
            <DialogTitle>{schedule ? "Edit schedule" : "New schedule"}</DialogTitle>
            <DialogDescription>
              Play a playlist on chosen days and hours, in the venue's time zone.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-2">
              <Label htmlFor="sch-name">Name</Label>
              <Input
                id="sch-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Lunch specials"
                maxLength={200}
                required
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="sch-playlist">Playlist</Label>
              <Select value={playlist} onValueChange={setPlaylist}>
                <SelectTrigger id="sch-playlist" className="w-full">
                  <SelectValue placeholder="Choose a playlist" />
                </SelectTrigger>
                <SelectContent>
                  {playlists.data?.map((p) => (
                    <SelectItem key={p.id} value={p.id}>
                      {p.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <fieldset className="grid gap-2">
            <legend className="text-sm font-medium">Days</legend>
            <ToggleGroup
              type="multiple"
              value={days.map(String)}
              onValueChange={(v) => setDays(v.map(Number))}
              className="flex-wrap"
              aria-label="Days"
            >
              {WEEK.map((d) => (
                <ToggleGroupItem key={d} value={String(d)}>
                  {DAY_LABELS[d]}
                </ToggleGroupItem>
              ))}
            </ToggleGroup>
          </fieldset>
          <div className="grid gap-4 sm:grid-cols-3">
            <div className="grid gap-2">
              <Label htmlFor="sch-start">From</Label>
              <Input
                id="sch-start"
                type="time"
                value={start}
                onChange={(e) => setStart(e.target.value)}
                required
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="sch-end">Until</Label>
              <Input
                id="sch-end"
                type="time"
                value={end}
                onChange={(e) => setEnd(e.target.value)}
                required
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="sch-tz">Time zone</Label>
              <Input
                id="sch-tz"
                list="sch-tz-list"
                value={tz}
                onChange={(e) => setTz(e.target.value)}
              />
              <datalist id="sch-tz-list">
                {zones.map((z) => (
                  <option key={z} value={z} />
                ))}
              </datalist>
            </div>
          </div>
          {minutes(end) <= minutes(start) && (
            <p className="text-xs text-muted-foreground">Runs past midnight into the next day.</p>
          )}
          <div className="grid gap-4 sm:grid-cols-2">
            <Targets
              label="Screens"
              items={(devices.data ?? []).map((d) => ({ id: d.id, name: d.name || d.id }))}
              chosen={deviceIds}
              onChange={setDeviceIds}
            />
            <Targets
              label="Groups"
              items={groups.data ?? []}
              chosen={groupIds}
              onChange={setGroupIds}
            />
          </div>
          <DialogFooter>
            <Button
              type="submit"
              disabled={save.isPending || !playlist || !days.length || !name.trim()}
            >
              {schedule ? "Save" : "Schedule"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function WeekView({
  schedules,
  playlistName,
  layoutName,
  onEdit,
}: {
  schedules: Schedule[];
  playlistName: Map<string, string>;
  layoutName: Map<string, string>;
  onEdit?: (s: Schedule) => void;
}) {
  const hours = Array.from({ length: 13 }, (_, i) => i * 2);
  // Each schedule becomes one block per day it runs; past midnight it
  // continues on the next day.
  const blocks = WEEK.map((day) =>
    schedules.flatMap((s, i) => {
      const a = minutes(s.start);
      const b = minutes(s.end);
      const out: { s: Schedule; i: number; from: number; to: number }[] = [];
      if (s.days.includes(day)) out.push({ s, i, from: a, to: b > a ? b : 1440 });
      const prev = (day + 6) % 7;
      if (b <= a && s.days.includes(prev) && b > 0) out.push({ s, i, from: 0, to: b });
      return out;
    }),
  );
  return (
    <Card className="overflow-x-auto p-0">
      <CardContent className="min-w-[44rem] p-4">
        <div className="grid grid-cols-[3rem_repeat(7,1fr)] gap-x-1">
          <div />
          {WEEK.map((d) => (
            <div key={d} className="pb-2 text-center text-xs font-medium text-muted-foreground">
              {DAY_LABELS[d]}
            </div>
          ))}
          <div className="relative h-[36rem]">
            {hours.map((h) => (
              <span
                key={h}
                className="absolute right-2 -translate-y-1/2 text-[10px] text-muted-foreground tabular-nums"
                style={{ top: `${(h / 24) * 100}%` }}
              >
                {String(h).padStart(2, "0")}:00
              </span>
            ))}
          </div>
          {blocks.map((list, col) => (
            <div key={col} className="relative h-[36rem] rounded-lg border bg-muted/30">
              {hours.slice(1, -1).map((h) => (
                <div
                  key={h}
                  className="absolute inset-x-0 border-t border-dashed border-border/60"
                  style={{ top: `${(h / 24) * 100}%` }}
                />
              ))}
              {list.map(({ s, i, from, to }) => (
                <button
                  key={s.id + from}
                  type="button"
                  disabled={!onEdit}
                  onClick={() => onEdit?.(s)}
                  className={cn(
                    "absolute inset-x-1 overflow-hidden rounded-md px-1.5 py-1 text-left text-[11px] leading-tight text-white shadow-sm",
                    COLORS[i % COLORS.length],
                    !onEdit && "cursor-default",
                  )}
                  style={{
                    top: `${(from / 1440) * 100}%`,
                    height: `${Math.max(((to - from) / 1440) * 100, 2.5)}%`,
                  }}
                  title={`${s.name}: ${s.start}–${s.end}`}
                >
                  <span className="block truncate font-semibold">{s.name}</span>
                  <span className="block truncate opacity-90">
                    {scheduleTargetLabel(s, playlistName, layoutName)}
                  </span>
                </button>
              ))}
            </div>
          ))}
        </div>
      </CardContent>
    </Card>
  );
}

function GroupDialog({
  group,
  open,
  onOpenChange,
}: {
  group?: Group;
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const devices = useDevices();
  const [name, setName] = useState(group?.name ?? "");
  const [ids, setIds] = useState<string[]>(group?.device_ids ?? []);
  const save = useWrite(
    () =>
      group
        ? unwrap(
            client.PATCH("/v1/groups/{id}", {
              ...byVersion(group),
              body: { name: name.trim(), device_ids: ids },
            }),
          )
        : unwrap(client.POST("/v1/groups", { body: { name: name.trim(), device_ids: ids } })),
    [ok.groups],
    group ? "Saved" : "Group created",
  );
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate(undefined, { onSuccess: () => onOpenChange(false) });
          }}
        >
          <DialogHeader>
            <DialogTitle>{group ? "Edit group" : "New group"}</DialogTitle>
            <DialogDescription>Schedule many screens at once.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="group-name">Name</Label>
            <Input
              id="group-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={200}
              required
            />
          </div>
          <Targets
            label="Screens"
            items={(devices.data ?? []).map((d) => ({ id: d.id, name: d.name || d.id }))}
            chosen={ids}
            onChange={setIds}
          />
          <DialogFooter>
            <Button type="submit" disabled={save.isPending || !name.trim()}>
              Save
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function SchedulePage() {
  const { data: me } = useMe();
  const edit = can(me, "editor");
  const schedules = useSchedules();
  const playlists = usePlaylists();
  const layouts = useLayouts();
  const groups = useGroups();
  const [view, setView] = useState<"week" | "list">("week");
  const [editing, setEditing] = useState<Schedule | "new" | null>(null);
  const [deleting, setDeleting] = useState<Schedule | null>(null);
  const [editingGroup, setEditingGroup] = useState<Group | "new" | null>(null);
  const [deletingGroup, setDeletingGroup] = useState<Group | null>(null);
  const playlistName = useMemo(
    () => new Map(playlists.data?.map((p) => [p.id, p.name])),
    [playlists.data],
  );
  const layoutName = useMemo(
    () => new Map(layouts.data?.map((l) => [l.id, l.name])),
    [layouts.data],
  );
  const remove = useWrite(
    (v: Versioned) => unwrap(client.DELETE("/v1/schedules/{id}", byVersion(v))),
    [ok.schedules],
    "Deleted",
  );
  const removeGroup = useWrite(
    (v: Versioned) => unwrap(client.DELETE("/v1/groups/{id}", byVersion(v))),
    [ok.groups],
    "Group deleted",
  );

  const columns = useMemo<ColumnDef<Schedule, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ getValue }) => <span className="font-medium">{getValue<string>()}</span>,
      },
      {
        id: "target",
        header: "Target",
        accessorFn: (s) => scheduleTargetLabel(s, playlistName, layoutName),
      },
      { id: "days", header: "Days", accessorFn: (s) => daysLabel(s.days) },
      {
        id: "hours",
        header: "Hours",
        accessorFn: (s) => `${s.start}–${s.end}`,
        cell: ({ getValue }) => <span className="tabular-nums">{getValue<string>()}</span>,
      },
      {
        accessorKey: "timezone",
        header: "Time zone",
        cell: ({ getValue }) =>
          getValue<string>() || <span className="text-muted-foreground">Screen's own</span>,
      },
      {
        id: "targets",
        header: "Targets",
        accessorFn: (s) => s.device_ids.length + s.group_ids.length,
        cell: ({ row }) =>
          `${row.original.device_ids.length} screens, ${row.original.group_ids.length} groups`,
      },
      ...(edit
        ? [
            {
              id: "actions",
              header: "",
              enableSorting: false,
              cell: ({ row }) => (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Actions for ${row.original.name}`}
                    >
                      <MoreHorizontal />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem onSelect={() => setEditing(row.original)}>
                      <Pencil /> Edit
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      variant="destructive"
                      onSelect={() => setDeleting(row.original)}
                    >
                      <Trash2 /> Delete
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              ),
            } as ColumnDef<Schedule, unknown>,
          ]
        : []),
    ],
    [playlistName, layoutName, edit],
  );

  return (
    <>
      <PageHeader
        title="Schedule"
        description="What plays when: dayparts, promotions, opening hours."
        actions={
          edit && (
            <Button onClick={() => setEditing("new")}>
              <Plus /> New schedule
            </Button>
          )
        }
      />
      <Tabs defaultValue="schedules">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList>
            <TabsTrigger value="schedules">
              <CalendarClock /> Schedules
            </TabsTrigger>
            <TabsTrigger value="groups">
              <Users /> Screen groups
            </TabsTrigger>
          </TabsList>
        </div>
        <TabsContent value="schedules" className="grid gap-4">
          <div className="flex justify-end">
            <ToggleGroup
              type="single"
              value={view}
              onValueChange={(v) => v && setView(v as typeof view)}
              aria-label="View"
            >
              <ToggleGroupItem value="week">
                <CalendarDays /> Week
              </ToggleGroupItem>
              <ToggleGroupItem value="list">
                <List /> List
              </ToggleGroupItem>
            </ToggleGroup>
          </div>
          {schedules.isPending ? (
            <Skeleton className="h-96" />
          ) : !schedules.data?.length ? (
            <EmptyState
              icon={CalendarClock}
              title="Nothing scheduled"
              description="Without a schedule, screens play their assigned playlist all day."
              action={
                edit && (
                  <Button onClick={() => setEditing("new")}>
                    <Plus /> New schedule
                  </Button>
                )
              }
            />
          ) : view === "week" ? (
            <WeekView
              schedules={schedules.data}
              playlistName={playlistName}
              layoutName={layoutName}
              onEdit={edit ? setEditing : undefined}
            />
          ) : (
            <DataTable
              aria-label="Schedules"
              columns={columns}
              data={schedules.data}
              searchPlaceholder="Search schedules"
              exportName="schedules"
            />
          )}
        </TabsContent>
        <TabsContent value="groups" className="grid gap-4">
          {edit && (
            <div>
              <Button variant="outline" onClick={() => setEditingGroup("new")}>
                <Plus /> New group
              </Button>
            </div>
          )}
          {groups.isPending ? (
            <Skeleton className="h-32" />
          ) : !groups.data?.length ? (
            <EmptyState
              icon={Users}
              title="No groups"
              description="Group screens by venue or purpose, then schedule the group."
            />
          ) : (
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {groups.data.map((g) => (
                <li key={g.id} className="flex items-center gap-3 rounded-2xl border bg-card p-4">
                  <div className="min-w-0 flex-1">
                    <div className="truncate font-medium">{g.name}</div>
                    <Badge variant="secondary">{g.device_ids.length} screens</Badge>
                  </div>
                  {edit && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${g.name}`}>
                          <MoreHorizontal />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setEditingGroup(g)}>
                          <Pencil /> Edit
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          variant="destructive"
                          onSelect={() => setDeletingGroup(g)}
                        >
                          <Trash2 /> Delete
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
                </li>
              ))}
            </ul>
          )}
        </TabsContent>
      </Tabs>
      {editing && (
        <ScheduleDialog
          key={editing === "new" ? "new" : editing.id}
          schedule={editing === "new" ? undefined : editing}
          open
          onOpenChange={(o) => !o && setEditing(null)}
        />
      )}
      {editingGroup && (
        <GroupDialog
          key={editingGroup === "new" ? "new" : editingGroup.id}
          group={editingGroup === "new" ? undefined : editingGroup}
          open
          onOpenChange={(o) => !o && setEditingGroup(null)}
        />
      )}
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => {
          if (o) return;
          setDeleting(null);
          remove.reset();
        }}
        error={remove.error}
        title={`Delete ${deleting?.name}?`}
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={() =>
          deleting && remove.mutate(deleting, { onSuccess: () => setDeleting(null) })
        }
      />
      <ConfirmDialog
        open={!!deletingGroup}
        onOpenChange={(o) => {
          if (o) return;
          setDeletingGroup(null);
          removeGroup.reset();
        }}
        error={removeGroup.error}
        title={`Delete group ${deletingGroup?.name}?`}
        description="Its screens aren't affected; schedules stop targeting the group."
        confirmLabel="Delete"
        destructive
        pending={removeGroup.isPending}
        onConfirm={() =>
          deletingGroup &&
          removeGroup.mutate(deletingGroup, { onSuccess: () => setDeletingGroup(null) })
        }
      />
    </>
  );
}
