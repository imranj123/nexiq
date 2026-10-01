import { useCallback, useState, type CSSProperties } from "react";

const STORAGE_KEY = "nexiq.menu.editor.cardMinPx";
export const MENU_CARD_MIN_DEFAULT = 200;
export const MENU_CARD_MIN_SMALL = 180;
export const MENU_CARD_MIN_LARGE = 320;

export function readMenuCardMinPx(): number {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    const n = raw ? Number(raw) : MENU_CARD_MIN_DEFAULT;
    if (!Number.isFinite(n)) return MENU_CARD_MIN_DEFAULT;
    return Math.min(MENU_CARD_MIN_LARGE, Math.max(MENU_CARD_MIN_SMALL, Math.round(n)));
  } catch {
    return MENU_CARD_MIN_DEFAULT;
  }
}

/** HQ-only grid density; not part of menu publish payload. */
export function useMenuCardMinPx() {
  const [minPx, setMinPxState] = useState(readMenuCardMinPx);
  const setMinPx = useCallback((value: number) => {
    const next = Math.min(MENU_CARD_MIN_LARGE, Math.max(MENU_CARD_MIN_SMALL, Math.round(value)));
    setMinPxState(next);
    try {
      localStorage.setItem(STORAGE_KEY, String(next));
    } catch {
      // Private mode or blocked storage.
    }
  }, []);
  return [minPx, setMinPx] as const;
}

export function menuCardGridStyle(minPx: number): CSSProperties {
  return { gridTemplateColumns: `repeat(auto-fill, minmax(${minPx}px, 1fr))` };
}
