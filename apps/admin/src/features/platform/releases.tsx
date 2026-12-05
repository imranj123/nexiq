import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { OctagonX, Pause, Play, Rocket, Upload, X } from "lucide-react";
import { useRef, useState } from "react";
import { client, unwrap, type Schemas } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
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
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { formatBytes, formatDateTime } from "@/lib/format";
import { uploadInParts } from "@/lib/multipart";
import { isPlatformAdmin } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { pk, useOTAFreeze, useReleases, useRollouts } from "./queries";

type Release = Schemas["OSRelease"];
type Rollout = Schemas["Rollout"];

/** Uploads a bundle as a new release, in parts, straight to storage. */
function uploadRelease(
  file: File,
  meta: { version: string; compatible: string; channel: Release["channel"]; notes: string },
  onProgress: (sent: number, total: number) => void,
): Promise<Release> {
  return uploadInParts(
    file,
    {
      start: async () => {
        const r = await unwrap(
          client.POST("/v1/platform/os-releases", { body: { ...meta, size: file.size } }),
        );
        return {
          id: r.release.id,
          part_size: r.part_size,
          part_count: r.part_count,
          parts: r.parts,
        };
      },
      sign: (id, from, to) =>
        unwrap(
          client.POST("/v1/platform/os-releases/{id}/parts", {
            params: { path: { id } },
            body: { from, to },
          }),
        ),
      complete: (id, parts) =>
        unwrap(
          client.POST("/v1/platform/os-releases/{id}/complete", {
            params: { path: { id } },
            body: { parts },
          }),
        ),
    },
    { onProgress },
  );
}

/** A version from a bundle's file name: nexiq-signage-rpi4_64-2026.10.0.raucb. */
function guess(name: string): { compatible: string; version: string } {
  const m = /^(nexiq-signage-[a-z0-9_]+?)-(\d[\w.+~-]*)\.raucb$/.exec(name);
  return m ? { compatible: m[1], version: m[2] } : { compatible: "", version: "" };
}

function UploadDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const qc = useQueryClient();
  const file = useRef<HTMLInputElement>(null);
  const [picked, setPicked] = useState<File | null>(null);
  const [version, setVersion] = useState("");
  const [compatible, setCompatible] = useState("");
  const [channel, setChannel] = useState<Release["channel"]>("dev");
  const [notes, setNotes] = useState("");
  const [progress, setProgress] = useState<number | null>(null);
  const [error, setError] = useState("");
  const busy = progress !== null;

  async function submit() {
    if (!picked) return;
    setError("");
    setProgress(0);
    try {
      await uploadRelease(picked, { version, compatible, channel, notes }, (sent, total) =>
        setProgress(Math.round((sent / total) * 100)),
      );
      void qc.invalidateQueries({ queryKey: pk.releases });
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "The upload failed.");
    } finally {
      setProgress(null);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(v) => !v && !busy && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
        >
          <DialogHeader>
            <DialogTitle>Upload an OS release</DialogTitle>
          </DialogHeader>
          <div className="grid gap-1.5">
            <Label htmlFor="release-file">Bundle (.raucb)</Label>
            <Input
              id="release-file"
              ref={file}
              type="file"
              accept=".raucb"
              disabled={busy}
              onChange={(e) => {
                const f = e.target.files?.[0] ?? null;
                setPicked(f);
                if (f) {
                  const g = guess(f.name);
                  if (g.version) setVersion(g.version);
                  if (g.compatible) setCompatible(g.compatible);
                }
              }}
              required
            />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor="release-version">Version</Label>
              <Input
                id="release-version"
                value={version}
                onChange={(e) => setVersion(e.target.value.trim())}
                placeholder="2026.10.0"
                disabled={busy}
                required
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="release-compatible">Board family</Label>
              <Input
                id="release-compatible"
                value={compatible}
                onChange={(e) => setCompatible(e.target.value.trim())}
                placeholder="nexiq-signage-rpi4_64"
                className="font-mono"
                disabled={busy}
                required
              />
            </div>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="release-channel">Channel</Label>
            <Select value={channel} onValueChange={(v) => setChannel(v as Release["channel"])}>
              <SelectTrigger id="release-channel" className="w-full" disabled={busy}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="dev">Dev (NEXIQ's own screens)</SelectItem>
                <SelectItem value="beta">Beta</SelectItem>
                <SelectItem value="stable">Stable</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="release-notes">What changed</Label>
            <Textarea
              id="release-notes"
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              maxLength={4000}
              disabled={busy}
            />
          </div>
          {progress !== null && <Progress value={progress} aria-label="Bundle uploaded" />}
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose} disabled={busy}>
              Cancel
            </Button>
            <Button type="submit" disabled={busy || !picked}>
              {busy ? `Uploading ${progress}%` : "Upload"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function RolloutDialog({ release, onClose }: { release: Release | null; onClose: () => void }) {
  const qc = useQueryClient();
  const [stages, setStages] = useState("1, 10, 50, 100");
  const [soakHours, setSoakHours] = useState("24");
  const [mandatory, setMandatory] = useState(false);
  const [error, setError] = useState("");
  const start = useMutation({
    mutationFn: () =>
      unwrap(
        client.POST("/v1/platform/rollouts", {
          body: {
            release_id: release!.id,
            stages: stages
              .split(/[\s,]+/)
              .filter(Boolean)
              .map((n) => Number(n)),
            soak_seconds: Math.round(Number(soakHours || 0) * 3600),
            mandatory,
          },
        }),
      ),
    meta: { success: "Rollout started", silent: true },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.rollouts });
      onClose();
    },
    onError: (e) => setError(e.message),
  });
  return (
    <Dialog open={!!release} onOpenChange={(v) => !v && onClose()}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            start.mutate();
          }}
        >
          <DialogHeader>
            <DialogTitle>
              Roll out {release?.version} to {release?.channel}
            </DialogTitle>
          </DialogHeader>
          <p className="text-sm text-muted-foreground">
            Screens of {release?.compatible} on the {release?.channel} channel get it stage by
            stage. It stops by itself if more than 5% fail or 2% roll back.
          </p>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="grid gap-1.5">
              <Label htmlFor="rollout-stages">Stages (% of screens)</Label>
              <Input
                id="rollout-stages"
                value={stages}
                onChange={(e) => setStages(e.target.value)}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="rollout-soak">Hours per stage</Label>
              <Input
                id="rollout-soak"
                inputMode="decimal"
                value={soakHours}
                onChange={(e) => setSoakHours(e.target.value.replace(/[^0-9.]/g, ""))}
              />
            </div>
          </div>
          <div className="flex items-center justify-between gap-4 rounded-xl border p-3">
            <Label htmlFor="rollout-mandatory" className="font-normal">
              Mandatory: also for organizations that turned automatic updates off
            </Label>
            <Switch id="rollout-mandatory" checked={mandatory} onCheckedChange={setMandatory} />
          </div>
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              Cancel
            </Button>
            <Button type="submit" disabled={start.isPending}>
              <Rocket /> Start
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function ReleasesPage() {
  const admin = isPlatformAdmin(useMe().data);
  const releases = useReleases();
  const qc = useQueryClient();
  const [uploading, setUploading] = useState(false);
  const [rolling, setRolling] = useState<Release | null>(null);
  const [yanking, setYanking] = useState<Release | null>(null);
  const yank = useMutation({
    mutationFn: (id: string) =>
      unwrap(client.POST("/v1/platform/os-releases/{id}/yank", { params: { path: { id } } })),
    meta: { success: "Release withdrawn" },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.releases });
      void qc.invalidateQueries({ queryKey: pk.rollouts });
    },
  });
  const columns: ColumnDef<Release, unknown>[] = [
    {
      accessorKey: "version",
      header: "Version",
      cell: ({ row }) => (
        <div className="grid">
          <span className="font-medium">{row.original.version}</span>
          <span className="font-mono text-xs text-muted-foreground">{row.original.compatible}</span>
        </div>
      ),
    },
    {
      accessorKey: "channel",
      header: "Channel",
      cell: ({ row }) => <Badge variant="secondary">{row.original.channel}</Badge>,
    },
    {
      accessorKey: "status",
      header: "Status",
      cell: ({ row }) => (
        <span title={row.original.error}>
          <StatusBadge status={releaseTone(row.original.status)} label={row.original.status} />
        </span>
      ),
    },
    { id: "size", header: "Size", cell: ({ row }) => formatBytes(row.original.size) },
    {
      id: "created",
      header: "Uploaded",
      cell: ({ row }) => formatDateTime(row.original.created_at),
    },
    {
      id: "actions",
      header: "",
      cell: ({ row }) =>
        admin &&
        row.original.status === "ready" && (
          <div className="flex justify-end gap-2">
            <Button size="sm" onClick={() => setRolling(row.original)}>
              <Rocket /> Roll out
            </Button>
            <Button size="sm" variant="outline" onClick={() => setYanking(row.original)}>
              Withdraw
            </Button>
          </div>
        ),
    },
  ];
  return (
    <div className="grid gap-6">
      <PageHeader
        title="Releases"
        description="Signed OS bundles, one per board family and version. Upload one, then roll it out."
        actions={
          admin && (
            <Button className="rounded-full" onClick={() => setUploading(true)}>
              <Upload /> Upload
            </Button>
          )
        }
      />
      <DataTable columns={columns} data={releases.data} loading={releases.isPending} />
      {uploading && <UploadDialog open onClose={() => setUploading(false)} />}
      <RolloutDialog release={rolling} onClose={() => setRolling(null)} />
      <ConfirmDialog
        open={!!yanking}
        onOpenChange={(v) => !v && setYanking(null)}
        title={`Withdraw ${yanking?.version}?`}
        description="No screen is offered it again, its rollouts stop and open offers are withdrawn. Screens that installed it keep it."
        confirmLabel="Withdraw"
        destructive
        onConfirm={() => yanking && yank.mutate(yanking.id)}
      />
    </div>
  );
}

function releaseTone(status: Release["status"]): string {
  return {
    uploading: "uploading",
    verifying: "processing",
    ready: "ready",
    failed: "failed",
    yanked: "retired",
  }[status];
}

function rate(n: number, of: number): string {
  return of === 0 ? "—" : `${((n / of) * 100).toFixed(1)}%`;
}

/** The fleet-wide stop: a banner while it is on, and the switch for admins. */
function FreezeControl({ admin }: { admin: boolean }) {
  const freeze = useOTAFreeze();
  const qc = useQueryClient();
  const [asking, setAsking] = useState(false);
  const [lifting, setLifting] = useState(false);
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: pk.otaFreeze });
    void qc.invalidateQueries({ queryKey: pk.rollouts });
  };
  const on = useMutation({
    mutationFn: () =>
      unwrap(client.PUT("/v1/platform/ota-freeze", { body: { reason: reason.trim() } })),
    meta: { success: "Updates frozen", silent: true },
    onSuccess: () => {
      refresh();
      setAsking(false);
      setReason("");
    },
    onError: (e) => setError(e.message),
  });
  const off = useMutation({
    mutationFn: () => unwrap(client.DELETE("/v1/platform/ota-freeze")),
    meta: { success: "Freeze lifted" },
    onSuccess: () => {
      refresh();
      setLifting(false);
    },
  });
  const f = freeze.data;
  return (
    <>
      {f?.frozen ? (
        <Alert variant="destructive">
          <OctagonX />
          <AlertTitle>OS updates are frozen fleet-wide</AlertTitle>
          <AlertDescription>
            <p>
              {f.reason}
              {f.frozen_at && ` · since ${formatDateTime(f.frozen_at)}`}
            </p>
            <p>
              No rollout advances, starts or resumes, and no screen is updated by hand. Screens
              already installing finish.
            </p>
            {admin && (
              <Button
                size="sm"
                variant="outline"
                className="mt-2 w-fit"
                onClick={() => setLifting(true)}
              >
                Lift the freeze
              </Button>
            )}
          </AlertDescription>
        </Alert>
      ) : (
        admin && (
          <div className="flex justify-end">
            <Button variant="destructive" className="rounded-full" onClick={() => setAsking(true)}>
              <OctagonX /> Freeze all updates
            </Button>
          </div>
        )
      )}
      <Dialog open={asking} onOpenChange={(v) => !v && setAsking(false)}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              setError("");
              on.mutate();
            }}
          >
            <DialogHeader>
              <DialogTitle>Freeze every OS update?</DialogTitle>
            </DialogHeader>
            <p className="text-sm text-muted-foreground">
              Every running rollout pauses and offers not yet installing are withdrawn, on every
              screen. Lifting the freeze leaves rollouts paused: resume each one when it&apos;s
              safe.
            </p>
            <div className="grid gap-1.5">
              <Label htmlFor="freeze-reason">Why</Label>
              <Textarea
                id="freeze-reason"
                value={reason}
                maxLength={500}
                onChange={(e) => setReason(e.target.value)}
                placeholder="2026.10.0 fails to boot on some Pi 4s"
              />
            </div>
            {error && (
              <Alert variant="destructive">
                <AlertDescription>{error}</AlertDescription>
              </Alert>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setAsking(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="destructive" disabled={on.isPending || !reason.trim()}>
                <OctagonX /> Freeze
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={lifting}
        onOpenChange={setLifting}
        title="Lift the freeze?"
        description="Rollouts can start again. The ones the freeze paused stay paused until you resume them."
        confirmLabel="Lift"
        onConfirm={() => off.mutate()}
      />
    </>
  );
}

export function RolloutsPage() {
  const admin = isPlatformAdmin(useMe().data);
  const rollouts = useRollouts();
  const frozen = useOTAFreeze().data?.frozen ?? false;
  const qc = useQueryClient();
  const change = useMutation({
    mutationFn: ({ id, verb }: { id: string; verb: "pause" | "resume" | "cancel" }) => {
      const path = {
        pause: "/v1/platform/rollouts/{id}/pause",
        resume: "/v1/platform/rollouts/{id}/resume",
        cancel: "/v1/platform/rollouts/{id}/cancel",
      } as const;
      return unwrap(client.POST(path[verb], { params: { path: { id } } }));
    },
    meta: { success: "Rollout updated" },
    onSuccess: () => void qc.invalidateQueries({ queryKey: pk.rollouts }),
  });
  const columns: ColumnDef<Rollout, unknown>[] = [
    {
      id: "release",
      header: "Release",
      cell: ({ row }) => (
        <div className="grid">
          <span className="font-medium">
            {row.original.release.version}{" "}
            {row.original.mandatory && <Badge variant="warning">Mandatory</Badge>}
          </span>
          <span className="font-mono text-xs text-muted-foreground">
            {row.original.release.compatible} · {row.original.channel}
          </span>
        </div>
      ),
    },
    {
      accessorKey: "status",
      header: "Status",
      cell: ({ row }) => (
        <div className="grid gap-1" title={row.original.halted_reason}>
          <StatusBadge status={rolloutTone(row.original.status)} label={row.original.status} />
          {row.original.halted_reason && (
            <span className="text-xs text-destructive">{row.original.halted_reason}</span>
          )}
        </div>
      ),
    },
    {
      id: "stage",
      header: "Stage",
      cell: ({ row }) => (
        <div className="grid min-w-32 gap-1">
          <span className="text-sm">{row.original.percent}% of screens</span>
          <Progress value={row.original.percent} aria-label="Stage" />
        </div>
      ),
    },
    {
      id: "counts",
      header: "Screens",
      cell: ({ row }) => {
        const c = row.original.counts;
        const done = c.succeeded + c.failed + c.rolled_back;
        return (
          <span className="text-sm tabular-nums">
            {c.succeeded} updated · {c.in_progress} in progress · {c.failed} failed (
            {rate(c.failed, done)}) · {c.rolled_back} rolled back ({rate(c.rolled_back, done)})
          </span>
        );
      },
    },
    {
      id: "actions",
      header: "",
      cell: ({ row }) => {
        const r = row.original;
        if (!admin || (r.status !== "running" && r.status !== "paused")) return null;
        return (
          <div className="flex justify-end gap-2">
            {r.status === "running" ? (
              <Button
                size="sm"
                variant="outline"
                onClick={() => change.mutate({ id: r.id, verb: "pause" })}
              >
                <Pause /> Pause
              </Button>
            ) : (
              <Button
                size="sm"
                variant="outline"
                disabled={frozen}
                title={frozen ? "Lift the fleet-wide freeze first" : undefined}
                onClick={() => change.mutate({ id: r.id, verb: "resume" })}
              >
                <Play /> Resume
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              onClick={() => change.mutate({ id: r.id, verb: "cancel" })}
            >
              <X /> Stop
            </Button>
          </div>
        );
      },
    },
  ];
  return (
    <div className="grid gap-6">
      <PageHeader
        title="Rollouts"
        description="Releases going out stage by stage. A rollout halts itself when too many screens fail or roll back."
      />
      <FreezeControl admin={admin} />
      <DataTable columns={columns} data={rollouts.data} loading={rollouts.isPending} />
    </div>
  );
}

function rolloutTone(status: Rollout["status"]): string {
  return {
    running: "active",
    paused: "pending",
    halted: "failed",
    completed: "succeeded",
    cancelled: "expired",
  }[status];
}
