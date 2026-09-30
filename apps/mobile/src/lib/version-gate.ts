import { useCallback, useEffect, useState } from "react";
import { AppState, Platform } from "react-native";
import * as Application from "expo-application";
import { getMeta } from "@/lib/api";

/** Whether version `a` ("1.4.0") is older than `b` ("1.10"). Missing parts count as 0. */
export function olderThan(a: string, b: string): boolean {
  const pa = a.split(".").map((n) => parseInt(n, 10) || 0);
  const pb = b.split(".").map((n) => parseInt(n, 10) || 0);
  for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
    const x = pa[i] ?? 0;
    const y = pb[i] ?? 0;
    if (x !== y) return x < y;
  }
  return false;
}

export interface VersionGate {
  /** This app is older than the cloud still supports: it must be updated first. */
  outdated: boolean;
  storeUrl?: string;
}

/**
 * Asks the cloud (GET /v1/meta) for the oldest app version it still supports,
 * at launch and whenever the app comes back to the foreground. Offline, or
 * on a platform the cloud says nothing about, the app carries on.
 */
export function useVersionGate(): VersionGate {
  const [gate, setGate] = useState<VersionGate>({ outdated: false });

  const check = useCallback(async () => {
    const current = Application.nativeApplicationVersion;
    if (!current || (Platform.OS !== "ios" && Platform.OS !== "android")) return;
    try {
      const meta = await getMeta();
      const release = Platform.OS === "ios" ? meta.mobile.ios : meta.mobile.android;
      const minimum = release.minimum;
      setGate({ outdated: !!minimum && olderThan(current, minimum), storeUrl: release.store_url || undefined });
    } catch {
      // Not reachable: never lock someone out over it.
    }
  }, []);

  useEffect(() => {
    void check();
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") void check();
    });
    return () => sub.remove();
  }, [check]);

  return gate;
}
