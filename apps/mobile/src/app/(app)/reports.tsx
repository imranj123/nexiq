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

const EMPTY_SUMMARY: PlaysSummary = {
  total_plays: 0,
  devices: 0,
  coverage_pct: 0,
};

export default function ReportsScreen() {
  const router = useRouter();
  const [summary, setSummary] = useState<PlaysSummary>(EMPTY_SUMMARY);
  const [uptime, setUptime] = useState<UptimeDevice[]>([]);
  const [loading, setLoading] = useState(true);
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
  }, []);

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
    />
  );
}
