import type { Device } from "@/lib/api";

export type FleetFilter = "all" | "online" | "offline";

export interface FleetListProps {
  devices: Device[];
  /** Total across all filters, for the headline. */
  total: number;
  onlineCount: number;
  /** Full fleet, independent of the visible filter. */
  onlineIds: string[];
  filter: FleetFilter;
  onFilterChange: (filter: FleetFilter) => void;
  playlistName: (id: string | null) => string;
  /** Delivery state from Cloud device fields (NEXIQ operator view). */
  deliveryLabel?: (device: Device) => string;
  lastSeen: (iso: string | null) => string;
  loading: boolean;
  refreshing: boolean;
  onRefresh: () => void;
  onSelect: (id: string) => void;
  /** Transient load failure, surfaced as a snackbar by the list's screen. */
  error?: string;
  onRetry?: () => void;
  onDismissError?: () => void;
  /** The venue (workspace) and organisation the fleet belongs to. */
  venue?: { name: string; org?: string };
  /** When the fleet was last loaded, in ms since the epoch. */
  updatedAt?: number | null;
  /** Screens that just appeared (all of them on the first load): they animate in. */
  freshIds?: string[];
  /** A billing notice for the organization (payment late, trial ending). */
  notice?: string;
  /** The notice's title, naming the situation ("Start your free trial"). */
  noticeTitle?: string;
  /** Opens Billing from the notice (admins and owners). */
  onNotice?: () => void;
  /** Screens that can update ("3 screens can update"); opens the first one's update sheet. */
  updates?: { title: string; meta: string; onPress: () => void };
  /** Shown in the fleet subtitle when some screens need attention. */
  attentionCount?: number;
}

export const FLEET_FILTERS: { key: FleetFilter; label: string }[] = [
  { key: "all", label: "All" },
  { key: "online", label: "Online" },
  { key: "offline", label: "Offline" },
];
