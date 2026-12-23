import { useQueryClient } from "@tanstack/react-query";
import { Monitor } from "lucide-react";
import { useState } from "react";
import { client, unwrap } from "@/api/client";
import { OnlineBadge } from "@/components/status-badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import { byId, ok, useDevices, useWrite, type Device } from "./queries";

type Kind = "layout" | "playlist";

/** Whether this is what the screen shows by default. A layout wins over a playlist. */
function shows(d: Device, kind: Kind, id: string): boolean {
  return kind === "layout" ? d.layout_id === id : d.playlist_id === id && !d.layout_id;
}

/**
 * Sets a published layout or playlist as what chosen screens show. Publishing
 * alone reaches only the screens already set to it.
 */
export function ShowOnScreens({
  kind,
  id,
  name,
  disabled,
}: {
  kind: Kind;
  id: string;
  name: string;
  disabled: boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        variant="outline"
        onClick={() => setOpen(true)}
        disabled={disabled}
        title={disabled ? "Publish your changes first" : undefined}
      >
        <Monitor /> Show on screens
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <Picker kind={kind} id={id} name={name} onDone={() => setOpen(false)} />
        </DialogContent>
      </Dialog>
    </>
  );
}

function Picker({
  kind,
  id,
  name,
  onDone,
}: {
  kind: Kind;
  id: string;
  name: string;
  onDone: () => void;
}) {
  const qc = useQueryClient();
  const devices = useDevices();
  const rows = devices.data ?? [];
  const [selected, setSelected] = useState<ReadonlySet<string>>(new Set());
  const chosen = rows.filter((d) => selected.has(d.id) && !shows(d, kind, id));

  const assign = useWrite(
    async (targets: Device[]) => {
      // Each screen on its own: one that is refused doesn't stop the rest.
      const results = await Promise.allSettled(
        targets.map((d) =>
          unwrap(
            client.PATCH("/v1/devices/{id}", {
              ...byId(d.id),
              // A layout would hide the playlist, so it goes.
              body: kind === "layout" ? { layout_id: id } : { playlist_id: id, layout_id: null },
            }),
          ),
        ),
      );
      void qc.invalidateQueries({ queryKey: ok.devicesAll });
      for (const d of targets) void qc.invalidateQueries({ queryKey: ok.device(d.id) });
      const failed = results.flatMap((r, i) => {
        const target = targets[i];
        if (r.status === "fulfilled" || !target) return [];
        const why = r.reason instanceof Error ? r.reason.message : "Could not update it";
        return [`${target.name || target.id}: ${why}`];
      });
      if (failed.length) throw new Error(failed.join("; "));
    },
    [],
    "Saved; online screens update within seconds",
  );

  return (
    <>
      <DialogHeader>
        <DialogTitle>Show on screens</DialogTitle>
        <DialogDescription>
          {kind === "layout"
            ? `“${name}” becomes what these screens show, in place of their current layout or playlist.`
            : `“${name}” becomes what these screens show. A layout set on them is taken off, because it would hide the playlist.`}{" "}
          Schedules still play at their times.
        </DialogDescription>
      </DialogHeader>
      {devices.isPending ? (
        <Skeleton className="h-32" />
      ) : devices.isError ? (
        <p className="text-sm text-destructive">Could not load your screens. Try again.</p>
      ) : rows.length === 0 ? (
        <p className="text-sm text-muted-foreground">No screens yet. Add one first.</p>
      ) : (
        <ul className="grid max-h-80 gap-2 overflow-y-auto">
          {rows.map((d) => {
            const current = shows(d, kind, id);
            const ownOutputs = Object.keys(d.output_assignments ?? {}).length > 0;
            const note = [
              current && "Showing this already",
              ownOutputs && "Its HDMI assignments still apply",
            ]
              .filter(Boolean)
              .join(" · ");
            return (
              <li key={d.id} className="flex items-center gap-3 rounded-xl border px-3 py-2">
                <Checkbox
                  id={`show-on-${d.id}`}
                  checked={current || selected.has(d.id)}
                  disabled={current || assign.isPending}
                  onCheckedChange={(v) =>
                    setSelected((cur) => {
                      const next = new Set(cur);
                      if (v === true) next.add(d.id);
                      else next.delete(d.id);
                      return next;
                    })
                  }
                />
                <label
                  htmlFor={`show-on-${d.id}`}
                  className="flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-2"
                >
                  <span className="grid min-w-0">
                    <span className="truncate font-medium">{d.name || d.id}</span>
                    {note && <span className="text-xs text-muted-foreground">{note}</span>}
                  </span>
                  <OnlineBadge online={d.online} />
                </label>
              </li>
            );
          })}
        </ul>
      )}
      <DialogFooter>
        <Button variant="outline" onClick={onDone}>
          Cancel
        </Button>
        <Button
          onClick={() => assign.mutate(chosen, { onSuccess: onDone })}
          disabled={assign.isPending || chosen.length === 0}
        >
          {assign.isPending ? "Saving…" : "Show"}
        </Button>
      </DialogFooter>
    </>
  );
}
