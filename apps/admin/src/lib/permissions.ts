import type { Schemas } from "@/api/client";

export type OrgRole = "owner" | "admin" | "publisher" | "editor" | "viewer";

// The server's role ranks (internal/authz), used only to hide what a role
// can't do. The server still checks every request.
const rank: Record<OrgRole, number> = { viewer: 1, editor: 2, publisher: 3, admin: 4, owner: 5 };

export function atLeast(role: string | undefined, least: OrgRole): boolean {
  return !!role && (rank[role as OrgRole] ?? 0) >= rank[least];
}

/** Whether the signed-in member may act at role least. */
export function can(me: Schemas["Me"] | null | undefined, least: OrgRole): boolean {
  return me?.scope === "org" && atLeast(me.role, least);
}

export function isPlatformAdmin(me: Schemas["Me"] | null | undefined): boolean {
  return me?.scope === "platform" && me.platform_role === "platform_admin";
}

export const ROLE_LABELS: Record<OrgRole, string> = {
  owner: "Owner",
  admin: "Admin",
  publisher: "Publisher",
  editor: "Editor",
  viewer: "Viewer",
};

export const ROLE_HINTS: Record<OrgRole, string> = {
  owner: "Everything, including billing, security and other owners",
  admin: "Team, screens and settings",
  publisher: "Decides what plays: publishes and approves",
  editor: "Creates and edits content, asks for approval",
  viewer: "Sees everything, changes nothing",
};
