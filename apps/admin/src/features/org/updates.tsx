import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CloudDownload, RefreshCw } from "lucide-react";
import { useState } from "react";
import { client, unwrap, type Schemas } from "@/api/client";
import { StatusBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Progress } from "@/components/ui/progress";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { formatDateTime } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";

type Attempt = Schemas["UpdateAttempt"];

const uk = {
  device: (id: string) => ["org", "device", id, "update"] as const,
  history: (id: string) => ["org", "device", id, "updates"] as const,
  policy: ["org", "update-policy"] as const,
};

const PHASES: Record<string, string> = {
  offered: "Offered",
  downloading: "Downloading",
  verifying: "Checking",
  deferred: "Waiting for its window",
  installing: "Installing",
  reboot_pending: "Restarting",
  confirming: "Confirming",
  succeeded: "Updated",
  failed: "Failed",
  rolled_back: "Rolled back",
  cancelled: "Withdrawn",
};

function phaseTone(phase: string): string {
  switch (phase) {
    case "succeeded":
      return "succeeded";
    case "failed":
    case "rolled_back":
      return "failed";
    case "cancelled":
      return "expired";
    default:
      return "processing";
  }
}

/** A screen's OS: what it runs, what it could, and updating it. */
export function ScreenUpdates({ id }: { id: string }) {
  const { data: me } = useMe();
  const qc = useQueryClient();
  const update = useQuery({
    queryKey: uk.device(id),
    queryFn: () => unwrap(client.GET("/v1/devices/{id}/update", { params: { path: { id } } })),
    refetchInterval: (q) => (q.state.data?.in_progress ? 5000 : 60_000),
  });
  const history = useQuery({
    queryKey: uk.history(id),
    queryFn: () => unwrap(client.GET("/v1/devices/{id}/updates", { params: { path: { id } } })),
  });
  const now = useMutation({
    mutationFn: () => unwrap(client.POST("/v1/devices/{id}/update", { params: { path: { id } } })),
    meta: { success: "Update sent to the screen" },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: uk.device(id) });
      void qc.invalidateQueries({ queryKey: uk.history(id) });
    },
  });
  const u = update.data;
  const running: Attempt | undefined = u?.in_progress;
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <RefreshCw className="size-4" /> Software
        </CardTitle>
        <CardDescription>
          {u?.version
            ? `Runs ${u.version}${u.slot ? ` (slot ${u.slot})` : ""}.`
            : "Version not reported yet."}
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4 text-sm">
        {update.isPending ? (
          <Skeleton className="h-16" />
        ) : !u?.can_update ? (
          <p className="text-muted-foreground">This screen's software doesn't update itself.</p>
        ) : running ? (
          <div className="grid gap-2">
            <div className="flex items-center justify-between gap-2">
              <span>{running.version}</span>
              <StatusBadge
                status={phaseTone(running.phase)}
                label={PHASES[running.phase] ?? running.phase}
              />
            </div>
            {running.progress != null && (
              <Progress value={Math.round(running.progress * 100)} aria-label="Update progress" />
            )}
          </div>
        ) : u.available ? (
          <div className="grid gap-3">
            <p>
              <span className="font-medium">{u.available.version}</span> is available.
            </p>
            {can(me, "publisher") && (
              <Button
                className="justify-self-start rounded-full"
                onClick={() => now.mutate()}
                disabled={now.isPending}
              >
                <CloudDownload /> Update now
              </Button>
            )}
          </div>
        ) : (
          <p className="text-muted-foreground">Up to date.</p>
        )}
        {(history.data?.length ?? 0) > 0 && (
          <ul className="grid gap-2 border-t pt-3" aria-label="Update history">
            {history.data!.slice(0, 5).map((a) => (
              <li key={a.offer_id} className="flex items-center justify-between gap-3">
                <span className="grid">
                  <span>{a.version}</span>
                  <span className="text-xs text-muted-foreground">
                    {formatDateTime(a.offered_at)}
                    {a.error_code ? ` · ${a.error_code}` : ""}
                  </span>
                </span>
                <StatusBadge status={phaseTone(a.phase)} label={PHASES[a.phase] ?? a.phase} />
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}

/** How the organization's screens take OS updates (admins change it). */
export function UpdatesCard() {
  const { data: me } = useMe();
  const admin = can(me, "admin");
  const qc = useQueryClient();
  const policy = useQuery({
    queryKey: uk.policy,
    queryFn: () => unwrap(client.GET("/v1/org/updates")),
  });
  const [start, setStart] = useState<string>();
  const [end, setEnd] = useState<string>();
  const save = useMutation({
    mutationFn: (body: Schemas["UpdatePolicyPatch"]) =>
      unwrap(client.PATCH("/v1/org/updates", { body })),
    meta: { success: "Saved" },
    onSuccess: (p) => {
      qc.setQueryData(uk.policy, p);
      setStart(undefined);
      setEnd(undefined);
    },
  });
  const p = policy.data;
  if (policy.isPending || !p) return <Skeleton className="h-40" />;
  const ws = start ?? p.window_start ?? "";
  const we = end ?? p.window_end ?? "";
  const windowChanged = ws !== (p.window_start ?? "") || we !== (p.window_end ?? "");
  return (
    <Card>
      <CardHeader>
        <CardTitle>Updates</CardTitle>
        <CardDescription>
          Screens update their software themselves, in stages, and go back to the previous version
          if an update doesn't start properly.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-5">
        <div className="flex items-start justify-between gap-4 rounded-xl border p-4">
          <div>
            <Label htmlFor="updates-auto" className="font-medium">
              Update automatically
            </Label>
            <p className="text-sm text-muted-foreground">
              Off: screens update only when someone presses Update now, or for urgent fixes.
            </p>
          </div>
          <Switch
            id="updates-auto"
            checked={p.auto_update}
            disabled={!admin || save.isPending}
            onCheckedChange={(v) => save.mutate({ auto_update: v })}
          />
        </div>
        <div className="grid gap-1.5 sm:max-w-xs">
          <Label htmlFor="updates-channel">Channel</Label>
          <Select
            value={p.channel === "dev" ? "beta" : p.channel}
            onValueChange={(v) => save.mutate({ channel: v as "beta" | "stable" })}
            disabled={!admin || save.isPending}
          >
            <SelectTrigger id="updates-channel" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="stable">Stable</SelectItem>
              <SelectItem value="beta">Beta: new versions first</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <form
          className="grid gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({ window_start: ws || null, window_end: we || null });
          }}
        >
          <Label>Install between (each screen's local time)</Label>
          <div className="flex flex-wrap items-center gap-2">
            <Input
              type="time"
              aria-label="Window starts"
              className="w-32"
              value={ws}
              onChange={(e) => setStart(e.target.value)}
              disabled={!admin}
            />
            <span className="text-sm text-muted-foreground">and</span>
            <Input
              type="time"
              aria-label="Window ends"
              className="w-32"
              value={we}
              onChange={(e) => setEnd(e.target.value)}
              disabled={!admin}
            />
            {admin && (
              <Button type="submit" variant="outline" disabled={!windowChanged || save.isPending}>
                Save
              </Button>
            )}
          </div>
          <p className="text-xs text-muted-foreground">
            Leave both empty to install as soon as an update arrives. Screens keep playing while
            they download.
          </p>
        </form>
      </CardContent>
    </Card>
  );
}
