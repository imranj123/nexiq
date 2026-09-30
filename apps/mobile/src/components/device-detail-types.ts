import type { Device, DeviceUpdate, RemoteAction, UpdateAttempt } from "@/lib/api";

/** One assignable choice; `null` is a real choice ("None" clears it). */
export interface AssignOption {
  id: string | null;
  label: string;
}

/**
 * A screen's detail view. The route owns the data and every call to the cloud;
 * each platform owns its own UI state — which picker is open, the confirm
 * dialogs, the name being edited — and draws it in its own idiom
 * (`device-detail-view.tsx`, and `ios/device-detail-view.tsx` on iOS).
 */
export interface DeviceDetailViewProps {
  /** First load still running. */
  loading: boolean;
  /** `null` once loaded means the screen was not found or could not load. */
  device: Device | null;
  /** The last failure; empty when there is none. */
  error: string;
  onRetry: () => void;
  onDismissError: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  /** Rename, assignment or reboot in flight. */
  busy: boolean;
  layoutOptions: AssignOption[];
  playlistOptions: AssignOption[];
  onRename: (name: string) => Promise<void>;
  onAssign: (patch: { playlist_id?: string | null; layout_id?: string | null }) => Promise<void>;
  /** Resolves `true` when the cloud accepted the command. */
  onReboot: () => Promise<boolean>;
  /**
   * One remote press: arrows, home, settings, or power. Resolves to whether
   * the screen already has the command. Does not mark the page busy.
   */
  onRemote: (action: RemoteAction) => Promise<"sent" | "queued" | null>;
  /** The screen's software; `null` until loaded or when the cloud can't say. */
  update: DeviceUpdate | null;
  /** Its most recent update attempt, for how it ended. */
  lastUpdate: UpdateAttempt | null;
  /** Opens the update sheet: what's new, and Update now. */
  onOpenUpdate: () => void;
  /** Opens the screen's update history. */
  onUpdateHistory: () => void;
  /** Opens the assigned layout's editor, or the layouts list when none is set. */
  onOpenLayout: () => void;
  onBack: () => void;
}
