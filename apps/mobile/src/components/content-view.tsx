import { useState } from "react";
import type { MediaAsset } from "@/lib/api";
import { canRetryMedia, mediaCaption } from "@/lib/use-media-library";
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
  M3Thumb,
} from "@/components/m3";
import type { ContentViewProps } from "./content-view-types";

type Prompt = { kind: "folder" } | { kind: "rename" } | { kind: "playlist"; ids: string[] };
type Sheet = { kind: "actions"; asset: MediaAsset } | { kind: "move"; ids: string[] };

/**
 * The media library for Android (and web), in the Material kit: folders as
 * rows at the top level, then media. The FAB menu uploads, makes folders and
 * starts a playlist; tapping an item offers Move and Delete. iOS draws its
 * own, in `ios/content-view.tsx`.
 */
export function ContentView({ library, folderId, onOpenFolder, onBack }: ContentViewProps) {
  const { folder, summaries, media, previews, folders } = library;
  const [prompt, setPrompt] = useState<Prompt | null>(null);
  const [sheet, setSheet] = useState<Sheet | null>(null);
  const [confirm, setConfirm] = useState<{ kind: "asset"; asset: MediaAsset } | { kind: "folder" } | null>(null);
  // Picking items for a new playlist; `null` when not picking.
  const [picked, setPicked] = useState<string[] | null>(null);

  const title = folderId ? (folder?.name ?? "Folder") : "Content";
  const toggle = (id: string) =>
    setPicked((prev) => (prev ? (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]) : prev));

  const moveTargets = [
    { id: null, label: "Top level", icon: require("@/assets/icons/photo_library.xml") },
    ...folders
      .filter((item) => item.id !== folderId)
      .map((item) => ({ id: item.id, label: item.name, icon: require("@/assets/icons/folder.xml") })),
  ].filter((option) => option.id !== null || !!folderId);

  return (
    <M3Screen
      title={title}
      subtitle={subtitleFor(media.length, folderId ? undefined : summaries.length)}
      onBack={onBack}
      busy={library.busy}
      refreshing={library.refreshing}
      onRefresh={library.onRefresh}
      snackbar={
        library.error
          ? { message: library.error, actionLabel: "Retry", onAction: library.retry, onDismiss: library.dismissError }
          : { message: library.notice, onDismiss: library.dismissNotice }
      }
      fab={
        picked ? undefined : (
          <M3FabMenu
            label="Add"
            icon={require("@/assets/icons/add.xml")}
            actions={[
              {
                label: "Upload from library",
                icon: require("@/assets/icons/upload.xml"),
                onPress: () => void library.upload("library"),
              },
              {
                label: "Take photo",
                icon: require("@/assets/icons/photo_camera.xml"),
                onPress: () => void library.upload("camera"),
              },
              ...(folderId
                ? [
                    {
                      label: "Rename folder",
                      icon: require("@/assets/icons/folder.xml"),
                      onPress: () => setPrompt({ kind: "rename" }),
                    },
                  ]
                : [
                    {
                      label: "New folder",
                      icon: require("@/assets/icons/create_new_folder.xml"),
                      onPress: () => setPrompt({ kind: "folder" }),
                    },
                  ]),
              {
                label: "New playlist",
                icon: require("@/assets/icons/playlist_add.xml"),
                onPress: () => setPicked([]),
              },
            ]}
          />
        )
      }
      footer={
        picked ? (
          <>
            <M3Button
              title={picked.length ? `Create playlist (${picked.length})` : "Pick items for the playlist"}
              disabled={!picked.length}
              onPress={() => setPrompt({ kind: "playlist", ids: picked })}
            />
            <M3Button title="Cancel" variant="outlined" onPress={() => setPicked(null)} />
          </>
        ) : undefined
      }
      dialog={
        <>
          <M3PromptDialog
            visible={!!prompt}
            title={
              prompt?.kind === "folder" ? "New folder" : prompt?.kind === "rename" ? "Rename folder" : "New playlist"
            }
            message={prompt?.kind === "playlist" ? `${prompt.ids.length} items, in the order you picked them.` : undefined}
            label="Name"
            initialValue={prompt?.kind === "rename" ? folder?.name : prompt?.kind === "playlist" ? folder?.name : ""}
            confirmLabel={prompt?.kind === "rename" ? "Rename" : "Create"}
            onDismiss={() => setPrompt(null)}
            onConfirm={(name) => {
              const current = prompt;
              setPrompt(null);
              if (current?.kind === "folder") void library.addFolder(name);
              else if (current?.kind === "rename" && folderId) void library.rename(folderId, name);
              else if (current?.kind === "playlist")
                void library.makePlaylist(name, current.ids).then((made) => made && setPicked(null));
            }}
          />
          <M3Dialog
            visible={!!confirm}
            title={confirm?.kind === "folder" ? "Delete folder?" : "Delete media?"}
            message={
              confirm?.kind === "folder"
                ? "Its items move to the top level of Content."
                : confirm
                  ? `Remove “${confirm.asset.name}” from your library?`
                  : undefined
            }
            confirmLabel="Delete"
            destructive
            onDismiss={() => setConfirm(null)}
            onConfirm={() => {
              const current = confirm;
              setConfirm(null);
              if (current?.kind === "asset") void library.remove([current.asset.id]);
              else if (current?.kind === "folder" && folderId)
                void library.removeFolder(folderId).then(onBack);
            }}
          />
        </>
      }
      sheet={
        <>
          <M3Picker
            visible={sheet?.kind === "actions"}
            title={sheet?.kind === "actions" ? sheet.asset.name : ""}
            options={[
              ...(sheet?.kind === "actions" && canRetryMedia(sheet.asset)
                ? [{ id: "retry", label: "Try again", icon: require("@/assets/icons/refresh.xml") }]
                : []),
              ...(moveTargets.length
                ? [{ id: "move", label: "Move to folder", icon: require("@/assets/icons/drive_file_move.xml") }]
                : []),
              { id: "delete", label: "Delete", icon: require("@/assets/icons/close.xml") },
            ]}
            value=""
            onChange={(choice) => {
              if (sheet?.kind !== "actions") return;
              const asset = sheet.asset;
              // The picker dismisses itself after a choice; open the next
              // step once it has.
              setTimeout(() => {
                if (choice === "retry") void library.retryItem(asset);
                else if (choice === "move") setSheet({ kind: "move", ids: [asset.id] });
                else setConfirm({ kind: "asset", asset });
              }, 250);
            }}
            onDismiss={() => setSheet((prev) => (prev?.kind === "actions" ? null : prev))}
          />
          <M3Picker
            visible={sheet?.kind === "move"}
            title="Move to"
            options={moveTargets}
            // Where it is now isn't offered, so nothing shows a tick.
            value={folderId ?? null}
            onChange={(target) => sheet?.kind === "move" && void library.move(sheet.ids, target)}
            onDismiss={() => setSheet((prev) => (prev?.kind === "move" ? null : prev))}
          />
        </>
      }
    >
      {library.loading ? (
        <M3Loading label="Loading media…" />
      ) : (
        <>
          {summaries.length ? <M3Section label={`Folders · ${summaries.length}`} /> : null}
          {summaries.map((item, index) => (
            <M3Row
              key={item.id}
              index={index}
              count={summaries.length}
              title={item.name}
              meta={countLabel(item.count)}
              leadingIcon={require("@/assets/icons/folder.xml")}
              onPress={() => onOpenFolder(item.id)}
            />
          ))}

          {media.length ? (
            <M3Section label={picked ? "Pick items for the playlist" : folderId ? "In this folder" : "Media"} />
          ) : null}
          {media.map((item, index) => (
            <M3Row
              key={item.id}
              index={index}
              count={media.length}
              title={item.name}
              meta={mediaCaption(item)}
              leading={<M3Thumb uri={previews[item.id]} kind={item.kind} />}
              badge={
                picked?.includes(item.id)
                  ? { label: `#${picked.indexOf(item.id) + 1}`, tone: "positive" }
                  : undefined
              }
              onPress={() => (picked ? toggle(item.id) : setSheet({ kind: "actions", asset: item }))}
            />
          ))}

          {media.length === 0 && summaries.length === 0 ? (
            <M3Empty
              title={folderId ? "This folder is empty" : "No media yet"}
              icon={folderId ? require("@/assets/icons/folder.xml") : require("@/assets/icons/photo_library.xml")}
              body={
                folderId
                  ? "Upload here, or move items in from Content."
                  : "Upload images or videos, and group them in folders."
              }
            />
          ) : null}

          {folderId && !picked ? (
            <M3Button title="Delete folder" variant="error" onPress={() => setConfirm({ kind: "folder" })} />
          ) : null}
        </>
      )}
    </M3Screen>
  );
}

function countLabel(count: number): string {
  return count === 1 ? "1 item" : `${count} items`;
}

function subtitleFor(items: number, folderCount?: number): string {
  const parts = [countLabel(items)];
  if (folderCount) parts.push(folderCount === 1 ? "1 folder" : `${folderCount} folders`);
  return parts.join(" · ");
}
