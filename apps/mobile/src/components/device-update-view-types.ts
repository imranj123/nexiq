import type { Device, DeviceUpdate } from "@/lib/api";

/** What the update sheet draws; the route loads it and runs the actions. */
export interface DeviceUpdateViewProps {
  loading: boolean;
  device: Device | null;
  update: DeviceUpdate | null;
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
  /** Opens the screen's past updates. */
  onHistory: () => void;
}
