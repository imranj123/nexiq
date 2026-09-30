import type { UpdateAttempt } from "@/lib/api";

/** One step of an update as the phone shows it. */
export interface UpdateStep {
  label: string;
  state: "done" | "active" | "todo";
  /** 0–1, for the step running now when the screen reports it. */
  progress?: number;
}

// The order nexiqd goes through (internal/ota), and how each step reads while
// it runs and once it's done.
const STEPS: { phase: string; active: string; done: string }[] = [
  { phase: "downloading", active: "Downloading", done: "Downloaded" },
  { phase: "verifying", active: "Checking the download", done: "Checked the download" },
  { phase: "installing", active: "Installing", done: "Installed" },
  { phase: "reboot_pending", active: "Restarting", done: "Restarted" },
  { phase: "confirming", active: "Checking it works", done: "Checked it works" },
];

/**
 * The steps of an update in `phase`. Before it starts (offered, or waiting for
 * its install window) none is running; once it succeeded all are done.
 */
export function updateSteps(phase: string, progress?: number): UpdateStep[] {
  const at = phase === "succeeded" ? STEPS.length : STEPS.findIndex((s) => s.phase === phase);
  return STEPS.map((s, i) => {
    if (at >= 0 && i < at) return { label: s.done, state: "done" };
    if (i === at) return { label: s.active, state: "active", ...(progress != null ? { progress } : {}) };
    return { label: s.active, state: "todo" };
  });
}

// What each code means for the person looking after the screen
// (docs/runbooks/ota.md).
const FAILURES: Record<string, string> = {
  checksum_mismatch: "The download didn't match the release, twice. Try again later.",
  download_failed: "The screen couldn't download it. Check its connection, then try again.",
  no_space: "The screen doesn't have room for it. Free some space by removing content, then try again.",
  install_failed: "The screen couldn't install it. Nothing changed on the screen.",
  new_slot_not_booted: "The screen restarted but the new version never started. It's back on the old one.",
  timeout: "The screen went quiet while updating. Check that it's powered and online.",
  no_response: "The screen never answered the offer. Check that it's online, then try again.",
  incompatible: "This update isn't for this screen's board.",
  unsupported: "This screen can't take updates this way.",
};

/** A sentence for an error code, and a general one for a code this app doesn't know. */
export function failureSentence(code: string | undefined): string {
  return (code && FAILURES[code]) || "Something went wrong on the screen. Nothing changed; try again.";
}

/** How an update ended, as a card or banner says it; null while it still runs. */
export function outcome(
  a: Pick<UpdateAttempt, "phase" | "version" | "error_code" | "error" | "from_version">,
): { tone: "positive" | "error" | "neutral"; title: string; body?: string; detail?: string } | null {
  switch (a.phase) {
    case "succeeded":
      return { tone: "positive", title: `Updated to ${a.version}` };
    case "rolled_back":
      return {
        tone: "error",
        title: `${a.version} didn't start properly`,
        body: a.from_version
          ? `The screen went back to ${a.from_version} on its own.`
          : "The screen went back to its old version on its own.",
        ...(a.error ? { detail: a.error } : {}),
      };
    case "failed":
      return {
        tone: "error",
        title: `${a.version} couldn't be installed`,
        body: failureSentence(a.error_code),
        ...(a.error ? { detail: a.error } : {}),
      };
    case "cancelled":
      return { tone: "neutral", title: `The update to ${a.version} was cancelled` };
  }
  return null;
}

/**
 * Release notes as lines to show as bullets: one a line, without the bullet
 * each was written with; a one-line note split at its semicolons.
 */
export function notesLines(notes: string | undefined): string[] {
  if (!notes) return [];
  let lines = notes
    .split("\n")
    .map((l) => l.replace(/^\s*[-*•]\s*/, "").trim())
    .filter(Boolean);
  if (lines.length === 1) lines = lines[0].split(/;\s+/).map((l) => l.trim()).filter(Boolean);
  return lines;
}

/**
 * Fleet's line for screens that can update (the device list's
 * `update_available`): the one, or how many, and the first to open.
 */
export function fleetUpdates(
  devices: { id: string; name?: string; update_available?: string }[],
): { title: string; meta: string; deviceId: string } | null {
  const can = devices.filter((d) => d.update_available);
  if (can.length === 0) return null;
  const first = can[0];
  const name = first.name || "A screen";
  if (can.length === 1) return { title: `${name} can update to ${first.update_available}`, meta: "See what's new", deviceId: first.id };
  const newest = can.map((d) => d.update_available!).sort((a, b) => b.localeCompare(a, undefined, { numeric: true }))[0];
  return { title: `${can.length} screens can update`, meta: `To ${newest} · starting with ${name}`, deviceId: first.id };
}
