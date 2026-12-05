import type { PlaysSummary, UptimeDevice } from "@/lib/api";

/**
 * The Reports screen's view. The route loads both reports; each platform
 * draws them in its own idiom (`reports-view.tsx`, and `ios/reports-view.tsx`
 * on iOS).
 */
export interface ReportsViewProps {
  loading: boolean;
  summary: PlaysSummary;
  uptime: UptimeDevice[];
  error: string;
  onRetry: () => void;
  onDismissError: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  /** Opens a screen's detail. */
  onSelectScreen: (deviceId: string) => void;
  onBack: () => void;
  onOpenUptime: () => void;
}
