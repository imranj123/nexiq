import type { ReactNode } from "react";

export type PlaylistItemAction = "up" | "down" | "duration" | "title" | "subtitle" | "remove";

export interface PlaylistEditorRow {
  key: string;
  title: string;
  meta: string;
  kind: "video" | "image" | "slide";
  isSlide: boolean;
  canMoveUp: boolean;
  canMoveDown: boolean;
}

export interface PlaylistEditorViewProps {
  loading: boolean;
  missing: boolean;
  title: string;
  subtitle: string;
  error: string;
  notice: string;
  busy: boolean;
  editor: boolean;
  publisher: boolean;
  dirty: boolean;
  canPublish: boolean;
  items: PlaylistEditorRow[];
  onBack: () => void;
  onRetry: () => void;
  onDismissSnack: () => void;
  onSelect: (index: number) => void;
  onAction: (index: number, action: PlaylistItemAction) => void;
  onAddMedia: () => void;
  onAddSlide: () => void;
  onSave: () => void;
  onPublish: () => void;
  onAsk: () => void;
  onRename: () => void;
  onDelete: () => void;
  sheet: ReactNode;
  dialog: ReactNode;
}
