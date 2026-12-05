import type { ReactNode } from "react";
import type { MenuItem } from "@/lib/api";

export interface MenuDetailRow {
  key: string;
  name: string;
  meta: string;
  caption?: string;
  soldOut: boolean;
  item: MenuItem;
}

export interface MenuDetailViewProps {
  title: string;
  loading: boolean;
  busy: boolean;
  error: string;
  refreshing: boolean;
  onRefresh: () => void;
  onBack: () => void;
  onRetry: () => void;
  onDismissError: () => void;
  query: string;
  onQuery: (query: string) => void;
  status: string;
  onStatus: (status: string) => void;
  sectionLabel: string;
  onPickSection: () => void;
  total: number;
  visible: MenuDetailRow[];
  matches: MenuDetailRow[];
  page: number;
  pages: number;
  onPage: (page: number) => void;
  onOpen: (item: MenuItem) => void;
  onToggleSoldOut: (item: MenuItem) => void;
  onOffer: (item: MenuItem) => void;
  sheet: ReactNode;
  dialog: ReactNode;
}
