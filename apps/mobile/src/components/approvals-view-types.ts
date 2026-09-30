import type { Approval } from "@/lib/api";

export type ApprovalsTab = "pending" | "history";

/**
 * The Approvals screen's view: what's waiting for review, kept apart from what
 * has been decided. The route owns the data and the actions; each platform
 * draws them in its own idiom (`approvals-view.tsx`, and
 * `ios/approvals-view.tsx` on iOS).
 */
export interface ApprovalsViewProps {
  loading: boolean;
  /** Oldest first: the one waiting longest is reviewed first. */
  pending: Approval[];
  /** Newest first. */
  decided: Approval[];
  tab: ApprovalsTab;
  onTabChange: (tab: ApprovalsTab) => void;
  /** The request an action is in flight for. */
  busyId: string | null;
  onApprove: (id: string) => void;
  /** Rejects with an optional note for the requester. */
  onReject: (id: string, note?: string) => void;
  error: string;
  onRetry: () => void;
  onDismissError: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  onBack: () => void;
}

export function formatWhen(iso: string | null | undefined): string {
  if (!iso) return "—";
  const time = Date.parse(iso);
  if (Number.isNaN(time)) return iso;
  const diff = Date.now() - time;
  if (diff < 60_000) return "Just now";
  if (diff < 3_600_000) return `${Math.floor(diff / 60_000)}m ago`;
  if (diff < 86_400_000) return `${Math.floor(diff / 3_600_000)}h ago`;
  if (diff < 7 * 86_400_000) return `${Math.floor(diff / 86_400_000)}d ago`;
  return new Date(time).toLocaleDateString();
}

/** "Playlist", "Layout" — the resource type as a person says it. */
export function resourceLabel(type: string): string {
  return type ? type.charAt(0).toUpperCase() + type.slice(1).replace(/_/g, " ") : "Request";
}
