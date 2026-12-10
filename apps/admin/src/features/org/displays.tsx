import type { ColumnDef } from "@tanstack/react-table";
import {
  Check,
  ChevronRight,
  LayoutGrid,
  List,
  ListVideo,
  Monitor,
  MonitorPlay,
  Plus,
  RotateCw,
  UserPlus,
  Wifi,
  WifiOff,
  X,
} from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";
import { Link, Navigate, useNavigate, useSearchParams } from "react-router-dom";
import { client, unwrap } from "@/api/client";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { percentChange, StatCard, StatGroup } from "@/components/stat-card";
import { OnlineBadge } from "@/components/status-badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { formatPairingCode, formatRelative, formatShare } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useQueryFlag } from "@/lib/use-query-flag";
import { cn } from "@/lib/utils";
import {
  ok,
  useDevices,
  useFleetReport,
  useInvites,
  useMembers,
  usePlaylists,
  useWrite,
  type Device,
} from "./queries";
import { DeviceScreenPreview } from "./device-screen-preview";
import { useWorkspace } from "./workspace";

const DISMISSED = "nexiq_onboarding_dismissed";

/**
 * Adds a screen by the code it shows, or, given `claimToken` (from the claim
 * link in the screen's QR code), by that link with no code to type.
 */
export function ClaimDialog({
  open,
  onOpenChange,
  claimToken,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  claimToken?: string;
}) {
  const navigate = useNavigate();
  const { workspaceId } = useWorkspace();
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const claim = useWrite(
    () =>
      unwrap(
        client.POST("/v1/devices/claim", {
          body: {
            ...(claimToken ? { claim_token: claimToken } : { pairing_code: code }),
            name: name.trim() || undefined,
            workspace_id: workspaceId || undefined,
          },
        }),
      ),
    [ok.devicesAll, ok.fleet(7)],
    "Screen claimed",
  );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    setError("");
    claim.mutate(undefined, {
      onSuccess: (d) => {
        onOpenChange(false);
        setCode("");
        setName("");
        navigate(`/screens/${d.id}`);
      },
      onError: (err) => setError(err.message),
    });
  };
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form className="grid gap-4" onSubmit={submit}>
          <DialogHeader>
            <DialogTitle>Add a screen</DialogTitle>
            <DialogDescription>
              {claimToken
                ? "You scanned the code on a screen. Name it, and it joins this organization."
                : "Enter the code the screen shows once it is online, such as 7KQ4-M2XP. A screen shows a new code every 15 minutes."}
            </DialogDescription>
          </DialogHeader>
          {!claimToken && (
            <div className="grid gap-2">
              <Label htmlFor="pairing-code">Pairing code</Label>
              <Input
                id="pairing-code"
                value={code}
                onChange={(e) => setCode(formatPairingCode(e.target.value))}
                className="h-12 text-center font-mono text-2xl tracking-[0.3em] uppercase"
                autoComplete="off"
                autoCapitalize="characters"
                spellCheck={false}
                placeholder="XXXX-XXXX"
                required
              />
            </div>
          )}
          <div className="grid gap-2">
            <Label htmlFor="screen-name">Name (optional)</Label>
            <Input
              id="screen-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Front counter"
              maxLength={120}
            />
          </div>
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button type="submit" disabled={claim.isPending || (!claimToken && code.length !== 9)}>
              Add screen
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function Onboarding({ devices, onClaim }: { devices: Device[]; onClaim: () => void }) {
  const { data: me } = useMe();
  const admin = can(me, "admin");
  const playlists = usePlaylists();
  const members = useMembers(admin);
  const invites = useInvites(admin);
  const [dismissed, setDismissed] = useState(() => {
    try {
      return localStorage.getItem(DISMISSED) === "1";
    } catch {
      return false;
    }
  });
  const steps = [
    ...(admin
      ? [
          {
            done: (members.data?.length ?? 0) > 1 || (invites.data?.length ?? 0) > 0,
            label: "Invite a teammate",
            hint: "Share the work of running your screens.",
            icon: UserPlus,
            to: "/team",
          },
        ]
      : []),
    {
      done: devices.length > 0,
      label: "Add your first screen",
      hint: "Plug in a NEXIQ player and enter the code it shows.",
      icon: Monitor,
      action: onClaim,
    },
    {
      done: (playlists.data?.length ?? 0) > 0,
      label: "Create a playlist",
      hint: "Choose what plays, and in what order.",
      icon: ListVideo,
      to: "/playlists",
    },
    {
      done: devices.some((d) => d.playlist_id || d.layout_id),
      label: "Put it on a screen",
      hint: "Send the playlist to a screen to start it.",
      icon: MonitorPlay,
      to: devices[0] ? `/screens/${devices[0].id}` : "/",
    },
  ];
  const done = steps.filter((s) => s.done).length;
  if (dismissed || done === steps.length || playlists.isPending) return null;
  const next = steps.findIndex((s) => !s.done);
  const left = steps.length - done;
  return (
    <Card className="gap-0 overflow-hidden py-0">
      <div className="flex items-center gap-4 px-5 py-4">
        <ProgressRing done={done} total={steps.length} />
        <div className="min-w-0 flex-1">
          <h2 className="text-heading">Get your screens playing</h2>
          <p className="text-sm text-muted-foreground">
            {left === 1 ? "One step left" : `${left} steps left`}
          </p>
        </div>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Hide the checklist"
          onClick={() => {
            try {
              localStorage.setItem(DISMISSED, "1");
            } catch {
              // Hidden for this visit.
            }
            setDismissed(true);
          }}
        >
          <X />
        </Button>
      </div>
      <ol className="grid gap-px border-t bg-border sm:grid-cols-2">
        {steps.map((s, i) => {
          const upNext = i === next;
          const body = (
            <>
              <span
                className={cn(
                  "flex size-9 shrink-0 items-center justify-center rounded-xl",
                  s.done
                    ? "bg-success/15 text-success"
                    : upNext
                      ? "bg-primary/12 text-primary"
                      : "bg-muted text-muted-foreground",
                )}
              >
                {s.done ? <Check className="size-4.5" /> : <s.icon className="size-4.5" />}
              </span>
              <span className="grid min-w-0 flex-1 gap-0.5">
                {upNext && <span className="text-caption font-medium text-primary">Up next</span>}
                <span className={cn("text-sm font-medium", s.done && "text-muted-foreground")}>
                  {s.label}
                </span>
                <span className="truncate text-xs text-muted-foreground">
                  {s.done ? "Done" : s.hint}
                </span>
              </span>
              {!s.done && <ChevronRight className="size-4 shrink-0 text-muted-foreground/60" />}
            </>
          );
          const cls = cn(
            "flex h-full w-full items-center gap-3 bg-card px-5 py-3.5 text-left",
            !s.done &&
              "transition-colors duration-(--quick) ease-quick hover:bg-muted/40 active:bg-muted active:duration-0",
          );
          return (
            // An odd last row spans both columns rather than leave a hole.
            <li key={s.label} className="sm:last:odd:col-span-2">
              {s.done ? (
                <div className={cls}>{body}</div>
              ) : s.to ? (
                <Link to={s.to} className={cls}>
                  {body}
                </Link>
              ) : (
                <button type="button" onClick={s.action} className={cls}>
                  {body}
                </button>
              )}
            </li>
          );
        })}
      </ol>
    </Card>
  );
}

/** How far along: a ring that fills on a spring, with the count inside. */
function ProgressRing({ done, total }: { done: number; total: number }) {
  const r = 19;
  const c = 2 * Math.PI * r;
  return (
    <div
      className="relative size-12 shrink-0"
      role="img"
      aria-label={`Setup progress: ${done} of ${total} done`}
    >
      <svg viewBox="0 0 48 48" className="size-12 -rotate-90">
        <circle cx="24" cy="24" r={r} fill="none" strokeWidth="4" className="stroke-muted" />
        <circle
          cx="24"
          cy="24"
          r={r}
          fill="none"
          strokeWidth="4"
          strokeLinecap="round"
          strokeDasharray={c}
          strokeDashoffset={c * (1 - done / total)}
          className="stroke-primary transition-[stroke-dashoffset] duration-(--spring) ease-spring"
        />
      </svg>
      <span className="absolute inset-0 flex items-center justify-center text-xs font-semibold tabular-nums">
        {done}/{total}
      </span>
    </div>
  );
}

function ScreenCard({ device, playlist }: { device: Device; playlist?: string }) {
  return (
    <Link
      to={`/screens/${device.id}`}
      className="group flex flex-col gap-3 rounded-2xl border bg-card p-4 transition-all hover:-translate-y-0.5 hover:shadow-md focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none sm:p-5"
    >
      <DeviceScreenPreview device={device} />
      <div className="flex items-start justify-between gap-2">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary">
          <Monitor className="size-5" aria-hidden="true" />
        </div>
        <OnlineBadge online={device.online} />
      </div>
      <div className="min-w-0">
        <div className="truncate font-medium">{device.name || device.id}</div>
        <div className="truncate text-sm text-muted-foreground">
          {device.layout_id
            ? "Showing a layout"
            : playlist
              ? `Playing ${playlist}`
              : "Nothing assigned"}
        </div>
      </div>
      <div className="mt-auto flex items-center justify-between text-xs text-muted-foreground">
        <span>{device.model}</span>
        <span>{device.online ? "Now" : formatRelative(device.last_seen)}</span>
      </div>
    </Link>
  );
}

export function DisplaysPage() {
  const { data: me } = useMe();
  const navigate = useNavigate();
  const { workspaceId } = useWorkspace();
  const devices = useDevices(workspaceId);
  const playlists = usePlaylists();
  const fleet = useFleetReport(7);
  const [view, setView] = useState<"grid" | "table">("grid");
  const [claiming, setClaiming] = useQueryFlag("claim");
  // A claim link (…/claim?c=) lands here as ?claim=1&c=…
  const [params, setParams] = useSearchParams();
  const claimToken = params.get("c") ?? undefined;
  const [filter, setFilter] = useState<"all" | "online" | "offline">("all");
  const playlistName = useMemo(
    () => new Map(playlists.data?.map((p) => [p.id, p.name])),
    [playlists.data],
  );
  const list = devices.data ?? [];
  const shown = list.filter((d) => filter === "all" || (filter === "online") === d.online);
  const online = list.filter((d) => d.online).length;
  const weekAgo = fleet.data?.history[0];
  const canClaim = can(me, "admin");
  const offlineBefore = weekAgo ? weekAgo.claimed - weekAgo.online : undefined;
  const offlineChange = percentChange(offlineBefore, list.length - online);
  // Fewer offline screens is the good direction.
  const offlineTrend = offlineChange && { ...offlineChange, invert: true };

  const columns = useMemo<ColumnDef<Device, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ row }) => (
          <span className="font-medium">{row.original.name || row.original.id}</span>
        ),
      },
      {
        accessorKey: "online",
        header: "Connection",
        cell: ({ getValue }) => <OnlineBadge online={getValue<boolean>()} />,
      },
      {
        id: "content",
        header: "Content",
        accessorFn: (d) =>
          d.layout_id
            ? "Layout"
            : d.playlist_id
              ? (playlistName.get(d.playlist_id) ?? "Playlist")
              : "",
        cell: ({ getValue }) =>
          getValue<string>() || <span className="text-muted-foreground">Nothing</span>,
      },
      { accessorKey: "model", header: "Model" },
      {
        accessorKey: "tags",
        header: "Tags",
        accessorFn: (d) => d.tags.join(", "),
        cell: ({ row }) => (
          <div className="flex flex-wrap gap-1">
            {row.original.tags.map((t) => (
              <Badge key={t} variant="secondary">
                {t}
              </Badge>
            ))}
          </div>
        ),
      },
      {
        accessorKey: "last_seen",
        header: "Last seen",
        cell: ({ row }) => (
          <span className="text-muted-foreground">
            {row.original.online ? "Now" : formatRelative(row.original.last_seen)}
          </span>
        ),
      },
    ],
    [playlistName],
  );

  return (
    <>
      <PageHeader
        title="Screens"
        description="Every display in your venues, live."
        actions={
          <>
            <Button
              variant="outline"
              size="icon"
              aria-label="Refresh"
              onClick={() => void devices.refetch()}
            >
              <RotateCw className={cn(devices.isFetching && "animate-spin")} />
            </Button>
            {canClaim && (
              <Button onClick={() => setClaiming(true)}>
                <Plus /> Add screen
              </Button>
            )}
          </>
        }
      />

      {devices.data && <Onboarding devices={list} onClaim={() => setClaiming(true)} />}

      <StatGroup className="sm:grid-cols-3">
        <StatCard
          label="Screens"
          icon={Monitor}
          loading={devices.isPending}
          value={list.length}
          trend={percentChange(weekAgo?.claimed, list.length)}
          hint="Change over 7 days"
        />
        <StatCard
          label="Online"
          icon={Wifi}
          tone="success"
          loading={devices.isPending}
          value={formatShare(online, list.length)}
          hint={`${online} of ${list.length} connected`}
        />
        <StatCard
          label="Offline"
          icon={WifiOff}
          tone={list.length - online > 0 ? "warning" : "default"}
          loading={devices.isPending}
          value={list.length - online}
          trend={offlineTrend}
          hint="Check power and network"
        />
      </StatGroup>

      <div className="flex flex-wrap items-center justify-between gap-2">
        <ToggleGroup
          type="single"
          value={filter}
          onValueChange={(v) => v && setFilter(v as typeof filter)}
          aria-label="Connection"
        >
          <ToggleGroupItem value="all">All</ToggleGroupItem>
          <ToggleGroupItem value="online">Online</ToggleGroupItem>
          <ToggleGroupItem value="offline">Offline</ToggleGroupItem>
        </ToggleGroup>
        <ToggleGroup
          type="single"
          value={view}
          onValueChange={(v) => v && setView(v as typeof view)}
          aria-label="View"
        >
          <ToggleGroupItem value="grid" aria-label="Grid">
            <LayoutGrid />
          </ToggleGroupItem>
          <ToggleGroupItem value="table" aria-label="Table">
            <List />
          </ToggleGroupItem>
        </ToggleGroup>
      </div>

      {devices.isPending ? (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-44 rounded-2xl" />
          ))}
        </div>
      ) : list.length === 0 ? (
        <EmptyState
          icon={Monitor}
          title="No screens yet"
          description="Plug in a NEXIQ player, connect it to Wi-Fi, and enter the code it shows."
          action={
            canClaim && (
              <Button onClick={() => setClaiming(true)}>
                <Plus /> Add screen
              </Button>
            )
          }
        />
      ) : view === "grid" ? (
        shown.length ? (
          <ul
            className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-4"
            aria-label="Screens"
          >
            {shown.map((d) => (
              <li key={d.id}>
                <ScreenCard
                  device={d}
                  playlist={d.playlist_id ? playlistName.get(d.playlist_id) : undefined}
                />
              </li>
            ))}
          </ul>
        ) : (
          <EmptyState title={`No ${filter} screens`} />
        )
      ) : (
        <DataTable
          aria-label="Screens"
          columns={columns}
          data={shown}
          searchPlaceholder="Search screens"
          exportName="screens"
          onRowClick={(d) => navigate(`/screens/${d.id}`)}
          getRowId={(d) => d.id}
        />
      )}
      <ClaimDialog
        open={claiming || !!claimToken}
        claimToken={claimToken}
        onOpenChange={(o) => {
          if (o || !claimToken) {
            setClaiming(o);
            return;
          }
          setParams(
            (p) => {
              p.delete("claim");
              p.delete("c");
              return p;
            },
            { replace: true },
          );
        }}
      />
    </>
  );
}

/** /claim?c=… (a screen's QR code, via app.): the screens page, adding it. */
export function ClaimLink() {
  const [params] = useSearchParams();
  const token = params.get("c");
  return <Navigate to={token ? `/?claim=1&c=${encodeURIComponent(token)}` : "/?claim=1"} replace />;
}
