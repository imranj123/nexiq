import { useCallback, useState } from "react";
import { useRouter } from "expo-router";
import { M3Empty, M3Loading, M3Row, M3Screen } from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { listSchedules, type Schedule } from "@/lib/api";
import { useLiveRefresh } from "@/lib/live-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

function targetLabel(s: Schedule): string {
  const parts: string[] = [];
  if (s.device_ids?.length) parts.push(`${s.device_ids.length} screen(s)`);
  if (s.group_ids?.length) parts.push(`${s.group_ids.length} group(s)`);
  return parts.join(" · ") || "No targets";
}

/** Read-only schedule list (Cloud authoritative). */
export default function SchedulesScreen() {
  const router = useRouter();
  const [rows, setRows] = useCached<Schedule[]>("schedules", []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("schedules"));
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setError("");
    try {
      setRows(await listSchedules());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load schedules");
    } finally {
      setLoading(false);
    }
  }, [setRows]);

  const { refreshing, onRefresh } = useRefresh(load);
  useLiveRefresh(load, 15_000);

  return (
    <M3Screen
      title="Schedules"
      subtitle="Menu dayparts and timed content"
      onBack={router.back}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
    >
      {loading ? (
        <M3Loading label="Loading schedules…" />
      ) : rows.length === 0 ? (
        <M3Empty
          icon={require("@/assets/icons/widgets.xml")}
          title="No schedules"
          body="Menu dayparts are created in Admin Go Live."
        />
      ) : (
        rows.map((s, index) => (
          <M3Row
            key={s.id}
            index={index}
            count={rows.length}
            title={s.name}
            meta={`${s.start}–${s.end} · ${targetLabel(s)}${s.layout_id ? " · menu layout" : s.playlist_id ? " · playlist" : ""}`}
          />
        ))
      )}
    </M3Screen>
  );
}
