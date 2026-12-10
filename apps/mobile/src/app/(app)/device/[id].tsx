import { performWithFeedback } from "@/lib/haptics";
import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useEffect, useRef, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import {
  commandDevice,
  getDevice,
  getDeviceUpdate,
  listDeviceUpdates,
  listLayouts,
  listPlaylists,
  rebootDevice,
  type RemoteAction,
  type RemoteDelivery,
  updateDevice,
  type Device,
  type DeviceUpdate,
  type UpdateAttempt,
  type Layout,
  type Playlist,
} from "@/lib/api";
import { useRefresh } from "@/components/m3/use-refresh";
import { DeviceDetailView } from "@/components/device-detail-view";
import { deviceHealth } from "@/components/device-format";
import { useAuth } from "@/lib/auth";
import { useLiveRefresh } from "@/lib/live-refresh";
import { isCached, useCached } from "@/lib/screen-cache";
import { useScreenLink } from "@/lib/use-screen-link";

/** Roles that may change a screen's Wi-Fi (the cloud checks the same). */
const CAN_CHANGE_WIFI = new Set(["owner", "admin"]);

/** How often to follow an update that is running. */
const UPDATE_POLL_MS = 3000;

/**
 * A screen's detail. This route owns the data and the calls to the cloud; the
 * view — `@/components/device-detail-view`, which Metro resolves to
 * `components/ios/device-detail-view.tsx` on iOS — owns how it looks.
 */
export default function DeviceDetailScreen() {
  usePaletteRevision();
  const { me } = useAuth();
  const canManage = me?.role === "owner" || me?.role === "admin";
  const { id } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [device, setDevice] = useCached<Device | null>(`device:${id}`, null);
  const [playlists, setPlaylists] = useCached<Playlist[]>("playlists", []);
  const [layouts, setLayouts] = useCached<Layout[]>("layouts:usable", []);
  const [update, setUpdate] = useCached<DeviceUpdate | null>(`device-update:${id}`, null);
  const [lastUpdate, setLastUpdate] = useCached<UpdateAttempt | null>(`device-last-update:${id}`, null);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached(`device:${id}`));
  const [error, setError] = useState("");
  const [working, setWorking] = useState(false);
  const link = useScreenLink(id, !!device?.online);

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      const [dev, pls, lays] = await Promise.all([
        getDevice(id),
        listPlaylists(),
        listLayouts(),
      ]);
      setDevice(dev);
      setPlaylists(pls);
      setLayouts(lays.filter((l) => !l.is_template));
      // The software card is extra: a screen that can't say still shows.
      const [upd, history] = await Promise.all([
        getDeviceUpdate(id).catch(() => null),
        listDeviceUpdates(id).catch(() => [] as UpdateAttempt[]),
      ]);
      setUpdate(upd);
      setLastUpdate(history[0] ?? null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load device");
    } finally {
      setLoading(false);
    }
  }, [id, setDevice, setPlaylists, setLayouts, setUpdate, setLastUpdate]);

  const { refreshing, onRefresh } = useRefresh(load);

  // Live on return from other pages, and while visible, for state and stats.
  useLiveRefresh(load, 5_000);

  // Follow an update while it runs; when it ends, reload for how it ended and
  // the version the screen now runs.
  const updating = !!update?.in_progress;
  const wasUpdating = useRef(false);
  useEffect(() => {
    if (wasUpdating.current && !updating) void load();
    wasUpdating.current = updating;
    if (!id || !updating) return;
    const timer = setInterval(() => {
      void getDeviceUpdate(id)
        .then(setUpdate)
        .catch(() => {});
    }, UPDATE_POLL_MS);
    return () => clearInterval(timer);
  }, [id, updating, load, setUpdate]);

  /** Runs one change against the cloud, holding `busy` and reporting failure. */
  async function change<T>(
    run: () => Promise<T>,
    failure: string,
  ): Promise<T | undefined> {
    setWorking(true);
    setError("");
    try {
      return await performWithFeedback(run);
    } catch (err) {
      setError(err instanceof Error ? err.message : failure);
      return undefined;
    } finally {
      setWorking(false);
    }
  }

  async function rename(name: string) {
    if (!id || !name || name === device?.name) return;
    const next = await change(
      () => updateDevice(id, { name }),
      "Rename failed",
    );
    if (next) setDevice(next);
  }

  async function assign(patch: {
    playlist_id?: string | null;
    layout_id?: string | null;
  }) {
    if (!id) return;
    const next = await change(() => updateDevice(id, patch), "Assign failed");
    if (next) setDevice(next);
  }

  async function assignOutput(port: string, choice: string | null) {
    if (!device || !canManage || working) return;
    const next = { ...device.output_assignments };
    if (choice === null) delete next[port];
    else if (choice === "none") next[port] = { kind: "none" };
    else {
      const [kind, ref] = choice.split(":");
      if ((kind !== "playlist" && kind !== "layout") || !ref) return;
      next[port] = { kind, ref };
    }
    const saved = await change(
      () => updateDevice(id, { output_assignments: next }, device.output_assignments_version ?? 0),
      "HDMI assignment failed",
    );
    if (saved) setDevice(saved);
  }

  async function remote(action: RemoteAction, output?: string): Promise<RemoteDelivery | null> {
    if (!id) return null;
    // Not `change`: a remote press must not put the whole page into a busy
    // state, or the pad locks between arrows.
    try {
      // The screen's own keys go Bluetooth first (P14); an HDMI output's
      // keys and Identify name the output, which only the cloud carries.
      return output ? await commandDevice(id, action, output) : await link.send(action);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "The screen didn't take that",
      );
      return null;
    }
  }

  async function reboot(): Promise<boolean> {
    if (!id) return false;
    const sent = await change(async () => {
      await rebootDevice(id);
      return true;
    }, "Reboot failed");
    return sent === true;
  }

  const layoutOptions = [
    { id: null, label: "None (playlist only)" },
    ...layouts.map((l) => ({
      id: l.id as string | null,
      label: `${l.name} · ${l.zones?.length ?? 0} zones`,
    })),
  ];
  const playlistOptions = [
    { id: null, label: "None" },
    ...playlists.map((p) => ({ id: p.id as string | null, label: p.name })),
  ];
  const outputOptions = [
    { id: null, label: "Use device default" },
    { id: "none", label: "No content" },
    ...playlists.filter((item) => item.status === "published")
      .map((item) => ({ id: `playlist:${item.id}`, label: `Playlist · ${item.name}` })),
    ...layouts.filter((item) => item.status === "published")
      .map((item) => ({ id: `layout:${item.id}`, label: `Layout · ${item.name}` })),
  ];
  const hdmi = deviceHealth(device?.telemetry).hdmi;
  const outputControls = device?.capabilities.includes("outputs.independent")
    ? [...new Set([...hdmi.map(({ port }) => port), ...Object.keys(device.output_assignments ?? {})])]
      .map((port) => {
        const assignment = device.output_assignments?.[port];
        const selected = assignment?.ref ? `${assignment.kind}:${assignment.ref}` : assignment?.kind ?? null;
        const activeSecondary = hdmi.some(
          (item) => item.port === port && item.active && item.presenting && !item.primary,
        );
        return {
          port, selected,
          label: outputOptions.find((option) => option.id === selected)?.label ?? "Previously assigned content",
          remote: device.online && activeSecondary && !!assignment,
        };
      })
    : [];

  return (
    <DeviceDetailView
      loading={loading}
      device={device}
      error={error}
      onRetry={load}
      onDismissError={() => setError("")}
      refreshing={refreshing}
      onRefresh={onRefresh}
      busy={working}
      layoutOptions={layoutOptions}
      playlistOptions={playlistOptions}
      outputOptions={outputOptions}
      outputControls={outputControls}
      onAssignOutput={canManage ? assignOutput : undefined}
      onRename={rename}
      onAssign={assign}
      onReboot={reboot}
      onRemote={remote}
      onRemoteOpen={(open) => (open ? link.open() : link.close())}
      remoteVia={link.via}
      onChangeWifi={
        me?.role && CAN_CHANGE_WIFI.has(me.role)
          ? () => router.push({ pathname: "/(app)/device-wifi/[id]", params: { id } })
          : undefined
      }
      update={update}
      lastUpdate={lastUpdate}
      onSystemSettings={canManage ? () => router.push({ pathname: "/(app)/device-system", params: { id } } as never) : undefined}
      onHomePreferences={canManage && device?.home_preferences_version !== undefined ? () => router.push(`/(app)/device-home/${id}` as never) : undefined}
      onOpenUpdate={() => router.push(`/(app)/device-update/${id}` as never)}
      onOpenLayout={() =>
        router.push(
          (device?.layout_id
            ? `/(app)/layouts/${device.layout_id}`
            : "/(app)/layouts") as never,
        )
      }
      onBack={router.back}
    />
  );
}
