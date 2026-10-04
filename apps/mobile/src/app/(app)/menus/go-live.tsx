import { useCallback, useMemo, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { M3Button, M3Loading, M3Row, M3Screen, M3Section } from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { useAuth } from "@/lib/auth";
import { getMenu, listDevices, type Device } from "@/lib/api";
import { screenDeliveryStatus } from "@/lib/delivery-status";
import { useLiveRefresh } from "@/lib/live-refresh";
import { assignMenuToScreens } from "@/lib/menu-screens";
import { menuReadyForScreens } from "@/lib/menu-state";
import { atLeast } from "@/lib/playlist";
import { isConflict, ApiError } from "@/lib/api";
import { isCached, useCached } from "@/lib/screen-cache";

/** Menu → screens (all-the-time layout assignment via Cloud). */
export default function MenuGoLiveScreen() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const { session } = useAuth();
  const publisher = atLeast(session?.role, "publisher");
  const [menuName, setMenuName] = useState("");
  const [devices, setDevices] = useCached<Device[]>("fleet:devices", []);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("fleet:devices"));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      const [menu, devs] = await Promise.all([getMenu(id), listDevices()]);
      setMenuName(menu.name);
      const ready = menuReadyForScreens(menu);
      if (!ready.ok) setError(ready.reason);
      setDevices(devs);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load");
    } finally {
      setLoading(false);
    }
  }, [id, setDevices]);

  const { refreshing, onRefresh } = useRefresh(load);
  useLiveRefresh(load, 8_000);

  const toggle = (deviceId: string) => {
    setSelected((cur) => {
      const next = new Set(cur);
      if (next.has(deviceId)) next.delete(deviceId);
      else next.add(deviceId);
      return next;
    });
  };

  const chosen = useMemo(
    () => devices.filter((d) => selected.has(d.id)),
    [devices, selected],
  );

  async function apply() {
    if (!id || !publisher) return;
    setBusy(true);
    setError("");
    setDone(null);
    try {
      const menu = await getMenu(id);
      const { outcomes } = await assignMenuToScreens(menu, chosen);
      const ok = outcomes.filter((o) => o.ok).length;
      const fail = outcomes.length - ok;
      setDone(
        fail === 0
          ? `Updated ${ok} screen${ok === 1 ? "" : "s"}. Delivery may take a minute.`
          : `${ok} updated, ${fail} failed. Check permissions or try again.`,
      );
    } catch (err) {
      if (isConflict(err)) setError("The menu changed on another device. Go back and try again.");
      else if (err instanceof ApiError && err.status === 403) {
        setError("You don't have permission to update those screens.");
      } else {
        setError(err instanceof Error ? err.message : "Go live failed");
      }
    } finally {
      setBusy(false);
    }
  }

  return (
    <M3Screen
      title="Show on screens"
      subtitle={menuName ? `Menu · ${menuName}` : undefined}
      onBack={router.back}
      busy={busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
    >
      {loading ? (
        <M3Loading label="Loading screens…" />
      ) : (
        <>
          {done ? <M3Section label={done} /> : null}
          {!publisher ? (
            <M3Section label="Publishers can assign menus to screens." />
          ) : (
            <>
              <M3Section label="Choose screens" />
              {devices.map((device, index) => {
                const delivery = screenDeliveryStatus(device);
                return (
                  <M3Row
                    key={device.id}
                    index={index}
                    count={devices.length}
                    title={device.name || device.id}
                    meta={selected.has(device.id) ? "Selected · " + delivery.label : delivery.label}
                    badge={{
                      label: device.online ? "Online" : "Offline",
                      tone: device.online ? "positive" : "neutral",
                    }}
                    onPress={() => toggle(device.id)}
                  />
                );
              })}
              <M3Button
                title={`Go live to ${chosen.length} screen${chosen.length === 1 ? "" : "s"}`}
                disabled={chosen.length === 0 || !!error}
                onPress={() => void apply()}
              />
              <M3Section label="Daypart schedules: use Admin for now." />
            </>
          )}
        </>
      )}
    </M3Screen>
  );
}
