import { useCallback, useState, type SetStateAction } from "react";
import { File, Paths } from "expo-file-system";

import { getSession } from "@/lib/api";

// What each screen last showed, so it opens on that at once and refreshes in
// the background, the way a phone app does, instead of a spinner and then
// the page popping in. Kept in memory and on disk (for the next cold start),
// for one organization at a time: a different organization, or signing out,
// starts empty.

const STORE = "screen-cache.json";
const SAVE_AFTER_MS = 800;

interface Stored {
  scope: string;
  entries: Record<string, unknown>;
}

/** Where the cache is kept; tests replace it. */
export interface CacheStore {
  read(): string | undefined;
  write(text: string): void;
  remove(): void;
}

const deviceStore: CacheStore = {
  read: () => {
    const file = new File(Paths.document, STORE);
    return file.exists ? file.textSync() : undefined;
  },
  write: (text) => {
    const file = new File(Paths.document, STORE);
    if (!file.exists) file.create();
    file.write(text);
  },
  remove: () => {
    const file = new File(Paths.document, STORE);
    if (file.exists) file.delete();
  },
};

let store: CacheStore = deviceStore;
let state: Stored | null = null;
let saving: ReturnType<typeof setTimeout> | undefined;

/** The organization the cache belongs to: the session's, or none. */
function scope(): string {
  return getSession()?.org?.id ?? "";
}

function current(): Stored {
  const want = scope();
  if (!state) {
    try {
      const parsed = JSON.parse(store.read() ?? "null") as Stored | null;
      state = parsed && typeof parsed.entries === "object" ? parsed : { scope: want, entries: {} };
    } catch {
      state = { scope: want, entries: {} };
    }
  }
  if (state.scope !== want) state = { scope: want, entries: {} };
  return state;
}

function save() {
  clearTimeout(saving);
  saving = setTimeout(() => {
    try {
      if (state?.scope) store.write(JSON.stringify(state));
    } catch {
      // Losing the cache only costs a spinner on the next cold start.
    }
  }, SAVE_AFTER_MS);
}

/** What `key` last held for this organization, if anything. */
export function cached<T>(key: string): T | undefined {
  return current().entries[key] as T | undefined;
}

/** Whether `key` has something to show at once. */
export function isCached(key: string): boolean {
  return key in current().entries;
}

export function remember<T>(key: string, value: T) {
  if (!scope()) return;
  current().entries[key] = value;
  save();
}

/** Forgets everything: on signing out, or switching organization. */
export function clearScreenCache() {
  clearTimeout(saving);
  state = null;
  try {
    store.remove();
  } catch {
    // Nothing to forget.
  }
}

/**
 * useState that starts from what `key` last held and remembers each change,
 * so the screen opens on its last state and only its refresh is live.
 */
export function useCached<T>(key: string, initial: T): [T, (next: SetStateAction<T>) => void] {
  const [value, setValue] = useState<T>(() => (isCached(key) ? (cached<T>(key) as T) : initial));
  const set = useCallback(
    (next: SetStateAction<T>) =>
      setValue((prev) => {
        const value = typeof next === "function" ? (next as (p: T) => T)(prev) : next;
        remember(key, value);
        return value;
      }),
    [key],
  );
  return [value, set];
}

/** For tests: a store of their own, and a fresh start. */
export function setCacheStoreForTests(next: CacheStore) {
  store = next;
  state = null;
}
