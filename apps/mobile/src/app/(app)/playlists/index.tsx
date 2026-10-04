import { useCallback, useMemo, useState } from "react";
import { useRouter } from "expo-router";
import { createPlaylist, listPlaylists, type Playlist } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { atLeast, formatLoop, loopSeconds, stateLabel } from "@/lib/playlist";
import {
  M3Chip,
  M3ChipRow,
  M3Empty,
  M3Fab,
  M3Loading,
  M3PromptDialog,
  M3Row,
  M3Screen,
} from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { useLiveRefresh } from "@/lib/live-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

type Filter = "all" | "draft" | "published";

const FILTERS: { key: Filter; label: string }[] = [
  { key: "all", label: "All" },
  { key: "draft", label: "Drafts" },
  { key: "published", label: "Published" },
];

/** The organization's playlists: what they hold, and whether screens show them yet. */
export default function PlaylistsScreen() {
  const router = useRouter();
  const { session } = useAuth();
  const editor = atLeast(session?.role, "editor");
  const [playlists, setPlaylists] = useCached<Playlist[]>("playlists", []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("playlists"));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [filter, setFilter] = useState<Filter>("all");
  const [naming, setNaming] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      setPlaylists(await listPlaylists());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load playlists");
    } finally {
      setLoading(false);
    }
  }, [setPlaylists]);

  const { refreshing, onRefresh } = useRefresh(load);

  // Back from the editor, and every few seconds while this list shows, so a
  // playlist published elsewhere appears without a pull to refresh.
  useLiveRefresh(load, 5_000);

  const shown = useMemo(
    () => (filter === "all" ? playlists : playlists.filter((p) => p.status === filter)),
    [playlists, filter],
  );

  async function create(name: string) {
    setNaming(false);
    setBusy(true);
    setError("");
    try {
      const playlist = await createPlaylist(name, []);
      router.push(`/(app)/playlists/${playlist.id}` as never);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't create the playlist");
    } finally {
      setBusy(false);
    }
  }

  return (
    <M3Screen
      title="Playlists"
      subtitle="What your screens play, in order"
      onBack={router.back}
      busy={busy}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
      dialog={
        <M3PromptDialog
          visible={naming}
          title="New playlist"
          message="A sequence of images, videos and text slides. It stays a draft until it's published."
          label="Name"
          confirmLabel="Create"
          onConfirm={(name) => void create(name)}
          onDismiss={() => setNaming(false)}
        />
      }
      fab={
        editor ? (
          <M3Fab label="New playlist" icon={require("@/assets/icons/add.xml")} onPress={() => setNaming(true)} />
        ) : undefined
      }
    >
      <M3ChipRow>
        {FILTERS.map((f) => (
          <M3Chip key={f.key} label={f.label} selected={filter === f.key} onPress={() => setFilter(f.key)} />
        ))}
      </M3ChipRow>

      {loading ? (
        <M3Loading label="Loading playlists…" />
      ) : shown.length === 0 ? (
        <M3Empty
          icon={require("@/assets/icons/playlist_play.xml")}
          title={playlists.length === 0 ? "No playlists yet" : "Nothing here"}
          body={
            playlists.length === 0
              ? editor
                ? "Create one, then add media from your library or a text slide."
                : "An editor creates playlists; they show up here."
              : filter === "draft"
                ? "Every playlist has been published."
                : "No playlist has been published yet."
          }
        />
      ) : (
        shown.map((playlist, index) => {
          const count = playlist.items.length;
          const state = stateLabel(playlist);
          return (
            <M3Row
              key={playlist.id}
              index={index}
              count={shown.length}
              title={playlist.name}
              meta={`${count} ${count === 1 ? "item" : "items"} · ${formatLoop(loopSeconds(playlist.items))} a loop`}
              leadingIcon={require("@/assets/icons/playlist_play.xml")}
              badge={{
                label: state,
                tone: state === "Published" ? "positive" : state === "Draft" ? "neutral" : "warning",
              }}
              onPress={() => router.push(`/(app)/playlists/${playlist.id}` as never)}
            />
          );
        })
      )}
    </M3Screen>
  );
}
