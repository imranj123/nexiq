/* eslint-disable react-refresh/only-export-components -- a route table, not a hot-reload boundary */
import type { ComponentType } from "react";
import {
  Activity,
  BarChart3,
  CalendarClock,
  CheckCheck,
  CreditCard,
  Grid3x3,
  Image,
  LayoutTemplate,
  ListVideo,
  UtensilsCrossed,
  Monitor,
  Network,
  Plus,
  Puzzle,
  Settings,
  ShieldCheck,
  UserPlus,
  Users,
} from "lucide-react";
import { Navigate, Outlet } from "react-router-dom";
import { AppShell, Brand, type NavGroup } from "@/components/app-shell";
import { ConflictDialog } from "@/components/conflict-dialog";
import { NotFound, RouteError } from "@/components/errors";
import { Login } from "@/features/auth/login";
import { AcceptInvite, ForgotPassword, Handoff, ResetPassword } from "@/features/auth/simple-pages";
import { ClaimLink, DisplaysPage } from "@/features/org/displays";
import { BillingBanner, QuickCreate, SupportBanner, WorkspaceSwitcher } from "@/features/org/shell";
import { WorkspaceProvider } from "@/features/org/workspace";
import { hostConfig } from "@/lib/host";
import { can } from "@/lib/permissions";
import { RequireSession, useMe } from "@/lib/session";
import type { RouteObject } from "react-router-dom";

/** A route that loads its page module on first visit. */
function page<K extends string>(load: () => Promise<Record<K, ComponentType>>, name: K) {
  return async () => ({ Component: (await load())[name] });
}

// <slug>.<domain>: one organization's console.

function nav(admin: boolean, features: readonly string[]): NavGroup[] {
  const labs = [
    ...(features.includes("walls") ? [{ to: "/walls", label: "Video walls", icon: Grid3x3 }] : []),
    ...(features.includes("mesh") ? [{ to: "/mesh", label: "Mesh", icon: Network }] : []),
  ];
  return [
    {
      items: [
        { to: "/", label: "Screens", icon: Monitor, end: true },
        { to: "/schedule", label: "Schedule", icon: CalendarClock },
      ],
    },
    {
      label: "Content",
      items: [
        { to: "/content", label: "Media", icon: Image },
        { to: "/menu", label: "Menu", icon: UtensilsCrossed },
        { to: "/playlists", label: "Playlists", icon: ListVideo },
        { to: "/layouts", label: "Layouts", icon: LayoutTemplate },
        { to: "/widgets", label: "Widgets", icon: Puzzle },
      ],
    },
    {
      label: "Review",
      items: [
        { to: "/approvals", label: "Approvals", icon: CheckCheck },
        { to: "/reports", label: "Reports", icon: BarChart3 },
        { to: "/activity", label: "Activity", icon: Activity },
      ],
    },
    // Labs features are off unless NEXIQ turns them on for the organization.
    ...(labs.length ? [{ label: "Labs", items: labs }] : []),
    {
      label: "Organization",
      items: [
        ...(admin
          ? [
              { to: "/team", label: "Team", icon: Users },
              { to: "/billing", label: "Billing", icon: CreditCard },
            ]
          : []),
        { to: "/settings", label: "Settings", icon: Settings },
        { to: "/security", label: "Security", icon: ShieldCheck },
      ],
    },
  ];
}

function Shell() {
  const { data: me } = useMe();
  const admin = can(me, "admin");
  const editor = can(me, "editor");
  return (
    <WorkspaceProvider>
      <AppShell
        brand={<Brand sub={me?.org?.name ?? hostConfig().slug} />}
        nav={nav(admin, me?.features ?? [])}
        sidebarTop={
          <div className="grid gap-2">
            <QuickCreate />
            <WorkspaceSwitcher />
          </div>
        }
        banner={
          <>
            <SupportBanner />
            <BillingBanner />
          </>
        }
        securityPath="/security"
        actions={[
          ...(editor
            ? [
                { label: "New playlist", icon: Plus, to: "/playlists?new=1", keywords: ["create"] },
                {
                  label: "Add media",
                  icon: Image,
                  to: "/content?add=1",
                  keywords: ["upload", "image", "video"],
                },
              ]
            : []),
          ...(admin
            ? [
                {
                  label: "Add a screen",
                  icon: Monitor,
                  to: "/?claim=1",
                  keywords: ["claim", "pair", "device"],
                },
                {
                  label: "Invite someone",
                  icon: UserPlus,
                  to: "/team?invite=1",
                  keywords: ["member", "team"],
                },
              ]
            : []),
        ]}
      />
      <ConflictDialog />
    </WorkspaceProvider>
  );
}

function Guarded() {
  return (
    <RequireSession scope="org">
      <Shell />
    </RequireSession>
  );
}

export const routes: RouteObject[] = [
  {
    errorElement: <RouteError />,
    children: [
      { path: "/login", element: <Login /> },
      { path: "/auth/handoff", element: <Handoff /> },
      { path: "/forgot-password", element: <ForgotPassword /> },
      { path: "/reset-password", element: <ResetPassword /> },
      { path: "/invite", element: <AcceptInvite /> },
      {
        path: "/",
        element: <Guarded />,
        errorElement: <RouteError />,
        children: [
          { index: true, element: <DisplaysPage />, handle: { crumb: "Screens" } },
          {
            path: "screens/:id",
            lazy: page(() => import("@/features/org/screen-detail"), "ScreenDetailPage"),
            handle: { crumb: "Screen" },
          },
          { path: "claim", element: <ClaimLink /> },
          { path: "devices/:id", element: <Navigate to="/" replace /> },
          {
            path: "schedule",
            lazy: page(() => import("@/features/org/schedule"), "SchedulePage"),
            handle: { crumb: "Schedule" },
          },
          {
            path: "content",
            lazy: page(() => import("@/features/org/content"), "ContentPage"),
            handle: { crumb: "Media" },
          },
          {
            path: "menu",
            element: <Outlet />,
            handle: { crumb: "Menu" },
            children: [
              { index: true, lazy: page(() => import("@/features/org/menus"), "MenuPage") },
              {
                path: ":id/design",
                lazy: page(() => import("@/features/org/menu-design-page"), "MenuDesignPage"),
                handle: { crumb: "Design", full: true },
              },
              {
                path: ":id",
                lazy: page(() => import("@/features/org/menus"), "MenuEditorPage"),
                handle: { crumb: "Board" },
              },
              {
                path: ":id/screens",
                lazy: page(() => import("@/features/org/menu-screens"), "MenuScreensPage"),
                handle: { crumb: "Screens" },
              },
            ],
          },
          {
            path: "playlists",
            element: <Outlet />,
            handle: { crumb: "Playlists" },
            children: [
              {
                index: true,
                lazy: page(() => import("@/features/org/playlists"), "PlaylistsPage"),
              },
              {
                path: ":id",
                lazy: page(() => import("@/features/org/playlists"), "PlaylistEditorPage"),
                handle: { crumb: "Playlist" },
              },
            ],
          },
          {
            path: "layouts",
            element: <Outlet />,
            handle: { crumb: "Layouts" },
            children: [
              { index: true, lazy: page(() => import("@/features/org/layouts"), "LayoutsPage") },
              {
                path: ":id",
                lazy: page(() => import("@/features/org/layouts"), "LayoutEditorPage"),
                handle: { crumb: "Layout" },
              },
            ],
          },
          {
            path: "widgets",
            lazy: page(() => import("@/features/org/widgets"), "WidgetsPage"),
            handle: { crumb: "Widgets" },
          },
          {
            path: "approvals",
            lazy: page(() => import("@/features/org/review"), "ApprovalsPage"),
            handle: { crumb: "Approvals" },
          },
          {
            path: "reports",
            lazy: page(() => import("@/features/org/review"), "ReportsPage"),
            handle: { crumb: "Reports" },
          },
          {
            path: "activity",
            lazy: page(() => import("@/features/org/review"), "ActivityPage"),
            handle: { crumb: "Activity" },
          },
          {
            path: "walls",
            lazy: page(() => import("@/features/org/labs"), "WallsPage"),
            handle: { crumb: "Video walls" },
          },
          {
            path: "mesh",
            lazy: page(() => import("@/features/org/labs"), "MeshPage"),
            handle: { crumb: "Mesh" },
          },
          {
            path: "team",
            lazy: page(() => import("@/features/org/team"), "TeamPage"),
            handle: { crumb: "Team" },
          },
          {
            path: "settings",
            lazy: page(() => import("@/features/org/settings"), "SettingsPage"),
            handle: { crumb: "Settings" },
          },
          {
            path: "billing",
            lazy: page(() => import("@/features/org/billing"), "BillingPage"),
            handle: { crumb: "Billing" },
          },
          {
            path: "security",
            lazy: page(() => import("@/features/account/security"), "SecurityPage"),
            handle: { crumb: "Security" },
          },
          { path: "*", element: <NotFound /> },
        ],
      },
    ],
  },
];
