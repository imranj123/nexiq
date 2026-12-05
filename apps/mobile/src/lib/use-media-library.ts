import { haptic, performWithFeedback } from "@/lib/haptics";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import * as ImagePicker from "expo-image-picker";
import {
  ApiError,
  createFolder,
  createPlaylist,
  deleteFolder,
  deleteMedia,
  listFolders,
  listMedia,
  isConflict,
  moveMedia,
  renameFolder,
  type MediaAsset,
  type MediaFolder,
  type PlaylistItem,
} from "@/lib/api";
import { useRefresh } from "@/components/m3/use-refresh";
import { startLiveRefresh } from "@/lib/live-refresh";
import { steadyPreview, toPreviewUri } from "@/lib/media-preview";
import { MediaUpload, UploadCancelled, pickedType } from "@/lib/media-upload";
import { forgetSource, pruneSources, rememberSource, sourceFor } from "@/lib/upload-sources";
import { isCached, useCached } from "@/lib/screen-cache";
import { useArrivals } from "@/lib/arrivals";

/** How long an image holds the screen in a playlist made from the library. */
export const IMAGE_SECONDS = 10;

/** How often the library is read again while its screen is open. */
const POLL_MS = 4000;

/** Still being sent, fetched or converted: screens can't show it yet. */
export const mediaBusy = (asset: Pick<MediaAsset, "status">) =>
  asset.status === "uploading" || asset.status === "importing" || asset.status === "processing";

const problems: Record<string, string> = {
  unsupported_type: "Not a supported image or video",
  too_large: "Too large",
  unreadable: "Damaged or unreadable",
  infected: "Flagged by the virus scan",
  fetch_failed: "Couldn't fetch its link",
  internal: "Processing failed; try again",
};

/** Failures that were the file's own: sending it again would fail the same way. */
const REFUSED = new Set(["unsupported_type", "too_large", "infected"]);

/** Whether an item can be sent again: it failed for a reason other than the file. */
export const canRetryMedia = (asset: Pick<MediaAsset, "status" | "error">) =>
  asset.status === "failed" && !REFUSED.has(asset.error ?? "");

/** The line under an item's name: its kind and length, or where it is. */
export function mediaCaption(asset: MediaAsset): string {
  if (asset.status === "failed") return problems[asset.error ?? ""] ?? "Processing failed";
  if (mediaBusy(asset)) return asset.status === "uploading" ? "Uploading…" : "Processing…";
  if (asset.kind !== "video") return "Image";
  if (!asset.duration_ms) return "Video";
  const s = Math.round(asset.duration_ms / 1000);
  return `Video · ${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

/** A still of the asset: its thumbnail, else an image itself. */
function previewOf(asset: MediaAsset): string | undefined {
  if (asset.thumbnail_url) return asset.thumbnail_url;
  if (asset.kind !== "image" || mediaBusy(asset)) return undefined;
  return toPreviewUri(asset.id, asset.url);
}

/** A folder with what the library view shows about it. */
export interface FolderSummary extends MediaFolder {
  count: number;
  /** A preview of its newest image, if it has one. */
  cover?: string;
}

/**
 * The media library, as the Content screens use it: the folders, what sits at
 * one level (the top, or inside `folderId`), and every action on them. Both
 * platforms' views draw from this; only how they look differs.
 */
export function useMediaLibrary(folderId?: string) {
  // Opens on the library it last showed, and refreshes behind it.
  const [folders, setFolders] = useCached<MediaFolder[]>("media:folders", []);
  const [media, setMedia] = useCached<MediaAsset[]>("media:assets", []);
  // Resolved once per asset when the list loads, so rendering stays free of
  // filesystem work.
  const [previews, setPreviews] = useCached<Record<string, string>>("media:previews", {});
  const [loading, setLoading] = useState(() => !isCached("media:assets"));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  // Uploads that stopped part way, kept so Retry sends only what is missing.
  const failed = useRef<MediaUpload[]>([]);
  const [progress, setProgress] = useState<{ sent: number; total: number; files: number } | null>(null);

  const load = useCallback(async () => {
    setError("");
    try {
      const [assets, folderList] = await Promise.all([
        listMedia(),
        // A cloud from before folders existed answers 404/405 here; the
        // library still works, as one flat level.
        listFolders().catch(() => [] as MediaFolder[]),
      ]);
      setMedia(assets);
      setFolders(folderList);
      pruneSources(assets);
      setPreviews((shown) =>
        Object.fromEntries(
          assets.flatMap((asset) => {
            // The same file keeps its URL, so a poll doesn't reload every image.
            const uri = steadyPreview(shown[asset.id], previewOf(asset));
            return uri ? [[asset.id, uri] as const] : [];
          }),
        ),
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load media");
    } finally {
      setLoading(false);
    }
  }, [setMedia, setFolders, setPreviews]);

  const { refreshing, onRefresh } = useRefresh(load);

  useEffect(() => {
    void load();
    // Ready or still processing: a file sent from this phone, or from the
    // admin, shows up without a pull to refresh. Pauses in the background.
    return startLiveRefresh(load, POLL_MS);
  }, [load]);

  const folder = folderId ? folders.find((item) => item.id === folderId) : undefined;

  /** Newest first, the way a photo library reads. */
  const here = useMemo(
    () =>
      media
        .filter((asset) => (asset.folder_id ?? undefined) === (folderId ?? undefined))
        .sort((a, b) => stamp(b) - stamp(a)),
    [media, folderId],
  );

  const freshIds = useArrivals(
    media.map((asset) => asset.id),
    !loading,
  );

  const summaries = useMemo<FolderSummary[]>(
    () =>
      [...folders]
        .sort((a, b) => a.name.localeCompare(b.name))
        .map((item) => {
          const inside = media.filter((asset) => asset.folder_id === item.id).sort((a, b) => stamp(b) - stamp(a));
          const coverAsset = inside.find((asset) => asset.kind === "image" && previews[asset.id]);
          return { ...item, count: inside.length, cover: coverAsset ? previews[coverAsset.id] : undefined };
        }),
    [folders, media, previews],
  );

  /**
   * Runs one action with the busy spinner up, reporting a failure as the
   * error. A change refused because someone else changed the thing first
   * reloads the library, so the next try builds on their change.
   */
  const run = useCallback(
    async <T,>(fallback: string, action: () => Promise<T>): Promise<T | undefined> => {
      setError("");
      setBusy(true);
      try {
        return await performWithFeedback(action);
      } catch (err) {
        if (isConflict(err)) {
          await load();
          setError("Someone else changed it first. The library is up to date now; try again.");
        } else {
          setError(err instanceof Error ? err.message : fallback);
        }
        return undefined;
      } finally {
        setBusy(false);
      }
    },
    [load],
  );

  /**
   * Sends each upload in parts; one that fails is kept for Retry to resume.
   * `replacing` is a failed item these uploads stand in for: it is deleted
   * once they all arrive.
   */
  const send = useCallback(
    async (uploads: MediaUpload[], replacing?: MediaAsset) => {
      setError("");
      setBusy(true);
      const total = uploads.reduce((n, u) => n + u.size, 0);
      const tick = () =>
        setProgress({ sent: uploads.reduce((n, u) => n + u.sent, 0), total, files: uploads.length });
      for (const u of uploads) u.listener = tick;
      tick();
      const stopped: MediaUpload[] = [];
      let completed = 0;
      let reason = "";
      for (const u of uploads) {
        try {
          await u.run();
          completed += 1;
        } catch (err) {
          if (err instanceof UploadCancelled) continue;
          if (u.media) rememberSource(u.media.id, u.file);
          stopped.push(u);
          reason =
            err instanceof ApiError && err.code === "quota_exceeded"
              ? "Your library is full. Delete media you no longer use, or upgrade your plan."
              : err instanceof Error
                ? err.message
                : "Upload failed";
        }
      }
      // A file that arrived may still fail to process: keep where it came from.
      for (const u of uploads) if (u.media && !stopped.includes(u)) rememberSource(u.media.id, u.file);
      if (replacing && !stopped.length) {
        await deleteMedia(replacing.id, replacing.version).catch(() => undefined);
        forgetSource(replacing.id);
      }
      failed.current = stopped;
      setProgress(null);
      setBusy(false);
      await load();
      if (stopped.length) {
        haptic("error");
        setError(
          `${stopped.length === 1 ? `“${stopped[0].file.name}” didn't upload` : `${stopped.length} files didn't upload`}: ${reason}`,
        );
      } else if (completed) {
        haptic("success");
        const n = completed;
        setNotice(`Uploaded ${n === 1 ? "1 item" : `${n} items`}. Screens can show it once it's processed.`);
      }
    },
    [load],
  );

  const upload = useCallback(
    async (source: "library" | "camera", replacing?: MediaAsset) => {
      setError("");
      const perm =
        source === "library"
          ? await ImagePicker.requestMediaLibraryPermissionsAsync()
          : await ImagePicker.requestCameraPermissionsAsync();
      if (!perm.granted) {
        setError(
          source === "library"
            ? "Photo library permission is required to upload"
            : "Camera permission is required",
        );
        return;
      }
      // No base64: the files are read from disk a part at a time, so a
      // gigabyte video never sits in memory.
      const result =
        source === "library"
          ? await ImagePicker.launchImageLibraryAsync({
              mediaTypes: ["images", "videos"],
              quality: 0.85,
              // Picking again for a failed item takes the one file.
              allowsMultipleSelection: !replacing,
              selectionLimit: replacing ? 1 : 20,
            })
          : await ImagePicker.launchCameraAsync({ mediaTypes: ["images"], quality: 0.85 });
      if (result.canceled || !result.assets?.length) return;

      const uploads = result.assets.map((asset) => {
        const isVideo = asset.type === "video" || !!asset.duration;
        const fileName = asset.fileName || `upload_${Date.now()}.${isVideo ? "mp4" : "jpg"}`;
        return new MediaUpload(
          {
            uri: asset.uri,
            name: fileName.replace(/\.[^.]+$/, "").slice(0, 200) || "Media",
            contentType: pickedType(fileName, asset.mimeType, isVideo),
            size: asset.fileSize ?? undefined,
          },
          { folderId: replacing ? (replacing.folder_id ?? undefined) : folderId, tags: ["mobile"] },
        );
      });
      await send(uploads, replacing);
    },
    [folderId, send],
  );

  /**
   * Sends a failed item again: resumes an upload that stopped, or sends the
   * file it came from if it's still on this phone, or asks for the file again.
   * The failed item is replaced by the new one.
   */
  const retryItem = useCallback(
    async (asset: MediaAsset) => {
      const stopped = failed.current.find((u) => u.media?.id === asset.id);
      if (stopped) {
        await send([stopped]);
        return;
      }
      const file = sourceFor(asset.id);
      if (file) {
        await send([new MediaUpload(file, { folderId: asset.folder_id ?? undefined, tags: ["mobile"] })], asset);
        return;
      }
      await upload("library", asset);
    },
    [send, upload],
  );

  /** Retry: resumes uploads that stopped, else reads the library again. */
  const retry = useCallback(async () => {
    if (failed.current.length) await send(failed.current);
    else await load();
  }, [load, send]);

  const addFolder = useCallback(
    (name: string) =>
      run("Couldn't create the folder", async () => {
        const created = await createFolder(name);
        setFolders((prev) => [...prev, created]);
        return created;
      }),
    [run, setFolders],
  );

  const rename = useCallback(
    (id: string, name: string) =>
      run("Couldn't rename the folder", async () => {
        const updated = await renameFolder(id, name, folders.find((item) => item.id === id)?.version);
        setFolders((prev) => prev.map((item) => (item.id === id ? { ...item, ...updated } : item)));
      }),
    [folders, run, setFolders],
  );

  const removeFolder = useCallback(
    (id: string) =>
      run("Couldn't delete the folder", async () => {
        await deleteFolder(id, folders.find((item) => item.id === id)?.version);
        setFolders((prev) => prev.filter((item) => item.id !== id));
        // Its contents moved to the top level on the server.
        setMedia((prev) => prev.map((asset) => (asset.folder_id === id ? { ...asset, folder_id: null } : asset)));
      }),
    [folders, run, setFolders, setMedia],
  );

  const move = useCallback(
    (assetIds: string[], target: string | null) =>
      run("Couldn't move the item", async () => {
        const moved = new Map<string, MediaAsset>();
        for (const id of assetIds) {
          moved.set(id, await moveMedia(id, target, media.find((asset) => asset.id === id)?.version));
        }
        setMedia((prev) => prev.map((asset) => moved.get(asset.id) ?? asset));
        const where = target ? folders.find((item) => item.id === target)?.name : "the top level";
        setNotice(`Moved ${assetIds.length === 1 ? "1 item" : `${assetIds.length} items`} to ${where ?? "the folder"}`);
      }),
    [folders, media, run, setMedia],
  );

  const remove = useCallback(
    (assetIds: string[]) =>
      run("Delete failed", async () => {
        for (const id of assetIds) {
          await deleteMedia(id, media.find((asset) => asset.id === id)?.version);
          forgetSource(id);
        }
        setMedia((prev) => prev.filter((asset) => !assetIds.includes(asset.id)));
      }),
    [media, run, setMedia],
  );

  /** A playlist of these assets, in the order given. */
  const makePlaylist = useCallback(
    (name: string, assetIds: string[]) =>
      run("Couldn't create the playlist", async () => {
        const items = assetIds.flatMap((id): PlaylistItem[] => {
          const asset = media.find((item) => item.id === id);
          if (!asset) return [];
          return asset.kind === "video"
            ? [{ asset_id: id, kind: "video" }]
            : [{ asset_id: id, kind: "image", duration_sec: IMAGE_SECONDS }];
        });
        const playlist = await createPlaylist(name, items);
        setNotice(`Playlist “${playlist.name}” created with ${items.length} item${items.length === 1 ? "" : "s"}`);
        return playlist;
      }),
    [media, run],
  );

  return {
    loading,
    refreshing,
    onRefresh,
    busy,
    error,
    // While files upload, the snackbar says how far along they are.
    notice: progress
      ? `Uploading ${progress.files === 1 ? "1 file" : `${progress.files} files`} · ${
          progress.total ? Math.floor((progress.sent / progress.total) * 100) : 0
        }%`
      : notice,
    dismissError: () => setError(""),
    dismissNotice: () => setNotice(""),
    retry,
    retryItem,
    /** Bytes sent of the uploads in progress, or null. */
    progress,
    folder,
    /** Every folder, for "Move to…". */
    folders,
    /** Folders with counts and covers — shown at the top level only. */
    summaries: folderId ? [] : summaries,
    media: here,
    previews,
    /** Items that just joined the library (an upload): they animate in. */
    freshIds,
    upload,
    addFolder,
    rename,
    removeFolder,
    move,
    remove,
    makePlaylist,
  };
}

export type MediaLibrary = ReturnType<typeof useMediaLibrary>;

function stamp(asset: MediaAsset): number {
  const value = Date.parse(asset.created_at ?? asset.updated_at ?? "");
  return Number.isNaN(value) ? 0 : value;
}
