import { haptic } from "@/lib/haptics";
import { useState } from "react";
import { Box, Column, Icon, Image, Row, Text } from "@expo/ui/jetpack-compose";
import { background, clip, fillMaxWidth, height, padding, Shapes, size } from "@expo/ui/jetpack-compose/modifiers";
import type { MediaAsset } from "@/lib/api";
import { canRetryMedia, mediaCaption, type FolderSummary } from "@/lib/use-media-library";
import { typeScale } from "@/constants/m3";
import { usePalette } from "@/theme/use-palette";
import {
  M3Appear,
  M3Button,
  M3Dialog,
  M3Empty,
  M3FabMenu,
  M3Picker,
  M3PromptDialog,
  M3Screen,
  M3Skeleton,
} from "@/components/m3";
import {
  Card,
  CardCaption,
  CardHeading,
  CardPair,
  CardRow,
  CardTitle,
  Grow,
  HalfFiller,
  IconBlob,
} from "@/components/m3/cards.android";
import type { ContentViewProps } from "./content-view-types";

/** The thumbnail's height inside a media card. */
const THUMB_HEIGHT = 112;

type Prompt =
  | { kind: "folder" }
  | { kind: "rename"; folder: { id: string; name: string } }
  | { kind: "playlist"; ids: string[]; suggested?: string };
type Confirm = { kind: "asset"; asset: MediaAsset } | { kind: "folder"; folder: { id: string; name: string } };
type Sheet =
  | { kind: "asset"; asset: MediaAsset }
  | { kind: "folder"; folder: FolderSummary }
  | { kind: "move"; asset: MediaAsset };

/**
 * The media library for Android, in the card language drawn in Material 3
 * Expressive: folders first as cards, then the media as a two-column grid,
 * newest first.
 *
 * - The FAB menu uploads (into the folder you're in), makes a folder, and
 *   starts a playlist.
 * - A long press on a card opens its actions as a sheet: Move, Delete, or
 *   Rename for a folder.
 * - New playlist switches the grid to picking: tap items in the order they
 *   should play, then Create names it.
 *
 * iOS draws the same layout in Liquid Glass (`ios/content-view.tsx`).
 */
export function ContentView({ library, folderId, onOpenFolder, onBack }: ContentViewProps) {
  const palette = usePalette();
  const { folder, summaries, media, previews, folders } = library;
  const [prompt, setPrompt] = useState<Prompt | null>(null);
  const [confirm, setConfirm] = useState<Confirm | null>(null);
  const [sheet, setSheet] = useState<Sheet | null>(null);
  // Picking items for a new playlist, in play order; `null` when not picking.
  const [picked, setPicked] = useState<string[] | null>(null);

  const toggle = (id: string) => {
    haptic("selection");
    setPicked((prev) => (prev ? (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]) : prev));
  };

  const title = picked ? "Select items" : folderId ? (folder?.name ?? "Folder") : "Content";
  const subtitle = picked
    ? picked.length
      ? `${picked.length} selected · plays in the order you tap`
      : "Tap items in the order they should play"
    : [countLabel(media.length), folderId ? null : summaries.length ? plural(summaries.length, "folder") : null]
        .filter(Boolean)
        .join(" · ");

  const moveTargets = [
    ...(folderId ? [{ id: null as string | null, label: "Content", icon: require("@/assets/icons/photo_library.xml") }] : []),
    ...folders
      .filter((target) => target.id !== folderId)
      .map((target) => ({ id: target.id as string | null, label: target.name, icon: require("@/assets/icons/folder.xml") })),
  ];

  const rows = pairs(media);
  const folderRows = pairs(summaries);
  const empty = !library.loading && media.length === 0 && summaries.length === 0;

  // Opens the next step once the action sheet has animated away.
  const after = (next: () => void) => setTimeout(next, 250);

  return (
    <M3Screen
      title={title}
      subtitle={subtitle}
      onBack={picked ? () => setPicked(null) : onBack}
      busy={library.busy}
      refreshing={library.refreshing}
      onRefresh={picked ? undefined : library.onRefresh}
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
              { label: "Upload from library", icon: require("@/assets/icons/upload.xml"), onPress: () => void library.upload("library") },
              { label: "Take photo", icon: require("@/assets/icons/photo_camera.xml"), onPress: () => void library.upload("camera") },
              ...(folderId
                ? []
                : [{ label: "New folder", icon: require("@/assets/icons/create_new_folder.xml"), onPress: () => setPrompt({ kind: "folder" }) }]),
              ...(media.length
                ? [{ label: "New playlist", icon: require("@/assets/icons/playlist_add.xml"), onPress: () => setPicked([]) }]
                : []),
            ]}
          />
        )
      }
      footer={
        picked ? (
          <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 10 }}>
            <M3Button title="Cancel" variant="outlined" layout="inline" onPress={() => setPicked(null)} />
            <M3Button
              title={picked.length ? `Create (${picked.length})` : "Create"}
              layout="inline"
              disabled={!picked.length}
              onPress={() => setPrompt({ kind: "playlist", ids: picked, suggested: folder?.name })}
            />
          </Row>
        ) : undefined
      }
      dialog={
        <>
          <M3PromptDialog
            visible={!!prompt}
            title={prompt?.kind === "folder" ? "New folder" : prompt?.kind === "rename" ? "Rename folder" : "New playlist"}
            message={
              prompt?.kind === "playlist"
                ? `${plural(prompt.ids.length, "item")}. Images show for 10 seconds each.`
                : undefined
            }
            label="Name"
            initialValue={prompt?.kind === "rename" ? prompt.folder.name : prompt?.kind === "playlist" ? prompt.suggested : ""}
            confirmLabel={prompt?.kind === "rename" ? "Rename" : "Create"}
            onDismiss={() => setPrompt(null)}
            onConfirm={(name) => {
              const current = prompt;
              setPrompt(null);
              if (current?.kind === "folder") void library.addFolder(name);
              else if (current?.kind === "rename") void library.rename(current.folder.id, name);
              else if (current?.kind === "playlist")
                void library.makePlaylist(name, current.ids).then((made) => made && setPicked(null));
            }}
          />
          <M3Dialog
            visible={!!confirm}
            title={confirm?.kind === "folder" ? `Delete “${confirm.folder.name}”?` : "Delete item?"}
            message={
              confirm?.kind === "folder"
                ? "The folder is removed. What's in it moves to Content."
                : confirm
                  ? `“${confirm.asset.name}” is removed from your library.`
                  : undefined
            }
            confirmLabel="Delete"
            destructive
            onDismiss={() => setConfirm(null)}
            onConfirm={() => {
              const current = confirm;
              setConfirm(null);
              if (current?.kind === "asset") void library.remove([current.asset.id]);
              else if (current?.kind === "folder")
                void library.removeFolder(current.folder.id).then(() => {
                  if (current.folder.id === folderId) onBack();
                });
            }}
          />
        </>
      }
      sheet={
        <>
          <M3Picker
            visible={sheet?.kind === "asset"}
            title={sheet?.kind === "asset" ? sheet.asset.name : ""}
            options={[
              ...(sheet?.kind === "asset" && canRetryMedia(sheet.asset)
                ? [{ id: "retry", label: "Try again", icon: require("@/assets/icons/refresh.xml") }]
                : []),
              ...(moveTargets.length ? [{ id: "move", label: "Move to folder", icon: require("@/assets/icons/drive_file_move.xml") }] : []),
              { id: "playlist", label: "New playlist from here", icon: require("@/assets/icons/playlist_add.xml") },
              { id: "delete", label: "Delete", icon: require("@/assets/icons/close.xml") },
            ]}
            value=""
            onChange={(choice) => {
              if (sheet?.kind !== "asset") return;
              const asset = sheet.asset;
              after(() => {
                if (choice === "retry") void library.retryItem(asset);
                else if (choice === "move") setSheet({ kind: "move", asset });
                else if (choice === "playlist") setPicked([asset.id]);
                else setConfirm({ kind: "asset", asset });
              });
            }}
            onDismiss={() => setSheet((prev) => (prev?.kind === "asset" ? null : prev))}
          />
          <M3Picker
            visible={sheet?.kind === "move"}
            title="Move to"
            options={moveTargets}
            // Where it is now isn't offered, so nothing shows a tick.
            value={folderId ?? null}
            onChange={(target) => sheet?.kind === "move" && void library.move([sheet.asset.id], target)}
            onDismiss={() => setSheet((prev) => (prev?.kind === "move" ? null : prev))}
          />
          <M3Picker
            visible={sheet?.kind === "folder"}
            title={sheet?.kind === "folder" ? sheet.folder.name : ""}
            options={[
              { id: "open", label: "Open", icon: require("@/assets/icons/folder.xml") },
              { id: "rename", label: "Rename", icon: require("@/assets/icons/edit.xml") },
              { id: "delete", label: "Delete folder", icon: require("@/assets/icons/close.xml") },
            ]}
            value=""
            onChange={(choice) => {
              if (sheet?.kind !== "folder") return;
              const target = sheet.folder;
              after(() => {
                if (choice === "open") onOpenFolder(target.id);
                else if (choice === "rename") setPrompt({ kind: "rename", folder: { id: target.id, name: target.name } });
                else setConfirm({ kind: "folder", folder: { id: target.id, name: target.name } });
              });
            }}
            onDismiss={() => setSheet((prev) => (prev?.kind === "folder" ? null : prev))}
          />
        </>
      }
    >
      {library.loading ? <M3Skeleton variant="cards" /> : null}

      {folderId && folder && !picked ? (
        <Card tone="tonal">
          <CardRow>
            <IconBlob icon={require("@/assets/icons/folder.xml")} shape="cookie" emphasis size={44} />
            <Grow>
              <CardTitle tone="tonal">{folder.name}</CardTitle>
              <CardCaption tone="tonal">Uploads here land in this folder. Long-press to move items.</CardCaption>
            </Grow>
          </CardRow>
          <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 10 }}>
            <M3Button
              title="Rename"
              variant="outlined"
              layout="inline"
              onPress={() => setPrompt({ kind: "rename", folder: { id: folder.id, name: folder.name } })}
            />
            <M3Button
              title="Delete"
              variant="error"
              layout="inline"
              onPress={() => setConfirm({ kind: "folder", folder: { id: folder.id, name: folder.name } })}
            />
          </Row>
        </Card>
      ) : null}

      {!picked && folderRows.length ? (
        <>
          <CardHeading title="Folders" count={summaries.length} />
          {folderRows.map((row) => (
            <CardPair key={row.map((item) => item.id).join("+")}>
              {row.map((item) => (
                <Card key={item.id} half onPress={() => onOpenFolder(item.id)} onLongPress={() => setSheet({ kind: "folder", folder: item })} spacing={10}>
                  <CardRow>
                    <IconBlob icon={require("@/assets/icons/folder.xml")} shape="cookie" emphasis size={44} />
                    <Grow />
                    <Icon source={require("@/assets/icons/chevron_right.xml")} size={22} tint={palette.onSurfaceVariant} />
                  </CardRow>
                  <Column verticalArrangement={{ spacedBy: 2 }}>
                    <CardTitle>{item.name}</CardTitle>
                    <CardCaption>{countLabel(item.count)}</CardCaption>
                  </Column>
                </Card>
              ))}
              {row.length === 1 ? <HalfFiller /> : null}
            </CardPair>
          ))}
        </>
      ) : null}

      {media.length ? (
        <CardHeading title={folderId ? "In this folder" : summaries.length ? "Not in a folder" : "Media"} count={media.length} />
      ) : null}
      {rows.map((row) => (
        <M3Appear
          key={row.map((item) => item.id).join("+")}
          // A new upload rises into its place; on the first load, the whole grid does.
          animate={row.some((item) => library.freshIds.includes(item.id))}
        >
          <CardPair>
            {row.map((item) => (
              <MediaCard
                key={item.id}
                asset={item}
                preview={previews[item.id]}
                order={picked ? picked.indexOf(item.id) + 1 : undefined}
                onPress={picked ? () => toggle(item.id) : () => setSheet({ kind: "asset", asset: item })}
                onLongPress={picked ? undefined : () => setSheet({ kind: "asset", asset: item })}
              />
            ))}
            {row.length === 1 ? <HalfFiller /> : null}
          </CardPair>
        </M3Appear>
      ))}

      {empty ? (
        <M3Empty
          title={folderId ? "This folder is empty" : "No media yet"}
          icon={folderId ? require("@/assets/icons/folder.xml") : require("@/assets/icons/photo_library.xml")}
          body={
            folderId
              ? "Upload here with the Add button, or move items in from Content with a long press."
              : "Upload images and video with the Add button, and group them in folders."
          }
        />
      ) : null}
    </M3Screen>
  );
}

function MediaCard({
  asset,
  preview,
  order,
  onPress,
  onLongPress,
}: {
  asset: MediaAsset;
  preview?: string;
  /** While picking: its place in the playlist, or 0 when not picked. */
  order?: number;
  onPress: () => void;
  onLongPress?: () => void;
}) {
  const palette = usePalette();
  const picking = order !== undefined;
  const video = asset.kind === "video";
  return (
    <Card half onPress={onPress} onLongPress={onLongPress} spacing={10}>
      <Box modifiers={[fillMaxWidth(), height(THUMB_HEIGHT), clip(Shapes.RoundedCorner(20))]} contentAlignment="topEnd">
        {preview ? (
          <Image modifiers={[fillMaxWidth(), height(THUMB_HEIGHT)]} source={{ uri: preview }} contentScale="crop" contentDescription={null} />
        ) : (
          <Box modifiers={[fillMaxWidth(), height(THUMB_HEIGHT), background(palette.secondaryContainer)]} contentAlignment="center">
            <Icon source={video ? require("@/assets/icons/movie.xml") : require("@/assets/icons/image.xml")} size={32} tint={palette.onSecondaryContainer} />
          </Box>
        )}
        {picking ? <PickBadge order={order} /> : null}
      </Box>
      <Column verticalArrangement={{ spacedBy: 2 }}>
        <CardTitle>{asset.name}</CardTitle>
        <Row verticalAlignment="center" horizontalArrangement={{ spacedBy: 4 }}>
          <Icon source={video ? require("@/assets/icons/movie.xml") : require("@/assets/icons/image.xml")} size={16} tint={palette.onSurfaceVariant} />
          <Text style={typeScale.labelMedium} color={palette.onSurfaceVariant}>
            {mediaCaption(asset)}
          </Text>
        </Row>
      </Column>
    </Card>
  );
}

/** A numbered primary shape when picked, a quiet one when not. */
function PickBadge({ order }: { order: number }) {
  const palette = usePalette();
  return (
    <Box modifiers={[padding(8, 8, 8, 8)]}>
      <Box
        modifiers={[size(30, 30), clip(order > 0 ? Shapes.Material.Cookie9Sided : Shapes.RoundedCorner(15)), background(order > 0 ? palette.primary : "#00000066")]}
        contentAlignment="center"
      >
        {order > 0 ? (
          <Text style={typeScale.labelLarge} color={palette.onPrimary}>
            {String(order)}
          </Text>
        ) : null}
      </Box>
    </Box>
  );
}

function pairs<T>(items: T[]): T[][] {
  const rows: T[][] = [];
  for (let i = 0; i < items.length; i += 2) rows.push(items.slice(i, i + 2));
  return rows;
}

function plural(count: number, noun: string): string {
  return count === 1 ? `1 ${noun}` : `${count} ${noun}s`;
}

function countLabel(count: number): string {
  return plural(count, "item");
}
