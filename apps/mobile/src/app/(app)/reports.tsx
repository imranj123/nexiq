import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useEffect, useState } from "react";
import { useRouter } from "expo-router";
import {
  getPlaysReport,
  getUptimeReport,
  type PlaysSummary,
  type UptimeDevice,
} from "@/lib/api";
import { ReportsView } from "@/components/reports-view";
import { useRefresh } from "@/components/m3/use-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

const EMPTY_SUMMARY: PlaysSummary = {
  total_plays: 0,
  devices: 0,
  coverage_pct: 0,
};

export default function ReportsScreen() {
  usePaletteRevision();
  const router = useRouter();
  const [summary, setSummary] = useCached<PlaysSummary>("reports:plays", EMPTY_SUMMARY);
  const [uptime, setUptime] = useCached<UptimeDevice[]>("reports:uptime", []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("reports:uptime"));
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setError("");
    try {
      const [playsRes, uptimeRes] = await Promise.all([
        getPlaysReport(),
        getUptimeReport(),
      ]);
      setSummary(playsRes.summary ?? EMPTY_SUMMARY);
      setUptime(uptimeRes.devices ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load reports");
    } finally {
      setLoading(false);
    }
  }, [setSummary, setUptime]);

  const { refreshing, onRefresh } = useRefresh(load);

  useEffect(() => {
    void load();
  }, [load]);

  // Each platform draws its own; on iOS Metro resolves this to
  // `components/ios/reports-view.tsx`.
  return (
    <ReportsView
      loading={loading}
      summary={summary}
      uptime={uptime}
      error={error}
      onRetry={load}
      onDismissError={() => setError("")}
      refreshing={refreshing}
      onRefresh={onRefresh}
      onSelectScreen={(id) => router.push({ pathname: "/(app)/device/[id]", params: { id } })}
      onBack={router.back}
      onOpenUptime={() => router.push("/(app)/reports/uptime" as never)}
    />
  );
}
