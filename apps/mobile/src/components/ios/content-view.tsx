import { haptic } from "@/lib/haptics";
import { useAccessibilityPreferences } from "@/lib/use-accessibility-preferences";
import { useState, type ReactNode } from "react";
import { ActivityIndicator, Image as RNImage, StyleSheet, useWindowDimensions } from "react-native";
import { Stack } from "expo-router";
import {
  Button,
  ContentUnavailableView,
  ContextMenu,
  Divider,
  HStack,
  Image,
  Menu,
  RNHostView,
  RoundedRectangle,
  Text,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import { animation, Animation, background, buttonStyle, clipShape, font, foregroundStyle, frame, lineLimit, padding, shapes } from "@expo/ui/swift-ui/modifiers";
import type { MediaAsset } from "@/lib/api";
import { canRetryMedia, mediaCaption, type FolderSummary } from "@/lib/use-media-library";
import { usePalette } from "@/theme/use-palette";
import { M3Appear, M3Dialog, M3PromptDialog, M3Skeleton } from "@/components/m3";
import type { ContentViewProps } from "../content-view-types";
import { Card, CardCaption, CardHeading, CardPage, CardPair, IconBubble, Spacer } from "./surfaces";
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

  const toggle = (id: string) => {
    haptic("selection");
    setPicked((prev) => (prev ? (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]) : prev));
  };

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
        <M3Skeleton variant="cards" />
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
        <CardHeading title={picked ? "Select" : folderId ? "In This Folder" : summaries.length ? "Not in a Folder" : "Media"} count={media.length} />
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

      {!picked && media.length ? (
        <>
          <CardHeading title="All items" count={media.length} />
          <Card spacing={0} inset={8}>
            {media.map((item, index) => (
              <VStack key={item.id} spacing={0}>
                {index > 0 ? <Divider /> : null}
                <HStack spacing={12} modifiers={[frame({ maxWidth: FILL, minHeight: 64 }), padding({ vertical: 6 })]}>
                  <ZStack modifiers={[frame({ width: 56, height: 56 }), clipShape("roundedRectangle", 12)]}>
                    <Thumb asset={item} preview={previews[item.id]} />
                  </ZStack>
                  <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
                    <Text modifiers={[font({ textStyle: "body", weight: "semibold" }), lineLimit(1)]}>{item.name}</Text>
                    <CardCaption>{[item.created_at ? new Date(item.created_at).toLocaleDateString() : null, mediaCaption(item)].filter(Boolean).join(" · ")}</CardCaption>
                  </VStack>
                </HStack>
              </VStack>
            ))}
          </Card>
        </>
      ) : null}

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
          <Text modifiers={[font({ textStyle: "headline" }), lineLimit(2)]}>{folder.name}</Text>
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
  const { fontScale } = useWindowDimensions();
  const caption = mediaCaption(asset);
  const previewHeight = Math.max(208, Math.min(360, 208 * fontScale));
  const card = preview ? (
    <Card onPress={onPress} inset={0} spacing={0}>
      <ZStack alignment="bottomLeading" modifiers={[frame({ maxWidth: FILL, minHeight: previewHeight, maxHeight: previewHeight }), clipShape("roundedRectangle", 24)]}>
        <Thumb asset={asset} preview={preview} />
        <VStack alignment="leading" spacing={4} modifiers={[frame({ maxWidth: FILL, alignment: "bottomLeading" }), padding({ all: 12 }), background("#00000073")]}>
          <Text modifiers={[font({ textStyle: "headline" }), foregroundStyle("#ffffff"), lineLimit(2)]}>{asset.name}</Text>
          <HStack spacing={5}>
            <Text modifiers={[font({ textStyle: "subheadline" }), foregroundStyle("#ffffffe6"), lineLimit(1)]}>{caption}</Text>
          </HStack>
        </VStack>
        {durationLabel(asset) ? (
          <VStack modifiers={[frame({ maxWidth: FILL, maxHeight: FILL, alignment: "topTrailing" }), padding({ all: 8 })]}>
            <Text modifiers={[font({ textStyle: "caption2", weight: "semibold" }), foregroundStyle("#ffffff"), padding({ horizontal: 8, vertical: 3 }), background("#0000008c", shapes.capsule())]}>{durationLabel(asset)}</Text>
          </VStack>
        ) : null}
        {picking ? <VStack modifiers={[frame({ maxWidth: FILL, maxHeight: FILL, alignment: "topTrailing" })]}><PickBadge order={order} /></VStack> : null}
      </ZStack>
    </Card>
  ) : (
    <Card onPress={onPress} spacing={10}>
      <ZStack alignment="topTrailing" modifiers={[frame({ maxWidth: FILL, minHeight: THUMB_HEIGHT, maxHeight: THUMB_HEIGHT })]}>
        <Thumb asset={asset} preview={preview} />
        {picking ? <PickBadge order={order} /> : null}
      </ZStack>
      <VStack alignment="leading" spacing={2}>
        <Text modifiers={[font({ textStyle: "subheadline", weight: "semibold" }), lineLimit(2)]}>{asset.name}</Text>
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
  const palette = usePalette();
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
  const palette = usePalette();
  const { reducedMotion } = useAccessibilityPreferences();
  return (
    <ZStack modifiers={[padding({ all: 8 }), ...(!reducedMotion ? [animation(Animation.spring({ duration: 0.3, bounce: 0.2 }), order)] : [])]}>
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
  const { width, fontScale } = useWindowDimensions();
  if (width < 360 || fontScale > 1.3) return null;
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

function durationLabel(asset: MediaAsset): string | null {
  if (asset.kind !== "video") return null;
  if (!asset.duration_ms) return "Video";
  const seconds = Math.round(asset.duration_ms / 1000);
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`;
}

function plural(count: number, noun: string): string {
  return count === 1 ? `1 ${noun}` : `${count} ${noun}s`;
}

function countLabel(count: number): string {
  return plural(count, "item");
}

const styles = StyleSheet.create({
  thumb: { flex: 1, width: "100%", borderRadius: 24, borderCurve: "continuous" },
});
