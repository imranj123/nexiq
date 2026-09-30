import { useSyncExternalStore } from "react";

// A version conflict (412 version_conflict) is not a failure to toast: the
// person's change was based on something another person has since changed.
// The console asks them once, in one dialog, whether to reload. Editors key
// their local state on `generation`, so a reload starts them afresh from the
// server's copy.

type State = { open: boolean; generation: number };

let state: State = { open: false, generation: 0 };
const listeners = new Set<() => void>();

function set(next: State) {
  state = next;
  for (const l of listeners) l();
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

/** Opens the conflict dialog. */
export function reportConflict(): void {
  if (!state.open) set({ ...state, open: true });
}

/** Closes the dialog; reloaded means editors start again from the server. */
export function resolveConflict(reloaded: boolean): void {
  set({ open: false, generation: state.generation + (reloaded ? 1 : 0) });
}

/** The conflict dialog's state, and the generation editors key on. */
export function useConflict(): State {
  return useSyncExternalStore(subscribe, () => state);
}

/** The If-Match header for a change based on version. */
export function ifMatch(version: number): { "If-Match": string } {
  return { "If-Match": `"${version}"` };
}
