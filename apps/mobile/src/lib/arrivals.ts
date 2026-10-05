import { useState } from "react";

/**
 * The ids that just joined a list, so only they animate in: a screen just
 * linked, an upload. What the list showed first (from the cache or the first
 * load) isn't news, and a refresh that brings the same ids adds nothing.
 *
 * Worked out while rendering (React's "information from previous renders"
 * pattern), so the new row mounts already knowing it should animate.
 */
export function useArrivals(ids: string[], ready: boolean): string[] {
  const key = ids.join("\n");
  const [seen, setSeen] = useState<{ key: string; ids: string[] } | null>(ready ? { key, ids } : null);
  const [fresh, setFresh] = useState<string[]>([]);
  if (ready && seen?.key !== key) {
    const before = new Set(seen?.ids ?? ids);
    setSeen({ key, ids });
    setFresh(seen ? ids.filter((id) => !before.has(id)) : []);
  }
  return fresh;
}
