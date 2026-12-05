import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { useCallback, useEffect, useRef, useState } from "react";
import { AppState } from "react-native";
import { useFocusEffect } from "expo-router";

/** A low-frequency target update; native views interpolate every frame. */
export function useFleetSignal(onlineIds: string[], loading: boolean) {
  const { reducedMotion: reduced } = useAccessibilityPreferences();
  const [phase, setPhase] = useState(false);
  const [connected, setConnected] = useState(false);
  const previous = useRef<Set<string> | null>(null);
  useFocusEffect(
    useCallback(() => {
      if (reduced) return;
      let timer: ReturnType<typeof setInterval> | undefined;
      const update = () => setPhase((value) => !value);
      const stop = () => {
        clearInterval(timer);
        timer = undefined;
      };
      const start = () => {
        if (!timer) {
          update();
          timer = setInterval(update, 6400);
        }
      };
      if (AppState.currentState === "active") start();
      const sub = AppState.addEventListener("change", (state) => {
        if (state === "active") start();
        else stop();
      });
      return () => {
        stop();
        sub.remove();
      };
    }, [reduced]),
  );
  const onlineKey = JSON.stringify(onlineIds);
  useEffect(() => {
    const ids: string[] = JSON.parse(onlineKey);
    // A new fleet snapshot starts or clears the native connection pulse.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setConnected(false);
    if (loading) {
      previous.current = null;
      return;
    }
    const cameOnline =
      previous.current !== null && ids.some((id) => !previous.current!.has(id));
    previous.current = new Set(ids);
    if (!cameOnline || reduced || AppState.currentState !== "active") return;
    setConnected(true);
    const timer = setTimeout(() => setConnected(false), 1200);
    return () => clearTimeout(timer);
  }, [onlineKey, loading, reduced]);
  return { phase, connected, reduced };
}
