import { useNearbySetup } from "@/lib/use-nearby-setup";
import { useCallback, useMemo, useRef, useState } from "react";
import { View, StyleSheet } from "react-native";
import { useRouter } from "expo-router";
import {
  listDevices,
  listPlaylists,
  type Device,
  type Playlist,
} from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useRefresh } from "@/components/m3/use-refresh";
import { publishFleetSnapshot } from "@/components/fleet-widget";
import { FleetList } from "@/components/fleet-list";
import type { FleetFilter } from "@/components/fleet-list-types";
import { usePalette } from "@/theme/use-palette";
import { billingNotice, billingNoticeTitle } from "@/lib/billing";
import { atLeast } from "@/lib/playlist";
import { relativeTime } from "@/lib/relative-time";
import { fleetUpdates } from "@/lib/update-steps";
import { useLiveRefresh } from "@/lib/live-refresh";
import { isCached, useCached } from "@/lib/screen-cache";
import { useArrivals } from "@/lib/arrivals";
import { fleetAttentionCount, screenDeliveryStatus } from "@/lib/delivery-status";

function formatLastSeen(iso: string | null): string {
  return relativeTime(iso);
}

export default function FleetScreen() {
  useNearbySetup();
  const palette = usePalette();
  const router = useRouter();
  const { me } = useAuth();
  // Opens on the fleet it last showed, and refreshes behind it.
  const [devices, setDevices] = useCached<Device[]>("fleet:devices", []);
  const [playlists, setPlaylists] = useCached<Playlist[]>("fleet:playlists", []);
  const [updatedAt, setUpdatedAt] = useCached<number | null>("fleet:updated", null);
  const [loading, setLoading] = useState(() => !isCached("fleet:devices"));
  // A screen that joins the fleet (just linked) animates in; the rest don't.
  const freshIds = useArrivals(
    devices.map((device) => device.id),
    !loading,
  );
  const [error, setError] = useState("");
  const [filter, setFilter] = useState<FleetFilter>("all");

  // An error dismissed while the cloud is still down stays dismissed: the
  // live refresh fails every few seconds and would bring it straight back.
  const dismissed = useRef("");

  const load = useCallback(async () => {
    try {
      const [devs, pls] = await Promise.all([listDevices(), listPlaylists()]);
      setDevices(devs);
      setPlaylists(pls);
      setUpdatedAt(Date.now());
      setError("");
      dismissed.current = "";
      // The home-screen widget (Android's Glance widget, or iOS's WidgetKit one)
      // cannot call the API itself, so hand it what this screen just loaded.
      publishFleetSnapshot(
        devs.map((device) => ({
          id: device.id,
          name: device.name,
          online: device.online,
          meta: device.playlist_id
            ? (pls.find((p) => p.id === device.playlist_id)?.name ?? "")
            : "No playlist",
        })),
      );
    } catch (err) {
      const message = err instanceof Error ? err.message : "Failed to load fleet";
      if (message !== dismissed.current) setError(message);
    } finally {
      setLoading(false);
    }
  }, [setDevices, setPlaylists, setUpdatedAt]);

  const { refreshing, onRefresh } = useRefresh(load);

  // Live: on coming back into view (the setup sheet closing, back from a
  // screen) and every 5 s while it shows, so screens going on or offline
  // appear without pulling to refresh.
  useLiveRefresh(load, 5_000);

  const playlistName = useCallback(
    (id: string | null) => {
      if (!id) return "No playlist";
      return playlists.find((p) => p.id === id)?.name ?? id;
    },
    [playlists],
  );

  const venue = me
    ? {
        name: me.workspaces?.[0]?.name ?? me.org?.name ?? "Your venue",
        org: me.org?.name,
      }
    : undefined;

  const filtered = useMemo(() => {
    if (filter === "online") return devices.filter((d) => d.online);
    if (filter === "offline") return devices.filter((d) => !d.online);
    return devices;
  }, [devices, filter]);

  const onlineCount = devices.filter((d) => d.online).length;

  return (
    <View style={[styles.container, { backgroundColor: palette.background }]}>
      <FleetList
        onlineIds={devices.filter(device => device.online).map(device => device.id)}
        devices={filtered}
        total={devices.length}
        onlineCount={onlineCount}
        filter={filter}
        onFilterChange={setFilter}
        playlistName={playlistName}
        deliveryLabel={(device) => screenDeliveryStatus(device).label}
        attentionCount={fleetAttentionCount(devices)}
        lastSeen={formatLastSeen}
        loading={loading}
        refreshing={refreshing}
        onRefresh={onRefresh}
        onSelect={(id) =>
          router.push({ pathname: "/(app)/device/[id]", params: { id } })
        }
        error={error}
        onRetry={load}
        onDismissError={() => {
          dismissed.current = error;
          setError("");
        }}
        venue={venue}
        updatedAt={updatedAt}
        freshIds={freshIds}
        notice={billingNotice(me?.org?.billing)}
        noticeTitle={billingNoticeTitle(me?.org?.billing)}
        onNotice={atLeast(me?.role, "admin") ? () => router.push("/(app)/billing" as never) : undefined}
        updates={(() => {
          const u = fleetUpdates(devices);
          return u
            ? { ...u, onPress: () => router.push(`/(app)/device-update/${u.deviceId}` as never) }
            : undefined;
        })()}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  // The background is applied inline: it follows the wallpaper, and a
  // StyleSheet entry is evaluated once.
  container: { flex: 1 },
});
