import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import type { paths } from "@/api/schema.gen";

/** Where the tests' API lives (vite.config.ts sets VITE_API_URL to it). */
export const API = "http://api.test";

type Method = "get" | "post" | "put" | "patch" | "delete";
type Json<P extends keyof paths, M extends Method> = paths[P][M] extends {
  responses: infer R;
}
  ? R extends Record<200 | 201, { content: { "application/json": infer B } }>
    ? B
    : R extends { 200: { content: { "application/json": infer B } } }
      ? B
      : R extends { 201: { content: { "application/json": infer B } } }
        ? B
        : unknown
  : unknown;

/**
 * A handler whose path and response are checked against the contract, so
 * the tests' fake server can't drift from the real one.
 */
export function api<P extends keyof paths, M extends Method>(
  method: M,
  path: P,
  reply:
    | Json<P, M>
    | ((
        req: Request,
        params: Record<string, string>,
      ) => Json<P, M> | Response | Promise<Json<P, M> | Response>),
  status = 200,
) {
  const url = API + String(path).replace(/\{(\w+)\}/g, ":$1");
  return http[method](url, async ({ request, params }) => {
    const body =
      typeof reply === "function"
        ? await (reply as (r: Request, p: Record<string, string>) => unknown)(
            request,
            params as Record<string, string>,
          )
        : reply;
    if (body instanceof Response) return body;
    return HttpResponse.json(body as object, { status });
  });
}

/** A problem document, as the cloud writes errors. */
export function problem(status: number, code: string, detail: string) {
  return HttpResponse.json(
    { status, title: "Error", code, detail, request_id: "req_test", instance: "/" },
    {
      status,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

const page = { items: [] };

/** The standard plan, as the API describes it. */
export const standardPlan = {
  id: "standard",
  name: "Standard",
  description: "For a shop or a small chain.",
  billing: "stripe" as const,
  self_serve: true,
  pricing: "per_screen" as const,
  unit_amount_cents: 2000,
  currency: "usd",
  interval: "month" as const,
  device_limit: 50,
  seat_limit: 10,
  storage_bytes: 20 * 1024 ** 3,
  features: [] as string[],
  trial_days: 14,
  sort: 10,
  archived: false,
};

/** An organization's billing page, trialing on standard. */
export const billingView = {
  plan: "standard",
  status: "trialing" as const,
  dunning: "good" as const,
  trial_ends_at: "2026-10-11T00:00:00Z",
  plan_detail: standardPlan,
  entitlements: {
    device_limit: 3,
    plan_device_limit: 50,
    seat_limit: 10,
    storage_bytes: 20 * 1024 ** 3,
    features: [] as string[],
  },
  usage: { devices: 1, seats: 2, storage_bytes: 1_400_000_000 },
  subscription: { cancel_at_period_end: false },
  mrr_cents: 0,
  plans: [standardPlan, { ...standardPlan, id: "pro", name: "Pro", unit_amount_cents: 3500 }],
  can_manage: false,
  available: true,
  mobile_checkout: { android: true, ios: false },
};

/** An organization that is paid up (or not billed). */
export const goodStanding = {
  plan: "standard",
  status: "active" as const,
  dunning: "good" as const,
};

export const me = {
  owner: {
    id: "usr_owner",
    email: "owner@acme.test",
    name: "Ada Owner",
    scope: "org" as const,
    role: "owner" as const,
    mfa_enabled: true,
    email_verified: true,
    org: {
      id: "org_acme",
      name: "Acme",
      slug: "acme",
      status: "active" as const,
      mfa_required: false,
      billing: goodStanding,
    },
    workspaces: [],
    features: [] as string[],
  },
  viewer: {
    id: "usr_viewer",
    email: "viewer@acme.test",
    name: "Vint Viewer",
    scope: "org" as const,
    role: "viewer" as const,
    mfa_enabled: false,
    email_verified: true,
    org: {
      id: "org_acme",
      name: "Acme",
      slug: "acme",
      status: "active" as const,
      mfa_required: false,
      billing: goodStanding,
    },
    workspaces: [],
    features: [] as string[],
  },
  staff: {
    id: "usr_boss",
    email: "boss@nexiq.test",
    name: "Boss",
    scope: "platform" as const,
    role: "platform_admin" as const,
    platform_role: "platform_admin" as const,
    mfa_enabled: true,
    email_verified: true,
    workspaces: [],
    features: [] as string[],
  },
};

/** Empty, well-formed answers for every list a page reads on load. */
export const defaults = [
  api("get", "/v1/me", me.owner),
  api("get", "/v1/devices", page),
  api("get", "/v1/playlists", page),
  api("get", "/v1/media", page),
  api("get", "/v1/folders", page),
  api("get", "/v1/layouts", page),
  api("get", "/v1/widgets", page),
  api("get", "/v1/products", page),
  api("get", "/v1/menus", page),
  api("get", "/v1/catalog/shopify", { connected: false }),
  api("get", "/v1/approvals", page),
  api("get", "/v1/walls", page),
  api("get", "/v1/mesh/servers", page),
  api("get", "/v1/schedules", page),
  api("get", "/v1/groups", page),
  api("get", "/v1/workspaces", page),
  api("get", "/v1/activity", page),
  api("get", "/v1/org", me.owner.org),
  api("get", "/v1/org/members", []),
  api("get", "/v1/org/invites", []),
  api("get", "/v1/org/audit", page),
  api("get", "/v1/billing", billingView),
  api("get", "/v1/org/updates", { channel: "stable" as const, auto_update: true }),
  api("get", "/v1/devices/{id}/update", { can_update: false }),
  api("get", "/v1/devices/{id}/updates", []),
  api("get", "/v1/devices/{id}/commands", { items: [] }),
  api("get", "/v1/platform/os-releases", []),
  api("get", "/v1/platform/rollouts", []),
  api("get", "/v1/platform/ota-freeze", { frozen: false }),
  api("get", "/v1/signup/plans", [standardPlan]),
  api("get", "/v1/platform/plans", [{ ...standardPlan, organizations: 3 }]),
  api("get", "/v1/platform/billing-settings", {
    trial_screens: 1,
    mobile_checkout: { android: true, ios: false },
  }),
  api("get", "/v1/account/sessions", []),
  api("get", "/v1/reports/fleet", { claimed: 0, online: 0, history: [] }),
  api("get", "/v1/reports/plays", {
    plays: [],
    summary: { total_plays: 0, devices: 0, coverage_pct: 0 },
  }),
  api("get", "/v1/reports/uptime", { devices: [], window_hours: 24 }),
  api("get", "/v1/platform/stats", {
    organizations: 2,
    active_organizations: 2,
    new_organizations_30d: 1,
    accounts: 7,
    devices: 3,
    claimed_devices: 2,
    online_devices: 1,
    billing: {
      mrr_cents: 12000,
      arr_cents: 144000,
      currency: "usd",
      paying: 1,
      trialing: 1,
      past_due: 0,
      manual: 0,
      customers: 2,
    },
  }),
  api("get", "/v1/platform/stats/series", { new_organizations: [], activations: [], fleet: [] }),
  api("get", "/v1/platform/orgs", page),
  api("get", "/v1/platform/audit", page),
  api("get", "/v1/platform/staff", []),
  api("get", "/v1/platform/staff/invites", []),
  api("get", "/v1/platform/support-sessions", []),
  api("get", "/v1/inventory/devices", page),
];

export const server = setupServer(...defaults);
