import type { ReactNode } from "react";
import type { Playlist } from "@/lib/api";

export type PlaylistFilter = "all" | "draft" | "published";

export interface PlaylistsViewProps {
  loading: boolean;
  busy: boolean;
  error: string;
  refreshing: boolean;
  onRefresh: () => void;
  onRetry: () => void;
  onDismissError: () => void;
  onBack: () => void;
  filter: PlaylistFilter;
  onFilter: (filter: PlaylistFilter) => void;
  playlists: Playlist[];
  shown: Playlist[];
  editor: boolean;
  onOpen: (id: string) => void;
  onNew: () => void;
  dialog: ReactNode;
}
