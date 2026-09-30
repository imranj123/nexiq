import { useCallback, useEffect, useRef } from "react";
import { AppState } from "react-native";
import { useFocusEffect } from "expo-router";

type AppStateLike = {
  currentState?: string | null;
  current?: string | null;
  addEventListener: (type: "change", listener: (state: string) => void) => { remove: () => void };
};

/**
 * Calls `load` every `everyMs` while the app is in the foreground, never two
 * at once; coming back to the foreground loads at once. Returns a stop.
 */
export function startLiveRefresh(
  load: () => Promise<unknown>,
  everyMs: number,
  app: AppStateLike = AppState as unknown as AppStateLike,
): () => void {
  let running = false;
  let timer: ReturnType<typeof setInterval> | null = null;
  const tick = () => {
    if (running) return;
    running = true;
    void load()
      .catch(() => {})
      .finally(() => {
        running = false;
      });
  };
  const start = () => {
    if (!timer) timer = setInterval(tick, everyMs);
  };
  const pause = () => {
    if (timer) clearInterval(timer);
    timer = null;
  };
  // `currentState` is null until native reports it. Treating that as
  // background meant a screen loaded once and then never again.
  const state = app.currentState ?? app.current;
  if (state == null || state === "active") start();
  const sub = app.addEventListener("change", (next) => {
    if (next === "active") {
      tick();
      start();
    } else {
      pause();
    }
  });
  return () => {
    pause();
    sub.remove();
  };
}

/**
 * Keeps a screen live: reloads it every `everyMs` while it's on top and the
 * app is in the foreground, quietly (no refresh indicator). It loads on
 * focus too, so a screen needn't also load on mount.
 */
export function useLiveRefresh(load: () => Promise<unknown>, everyMs: number) {
  const latest = useRef(load);
  useEffect(() => {
    latest.current = load;
  }, [load]);
  useFocusEffect(
    useCallback(() => {
      void latest.current();
      return startLiveRefresh(() => latest.current(), everyMs);
    }, [everyMs]),
  );
}
