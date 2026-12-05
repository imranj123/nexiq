/**
 * Undo and redo over whole values. Changes that share a key (one drag, typing
 * in one field) are one step.
 */
export type History<T> = { past: T[]; future: T[]; key: string | null };

export const HISTORY_LIMIT = 100;

export function emptyHistory<T>(): History<T> {
  return { past: [], future: [], key: null };
}

/** Before `present` changes. */
export function record<T>(history: History<T>, present: T, key: string | null = null): History<T> {
  if (key !== null && key === history.key) return { ...history, future: [] };
  const past = [...history.past, present].slice(-HISTORY_LIMIT);
  return { past, future: [], key };
}

/** The next change starts a new step, even with the same key. */
export function seal<T>(history: History<T>): History<T> {
  return history.key === null ? history : { ...history, key: null };
}

export function undo<T>(history: History<T>, present: T): { history: History<T>; value: T } | null {
  const value = history.past[history.past.length - 1];
  if (value === undefined) return null;
  return {
    history: { past: history.past.slice(0, -1), future: [present, ...history.future], key: null },
    value,
  };
}

export function redo<T>(history: History<T>, present: T): { history: History<T>; value: T } | null {
  const [value, ...future] = history.future;
  if (value === undefined) return null;
  return {
    history: { past: [...history.past, present].slice(-HISTORY_LIMIT), future, key: null },
    value,
  };
}
