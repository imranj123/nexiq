import type { UpdateAttempt } from "@/lib/api";

export interface UpdateHistoryViewProps {
  loading: boolean;
  attempts: UpdateAttempt[];
  error: string;
  refreshing: boolean;
  onRefresh: () => void;
  onBack: () => void;
  onRetry: () => void;
  onDismissError: () => void;
}
