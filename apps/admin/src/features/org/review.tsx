import type { ColumnDef } from "@tanstack/react-table";
import { Activity, BarChart3, Check, CheckCheck, Inbox, X } from "lucide-react";
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { Bar, BarChart, CartesianGrid, XAxis, YAxis } from "recharts";
import { client, unwrap, type Schemas } from "@/api/client";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { StatCard, StatGroup } from "@/components/stat-card";
import { OnlineBadge, StatusBadge } from "@/components/status-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from "@/components/ui/chart";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { formatDateTime, formatRelative } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import {
  byId,
  ok,
  useActivity,
  useApprovals,
  usePlaysReport,
  useUptimeReport,
  useWrite,
  type Approval,
} from "./queries";

export function ApprovalsPage() {
  const { data: me } = useMe();
  const reviewer = can(me, "publisher");
  const approvals = useApprovals();
  const [tab, setTab] = useState<"pending" | "history">("pending");
  const [deciding, setDeciding] = useState<{ a: Approval; verb: "approve" | "reject" } | null>(
    null,
  );
  const [note, setNote] = useState("");
  const decide = useWrite(
    (v: { id: string; verb: "approve" | "reject"; note: string }) =>
      v.verb === "approve"
        ? unwrap(
            client.POST("/v1/approvals/{id}/approve", {
              ...byId(v.id),
              body: { note: v.note || undefined },
            }),
          )
        : unwrap(
            client.POST("/v1/approvals/{id}/reject", {
              ...byId(v.id),
              body: { note: v.note || undefined },
            }),
          ),
    [ok.approvals, ok.playlists, ok.layouts],
    "Decision recorded",
  );
  const list = (approvals.data ?? []).filter((a) =>
    tab === "pending" ? a.status === "pending" : a.status !== "pending",
  );
  const columns = useMemo<ColumnDef<Approval, unknown>[]>(
    () => [
      {
        id: "resource",
        header: "Request",
        accessorFn: (a) => a.resource_name || a.resource_id,
        cell: ({ row }) => (
          <div className="grid">
            <Link
              to={`/${row.original.resource_type}s/${row.original.resource_id}`}
              className="font-medium hover:underline"
            >
              {row.original.resource_name || row.original.resource_id}
            </Link>
            <span className="text-xs text-muted-foreground capitalize">
              {row.original.resource_type}
            </span>
          </div>
        ),
      },
      { accessorKey: "requester", header: "From" },
      {
        accessorKey: "note",
        header: "Note",
        cell: ({ getValue }) => (
          <span className="block max-w-64 truncate text-muted-foreground">
            {getValue<string>() || "—"}
          </span>
        ),
      },
      {
        accessorKey: "created_at",
        header: "Asked",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground">{formatRelative(getValue<string>())}</span>
        ),
      },
      ...(tab === "history"
        ? [
            {
              accessorKey: "status",
              header: "Decision",
              cell: ({ getValue }) => <StatusBadge status={getValue<string>()} />,
            } as ColumnDef<Approval, unknown>,
            {
              id: "by",
              header: "By",
              accessorFn: (a) => a.reviewer ?? "",
              cell: ({ row }) => (
                <span className="grid">
                  <span>{row.original.reviewer}</span>
                  <span className="text-xs text-muted-foreground">{row.original.review_note}</span>
                </span>
              ),
            } as ColumnDef<Approval, unknown>,
          ]
        : reviewer
          ? [
              {
                id: "actions",
                header: "",
                enableSorting: false,
                cell: ({ row }) =>
                  row.original.requester === me?.email ? (
                    <span className="text-xs text-muted-foreground">
                      Yours: another publisher decides
                    </span>
                  ) : (
                    <div className="flex justify-end gap-2">
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => {
                          setNote("");
                          setDeciding({ a: row.original, verb: "reject" });
                        }}
                      >
                        <X /> Reject
                      </Button>
                      <Button
                        size="sm"
                        onClick={() => {
                          setNote("");
                          setDeciding({ a: row.original, verb: "approve" });
                        }}
                      >
                        <Check /> Approve
                      </Button>
                    </div>
                  ),
              } as ColumnDef<Approval, unknown>,
            ]
          : []),
    ],
    [tab, reviewer, me?.email],
  );
  return (
    <>
      <PageHeader
        title="Approvals"
        description={
          reviewer
            ? "Editors' requests to publish. Approving publishes."
            : "Your requests to publish, and their answers."
        }
      />
      <ToggleGroup
        type="single"
        value={tab}
        onValueChange={(v) => v && setTab(v as typeof tab)}
        aria-label="Which requests"
      >
        <ToggleGroupItem value="pending">
          Waiting{" "}
          <Badge variant="secondary">
            {approvals.data?.filter((a) => a.status === "pending").length ?? 0}
          </Badge>
        </ToggleGroupItem>
        <ToggleGroupItem value="history">Decided</ToggleGroupItem>
      </ToggleGroup>
      <DataTable
        aria-label="Approvals"
        columns={columns}
        data={list}
        loading={approvals.isPending}
        searchPlaceholder="Search requests"
        empty={
          <EmptyState
            icon={tab === "pending" ? CheckCheck : Inbox}
            title={tab === "pending" ? "Nothing waiting" : "No decisions yet"}
          />
        }
      />
      <Dialog open={!!deciding} onOpenChange={(o) => !o && setDeciding(null)}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (deciding)
                decide.mutate(
                  { id: deciding.a.id, verb: deciding.verb, note: note.trim() },
                  { onSuccess: () => setDeciding(null) },
                );
            }}
          >
            <DialogHeader>
              <DialogTitle>
                {deciding?.verb === "approve" ? "Approve and publish?" : "Reject this request?"}
              </DialogTitle>
              <DialogDescription>
                {deciding?.a.resource_name} · from {deciding?.a.requester}
              </DialogDescription>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="decision-note">Note to {deciding?.a.requester} (optional)</Label>
              <Textarea
                id="decision-note"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                maxLength={500}
              />
            </div>
            <DialogFooter>
              <Button
                type="submit"
                variant={deciding?.verb === "reject" ? "destructive" : "default"}
                disabled={decide.isPending}
              >
                {deciding?.verb === "approve" ? "Approve" : "Reject"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

const uptimeConfig = {
  uptime: { label: "Uptime %", color: "var(--chart-1)" },
} satisfies ChartConfig;

export function ReportsPage() {
  const [days, setDays] = useState(7);
  const plays = usePlaysReport(days);
  const uptime = useUptimeReport();
  const s = plays.data?.summary;
  const devices = uptime.data?.devices ?? [];
  const avg = devices.length
    ? Math.round(devices.reduce((n, d) => n + d.uptime_pct, 0) / devices.length)
    : undefined;
  const playColumns = useMemo<ColumnDef<Schemas["PlayEvent"], unknown>[]>(
    () => [
      {
        accessorKey: "played_at",
        header: "Played",
        cell: ({ getValue }) => (
          <span className="tabular-nums">{formatDateTime(getValue<string>())}</span>
        ),
      },
      { id: "device", header: "Screen", accessorFn: (p) => p.device_name || p.device_id },
      {
        accessorKey: "playlist_id",
        header: "Playlist",
        cell: ({ getValue }) => (
          <span className="font-mono text-xs">{getValue<string>() || "—"}</span>
        ),
      },
      {
        accessorKey: "item_id",
        header: "Item",
        cell: ({ getValue }) => (
          <span className="font-mono text-xs">{getValue<string>() || "—"}</span>
        ),
      },
      { accessorKey: "duration_sec", header: "Seconds" },
    ],
    [],
  );
  const uptimeColumns = useMemo<ColumnDef<Schemas["UptimeDevice"], unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Screen",
        cell: ({ getValue }) => <span className="font-medium">{getValue<string>()}</span>,
      },
      {
        accessorKey: "online",
        header: "Now",
        cell: ({ getValue }) => <OnlineBadge online={getValue<boolean>()} />,
      },
      {
        accessorKey: "uptime_pct",
        header: "Uptime",
        cell: ({ getValue }) => <span className="tabular-nums">{getValue<number>()}%</span>,
      },
      {
        accessorKey: "online_hours",
        header: "Hours online",
        cell: ({ row }) => (
          <span className="tabular-nums">
            {row.original.online_hours.toFixed(1)} of {row.original.expected_hours}
          </span>
        ),
      },
    ],
    [],
  );
  return (
    <>
      <PageHeader
        title="Reports"
        description="Proof of play and how reliably your screens stay up."
        actions={
          <ToggleGroup
            type="single"
            value={String(days)}
            onValueChange={(v) => v && setDays(Number(v))}
            aria-label="Period"
          >
            <ToggleGroupItem value="1">Day</ToggleGroupItem>
            <ToggleGroupItem value="7">Week</ToggleGroupItem>
            <ToggleGroupItem value="30">Month</ToggleGroupItem>
          </ToggleGroup>
        }
      />
      <StatGroup className="sm:grid-cols-3">
        <StatCard
          label="Plays recorded"
          icon={BarChart3}
          loading={plays.isPending}
          value={s?.total_plays ?? "—"}
          hint={days === 1 ? "In the last day" : `In the last ${days} days`}
        />
        <StatCard
          label="Screens reporting"
          loading={plays.isPending}
          value={s?.devices ?? "—"}
          hint={s && `${Math.round(s.coverage_pct)}% of your screens`}
        />
        <StatCard
          label="Average uptime"
          loading={uptime.isPending}
          value={avg === undefined ? "—" : `${avg}%`}
          hint={uptime.data && `Last ${uptime.data.window_hours} hours`}
        />
      </StatGroup>
      <Card>
        <CardHeader>
          <CardTitle>Uptime by screen</CardTitle>
          <CardDescription>Share of the last day each screen was connected.</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-6">
          {uptime.isPending ? (
            <Skeleton className="h-64" />
          ) : devices.length === 0 ? (
            <EmptyState title="No screens yet" />
          ) : (
            <>
              <ChartContainer config={uptimeConfig} className="aspect-auto h-64 w-full">
                <BarChart
                  data={devices.map((d) => ({ name: d.name, uptime: d.uptime_pct }))}
                  margin={{ left: -20 }}
                >
                  <CartesianGrid vertical={false} />
                  <XAxis
                    dataKey="name"
                    tickLine={false}
                    axisLine={false}
                    tickMargin={8}
                    minTickGap={16}
                  />
                  <YAxis domain={[0, 100]} tickLine={false} axisLine={false} width={48} />
                  <ChartTooltip
                    cursor={false}
                    content={<ChartTooltipContent valueFormatter={(v) => `${v}%`} />}
                  />
                  <Bar dataKey="uptime" fill="var(--color-uptime)" radius={[6, 6, 0, 0]} />
                </BarChart>
              </ChartContainer>
              <DataTable
                aria-label="Uptime"
                columns={uptimeColumns}
                data={devices}
                exportName="uptime"
              />
            </>
          )}
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>Plays</CardTitle>
          <CardDescription>
            The newest items screens reported playing. Screens send plays in batches, and keep them
            while offline, so the last few minutes fill in shortly.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <DataTable
            aria-label="Plays"
            columns={playColumns}
            data={plays.data?.plays}
            loading={plays.isPending}
            searchPlaceholder="Search plays"
            exportName="proof-of-play"
            empty={
              <EmptyState
                icon={BarChart3}
                title="No plays in this period"
                description="A screen reports each item it shows once it has something assigned to play."
              />
            }
          />
        </CardContent>
      </Card>
    </>
  );
}

export function ActivityPage() {
  const activity = useActivity();
  const columns = useMemo<ColumnDef<Schemas["ActivityEvent"], unknown>[]>(
    () => [
      {
        accessorKey: "at",
        header: "When",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground tabular-nums">
            {formatDateTime(getValue<string>())}
          </span>
        ),
      },
      { accessorKey: "actor", header: "Who" },
      {
        accessorKey: "action",
        header: "What",
        cell: ({ getValue }) => <Badge variant="secondary">{getValue<string>()}</Badge>,
      },
      { accessorKey: "target", header: "On" },
      {
        accessorKey: "detail",
        header: "Detail",
        cell: ({ getValue }) => (
          <span className="block max-w-96 truncate text-muted-foreground">
            {getValue<string>()}
          </span>
        ),
      },
    ],
    [],
  );
  return (
    <>
      <PageHeader title="Activity" description="Content changes across the organization." />
      <DataTable
        aria-label="Activity"
        columns={columns}
        data={activity.data}
        loading={activity.isPending}
        searchPlaceholder="Search activity"
        exportName="activity"
        empty={<EmptyState icon={Activity} title="No activity yet" />}
      />
    </>
  );
}
