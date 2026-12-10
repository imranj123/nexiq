import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useMemo, useState } from "react";
import { useRouter } from "expo-router";
import { createPlaylist, listPlaylists, type Playlist } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { atLeast } from "@/lib/playlist";
import { PlaylistsView } from "@/components/playlists-view";
import type { PlaylistFilter } from "@/components/playlists-view-types";
import { M3PromptDialog } from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { useLiveRefresh } from "@/lib/live-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

type Filter = PlaylistFilter;

/** The organization's playlists: what they hold, and whether screens show them yet. */
export default function PlaylistsScreen() {
  usePaletteRevision();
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
    <PlaylistsView
      loading={loading}
      busy={busy}
      error={error}
      refreshing={refreshing}
      onRefresh={onRefresh}
      onRetry={load}
      onDismissError={() => setError("")}
      onBack={router.back}
      filter={filter}
      onFilter={setFilter}
      playlists={playlists}
      shown={shown}
      editor={editor}
      onOpen={(id) => router.push(`/(app)/playlists/${id}` as never)}
      onNew={() => setNaming(true)}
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
    />
  );
}
