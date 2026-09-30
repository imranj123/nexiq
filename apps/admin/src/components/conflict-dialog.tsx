import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { resolveConflict, useConflict } from "@/api/conflict";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";

/**
 * Shown when a change is refused because someone else changed the same thing
 * first. Reload discards this person's unsaved edits and shows the other
 * change; keep editing leaves their edits on screen to copy or redo.
 */
export function ConflictDialog() {
  const { open } = useConflict();
  const qc = useQueryClient();
  const [reloading, setReloading] = useState(false);
  const reload = async () => {
    setReloading(true);
    try {
      await qc.refetchQueries({ type: "active" });
    } finally {
      setReloading(false);
      resolveConflict(true);
    }
  };
  return (
    <AlertDialog open={open} onOpenChange={(o) => !o && resolveConflict(false)}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Changed by someone else</AlertDialogTitle>
          <AlertDialogDescription>
            Someone changed this since you opened it, so your change wasn&apos;t saved. Reload to
            see their version (your unsaved edits are discarded), or keep editing to copy what you
            need first.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={reloading}>Keep editing</AlertDialogCancel>
          <Button onClick={() => void reload()} disabled={reloading}>
            {reloading ? "Reloading…" : "Reload"}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
