import { useCallback, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { getDevice, getDeviceUpdate, updateDeviceOS, type Device, type DeviceUpdate } from "@/lib/api";
import { useLiveRefresh } from "@/lib/live-refresh";
import { notesLines } from "@/lib/update-steps";
import { formatBytes } from "@/components/device-format";
import { M3Button, M3Empty, M3Loading, M3Row, M3Screen, M3Section } from "@/components/m3";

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

  if (loading) {
    return (
      <M3Screen title="Software Update" onBack={router.back}>
        <M3Loading label="Loading the update…" />
      </M3Screen>
    );
  }

  const rel = update?.available;
  if (!device || !update || !rel) {
    return (
      <M3Screen
        title="Software Update"
        onBack={router.back}
        snackbar={{ message: error, actionLabel: "Retry", onAction: () => void load(), onDismiss: () => setError("") }}
      >
        {error ? (
          <M3Empty
            icon={require("@/assets/icons/wifi_off.xml")}
            title="Can’t check for updates"
            body="NEXIQ didn’t answer. Check your connection and try again."
          />
        ) : (
          <M3Empty
            icon={require("@/assets/icons/check_circle.xml")}
            title="Up to date"
            body={update?.version ? `This screen runs ${update.version}, the newest on its channel.` : "Nothing newer is available."}
          />
        )}
      </M3Screen>
    );
  }

  const notes = notesLines(rel.notes);
  const released = rel.ready_at ? new Date(rel.ready_at).toLocaleDateString() : undefined;
  const current = update.version || "its current version";
  const name = device.name || "This screen";
  const installing = update.in_progress;

  return (
    <M3Screen
      title={`NEXIQ OS ${rel.version}`}
      subtitle={[released ? `Released ${released}` : undefined, rel.size ? formatBytes(rel.size) : undefined]
        .filter(Boolean)
        .join(" · ")}
      onBack={router.back}
      busy={busy}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
      footer={
        <>
          {installing ? (
            <M3Row
              index={0}
              count={1}
              title={`Installing ${installing.version}`}
              meta="The screen's page shows how far along it is."
              leadingIcon={require("@/assets/icons/system_update.xml")}
            />
          ) : device.online ? null : (
            <M3Row
              index={0}
              count={1}
              title={`${name} is offline`}
              meta="Update now needs the cloud. Carry it from this phone, or wait until the screen is back."
              leadingIcon={require("@/assets/icons/wifi_off.xml")}
            />
          )}
          {!installing && device.online ? (
            <M3Button title="Update now" onPress={() => void install()} />
          ) : null}
          {!installing && update.download_url ? (
            <M3Button
              title="Update from this phone"
              variant={device.online ? "outlined" : "filled"}
              onPress={() => router.push(`/(app)/update/${id}` as never)}
            />
          ) : null}
        </>
      }
    >
      <M3Section label="What's new" />
      {notes.length ? (
        notes.map((line, index) => (
          <M3Row
            key={`${index}-${line}`}
            index={index}
            count={notes.length}
            title={line}
            leadingIcon={require("@/assets/icons/check_circle.xml")}
          />
        ))
      ) : (
        <M3Row index={0} count={1} title="Improvements and fixes" />
      )}

      <M3Section label="What happens" />
      <M3Row
        index={0}
        count={3}
        title="It downloads while the screen plays"
        meta={rel.size ? `${formatBytes(rel.size)}, checked before it installs.` : "Checked before it installs."}
        leadingIcon={require("@/assets/icons/system_update.xml")}
      />
      <M3Row
        index={1}
        count={3}
        title="The screen restarts once"
        meta="About two minutes of nothing on the TV, in its update window if it has one."
        leadingIcon={require("@/assets/icons/restart_alt.xml")}
      />
      <M3Row
        index={2}
        count={3}
        title="It goes back if anything's wrong"
        meta={`If ${rel.version} doesn't start properly, the screen returns to ${current} on its own.`}
        leadingIcon={require("@/assets/icons/history.xml")}
      />
    </M3Screen>
  );
}
