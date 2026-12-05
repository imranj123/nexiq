import { M3Chip, M3ChipRow, M3Empty, M3Fab, M3Loading, M3Row, M3Screen } from "@/components/m3";
import { formatLoop, loopSeconds, stateLabel } from "@/lib/playlist";
import type { PlaylistFilter, PlaylistsViewProps } from "./playlists-view-types";

const FILTERS: { key: PlaylistFilter; label: string }[] = [
  { key: "all", label: "All" },
  { key: "draft", label: "Drafts" },
  { key: "published", label: "Published" },
];

export function PlaylistsView(props: PlaylistsViewProps) {
  const empty = props.playlists.length === 0;
  return (
    <M3Screen
      title="Playlists"
      subtitle="What your screens play, in order"
      onBack={props.onBack}
      busy={props.busy}
      refreshing={props.refreshing}
      onRefresh={props.onRefresh}
      snackbar={{ message: props.error, actionLabel: "Retry", onAction: props.onRetry, onDismiss: props.onDismissError }}
      dialog={props.dialog}
      fab={props.editor ? <M3Fab label="New playlist" icon={require("@/assets/icons/add.xml")} onPress={props.onNew} /> : undefined}
    >
      <M3ChipRow>
        {FILTERS.map((filter) => (
          <M3Chip key={filter.key} label={filter.label} selected={props.filter === filter.key} onPress={() => props.onFilter(filter.key)} />
        ))}
      </M3ChipRow>
      {props.loading ? <M3Loading label="Loading playlists…" /> : props.shown.length === 0 ? (
        <M3Empty
          icon={require("@/assets/icons/playlist_play.xml")}
          title={empty ? "No playlists yet" : "Nothing here"}
          body={empty ? (props.editor ? "Create one, then add media from your library or a text slide." : "An editor creates playlists; they show up here.") : props.filter === "draft" ? "Every playlist has been published." : "No playlist has been published yet."}
        />
      ) : props.shown.map((playlist, index) => {
        const count = playlist.items.length;
        const state = stateLabel(playlist);
        return (
          <M3Row
            key={playlist.id}
            index={index}
            count={props.shown.length}
            title={playlist.name}
            meta={`${count} ${count === 1 ? "item" : "items"} · ${formatLoop(loopSeconds(playlist.items))} a loop`}
            leadingIcon={require("@/assets/icons/playlist_play.xml")}
            badge={{ label: state, tone: state === "Published" ? "positive" : state === "Draft" ? "neutral" : "warning" }}
            onPress={() => props.onOpen(playlist.id)}
          />
        );
      })}
    </M3Screen>
  );
}
