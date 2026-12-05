import { M3Banner, M3Button, M3Empty, M3FabMenu, M3Loading, M3Row, M3Screen, M3Section } from "@/components/m3";
import type { PlaylistEditorViewProps } from "./playlist-editor-view-types";

function iconFor(kind: PlaylistEditorViewProps["items"][number]["kind"]) {
  if (kind === "video") return require("@/assets/icons/movie.xml");
  if (kind === "image") return require("@/assets/icons/image.xml");
  return require("@/assets/icons/text_fields.xml");
}

export function PlaylistEditorView(props: PlaylistEditorViewProps) {
  if (props.loading) {
    return (
      <M3Screen title="Playlist" onBack={props.onBack}>
        <M3Loading label="Loading playlist…" />
      </M3Screen>
    );
  }
  if (props.missing) {
    return (
      <M3Screen title="Playlist" onBack={props.onBack}>
        <M3Banner message={props.error || "Playlist not found"} onRetry={props.onRetry} />
      </M3Screen>
    );
  }
  return (
    <M3Screen
      title={props.title}
      subtitle={props.subtitle}
      onBack={props.onBack}
      busy={props.busy}
      snackbar={{ message: props.error || props.notice, actionLabel: props.error ? "Retry" : undefined, onAction: props.error ? props.onRetry : undefined, onDismiss: props.onDismissSnack }}
      sheet={props.sheet}
      dialog={props.dialog}
      fab={props.editor ? (
        <M3FabMenu
          label="Add"
          icon={require("@/assets/icons/add.xml")}
          actions={[
            { label: "Add media", icon: require("@/assets/icons/photo_library.xml"), onPress: props.onAddMedia },
            { label: "Add text slide", icon: require("@/assets/icons/text_fields.xml"), onPress: props.onAddSlide },
            ...(props.dirty ? [{ label: "Save", icon: require("@/assets/icons/save.xml"), onPress: props.onSave }] : []),
          ]}
        />
      ) : undefined}
    >
      <M3Section label={props.editor ? "Items · tap one to change it" : "Items"} />
      {props.items.length === 0 ? (
        <M3Empty icon={require("@/assets/icons/playlist_play.xml")} title="Empty playlist" body={props.editor ? "Add media from your library, or a text slide, with the Add button." : "Nothing in it yet."} />
      ) : props.items.map((item, index) => (
        <M3Row
          key={item.key}
          index={index}
          count={props.items.length}
          title={`${index + 1}. ${item.title}`}
          meta={item.meta}
          leadingIcon={iconFor(item.kind)}
          onPress={props.editor ? () => props.onSelect(index) : undefined}
        />
      ))}
      {props.editor ? <>
        <M3Section label="Playlist" />
        {props.dirty ? <M3Button title="Save changes" onPress={props.onSave} /> : null}
        {props.publisher ? (
          <M3Button title="Publish" variant={props.dirty ? "outlined" : undefined} disabled={!props.canPublish} onPress={props.onPublish} />
        ) : (
          <M3Button title="Ask to publish" disabled={!props.canPublish} onPress={props.onAsk} />
        )}
        <M3Row index={0} count={2} title="Rename" meta={props.title} leadingIcon={require("@/assets/icons/edit.xml")} onPress={props.onRename} />
        <M3Row index={1} count={2} title="Delete playlist" leadingIcon={require("@/assets/icons/delete.xml")} onPress={props.onDelete} />
      </> : null}
    </M3Screen>
  );
}
