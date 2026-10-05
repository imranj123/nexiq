import type { ReactNode } from "react";

/** One of the operator tools the More tab links to. */
export interface MoreLink {
  href: string;
  title: string;
  meta: string;
}

export const OPERATOR_LINKS: MoreLink[] = [
  { href: "/(app)/menus", title: "Menus", meta: "Sold out, publish, go live" },
  { href: "/(app)/schedules", title: "Schedules", meta: "Menu dayparts (read-only)" },
  { href: "/(app)/content", title: "Media", meta: "Browse and upload assets" },
  { href: "/(app)/approvals", title: "Approvals", meta: "Review publish requests" },
  { href: "/(app)/reports", title: "Reports", meta: "Proof of play and uptime" },
  { href: "/(app)/organization", title: "Organizations", meta: "Switch org or workspace" },
];

/**
 * The More tab's view. The route owns the account, the appearance choice and
 * sign-out; each platform draws them in its own idiom (`more-view.tsx`, and
 * `ios/more-view.tsx` on iOS).
 */
export interface MoreViewProps {
  account: { email: string; name?: string; role?: string };
  org: { name: string; workspaces: { id: string; name: string }[] };
  /** "Version 1.2.0 (41)", with the cloud's address in development. */
  about: string;
  /** Opens account deletion. */
  onDeleteAccount: () => void;
  /** The current theme's label, e.g. "Dark". */
  appearance: string;
  onPickAppearance: () => void;
  /**
   * "Notify me about new screens nearby", for people who can add screens on
   * a build with Bluetooth; absent otherwise.
   */
  nearby?: { on: boolean; onChange: (on: boolean) => void };
  /** Billing, for admins and owners: its state in a line ("Trial until 19 Oct"); absent otherwise. */
  billing?: { caption: string; onOpen: () => void };
  /** The appearance picker (`M3Picker`), placed by each view where sheets go. */
  sheet: ReactNode;
  onOpen: (href: string) => void;
  signingOut: boolean;
  onSignOut: () => void;
  error: string;
  onRetry: () => void;
  onDismissError: () => void;
  refreshing: boolean;
  onRefresh: () => void;
}
