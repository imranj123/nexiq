import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useEffect, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { listDeviceUpdates, type UpdateAttempt } from "@/lib/api";
import { UpdateHistoryView } from "@/components/update-history-view";
import { useRefresh } from "@/components/m3/use-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

/** A screen's updates, newest first. */
export default function DeviceUpdatesScreen() {
  usePaletteRevision();
  const { id = "" } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [attempts, setAttempts] = useCached<UpdateAttempt[]>(`device-updates:${id}`, []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached(`device-updates:${id}`));
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      setAttempts(await listDeviceUpdates(id));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't load the history");
    } finally {
      setLoading(false);
    }
  }, [id, setAttempts]);

  const { refreshing, onRefresh } = useRefresh(load);
  useEffect(() => { void load(); }, [load]);

  return (
    <UpdateHistoryView
      loading={loading}
      attempts={attempts}
      error={error}
      refreshing={refreshing}
      onRefresh={onRefresh}
      onBack={router.back}
      onRetry={load}
      onDismissError={() => setError("")}
    />
  );
}
