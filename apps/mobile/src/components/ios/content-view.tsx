import { useState, type ReactNode } from "react";
import { ActivityIndicator, Image as RNImage, StyleSheet } from "react-native";
import { Stack } from "expo-router";
import {
  Button,
  ContentUnavailableView,
  ContextMenu,
  Divider,
  HStack,
  Image,
  Menu,
  ProgressView,
  RNHostView,
  RoundedRectangle,
  Text,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import { buttonStyle, font, foregroundStyle, frame, lineLimit, padding } from "@expo/ui/swift-ui/modifiers";
import type { MediaAsset } from "@/lib/api";
import { canRetryMedia, mediaCaption, type FolderSummary } from "@/lib/use-media-library";
import { palette } from "@/theme/material";
import { M3Appear, M3Dialog, M3PromptDialog } from "@/components/m3";
import type { ContentViewProps } from "../content-view-types";
import { Card, CardCaption, CardHeading, CardPage, CardPair, CardTitle, IconBubble, Spacer } from "./surfaces";
import { FILL } from "./shared";

/** The thumbnail's height inside a media card. */
const THUMB_HEIGHT = 112;

type Prompt =
  | { kind: "folder" }
  | { kind: "rename"; folder: { id: string; name: string } }
  | { kind: "playlist"; ids: string[]; suggested?: string };
type Confirm = { kind: "asset"; asset: MediaAsset } | { kind: "folder"; folder: { id: string; name: string } };

/**
 * The media library for iOS, in the NEXIQ card language, organised the way
 * Files and Photos are: folders first as cards, then the media as a two-column
 * grid, newest first.
 *
 * - The bar's **+** menu uploads (into the folder you're in), makes a folder,
 *   and starts a playlist.
 * - A long press on any card is its native context menu: Move to a folder, or
 *   Delete; on a folder, Rename or Delete.
 * - **New Playlist** switches the grid to picking: tap items in the order
 *   they should play, then Create names it.
 */
export function ContentView({ library, folderId, onOpenFolder, onBack }: ContentViewProps) {
  const { folder, summaries, media, previews, folders } = library;
  const [prompt, setPrompt] = useState<Prompt | null>(null);
  const [confirm, setConfirm] = useState<Confirm | null>(null);
  // Picking items for a new playlist, in play order; `null` when not picking.
  const [picked, setPicked] = useState<string[] | null>(null);

  const toggle = (id: string) =>
    setPicked((prev) => (prev ? (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]) : prev));

  const title = picked ? "Select Items" : folderId ? (folder?.name ?? "Folder") : "Content";
  const subtitle = picked
    ? picked.length
      ? `${picked.length} selected · plays in the order you tap`
      : "Tap items in the order they should play"
    : [countLabel(media.length), folderId ? null : summaries.length ? plural(summaries.length, "folder") : null]
        .filter(Boolean)
        .join(" · ");

  const rows = pairs(media);
  const folderRows = pairs(summaries);
  const empty = !library.loading && media.length === 0 && summaries.length === 0;

  return (
    <CardPage
      title={title}
      subtitle={subtitle}
      refreshing={library.refreshing}
      onRefresh={picked ? undefined : library.onRefresh}
      snackbar={
        library.error
          ? { message: library.error, actionLabel: "Retry", onAction: library.retry, onDismiss: library.dismissError }
          : { message: library.notice, onDismiss: library.dismissNotice }
      }
      toolbar={
        picked ? (
          <Stack.Toolbar placement="right">
            <Stack.Toolbar.Button onPress={() => setPicked(null)}>Cancel</Stack.Toolbar.Button>
            <Stack.Toolbar.Button
              variant="prominent"
              disabled={!picked.length}
              onPress={() => setPrompt({ kind: "playlist", ids: picked, suggested: folder?.name })}
            >
              Create
            </Stack.Toolbar.Button>
          </Stack.Toolbar>
        ) : (
          <Stack.Toolbar placement="right">
            {library.busy ? (
              <Stack.Toolbar.View hidesSharedBackground>
                <ActivityIndicator />
              </Stack.Toolbar.View>
            ) : null}
            {folderId && folder ? (
              <Stack.Toolbar.Menu icon="ellipsis" accessibilityLabel="Folder actions">
                <Stack.Toolbar.MenuAction
                  icon="pencil"
                  onPress={() => setPrompt({ kind: "rename", folder: { id: folder.id, name: folder.name } })}
                >
                  Rename Folder
                </Stack.Toolbar.MenuAction>
                <Stack.Toolbar.MenuAction
                  icon="trash"
                  destructive
                  onPress={() => setConfirm({ kind: "folder", folder: { id: folder.id, name: folder.name } })}
                >
                  Delete Folder
                </Stack.Toolbar.MenuAction>
              </Stack.Toolbar.Menu>
            ) : null}
            <Stack.Toolbar.Menu icon="plus" accessibilityLabel="Add">
              <Stack.Toolbar.Menu inline title={folderId ? `Upload to ${folder?.name ?? "this folder"}` : "Upload"}>
                <Stack.Toolbar.MenuAction icon="photo.on.rectangle" onPress={() => void library.upload("library")}>
                  Choose from Photos
                </Stack.Toolbar.MenuAction>
                <Stack.Toolbar.MenuAction icon="camera" onPress={() => void library.upload("camera")}>
                  Take Photo
                </Stack.Toolbar.MenuAction>
              </Stack.Toolbar.Menu>
              <Stack.Toolbar.Menu inline>
                {folderId ? null : (
                  <Stack.Toolbar.MenuAction icon="folder.badge.plus" onPress={() => setPrompt({ kind: "folder" })}>
                    New Folder
                  </Stack.Toolbar.MenuAction>
                )}
                <Stack.Toolbar.MenuAction
                  icon="text.badge.plus"
                  disabled={media.length === 0}
                  onPress={() => setPicked([])}
                >
                  New Playlist…
                </Stack.Toolbar.MenuAction>
                {folderId && folder ? (
                  <Stack.Toolbar.MenuAction
                    icon="play.rectangle.on.rectangle"
                    disabled={media.length === 0}
                    onPress={() =>
                      setPrompt({ kind: "playlist", ids: media.map((asset) => asset.id), suggested: folder.name })
                    }
                  >
                    Playlist from This Folder
                  </Stack.Toolbar.MenuAction>
                ) : null}
              </Stack.Toolbar.Menu>
            </Stack.Toolbar.Menu>
          </Stack.Toolbar>
        )
      }
    >
      <M3PromptDialog
        visible={!!prompt}
        title={
          prompt?.kind === "folder" ? "New Folder" : prompt?.kind === "rename" ? "Rename Folder" : "New Playlist"
        }
        message={
          prompt?.kind === "folder"
            ? "Enter a name for this folder."
            : prompt?.kind === "playlist"
              ? `${plural(prompt.ids.length, "item")}. Images show for 10 seconds each.`
              : undefined
        }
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
        title={confirm?.kind === "folder" ? `Delete “${confirm.folder.name}”?` : "Delete Item?"}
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

      {library.loading ? (
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL }), padding({ top: 80 })]}>
          <ProgressView />
          <CardCaption>Loading media…</CardCaption>
        </VStack>
      ) : null}

      {!picked && folderRows.length ? (
        <>
          <CardHeading title="Folders" count={summaries.length} />
          {folderRows.map((row) => (
            <CardPair key={row.map((item) => item.id).join("+")}>
              {row.map((item) => (
                <FolderCard
                  key={item.id}
                  folder={item}
                  onOpen={() => onOpenFolder(item.id)}
                  onRename={() => setPrompt({ kind: "rename", folder: { id: item.id, name: item.name } })}
                  onDelete={() => setConfirm({ kind: "folder", folder: { id: item.id, name: item.name } })}
                />
              ))}
              {row.length === 1 ? <HalfFiller /> : null}
            </CardPair>
          ))}
        </>
      ) : null}

      {media.length ? (
        <CardHeading title={folderId ? "In This Folder" : summaries.length ? "Not in a Folder" : "Media"} count={media.length} />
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
                onPress={picked ? () => toggle(item.id) : undefined}
                moveTargets={[
                  ...(folderId ? [{ id: null, name: "Content" }] : []),
                  ...folders.filter((target) => target.id !== folderId),
                ]}
                onMove={(target) => void library.move([item.id], target)}
                onDelete={() => setConfirm({ kind: "asset", asset: item })}
                onPlaylist={() => setPicked([item.id])}
                onRetry={canRetryMedia(item) ? () => void library.retryItem(item) : undefined}
              />
            ))}
            {row.length === 1 ? <HalfFiller /> : null}
          </CardPair>
        </M3Appear>
      ))}

      {empty ? (
        <ContentUnavailableView
          title={folderId ? "Folder Is Empty" : "No Media Yet"}
          systemImage={folderId ? "folder" : "photo.on.rectangle"}
          description={
            folderId
              ? "Upload here with +, or move items in from Content with a long press."
              : "Upload images and video with +, and group them in folders."
          }
        />
      ) : null}
    </CardPage>
  );
}

function FolderCard({
  folder,
  onOpen,
  onRename,
  onDelete,
}: {
  folder: FolderSummary;
  onOpen: () => void;
  onRename: () => void;
  onDelete: () => void;
}) {
  return (
    <WithMenu
      items={
        <>
          <Button label="Open" systemImage="folder" onPress={onOpen} />
          <Button label="Rename" systemImage="pencil" onPress={onRename} />
          <Divider />
          <Button label="Delete Folder" systemImage="trash" role="destructive" onPress={onDelete} />
        </>
      }
    >
      <Card onPress={onOpen} spacing={12}>
        <HStack modifiers={[frame({ maxWidth: FILL })]}>
          <IconBubble systemName="folder.fill" emphasis size={40} />
          <Spacer />
          <Image
            systemName="chevron.right"
            modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
          />
        </HStack>
        <VStack alignment="leading" spacing={2}>
          <Text modifiers={[font({ textStyle: "headline" }), lineLimit(1)]}>{folder.name}</Text>
          <CardCaption>{countLabel(folder.count)}</CardCaption>
        </VStack>
      </Card>
    </WithMenu>
  );
}

function MediaCard({
  asset,
  preview,
  order,
  onPress,
  moveTargets,
  onMove,
  onDelete,
  onPlaylist,
  onRetry,
}: {
  asset: MediaAsset;
  preview?: string;
  /** While picking: its place in the playlist, or 0 when not picked. */
  order?: number;
  onPress?: () => void;
  moveTargets: { id: string | null; name: string }[];
  onMove: (target: string | null) => void;
  onDelete: () => void;
  onPlaylist: () => void;
  /** Sends a failed item again; absent when it can't be. */
  onRetry?: () => void;
}) {
  const picking = order !== undefined;
  const card = (
    <Card onPress={onPress} spacing={10}>
      <ZStack alignment="topTrailing" modifiers={[frame({ maxWidth: FILL, minHeight: THUMB_HEIGHT, maxHeight: THUMB_HEIGHT })]}>
        <Thumb asset={asset} preview={preview} />
        {picking ? <PickBadge order={order} /> : null}
      </ZStack>
      <VStack alignment="leading" spacing={2}>
        <Text modifiers={[font({ textStyle: "subheadline", weight: "semibold" }), lineLimit(1)]}>{asset.name}</Text>
        <HStack spacing={4}>
          <Image
            systemName={asset.kind === "video" ? "film" : "photo"}
            modifiers={[font({ textStyle: "caption2" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}
          />
          <CardCaption>{mediaCaption(asset)}</CardCaption>
        </HStack>
      </VStack>
    </Card>
  );
  if (picking) return card;
  return (
    <WithMenu
      items={
        <>
          {onRetry ? <Button label="Try Again" systemImage="arrow.clockwise" onPress={onRetry} /> : null}
          {moveTargets.length ? (
            <Menu label="Move to" systemImage="folder">
              {moveTargets.map((target) => (
                <Button
                  key={target.id ?? "top"}
                  label={target.name}
                  systemImage={target.id ? "folder" : "tray.full"}
                  onPress={() => onMove(target.id)}
                />
              ))}
            </Menu>
          ) : null}
          <Button label="New Playlist from Here" systemImage="text.badge.plus" onPress={onPlaylist} />
          <Divider />
          <Button label="Delete" systemImage="trash" role="destructive" onPress={onDelete} />
        </>
      }
    >
      {card}
    </WithMenu>
  );
}

/** The image itself for an image with a preview; a quiet tile with its kind otherwise. */
function Thumb({ asset, preview }: { asset: MediaAsset; preview?: string }) {
  if (preview) {
    return (
      <RNHostView>
        <RNImage source={{ uri: preview }} style={styles.thumb} resizeMode="cover" />
      </RNHostView>
    );
  }
  return (
    <ZStack modifiers={[frame({ maxWidth: FILL, maxHeight: FILL })]}>
      <RoundedRectangle cornerRadius={14} modifiers={[foregroundStyle(palette.surfaceContainerHigh)]} />
      <Image
        systemName={asset.kind === "video" ? "film" : "photo"}
        modifiers={[font({ size: 28, weight: "light" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}
      />
    </ZStack>
  );
}

/** A numbered accent circle when picked, an empty ring when not — the Photos select mark. */
function PickBadge({ order }: { order: number }) {
  return (
    <ZStack modifiers={[padding({ all: 8 })]}>
      {order > 0 ? (
        <>
          <Image systemName="circle.fill" modifiers={[font({ size: 26 }), foregroundStyle(palette.primary)]} />
          <Text modifiers={[font({ textStyle: "footnote", weight: "bold" }), foregroundStyle(palette.onPrimary)]}>
            {String(order)}
          </Text>
        </>
      ) : (
        <Image systemName="circle" modifiers={[font({ size: 26, weight: "semibold" }), foregroundStyle("#ffffff")]} />
      )}
    </ZStack>
  );
}

/** A card with a long-press context menu. */
function WithMenu({ items, children }: { items: ReactNode; children: ReactNode }) {
  return (
    <ContextMenu modifiers={[buttonStyle("plain"), frame({ maxWidth: FILL })]}>
      <ContextMenu.Items>{items}</ContextMenu.Items>
      <ContextMenu.Trigger>{children}</ContextMenu.Trigger>
    </ContextMenu>
  );
}

/** Holds the half width, so a lone last card doesn't stretch across. */
function HalfFiller() {
  return (
    <VStack modifiers={[frame({ maxWidth: FILL })]}>
      <Spacer />
    </VStack>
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

const styles = StyleSheet.create({
  thumb: { flex: 1, width: "100%", borderRadius: 14, borderCurve: "continuous" },
});
