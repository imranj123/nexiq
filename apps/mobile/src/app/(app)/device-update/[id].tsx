import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useRef, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { getDevice, getDeviceUpdate, listDeviceUpdates, updateDeviceOS, type Device, type DeviceUpdate, type UpdateAttempt } from "@/lib/api";
import { useLiveRefresh } from "@/lib/live-refresh";
import { useRefresh } from "@/components/m3/use-refresh";
import { DeviceUpdateView } from "@/components/device-update-view";
import { isCached, useCached } from "@/lib/screen-cache";

/** Versions, downloads and live repair feedback stay together on a native stack page. */
export default function DeviceUpdateScreen() {
  usePaletteRevision();
  const { id = "" } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [device, setDevice] = useCached<Device | null>(`device:${id}`, null);
  const [update, setUpdate] = useCached<DeviceUpdate | null>(`device-update:${id}`, null);
  const [lastUpdate, setLastUpdate] = useCached<UpdateAttempt | null>(`device-last-update:${id}`, null);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached(`device-update:${id}`));
  const [busy, setBusy] = useState(false);
  const [checkedAt, setCheckedAt] = useState<number | null>(null);
  const starting = useRef(false);
  const updateRevision = useRef(0);
  const checkSequence = useRef(0);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!id) {
      setError("Screen not found");
      setLoading(false);
      return;
    }
    const revision = updateRevision.current;
    const sequence = ++checkSequence.current;
    try {
      const [dev, upd, history] = await Promise.all([
        getDevice(id), getDeviceUpdate(id), listDeviceUpdates(id).catch(() => [] as UpdateAttempt[]),
      ]);
      // A check started before install acceptance must not erase its progress.
      if (revision !== updateRevision.current || sequence !== checkSequence.current) return;
      setDevice(dev);
      setUpdate(upd);
      setLastUpdate(history[0] ?? null);
      setCheckedAt(Date.now());
      setError("");
    } catch (err) {
      if (revision === updateRevision.current && sequence === checkSequence.current) setError(err instanceof Error ? err.message : "Couldn't load the update");
    } finally {
      if (sequence === checkSequence.current) setLoading(false);
    }
  }, [id, setDevice, setUpdate, setLastUpdate]);

  // Presence flips while this page is open (a screen reconnects, or drops
  // off to install). A single load left "offline" on screen after it was back.
  useLiveRefresh(load, 5_000);
  const { refreshing, onRefresh } = useRefresh(load);

  async function install() {
    if (starting.current || update?.in_progress || !device?.online || !update?.available || !update.can_update) return;
    starting.current = true;
    setBusy(true);
    setError("");
    try {
      const attempt = await updateDeviceOS(id);
      updateRevision.current += 1;
      setUpdate((current) => current ? { ...current, in_progress: attempt } : current);
      // Stay here: the next live refresh follows download, restart and final outcome.
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't start the update");
    } finally {
      starting.current = false;
      setBusy(false);
    }
  }

  return (
    <DeviceUpdateView
      loading={loading}
      device={device}
      update={update}
      lastUpdate={lastUpdate}
      checkedAt={checkedAt}
      busy={busy}
      refreshing={refreshing}
      onRefresh={() => void onRefresh()}
      error={error}
      onBack={router.back}
      onRetry={() => void load()}
      onDismissError={() => setError("")}
      onInstall={() => void install()}
      onUpdateFromPhone={() => router.push(`/(app)/update/${id}` as never)}
      onSideload={() => router.push(`/(app)/update/${id}` as never)}
      onHistory={() => router.push(`/(app)/device-updates/${id}` as never)}
    />
  );
}
