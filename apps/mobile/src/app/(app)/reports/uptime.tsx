import { useCallback, useEffect, useState } from "react";
import { useRouter } from "expo-router";
import { UptimeView } from "@/components/uptime-view";
import { useRefresh } from "@/components/m3/use-refresh";
import { getUptimeReport, type UptimeDevice } from "@/lib/api";
import { prioritizeUptime } from "@/lib/reports";

export default function UptimeScreen() {
  const router = useRouter();
  const [devices, setDevices] = useState<UptimeDevice[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(0);
  const load = useCallback(async () => {
    setError("");
    try { setDevices((await getUptimeReport()).devices ?? []); }
    catch (err) { setError(err instanceof Error ? err.message : "Couldn't load uptime"); }
    finally { setLoading(false); }
  }, []);
  useEffect(() => { void load(); }, [load]);
  const { refreshing, onRefresh } = useRefresh(load);
  const matches = prioritizeUptime(devices).filter(device => `${device.name} ${device.device_id}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  const pages = Math.max(1, Math.ceil(matches.length / 20));
  const currentPage = Math.min(page, pages - 1);
  const visible = matches.slice(currentPage * 20, (currentPage + 1) * 20);
  return (
    <UptimeView
      loading={loading}
      error={error}
      refreshing={refreshing}
      onRefresh={onRefresh}
      onBack={router.back}
      onRetry={load}
      onDismissError={() => setError("")}
      query={query}
      onQuery={(value) => { setQuery(value); setPage(0); }}
      total={devices.length}
      matches={matches}
      visible={visible}
      page={currentPage}
      pages={pages}
      onPage={setPage}
      onOpen={(id) => router.push({ pathname: "/(app)/device/[id]", params: { id } })}
    />
  );
}
