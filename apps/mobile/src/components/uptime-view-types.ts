import type { UptimeDevice } from "@/lib/api";

export interface UptimeViewProps {
  loading: boolean;
  error: string;
  refreshing: boolean;
  onRefresh: () => void;
  onBack: () => void;
  onRetry: () => void;
  onDismissError: () => void;
  query: string;
  onQuery: (query: string) => void;
  total: number;
  matches: UptimeDevice[];
  visible: UptimeDevice[];
  page: number;
  pages: number;
  onPage: (page: number) => void;
  onOpen: (id: string) => void;
}
