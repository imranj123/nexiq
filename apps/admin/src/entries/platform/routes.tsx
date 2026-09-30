/* eslint-disable react-refresh/only-export-components -- a route table, not a hot-reload boundary */
import type { ComponentType } from "react";
import {
  Boxes,
  Building2,
  CreditCard,
  HardDriveDownload,
  Rocket,
  LayoutDashboard,
  LifeBuoy,
  Plus,
  ScrollText,
  ShieldCheck,
  Users,
} from "lucide-react";
import { AppShell, Brand, type NavGroup } from "@/components/app-shell";
import { NotFound, RouteError } from "@/components/errors";
import { Login } from "@/features/auth/login";
import { AcceptInvite, ForgotPassword, ResetPassword } from "@/features/auth/simple-pages";
import { RequireSession } from "@/lib/session";
import type { RouteObject } from "react-router-dom";

/** A route that loads its page module on first visit. */
function page<K extends string>(load: () => Promise<Record<K, ComponentType>>, name: K) {
  return async () => ({ Component: (await load())[name] });
}

// admin.<domain>: the platform console, for NEXIQ staff only.
const nav: NavGroup[] = [
  { items: [{ to: "/", label: "Overview", icon: LayoutDashboard, end: true }] },
  {
    label: "Customers",
    items: [
      { to: "/orgs", label: "Organizations", icon: Building2 },
      { to: "/plans", label: "Plans", icon: CreditCard },
      { to: "/inventory", label: "Inventory", icon: Boxes },
      { to: "/support", label: "Support sessions", icon: LifeBuoy },
    ],
  },
  {
    label: "Platform",
    items: [
      { to: "/releases", label: "Releases", icon: HardDriveDownload },
      { to: "/rollouts", label: "Rollouts", icon: Rocket },
      { to: "/staff", label: "Staff", icon: Users },
      { to: "/audit", label: "Audit", icon: ScrollText },
      { to: "/account", label: "Security", icon: ShieldCheck },
    ],
  },
];

function Shell() {
  return (
    <RequireSession scope="platform">
      <AppShell
        brand={<Brand sub="Platform console" />}
        nav={nav}
        securityPath="/account"
        actions={[
          {
            label: "New organization",
            icon: Plus,
            to: "/orgs?new=1",
            keywords: ["create", "customer"],
          },
          {
            label: "Register a unit",
            icon: Boxes,
            to: "/inventory",
            keywords: ["device", "hardware"],
          },
        ]}
      />
    </RequireSession>
  );
}

export const routes: RouteObject[] = [
  {
    errorElement: <RouteError />,
    children: [
      { path: "/login", element: <Login /> },
      { path: "/forgot-password", element: <ForgotPassword /> },
      { path: "/reset-password", element: <ResetPassword /> },
      { path: "/invite", element: <AcceptInvite /> },
      {
        path: "/",
        element: <Shell />,
        errorElement: <RouteError />,
        handle: { crumb: "Platform" },
        children: [
          {
            index: true,
            lazy: page(() => import("@/features/platform/dashboard"), "PlatformDashboard"),
            handle: { crumb: "Overview" },
          },
          {
            path: "orgs",
            handle: { crumb: "Organizations" },
            children: [
              { index: true, lazy: page(() => import("@/features/platform/orgs"), "OrgsPage") },
              {
                path: ":id",
                lazy: page(() => import("@/features/platform/org-detail"), "OrgDetailPage"),
                handle: { crumb: "Organization" },
              },
            ],
          },
          {
            path: "inventory",
            handle: { crumb: "Inventory" },
            children: [
              {
                index: true,
                lazy: page(() => import("@/features/platform/inventory"), "InventoryPage"),
              },
              {
                path: ":id",
                lazy: page(() => import("@/features/platform/inventory"), "UnitDetailPage"),
                handle: { crumb: "Unit" },
              },
            ],
          },
          {
            path: "releases",
            lazy: page(() => import("@/features/platform/releases"), "ReleasesPage"),
            handle: { crumb: "Releases" },
          },
          {
            path: "rollouts",
            lazy: page(() => import("@/features/platform/releases"), "RolloutsPage"),
            handle: { crumb: "Rollouts" },
          },
          {
            path: "plans",
            lazy: page(() => import("@/features/platform/plans"), "PlansPage"),
            handle: { crumb: "Plans" },
          },
          {
            path: "support",
            lazy: page(() => import("@/features/platform/people"), "SupportPage"),
            handle: { crumb: "Support sessions" },
          },
          {
            path: "staff",
            lazy: page(() => import("@/features/platform/people"), "StaffPage"),
            handle: { crumb: "Staff" },
          },
          {
            path: "audit",
            lazy: page(() => import("@/features/platform/people"), "AuditPage"),
            handle: { crumb: "Audit" },
          },
          {
            path: "account",
            lazy: page(() => import("@/features/account/security"), "SecurityPage"),
            handle: { crumb: "Security" },
          },
          { path: "*", element: <NotFound /> },
        ],
      },
    ],
  },
];
