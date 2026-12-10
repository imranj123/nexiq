import type { Device, DeviceUpdate, UpdateAttempt } from "@/lib/api";

/** What Software Update draws; the route loads it and runs the actions. */
export interface DeviceUpdateViewProps {
  loading: boolean;
  device: Device | null;
  update: DeviceUpdate | null;
  /** Its most recent update attempt, for how it ended. */
  lastUpdate: UpdateAttempt | null;
  /** When the last check finished, in ms; `null` before the first. */
  checkedAt: number | null;
  busy: boolean;
  refreshing: boolean;
  onRefresh: () => void;
  error: string;
  onBack: () => void;
  onRetry: () => void;
  onDismissError: () => void;
  onInstall: () => void;
  /** Opens carrying the update over from this phone. */
  onUpdateFromPhone: () => void;
  /** The same, by the name the iOS view uses. */
  onSideload: () => void;
  /** Opens the screen's past updates. */
  onHistory: () => void;
}
