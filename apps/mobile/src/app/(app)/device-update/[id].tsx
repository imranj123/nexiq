import { useCallback, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { getDevice, getDeviceUpdate, updateDeviceOS, type Device, type DeviceUpdate } from "@/lib/api";
import { useLiveRefresh } from "@/lib/live-refresh";
import { DeviceUpdateView } from "@/components/device-update-view";

/**
 * The update sheet: the newer version a screen can take, what's new in it,
 * what happens when it installs, and Update now (or, for a screen that can't
 * reach the cloud, the phone carrying it over). The screen's page follows the
 * update once it starts.
 */
export default function DeviceUpdateScreen() {
  const { id = "" } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [device, setDevice] = useState<Device | null>(null);
  const [update, setUpdate] = useState<DeviceUpdate | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!id) return;
    try {
      const [dev, upd] = await Promise.all([getDevice(id), getDeviceUpdate(id)]);
      setDevice(dev);
      setUpdate(upd);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't load the update");
    } finally {
      setLoading(false);
    }
  }, [id]);

  // Presence flips while this sheet is open (a screen reconnects, or drops
  // off to install). A single load left "offline" on screen after it was back.
  useLiveRefresh(load, 5_000);

  async function install() {
    setBusy(true);
    setError("");
    try {
      await updateDeviceOS(id);
      router.back(); // the screen's page shows the steps from here
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't start the update");
    } finally {
      setBusy(false);
    }
  }

  return (
    <DeviceUpdateView
      loading={loading}
      device={device}
      update={update}
      busy={busy}
      error={error}
      onBack={router.back}
      onRetry={() => void load()}
      onDismissError={() => setError("")}
      onInstall={() => void install()}
      onUpdateFromPhone={() => router.push(`/(app)/update/${id}` as never)}
      onHistory={() => router.push(`/(app)/device-updates/${id}` as never)}
    />
  );
}
