import { Locate, Monitor, Power, RefreshCw, RotateCw, ShieldAlert, Trash2 } from "lucide-react";
import { useState, type FormEvent, type ReactNode } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { ApiError, client, unwrap } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { NotFound } from "@/components/errors";
import { PageHeader } from "@/components/page-header";
import { OnlineBadge, StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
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
import {
  formatDateTime,
  formatRelative,
  formatStorage,
  formatUptime,
  formatWifi,
} from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import {
  byId,
  ok,
  useDevice,
  useDeviceCommands,
  useGroups,
  useLayouts,
  usePlaylists,
  useWorkspaces,
  useWrite,
  type Device,
} from "./queries";
import { ScreenUpdates } from "./updates";
import { ScreenHome } from "./screen-home";

const NONE = "__none__";
const outputKeys = { up: "Up", down: "Down", left: "Left", right: "Right", ok: "OK", back: "Back" };
type OutputKey = keyof typeof outputKeys;

/** What a screen reports, from the v1 status and metrics messages, with the
 *  old flat keys as a fallback. */
function health(t: Record<string, unknown>) {
  const obj = (v: unknown) => (v && typeof v === "object" ? (v as Record<string, unknown>) : {});
  const status = obj(t.status);
  const metrics = obj(t.metrics);
  const net = obj(status.net);
  const storage = obj(status.storage);
  const reportedOutputs = obj(status.display).outputs;
  const outputs = Array.isArray(reportedOutputs)
    ? reportedOutputs.flatMap((value: unknown) => {
        const output = obj(value);
        return typeof output.port === "string" && /^HDMI-A-[1-9][0-9]*$/.test(output.port)
          ? [
              {
                port: output.port,
                connected: output.connected === true,
                primary: output.primary === true,
                worker:
                  output.worker === "starting" ||
                  output.worker === "presenting" ||
                  output.worker === "restarting"
                    ? output.worker
                    : undefined,
                mode:
                  output.connected === true && typeof output.active_mode === "string"
                    ? output.active_mode
                    : "",
              },
            ]
          : [];
      })
    : [];
  const num = (...vs: unknown[]) => vs.find((v): v is number => typeof v === "number");
  return {
    uptime: num(metrics.uptime_s, t.uptime_sec),
    freeMB: num(storage.free_mb, t.storage_free_mb),
    wifi: typeof net.ssid === "string" && net.ssid ? net.ssid : undefined,
    rssi: num(t.wifi_rssi),
    address: (net.ip ?? t.lan_ip) as string | undefined,
    cpu: num(metrics.cpu_pct),
    temp: num(metrics.temp_c),
    outputs,
  };
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid gap-1 rounded-xl bg-muted/40 p-3">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-sm font-medium tabular-nums">{children}</dd>
    </div>
  );
}

function Picker({
  id,
  label,
  value,
  onChange,
  options,
  none,
  disabled,
  hint,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string }[];
  none: string;
  disabled?: boolean;
  hint?: string;
}) {
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{label}</Label>
      <Select
        value={value || NONE}
        onValueChange={(v) => onChange(v === NONE ? "" : v)}
        disabled={disabled}
      >
        <SelectTrigger id={id} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={NONE}>{none}</SelectItem>
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );
}

function Configuration({ device }: { device: Device }) {
  const { data: me } = useMe();
  const editable = can(me, "publisher");
  const playlists = usePlaylists();
  const layouts = useLayouts();
  const groups = useGroups();
  const workspaces = useWorkspaces();
  const [name, setName] = useState(device.name);
  const [playlist, setPlaylist] = useState(device.playlist_id ?? "");
  const [layout, setLayout] = useState(device.layout_id ?? "");
  const [group, setGroup] = useState(device.group_id ?? "");
  const [workspace, setWorkspace] = useState(device.workspace_id ?? "");
  const [tags, setTags] = useState(device.tags.join(", "));
  const save = useWrite(
    () =>
      unwrap(
        client.PATCH("/v1/devices/{id}", {
          ...byId(device.id),
          body: {
            name: name.trim(),
            playlist_id: playlist || null,
            layout_id: layout || null,
            group_id: group || null,
            workspace_id: workspace || null,
            tags: tags
              .split(",")
              .map((t) => t.trim())
              .filter(Boolean),
          },
        }),
      ),
    [ok.device(device.id), ok.devicesAll],
    "Saved; the screen updates within seconds",
  );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate(undefined);
  };
  return (
    <Card>
      <CardHeader>
        <CardTitle>What it shows</CardTitle>
        <CardDescription>A layout takes precedence over a playlist.</CardDescription>
      </CardHeader>
      <CardContent>
        <form className="grid gap-4 sm:grid-cols-2" onSubmit={submit}>
          <div className="grid gap-2 sm:col-span-2">
            <Label htmlFor="screen-name">Name</Label>
            <Input
              id="screen-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              disabled={!editable}
              maxLength={120}
              required
            />
          </div>
          <Picker
            id="screen-playlist"
            label="Playlist"
            value={playlist}
            onChange={setPlaylist}
            none="No playlist"
            disabled={!editable}
            options={(playlists.data ?? []).map((p) => ({
              value: p.id,
              label: p.status === "draft" ? `${p.name} (draft)` : p.name,
            }))}
          />
          <Picker
            id="screen-layout"
            label="Layout"
            value={layout}
            onChange={setLayout}
            none="No layout"
            disabled={!editable}
            options={(layouts.data ?? [])
              .filter((l) => !l.is_template)
              .map((l) => ({ value: l.id, label: l.name }))}
          />
          <Picker
            id="screen-group"
            label="Group"
            value={group}
            onChange={setGroup}
            none="No group"
            disabled={!editable}
            options={(groups.data ?? []).map((g) => ({ value: g.id, label: g.name }))}
          />
          <Picker
            id="screen-workspace"
            label="Workspace"
            value={workspace}
            onChange={setWorkspace}
            none="No workspace"
            disabled={!editable}
            options={(workspaces.data ?? []).map((w) => ({ value: w.id, label: w.name }))}
          />
          <div className="grid gap-2 sm:col-span-2">
            <Label htmlFor="screen-tags">Tags</Label>
            <Input
              id="screen-tags"
              value={tags}
              onChange={(e) => setTags(e.target.value)}
              placeholder="lobby, menu-board"
              disabled={!editable}
            />
            <p className="text-xs text-muted-foreground">Separate with commas.</p>
          </div>
          {editable && (
            <div className="sm:col-span-2">
              <Button type="submit" disabled={save.isPending}>
                Save
              </Button>
            </div>
          )}
        </form>
      </CardContent>
    </Card>
  );
}

function ScreenOutputs({
  device,
  outputs,
  reload,
}: {
  device: Device;
  outputs: ReturnType<typeof health>["outputs"];
  reload: () => void;
}) {
  const playlists = usePlaylists();
  const layouts = useLayouts();
  const assignments = device.output_assignments ?? {};
  const ports = [...new Set([...outputs.map(({ port }) => port), ...Object.keys(assignments)])];
  const options = [
    { value: "none", label: "No content" },
    ...(playlists.data ?? [])
      .filter((item) => item.status === "published")
      .map((item) => ({ value: `playlist:${item.id}`, label: `Playlist · ${item.name}` })),
    ...(layouts.data ?? [])
      .filter((item) => item.status === "published" && !item.is_template)
      .map((item) => ({ value: `layout:${item.id}`, label: `Layout · ${item.name}` })),
  ];
  const save = useWrite(
    ({ port, value }: { port: string; value: string }) => {
      const next = { ...assignments };
      if (!value) delete next[port];
      else if (value === "none") next[port] = { kind: "none" };
      else {
        const [kind, ref] = value.split(":");
        if ((kind === "layout" || kind === "playlist") && ref) next[port] = { kind, ref };
      }
      return unwrap(
        client.PATCH("/v1/devices/{id}", {
          params: {
            ...byId(device.id).params,
            header: { "If-Match": `"${device.output_assignments_version ?? 0}"` },
          },
          body: { output_assignments: next },
        }),
      );
    },
    [ok.device(device.id), ok.devicesAll],
    "HDMI assignment saved",
  );
  if (ports.length === 0) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>HDMI assignments</CardTitle>
        <CardDescription>
          Assign an output its own program. Use the device default to restore its usual playback.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {ports.map((port) => {
          const assignment = assignments[port];
          const value = assignment?.ref
            ? `${assignment.kind}:${assignment.ref}`
            : (assignment?.kind ?? "");
          const current = outputs.find((output) => output.port === port);
          return (
            <Picker
              key={port}
              id={`assign-${port}`}
              label={port}
              value={value}
              none="Use device default"
              disabled={save.isPending || playlists.isPending || layouts.isPending}
              hint={current?.mode || (current?.connected ? "Connected" : "Disconnected")}
              options={
                value && !options.some((option) => option.value === value)
                  ? [...options, { value, label: "Previously assigned content" }]
                  : options
              }
              onChange={(next) =>
                save.mutate(
                  { port, value: next },
                  {
                    onError: (error) => {
                      if (error instanceof ApiError && error.status === 412) reload();
                    },
                  },
                )
              }
            />
          );
        })}
      </CardContent>
    </Card>
  );
}

export function ScreenDetailPage() {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const { data: me } = useMe();
  const device = useDevice(id);
  const [confirm, setConfirm] = useState<"reboot" | "display_off" | "remove" | null>(null);
  // Commands wait for an offline screen (for five minutes), so they are
  // offered whether or not it is connected now.
  const command = useWrite(
    (c: "reboot" | "display_off" | "refresh" | "identify") =>
      unwrap(
        client.POST("/v1/devices/{id}/commands", {
          ...byId(id),
          body:
            c === "display_off"
              ? { name: "display_power", args: { on: false } }
              : c === "identify"
                ? { name: "identify", args: { seconds: 30 } }
                : { name: c },
        }),
      ),
    [ok.device(id), ok.commands(id)],
    "Sent to the screen",
  );
  const remove = useWrite(
    () => unwrap(client.DELETE("/v1/devices/{id}", byId(id))),
    [ok.devicesAll],
    "Screen removed",
  );
  const identifyOutput = useWrite(
    (output: string) =>
      unwrap(
        client.POST("/v1/devices/{id}/commands", {
          ...byId(id),
          body: { name: "identify", args: { seconds: 10, output } },
        }),
      ),
    [ok.commands(id)],
    "Identify requested",
  );
  const keyOutput = useWrite(
    ({ output, key }: { output: string; key: OutputKey }) =>
      unwrap(
        client.POST("/v1/devices/{id}/commands", {
          ...byId(id),
          body: { name: "key", args: { output, key } },
        }),
      ),
    [ok.commands(id)],
  );
  const clearClone = useWrite(
    () => unwrap(client.DELETE("/v1/devices/{id}/clone-suspicion", byId(id))),
    [ok.device(id)],
    "Marked as checked",
  );

  if (device.isPending) return <Skeleton className="h-96" />;
  if (device.error instanceof ApiError && device.error.status === 404) return <NotFound />;
  const d = device.data;
  if (!d) return null;
  const t = (d.telemetry ?? {}) as Record<string, unknown>;
  const h = health(t);
  const versions = (d.versions ?? {}) as Record<string, unknown>;
  const operate = can(me, "publisher");

  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-3">
            {d.name || d.id}
            <OnlineBadge online={d.online} />
            {d.clone_suspected_at && <StatusBadge status="failed" label="Possible clone" />}
          </span>
        }
        description={`${d.model} · ${d.online ? "connected now" : `last seen ${formatRelative(d.last_seen)}`}`}
        actions={
          operate && (
            <>
              <Button
                variant="outline"
                onClick={() => command.mutate("refresh")}
                disabled={command.isPending}
              >
                <RefreshCw /> Refresh content
              </Button>
              <Button
                variant="outline"
                onClick={() => command.mutate("identify")}
                disabled={command.isPending}
              >
                <Locate /> Identify
              </Button>
              <Button variant="outline" onClick={() => setConfirm("reboot")}>
                <RotateCw /> Reboot
              </Button>
              <Button
                variant="outline"
                size="icon"
                aria-label="Turn the display off"
                onClick={() => setConfirm("display_off")}
              >
                <Power />
              </Button>
              {can(me, "admin") && (
                <Button
                  variant="outline"
                  size="icon"
                  aria-label="Remove screen"
                  onClick={() => setConfirm("remove")}
                >
                  <Trash2 />
                </Button>
              )}
            </>
          )
        }
      />
      {d.clone_suspected_at && (
        <Alert variant="destructive">
          <ShieldAlert />
          <AlertTitle>Two units may share this screen&apos;s identity</AlertTitle>
          <AlertDescription>
            Since {formatDateTime(d.clone_suspected_at)}, more than one unit has connected with this
            screen&apos;s key, taking turns. That happens when its SD card is copied. Check the
            screens at this venue, remove the copy, then mark it checked.
            {can(me, "admin") && (
              <Button
                className="mt-2 w-fit"
                variant="outline"
                size="sm"
                disabled={clearClone.isPending}
                onClick={() => clearClone.mutate(undefined)}
              >
                Mark as checked
              </Button>
            )}
          </AlertDescription>
        </Alert>
      )}
      <div className="grid gap-6 lg:grid-cols-[2fr_1fr]">
        <div className="grid content-start gap-6">
          <Configuration key={d.id + (d.name ?? "")} device={d} />
          {can(me, "admin") && d.capabilities.includes("outputs.independent") && (
            <ScreenOutputs device={d} outputs={h.outputs} reload={() => void device.refetch()} />
          )}
          {can(me, "admin") && d.home_preferences_version !== undefined && (
            <ScreenHome
              key={`${d.id}:${d.home_preferences_version}`}
              device={d}
              reload={() => void device.refetch()}
            />
          )}
          <CommandHistory id={d.id} />
        </div>
        <div className="grid content-start gap-6">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2">
                <Monitor className="size-4" /> Health
              </CardTitle>
            </CardHeader>
            <CardContent>
              {Object.keys(t).length === 0 ? (
                <p className="text-sm text-muted-foreground">Nothing reported yet.</p>
              ) : (
                <dl className="grid grid-cols-2 gap-2">
                  <Fact label="Uptime">{formatUptime(h.uptime)}</Fact>
                  <Fact label="Storage">{formatStorage(h.freeMB)}</Fact>
                  <Fact label="Wi-Fi">{h.wifi ?? formatWifi(h.rssi)}</Fact>
                  <Fact label="Address">{h.address || "—"}</Fact>
                  {h.cpu !== undefined && <Fact label="CPU">{Math.round(h.cpu)}%</Fact>}
                  {h.temp !== undefined && <Fact label="Temperature">{Math.round(h.temp)} °C</Fact>}
                </dl>
              )}
            </CardContent>
          </Card>
          <ScreenUpdates id={d.id} />
          <Card>
            <CardHeader>
              <CardTitle>Details</CardTitle>
            </CardHeader>
            <CardContent>
              <dl className="grid gap-3 text-sm">
                <div className="flex justify-between gap-2">
                  <dt className="text-muted-foreground">Serial</dt>
                  <dd className="font-mono text-xs">{d.serial || "—"}</dd>
                </div>
                <div className="flex justify-between gap-2">
                  <dt className="text-muted-foreground">Hardware</dt>
                  <dd>{d.board || "—"}</dd>
                </div>
                {h.outputs
                  .filter(({ mode }) => mode)
                  .map(({ port, mode, primary, worker }) => (
                    <div key={port} className="flex flex-wrap items-center justify-between gap-2">
                      <dt className="text-muted-foreground">{port}</dt>
                      <dd className="flex flex-wrap items-center gap-2">
                        {mode}
                        {worker === "restarting" && (
                          <Badge variant="outline">Restarting content</Badge>
                        )}
                        {operate && d.capabilities.includes("identify.output") && (
                          <Button
                            size="sm"
                            variant="outline"
                            aria-label={`Identify ${port}`}
                            disabled={!d.online || identifyOutput.isPending}
                            onClick={() => identifyOutput.mutate(port)}
                          >
                            <Locate /> Identify
                          </Button>
                        )}
                      </dd>
                      {operate &&
                        d.online &&
                        !primary &&
                        worker === "presenting" &&
                        d.capabilities.includes("outputs.independent") &&
                        d.output_assignments?.[port] && (
                          <details className="w-full">
                            <summary className="cursor-pointer">Remote for {port}</summary>
                            <div className="flex flex-wrap gap-1 pt-2">
                              {(Object.keys(outputKeys) as OutputKey[]).map((key) => (
                                <Button
                                  key={key}
                                  size="sm"
                                  variant="outline"
                                  disabled={keyOutput.isPending}
                                  onClick={() => keyOutput.mutate({ output: port, key })}
                                >
                                  {outputKeys[key]}
                                </Button>
                              ))}
                            </div>
                          </details>
                        )}
                    </div>
                  ))}
                <div className="flex justify-between gap-2">
                  <dt className="text-muted-foreground">Software</dt>
                  <dd>
                    {[
                      versions.os && `OS ${String(versions.os)}`,
                      versions.daemon && `nexiqd ${String(versions.daemon)}`,
                    ]
                      .filter(Boolean)
                      .join(" · ") || String(t.daemon_version ?? "—")}
                  </dd>
                </div>
                <div className="flex items-center justify-between gap-2">
                  <dt className="text-muted-foreground">Content</dt>
                  <dd className="flex items-center gap-2">
                    {d.manifest_version === 0 ? (
                      "—"
                    ) : d.applied_manifest_version === d.manifest_version && d.manifest_status ? (
                      <StatusBadge status={d.manifest_status} />
                    ) : (
                      <StatusBadge status="sent" label="Updating" />
                    )}
                  </dd>
                </div>
                <div className="flex justify-between gap-2">
                  <dt className="text-muted-foreground">Added</dt>
                  <dd>{formatDateTime(d.created_at)}</dd>
                </div>
                <div className="flex flex-wrap justify-between gap-2">
                  <dt className="text-muted-foreground">Capabilities</dt>
                  <dd className="flex flex-wrap gap-1">
                    {d.capabilities.length
                      ? d.capabilities.map((c) => (
                          <Badge key={c} variant="secondary">
                            {c}
                          </Badge>
                        ))
                      : "—"}
                  </dd>
                </div>
              </dl>
            </CardContent>
          </Card>
        </div>
      </div>
      <ConfirmDialog
        open={confirm === "reboot" || confirm === "display_off"}
        onOpenChange={(o) => !o && setConfirm(null)}
        title={confirm === "reboot" ? `Reboot ${d.name}?` : `Turn off ${d.name}'s display?`}
        description={
          confirm === "reboot"
            ? "It goes dark for about a minute."
            : "The screen goes dark until its display is turned on again or it restarts."
        }
        confirmLabel={confirm === "reboot" ? "Reboot" : "Turn off"}
        destructive={confirm === "display_off"}
        pending={command.isPending}
        onConfirm={() =>
          confirm &&
          confirm !== "remove" &&
          command.mutate(confirm, { onSuccess: () => setConfirm(null) })
        }
      />
      <ConfirmDialog
        open={confirm === "remove"}
        onOpenChange={(o) => !o && setConfirm(null)}
        title={`Remove ${d.name}?`}
        description="It leaves your organization and stops playing. It can be added again with a new pairing code."
        confirmLabel="Remove screen"
        destructive
        confirmText={d.name || d.id}
        pending={remove.isPending}
        onConfirm={() =>
          remove.mutate(undefined, { onSuccess: () => navigate("/", { replace: true }) })
        }
      />
    </>
  );
}

/** What the screen was asked to do, and how each went. */
function CommandHistory({ id }: { id: string }) {
  const commands = useDeviceCommands(id);
  const items = commands.data?.items ?? [];
  return (
    <Card>
      <CardHeader>
        <CardTitle>Commands</CardTitle>
        <CardDescription>
          A screen that is offline gets a command when it reconnects, unless it expires first.
        </CardDescription>
      </CardHeader>
      <CardContent>
        {commands.isPending ? (
          <Skeleton className="h-24" />
        ) : items.length === 0 ? (
          <p className="text-sm text-muted-foreground">None sent yet.</p>
        ) : (
          <ul className="grid gap-2" aria-label="Command history">
            {items.slice(0, 10).map((c) => (
              <li key={c.id} className="flex items-center justify-between gap-3 text-sm">
                <span className="grid">
                  <span className="font-medium">{COMMAND_LABELS[c.name] ?? c.name}</span>
                  <span className="text-xs text-muted-foreground">
                    {formatDateTime(c.created_at)}
                    {c.error ? ` · ${c.error}` : ""}
                  </span>
                </span>
                <StatusBadge status={c.status} />
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}

const COMMAND_LABELS: Record<string, string> = {
  reboot: "Reboot",
  display_power: "Display power",
  identify: "Identify",
  refresh: "Refresh content",
  clear_cache: "Clear cache",
  screenshot: "Screenshot",
  upload_logs: "Upload logs",
  factory_reset: "Factory reset",
};
