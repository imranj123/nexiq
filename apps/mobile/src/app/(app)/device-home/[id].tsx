import { useCallback, useRef, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import {
  M3Banner,
  M3Button,
  M3Row,
  M3Screen,
  M3Section,
  M3Skeleton,
} from "@/components/m3";
import { useLiveRefresh } from "@/lib/live-refresh";
import { homeDelivery } from "@/lib/os1-status";
import { ApiError, getDevice, updateDevice, type Device } from "@/lib/api";

const labels: Record<string, string> = {
  playback: "Playback",
  network: "Network",
  cloud: "Cloud",
  output: "Output",
  storage: "Storage",
  settings: "Settings",
};

type Preferences = NonNullable<Device["home_preferences"]>;
const initial: Preferences = {
  show_home: true,
  show_top_shelf: true,
  tiles: Object.keys(labels),
};

export default function DeviceHomePreferences() {
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [device, setDevice] = useState<Device>();
  const [draft, setDraft] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [dirty, setDirty] = useState(false);
  const baseVersion = useRef<number | undefined>(undefined);
  const accept = (next: Device) => {
    setDevice(next);
    if (!dirty) {
      setDraft(next.home_preferences ?? initial);
      baseVersion.current = next.home_preferences_version;
    }
  };
  const load = useCallback(async () => {
    try {
      accept(await getDevice(id));
    } catch (error) {
      setMessage(
        error instanceof Error ? error.message : "Couldn’t load the display.",
      );
    }
  }, [id, dirty]);
  useLiveRefresh(load, 3000);

  async function save(value: Preferences | null) {
    if (!device || device.home_preferences_version === undefined || busy)
      return;
    setBusy(true);
    try {
      const next = await updateDevice(
        id,
        { home_preferences: value },
        baseVersion.current,
      );
      baseVersion.current = next.home_preferences_version;
      setDevice(next);
      setDraft(next.home_preferences ?? initial);
      setDirty(false);
      setMessage("Saved. The display applies the change on its next sync.");
    } catch (error) {
      if (error instanceof ApiError && error.status === 412) {
        const latest = await getDevice(id);
        baseVersion.current = latest.home_preferences_version;
        setDevice(latest);
        setDraft(latest.home_preferences ?? initial);
        setDirty(false);
      }
      setMessage(
        error instanceof Error
          ? error.message
          : "Couldn’t save Home preferences.",
      );
    } finally {
      setBusy(false);
    }
  }

  function move(index: number, step: number) {
    setDirty(true);
    const tiles = [...draft.tiles];
    [tiles[index], tiles[index + step]] = [tiles[index + step], tiles[index]];
    setDraft({ ...draft, tiles });
  }

  const order = [
    ...draft.tiles,
    ...Object.keys(labels).filter((tile) => !draft.tiles.includes(tile)),
  ];
  return (
    <M3Screen
      title="Home preferences"
      subtitle={device?.name}
      onBack={router.back}
      busy={busy}
      snackbar={
        device && message
          ? { message, onDismiss: () => setMessage("") }
          : undefined
      }
    >
      {!device ? (
        message ? (
          <M3Banner message={message} onRetry={() => void load()} />
        ) : (
          <M3Skeleton variant="detail" />
        )
      ) : (
        <>
          <M3Row
            index={0}
            count={1}
            title="Display sync"
            meta={
              dirty ? "Unsaved changes on this phone" : homeDelivery(device)
            }
          />
          <M3Section
            label={
              device.home_preferences
                ? "Managed by your organization"
                : "Managed on the display"
            }
          />
          <M3Row
            index={0}
            count={2}
            title="Open Home with the remote"
            meta={draft.show_home ? "On" : "Off"}
            onPress={() => {
              setDirty(true);
              setDraft({ ...draft, show_home: !draft.show_home });
            }}
          />
          <M3Row
            index={1}
            count={2}
            title="Show the playback row"
            meta={draft.show_top_shelf ? "On" : "Off"}
            onPress={() => {
              setDirty(true);
              setDraft({ ...draft, show_top_shelf: !draft.show_top_shelf });
            }}
          />
          <M3Section label="Tile order" />
          {order.map((tile, index) => {
            const visible = index < draft.tiles.length;
            return (
              <M3Row
                key={tile}
                index={index}
                count={order.length}
                title={labels[tile] ?? tile}
                meta={
                  tile === "settings"
                    ? "Always shown"
                    : visible
                      ? "Shown"
                      : "Hidden"
                }
                actions={
                  <>
                    {tile !== "settings" && (
                      <M3Button
                        title={visible ? "Hide" : "Show"}
                        onPress={() => {
                          setDirty(true);
                          setDraft({
                            ...draft,
                            tiles: visible
                              ? draft.tiles.filter((item) => item !== tile)
                              : [...draft.tiles, tile],
                          });
                        }}
                      />
                    )}
                    {visible && index > 0 && (
                      <M3Button
                        title="Move up"
                        onPress={() => move(index, -1)}
                      />
                    )}
                    {visible && index < draft.tiles.length - 1 && (
                      <M3Button
                        title="Move down"
                        onPress={() => move(index, 1)}
                      />
                    )}
                  </>
                }
              />
            );
          })}
          <M3Button
            title="Save Home preferences"
            onPress={() => void save(draft)}
            disabled={busy}
          />
          {device.home_preferences && (
            <M3Button
              title="Manage on the display"
              onPress={() => void save(null)}
              disabled={busy}
            />
          )}
        </>
      )}
    </M3Screen>
  );
}
