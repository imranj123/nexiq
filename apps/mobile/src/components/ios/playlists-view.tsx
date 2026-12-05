import { Stack } from "expo-router";
import { ContentUnavailableView, HStack, Image, Picker, ProgressView, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import { font, foregroundStyle, frame, pickerStyle, tag } from "@expo/ui/swift-ui/modifiers";
import { haptic } from "@/lib/haptics";
import { formatLoop, loopSeconds, stateLabel } from "@/lib/playlist";
import type { PlaylistFilter, PlaylistsViewProps } from "../playlists-view-types";
import { Card, CardCaption, CardPage, CardTitle, IconBubble } from "./surfaces";
import { FILL } from "./shared";

export function PlaylistsView(props: PlaylistsViewProps) {
  const empty = props.playlists.length === 0;
  return (
    <CardPage
      title="Playlists"
      subtitle="What your screens play, in order"
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      dialog={props.dialog}
      toolbar={props.editor ? (
        <Stack.Toolbar placement="right">
          <Stack.Toolbar.Button icon="plus" accessibilityLabel="New playlist" onPress={props.onNew} />
        </Stack.Toolbar>
      ) : undefined}
    >
      <Picker selection={props.filter} onSelectionChange={(value) => { const next = String(value) as PlaylistFilter; if (next !== props.filter) { haptic("selection"); props.onFilter(next); } }} modifiers={[pickerStyle("segmented"), frame({ maxWidth: FILL })]}>
        <Text modifiers={[tag("all")]}>All</Text>
        <Text modifiers={[tag("draft")]}>Drafts</Text>
        <Text modifiers={[tag("published")]}>Published</Text>
      </Picker>
      {props.loading ? (
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
          <ProgressView />
          <CardCaption>Loading playlists…</CardCaption>
        </VStack>
      ) : props.shown.length === 0 ? (
        <ContentUnavailableView
          title={empty ? "No Playlists Yet" : "Nothing Here"}
          systemImage="list.and.film"
          description={empty ? (props.editor ? "Create one, then add media from your library or a text slide." : "An editor creates playlists; they show up here.") : props.filter === "draft" ? "Every playlist has been published." : "No playlist has been published yet."}
        />
      ) : props.shown.map((playlist) => {
        const count = playlist.items.length;
        const state = stateLabel(playlist);
        return (
          <Card key={playlist.id} onPress={() => props.onOpen(playlist.id)} spacing={12}>
            <HStack spacing={12}>
              <IconBubble systemName="list.and.film" emphasis size={44} />
              <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
                <CardTitle>{playlist.name}</CardTitle>
                <CardCaption>{`${count} ${count === 1 ? "item" : "items"} · ${formatLoop(loopSeconds(playlist.items))} a loop`}</CardCaption>
              </VStack>
              <Spacer />
              <Image systemName="chevron.right" modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]} />
            </HStack>
            <CardCaption>{state}</CardCaption>
          </Card>
        );
      })}
      {props.busy ? <ProgressView /> : null}
    </CardPage>
  );
}
