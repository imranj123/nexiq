import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useLocalSearchParams, usePreventRemove, useRouter } from "expo-router";
import {
  askToPublish,
  deletePlaylist,
  getPlaylist,
  isConflict,
  listMedia,
  publishPlaylist,
  updatePlaylist,
  type MediaAsset,
  type Playlist,
  type PlaylistItem,
} from "@/lib/api";
import { useAuth } from "@/lib/auth";
import {
  DEFAULT_ITEM_SEC,
  atLeast,
  formatLoop,
  itemFromMedia,
  loopSeconds,
  moveItem,
  publishable,
  stateLabel,
  textSlide,
} from "@/lib/playlist";
import {
  M3Button,
  M3Dialog,
  M3Empty,
  M3FabMenu,
  M3Loading,
  M3Picker,
  M3PromptDialog,
  M3Row,
  M3Screen,
  M3Section,
} from "@/components/m3";
import { cached, isCached, useCached } from "@/lib/screen-cache";

/** Stands for "nothing chosen" in the pickers here, which pick an action or what to add. */
const NONE = "__none__";

type ItemAction = "up" | "down" | "duration" | "title" | "subtitle" | "remove";
type Prompt = "rename" | "duration" | "title" | "subtitle" | "ask";

/** The text a slide shows, for kind layout. */
function slideText(item: PlaylistItem): { title: string; subtitle: string } {
  const layout = (item.layout ?? {}) as { title?: unknown; subtitle?: unknown };
  return {
    title: typeof layout.title === "string" ? layout.title : "",
    subtitle: typeof layout.subtitle === "string" ? layout.subtitle : "",
  };
}

function itemIcon(item: PlaylistItem): number {
  if (item.kind === "video") return require("@/assets/icons/movie.xml");
  if (item.kind === "image") return require("@/assets/icons/image.xml");
  return require("@/assets/icons/text_fields.xml");
}

/**
 * One playlist: its items in play order, each with a sheet of what can be done
 * to it (move, how long it shows, its text, remove); media from the library and
 * text slides added at the end; then save, publish (or ask a publisher to), and
 * rename or delete. Edits stay here until saved, and are sent against the
 * version they started from, so someone else's change in between is never
 * overwritten.
 */
export default function PlaylistEditorScreen() {
  const { id = "" } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const { session } = useAuth();
  const editor = atLeast(session?.role, "editor");
  const publisher = atLeast(session?.role, "publisher");

  // Opens on the playlist as it was last saved, and refreshes behind it. Only
  // the saved copy is cached: the edits made here never are.
  const [playlist, setPlaylist] = useCached<Playlist | null>(`playlist:${id}`, null);
  const [name, setName] = useState(() => cached<Playlist>(`playlist:${id}`)?.name ?? "");
  const [items, setItems] = useState<PlaylistItem[]>(() => cached<Playlist>(`playlist:${id}`)?.items ?? []);
  const [dirty, setDirty] = useState(false);
  const [media, setMedia] = useCached<MediaAsset[]>("media:assets", []);
  const [loading, setLoading] = useState(() => !isCached(`playlist:${id}`));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [sheet, setSheet] = useState<"item" | "media" | null>(null);
  const [prompt, setPrompt] = useState<Prompt | null>(null);
  const [confirm, setConfirm] = useState<"delete" | "leave" | null>(null);
  const [selected, setSelected] = useState(-1);
  // The version these edits build on: the one loaded, then each of ours.
  // A stale cached version is refused as a conflict, which reloads.
  const version = useRef<number | undefined>(cached<Playlist>(`playlist:${id}`)?.version);
  const leave = useRef<(() => void) | null>(null);

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      const [pl, med] = await Promise.all([getPlaylist(id), listMedia()]);
      setPlaylist(pl);
      setName(pl.name);
      setItems(pl.items);
      setDirty(false);
      version.current = pl.version;
      setMedia(med);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load the playlist");
    } finally {
      setLoading(false);
    }
  }, [id, setPlaylist, setMedia]);

  useEffect(() => {
    void load();
  }, [load]);

  // Leaving with unsaved edits asks first, the back gesture included.
  usePreventRemove(dirty, ({ repeat }) => {
    leave.current = repeat;
    setConfirm("leave");
  });

  const mediaById = useMemo(() => new Map(media.map((m) => [m.id, m])), [media]);
  const addable = useMemo(
    () => media.filter((m) => (m.kind === "image" || m.kind === "video") && m.status === "ready"),
    [media],
  );

  function change(next: PlaylistItem[]) {
    setItems(next);
    setDirty(true);
  }

  function patchItem(index: number, patch: Partial<PlaylistItem>) {
    change(items.map((item, i) => (i === index ? { ...item, ...patch } : item)));
  }

  function itemTitle(item: PlaylistItem): string {
    if (item.kind === "layout" || !item.kind) return slideText(item).title || "Text slide";
    return (item.asset_id && mediaById.get(item.asset_id)?.name) || "Missing from the library";
  }

  function itemMeta(item: PlaylistItem): string {
    const kind = item.kind === "video" ? "Video" : item.kind === "image" ? "Image" : "Text slide";
    const sub = item.kind === "layout" || !item.kind ? slideText(item).subtitle : "";
    return [kind, formatLoop(item.duration_sec ?? DEFAULT_ITEM_SEC), sub].filter(Boolean).join(" · ");
  }

  /** Saves the edits, and returns false when they couldn't be. */
  async function persist(): Promise<boolean> {
    try {
      const saved = await updatePlaylist(id, { name: name.trim(), items }, version.current);
      version.current = saved.version;
      setPlaylist(saved);
      setItems(saved.items);
      setDirty(false);
      return true;
    } catch (err) {
      if (isConflict(err)) {
        await load();
        setError("Someone else changed this playlist, so yours wasn't saved. It now shows theirs.");
      } else {
        setError(err instanceof Error ? err.message : "Save failed");
      }
      return false;
    }
  }

  async function run(work: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await work();
    } finally {
      setBusy(false);
    }
  }

  const save = () =>
    run(async () => {
      if (await persist()) setNotice("Saved");
    });

  const publish = () =>
    run(async () => {
      if (dirty && !(await persist())) return;
      try {
        const done = await publishPlaylist(id, version.current);
        version.current = done.version;
        setPlaylist(done);
        setNotice("Published: screens showing it update now");
      } catch (err) {
        if (isConflict(err)) {
          await load();
          setError("Someone else changed this playlist first. Check it, then publish again.");
        } else {
          setError(err instanceof Error ? err.message : "Publish failed");
        }
      }
    });

  const ask = (note: string) =>
    run(async () => {
      setPrompt(null);
      if (dirty && !(await persist())) return;
      try {
        await askToPublish("playlist", id, note || undefined);
        setNotice("Sent for approval. You'll see the answer under Approvals.");
      } catch (err) {
        setError(err instanceof Error ? err.message : "Couldn't send it for approval");
      }
    });

  const remove = () =>
    run(async () => {
      setConfirm(null);
      try {
        await deletePlaylist(id, version.current);
        setDirty(false);
        leave.current = null;
        router.back();
      } catch (err) {
        if (isConflict(err)) await load();
        setError(err instanceof Error ? err.message : "Delete failed");
      }
    });

  function onItemAction(action: ItemAction) {
    setSheet(null);
    const index = selected;
    if (index < 0 || index >= items.length) return;
    if (action === "up" || action === "down") change(moveItem(items, index, action === "up" ? -1 : 1));
    else if (action === "remove") change(items.filter((_, i) => i !== index));
    else setPrompt(action);
  }

  function onPrompt(value: string) {
    const which = prompt;
    setPrompt(null);
    if (which === "rename") {
      setName(value);
      setDirty(true);
    } else if (which === "duration") {
      const sec = Number(value.replace(",", "."));
      if (!Number.isFinite(sec) || sec < 1 || sec > 86400) {
        setError("How long it shows is a number of seconds, from 1 to 86400.");
        return;
      }
      patchItem(selected, { duration_sec: sec });
    } else if (which === "title" || which === "subtitle") {
      const text = slideText(items[selected]);
      patchItem(selected, { layout: { ...text, [which]: value } });
    }
  }

  if (loading) {
    return (
      <M3Screen title="Playlist" onBack={router.back}>
        <M3Loading label="Loading playlist…" />
      </M3Screen>
    );
  }

  if (!playlist) {
    return (
      <M3Screen
        title="Playlist"
        onBack={router.back}
        snackbar={{ message: error, actionLabel: "Retry", onAction: () => void load(), onDismiss: () => setError("") }}
      >
        <M3Empty
          icon={error ? require("@/assets/icons/wifi_off.xml") : require("@/assets/icons/playlist_play.xml")}
          title={error ? "Can’t load this playlist" : "Playlist not found"}
          body={error ? "NEXIQ didn’t answer. Check your connection and try again." : "It may have been deleted."}
        />
      </M3Screen>
    );
  }

  const current = items[selected];
  const isSlide = !!current && (current.kind === "layout" || !current.kind);
  const itemActions: { id: ItemAction; label: string; icon: number }[] = current
    ? [
        ...(selected > 0 ? [{ id: "up" as const, label: "Move up", icon: require("@/assets/icons/arrow_upward.xml") }] : []),
        ...(selected < items.length - 1
          ? [{ id: "down" as const, label: "Move down", icon: require("@/assets/icons/arrow_downward.xml") }]
          : []),
        { id: "duration", label: `Show for… (${formatLoop(current.duration_sec ?? DEFAULT_ITEM_SEC)})`, icon: require("@/assets/icons/timer.xml") },
        ...(isSlide
          ? [
              { id: "title" as const, label: "Edit title", icon: require("@/assets/icons/edit.xml") },
              { id: "subtitle" as const, label: "Edit subtitle", icon: require("@/assets/icons/text_fields.xml") },
            ]
          : []),
        { id: "remove", label: "Remove", icon: require("@/assets/icons/delete.xml") },
      ]
    : [];
  const canPublish = items.length > 0 && publishable(playlist, dirty);
  const count = items.length;

  return (
    <M3Screen
      title={name || playlist.name}
      subtitle={`${stateLabel(playlist, dirty)} · ${count} ${count === 1 ? "item" : "items"} · ${formatLoop(loopSeconds(items))} a loop`}
      onBack={router.back}
      busy={busy}
      snackbar={{
        message: error || notice,
        actionLabel: error ? "Retry" : undefined,
        onAction: error ? load : undefined,
        onDismiss: () => {
          setError("");
          setNotice("");
        },
      }}
      sheet={
        <>
          <M3Picker
            visible={sheet === "item"}
            title={current ? itemTitle(current) : "Item"}
            options={itemActions.map((a) => ({ id: a.id, label: a.label, icon: a.icon }))}
            value={NONE}
            searchable={false}
            onChange={(action) => action && onItemAction(action as ItemAction)}
            onDismiss={() => setSheet(null)}
          />
          <M3Picker
            visible={sheet === "media"}
            title="Add from the library"
            options={addable.map((m) => ({
              id: m.id,
              label: m.name,
              meta: m.kind === "video" ? "Video · shows 30 s" : "Image · shows 10 s",
              icon: m.kind === "video" ? require("@/assets/icons/movie.xml") : require("@/assets/icons/image.xml"),
            }))}
            value={NONE}
            onChange={(assetId) => {
              setSheet(null);
              const asset = assetId ? mediaById.get(assetId) : undefined;
              if (asset) change([...items, itemFromMedia(asset)]);
            }}
            onDismiss={() => setSheet(null)}
            icon={require("@/assets/icons/photo_library.xml")}
            emptyTitle="Your library is empty"
            emptyBody="Upload images and videos in Content first."
          />
        </>
      }
      dialog={
        <>
          <M3PromptDialog
            visible={prompt === "rename"}
            title="Rename playlist"
            label="Name"
            initialValue={name}
            onConfirm={onPrompt}
            onDismiss={() => setPrompt(null)}
          />
          <M3PromptDialog
            visible={prompt === "duration"}
            title="Show for"
            message="How many seconds this item stays on screen."
            label="Seconds"
            initialValue={String(current?.duration_sec ?? DEFAULT_ITEM_SEC)}
            onConfirm={onPrompt}
            onDismiss={() => setPrompt(null)}
          />
          <M3PromptDialog
            visible={prompt === "title"}
            title="Slide title"
            label="Title"
            initialValue={current ? slideText(current).title : ""}
            onConfirm={onPrompt}
            onDismiss={() => setPrompt(null)}
          />
          <M3PromptDialog
            visible={prompt === "subtitle"}
            title="Slide subtitle"
            label="Subtitle"
            optional
            initialValue={current ? slideText(current).subtitle : ""}
            onConfirm={onPrompt}
            onDismiss={() => setPrompt(null)}
          />
          <M3PromptDialog
            visible={prompt === "ask"}
            title="Ask to publish"
            message="A publisher reviews it; it goes live when they approve."
            label="Note (optional)"
            confirmLabel="Send"
            optional
            onConfirm={(note) => void ask(note)}
            onDismiss={() => setPrompt(null)}
          />
          <M3Dialog
            visible={confirm === "delete"}
            title="Delete this playlist?"
            message="It can't be undone. A playlist a screen or layout still shows can't be deleted."
            confirmLabel="Delete"
            destructive
            onConfirm={() => void remove()}
            onDismiss={() => setConfirm(null)}
          />
          <M3Dialog
            visible={confirm === "leave"}
            title="Discard your changes?"
            message="They haven't been saved."
            confirmLabel="Discard"
            destructive
            onConfirm={() => {
              setConfirm(null);
              setDirty(false);
              const go = leave.current;
              leave.current = null;
              go?.();
            }}
            onDismiss={() => {
              setConfirm(null);
              leave.current = null;
            }}
          />
        </>
      }
      fab={
        editor ? (
          <M3FabMenu
            label="Add"
            icon={require("@/assets/icons/add.xml")}
            actions={[
              { label: "Add media", icon: require("@/assets/icons/photo_library.xml"), onPress: () => setSheet("media") },
              {
                label: "Add text slide",
                icon: require("@/assets/icons/text_fields.xml"),
                onPress: () => change([...items, textSlide("New slide")]),
              },
              ...(dirty ? [{ label: "Save", icon: require("@/assets/icons/save.xml"), onPress: () => void save() }] : []),
            ]}
          />
        ) : undefined
      }
    >
      <M3Section label={editor ? "Items · tap one to change it" : "Items"} />
      {count === 0 ? (
        <M3Empty
          icon={require("@/assets/icons/playlist_play.xml")}
          title="Empty playlist"
          body={editor ? "Add media from your library, or a text slide, with the Add button." : "Nothing in it yet."}
        />
      ) : (
        items.map((item, index) => (
          <M3Row
            key={item.id ?? `${index}`}
            index={index}
            count={count}
            title={`${index + 1}. ${itemTitle(item)}`}
            meta={itemMeta(item)}
            leadingIcon={itemIcon(item)}
            onPress={
              editor
                ? () => {
                    setSelected(index);
                    setSheet("item");
                  }
                : undefined
            }
          />
        ))
      )}

      {editor ? (
        <>
          <M3Section label="Playlist" />
          {dirty ? <M3Button title="Save changes" onPress={() => void save()} /> : null}
          {publisher ? (
            <M3Button
              title="Publish"
              variant={dirty ? "outlined" : undefined}
              disabled={!canPublish}
              onPress={() => void publish()}
            />
          ) : (
            <M3Button title="Ask to publish" disabled={!canPublish} onPress={() => setPrompt("ask")} />
          )}
          <M3Row
            index={0}
            count={2}
            title="Rename"
            meta={name}
            leadingIcon={require("@/assets/icons/edit.xml")}
            onPress={() => setPrompt("rename")}
          />
          <M3Row
            index={1}
            count={2}
            title="Delete playlist"
            leadingIcon={require("@/assets/icons/delete.xml")}
            onPress={() => setConfirm("delete")}
          />
        </>
      ) : null}
    </M3Screen>
  );
}
