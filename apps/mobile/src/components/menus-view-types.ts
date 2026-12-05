import type { Menu } from "@/lib/api";

export interface MenusViewProps {
  loading: boolean;
  error: string;
  refreshing: boolean;
  onRefresh: () => void;
  onRetry: () => void;
  onDismissError: () => void;
  onBack: () => void;
  menus: Menu[];
  onOpen: (id: string) => void;
}
