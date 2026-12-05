import type { ReactNode } from "react";
import type { Layout } from "@/lib/api";

export interface LayoutsViewProps {
  loading: boolean;
  busy: boolean;
  error: string;
  refreshing: boolean;
  onRefresh: () => void;
  onRetry: () => void;
  onDismissError: () => void;
  onBack: () => void;
  tab: string;
  onTab: (tab: string) => void;
  query: string;
  onQuery: (query: string) => void;
  customCount: number;
  templateCount: number;
  /** The page the shared list shows. */
  visible: Layout[];
  /** Every match, so iOS can scroll instead of paging. */
  matches: Layout[];
  isTemplate: boolean;
  page: number;
  pages: number;
  onPage: (page: number) => void;
  onOpen: (layout: Layout) => void;
  onNew: () => void;
  sheet: ReactNode;
}
