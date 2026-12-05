import { M3Skeleton } from "@/components/m3";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { View } from "react-native";
import { Stack } from "expo-router";
import { Button, ContentUnavailableView, Form, Host, HStack, Image, ProgressView, Section, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import { buttonStyle, contentShape, shapes, disabled as disabledModifier, font, foregroundStyle, frame, listStyle, scrollContentBackground, tint } from "@expo/ui/swift-ui/modifiers";
import { usePalette } from "@/theme/use-palette";
import type { PlaylistEditorRow, PlaylistEditorViewProps } from "../playlist-editor-view-types";
import { FILL, GlassToast } from "./shared";
import { CardPage, ColorWash, glassListRow, useGroupedSurface } from "./surfaces";
import { ScrollEdgeLink } from "../../../modules/nexiq-scroll-edge";

const DESTRUCTIVE = "#ff3b30";

/**
 * A playlist as an inset grouped list. Item actions open the one sheet the
 * route already owns — a Menu inside this Form crashes the dev client.
 */
export function PlaylistEditorView(props: PlaylistEditorViewProps) {
  const palette = usePalette();
  const groupedSurface = useGroupedSurface();
  const insets = useSafeAreaInsets();
  if (props.loading) {
    return <CardPage title="Playlist"><M3Skeleton variant="detail" /></CardPage>;
  }
  if (props.missing) {
    return <CardPage title="Playlist">
      <ContentUnavailableView title="Playlist Not Found" systemImage="list.and.film" description={props.error || "It may have been deleted."} />
      <Button label="Try Again" onPress={props.onRetry} modifiers={[buttonStyle("borderedProminent"), frame({ maxWidth: FILL, minHeight: 44 }), tint(palette.primary)]} />
    </CardPage>;
  }
  return (
    <View style={{ flex: 1, backgroundColor: palette.background }}>
      <Stack.Screen options={{ title: props.title, headerLargeTitleEnabled: true }} />
      <ScrollEdgeLink subtitle={props.subtitle} />
      {props.editor ? (
        <Stack.Toolbar placement="right">
          <Stack.Toolbar.Menu disabled={props.busy} icon="plus" accessibilityLabel="Add">
            <Stack.Toolbar.MenuAction icon="photo.on.rectangle" onPress={props.onAddMedia}>Add media</Stack.Toolbar.MenuAction>
            <Stack.Toolbar.MenuAction icon="textformat" onPress={props.onAddSlide}>Add text slide</Stack.Toolbar.MenuAction>
            {props.dirty ? <Stack.Toolbar.MenuAction icon="square.and.arrow.down" onPress={props.onSave}>Save</Stack.Toolbar.MenuAction> : null}
          </Stack.Toolbar.Menu>
        </Stack.Toolbar>
      ) : null}
      <Host style={{ position: "absolute", top: 0, right: 0, bottom: 0, left: 0 }} colorScheme={palette.scheme} pointerEvents="none">
        <ColorWash />
      </Host>
      <Host style={{ flex: 1 }} colorScheme={palette.scheme}>
        <Form modifiers={[disabledModifier(props.busy), tint(palette.primary), listStyle("insetGrouped"), scrollContentBackground("hidden")]}>
          <Section title="Items" footer={props.items.length === 0 && props.editor ? "Add media from your library, or a text slide." : undefined}>
            {props.items.length === 0 ? (
              <Text modifiers={[foregroundStyle(palette.onSurfaceVariant)]}>No items yet</Text>
            ) : props.items.map((item, index) => (
              <ItemRow key={item.key} item={item} editor={props.editor} onPress={() => props.onSelect(index)} />
            ))}
          </Section>
          {props.editor ? (
            <Section>
              {props.dirty ? <RowButton label="Save changes" onPress={props.onSave} /> : null}
              {props.publisher ? (
                <RowButton label="Publish" onPress={props.canPublish ? props.onPublish : undefined} color={props.canPublish ? palette.primary : palette.onSurfaceVariant} />
              ) : (
                <RowButton label="Ask to publish" onPress={props.canPublish ? props.onAsk : undefined} />
              )}
              <Button onPress={props.onRename} modifiers={[buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 }), ...glassListRow(groupedSurface)]}>
                <HStack modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
                  <Text>Rename</Text>
                  <Spacer />
                  <Text modifiers={[foregroundStyle(palette.onSurfaceVariant)]}>{props.title}</Text>
                </HStack>
              </Button>
            </Section>
          ) : null}
          {props.editor ? (
            <Section>
              <RowButton label="Delete playlist" onPress={props.onDelete} color={DESTRUCTIVE} />
            </Section>
          ) : null}
          {props.busy ? <Section><ProgressView /></Section> : null}
        </Form>
      </Host>
      {props.sheet}
      {props.dialog}
      <GlassToast request={{ message: props.error || props.notice, actionLabel: props.error ? "Retry" : undefined, onAction: props.error ? props.onRetry : undefined, onDismiss: props.onDismissSnack }} bottom={insets.bottom + 12} />
    </View>
  );
}

function ItemRow({ item, editor, onPress }: { item: PlaylistEditorRow; editor: boolean; onPress: () => void }) {
  const palette = usePalette();
  const groupedSurface = useGroupedSurface();
  const glass = glassListRow(groupedSurface);
  const symbol = item.kind === "video" ? "film" : item.kind === "image" ? "photo" : "textformat";
  const body = (
    <HStack spacing={12} modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
      <Image systemName={symbol} modifiers={[font({ textStyle: "body" }), foregroundStyle({ type: "hierarchical", style: "secondary" }), frame({ width: 24 })]} />
      <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
        <Text>{item.title}</Text>
        <Text modifiers={[font({ textStyle: "footnote" }), foregroundStyle(palette.onSurfaceVariant)]}>{item.meta}</Text>
      </VStack>
      {editor ? <Image systemName="chevron.right" modifiers={[font({ size: 13, weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} /> : null}
    </HStack>
  );
  if (!editor) return <HStack modifiers={glass}>{body}</HStack>;
  return (
    <Button onPress={onPress} modifiers={[disabledModifier(!onPress), buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 }), ...glass]}>
      {body}
    </Button>
  );
}

function RowButton({ label, onPress, color }: { label: string; onPress?: () => void; color?: string }) {
  const groupedSurface = useGroupedSurface();
  return (
    <Button onPress={onPress} modifiers={[disabledModifier(!onPress), buttonStyle("plain"), frame({ maxWidth: FILL, minHeight: 44 }), ...glassListRow(groupedSurface)]}>
      <HStack modifiers={[frame({ maxWidth: 100_000, minHeight: 44 }), contentShape(shapes.rectangle())]}>
        <Text modifiers={color ? [foregroundStyle(color)] : []}>{label}</Text>
        <Spacer />
      </HStack>
    </Button>
  );
}
