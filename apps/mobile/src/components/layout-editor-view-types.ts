import type { ReactNode } from "react";
import type { FitMode, Zone } from "@/lib/api";

export type LayoutContentMode = "playlist" | "media" | "widget";

export interface LayoutEditorViewProps {
  loading: boolean;
  missing: boolean;
  title: string;
  subtitle: string;
  error: string;
  busy: boolean;
  readOnly: boolean;
  zones: Zone[];
  selectedId: string | null;
  selectedName?: string;
  mode: LayoutContentMode;
  modeLabel: string;
  fit: FitMode;
  fitLabel: string;
  contentLabel?: string;
  showUpload: boolean;
  onBack: () => void;
  onRetry: () => void;
  onDismissError: () => void;
  onSelectZone: (id: string) => void;
  zoneCaption: (zoneId: string) => string | undefined;
  onPickMode: () => void;
  onPickFit: () => void;
  onPickContent: () => void;
  onSetMode: (mode: LayoutContentMode) => void;
  onSetFit: (fit: FitMode) => void;
  onUpload: () => void;
  onSave: () => void;
  sheet: ReactNode;
}
