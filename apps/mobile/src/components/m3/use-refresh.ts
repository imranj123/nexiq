import { Platform } from "react-native";
import { haptic } from "@/lib/haptics";
import { useCallback, useRef, useState } from "react";

/**
 * Material's refresh indicator only communicates anything if a person actually
 * sees it. Against a local cloud a reload finishes in ~60ms, so the indicator
 * snapped back before it registered and the refresh read as a no-op. Hold it
 * for a beat once a refresh has started.
 */
const MIN_VISIBLE_MS = 700;

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

export function useRefresh(load: () => Promise<unknown>) {
  const [refreshing, setRefreshing] = useState(false);
  const inFlight = useRef(false);

  const onRefresh = useCallback(async () => {
    if (inFlight.current) return;
    inFlight.current = true;
    // iOS emits at the native pull threshold, before the JS callback.
    if (Platform.OS !== "ios") haptic("refresh");
    setRefreshing(true);
    const startedAt = Date.now();
    try {
      await load();
    } finally {
      const elapsed = Date.now() - startedAt;
      if (elapsed < MIN_VISIBLE_MS) {
        await wait(MIN_VISIBLE_MS - elapsed);
      }
      inFlight.current = false;
      setRefreshing(false);
    }
  }, [load]);

  return { refreshing, onRefresh };
}
