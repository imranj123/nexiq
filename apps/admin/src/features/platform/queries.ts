import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { all, client, PAGE, unwrap } from "@/api/client";

// Query keys and reads of the platform console. Mutations live beside the
// screens that make them and invalidate these keys.
export const pk = {
  stats: ["platform", "stats"] as const,
  series: (days: number) => ["platform", "series", days] as const,
  orgs: (q: string, status: string) => ["platform", "orgs", q, status] as const,
  orgsAll: ["platform", "orgs"] as const,
  org: (id: string) => ["platform", "org", id] as const,
  orgMembers: (id: string) => ["platform", "org", id, "members"] as const,
  orgWorkspaces: (id: string) => ["platform", "org", id, "workspaces"] as const,
  inventory: (f: InventoryFilter) => ["platform", "inventory", f] as const,
  inventoryAll: ["platform", "inventory"] as const,
  unit: (id: string) => ["platform", "unit", id] as const,
  staff: ["platform", "staff"] as const,
  staffInvites: ["platform", "staff-invites"] as const,
  audit: (f: AuditFilter) => ["platform", "audit", f] as const,
  support: (active: boolean, orgId?: string) =>
    ["platform", "support", active, orgId ?? ""] as const,
  plans: ["platform", "plans"] as const,
  billingSettings: ["platform", "billing-settings"] as const,
  releases: ["platform", "os-releases"] as const,
  rollouts: ["platform", "rollouts"] as const,
  otaFreeze: ["platform", "ota-freeze"] as const,
  orgBilling: (id: string) => ["platform", "org", id, "billing"] as const,
};

export function usePlans() {
  return useQuery({
    queryKey: pk.plans,
    queryFn: () => unwrap(client.GET("/v1/platform/plans")),
  });
}

/** The plans an organization can be put on: current ones, and the one it is on. */
export function usePlanOptions(current?: string) {
  const plans = usePlans();
  const list = (plans.data ?? []).filter((p) => !p.archived || p.id === current);
  return list.map((p) => ({
    value: p.id,
    label: p.billing === "manual" ? `${p.name} (manual billing)` : p.name,
  }));
}

export function useOrgBilling(id: string) {
  return useQuery({
    queryKey: pk.orgBilling(id),
    queryFn: () =>
      unwrap(client.GET("/v1/platform/orgs/{id}/billing", { params: { path: { id } } })),
  });
}

export interface InventoryFilter {
  status?: "unassigned" | "shipped" | "pairing" | "active" | "retired";
  org_id?: string;
  q?: string;
}

export interface AuditFilter {
  action?: string;
  actor_id?: string;
  org_id?: string;
  from?: string;
  to?: string;
}

export function usePlatformStats() {
  return useQuery({
    queryKey: pk.stats,
    queryFn: () => unwrap(client.GET("/v1/platform/stats")),
    refetchInterval: 60_000,
  });
}

export function usePlatformSeries(days: number) {
  return useQuery({
    queryKey: pk.series(days),
    queryFn: () => unwrap(client.GET("/v1/platform/stats/series", { params: { query: { days } } })),
  });
}

export function useOrgs(q = "", status = "") {
  return useQuery({
    queryKey: pk.orgs(q, status),
    queryFn: () =>
      all((cursor) =>
        client.GET("/v1/platform/orgs", {
          params: {
            query: {
              cursor,
              limit: PAGE,
              q: q || undefined,
              status: (status || undefined) as "active" | "suspended" | "deleted" | undefined,
            },
          },
        }),
      ),
    placeholderData: keepPreviousData,
  });
}

export function useOrg(id: string) {
  return useQuery({
    queryKey: pk.org(id),
    queryFn: () => unwrap(client.GET("/v1/platform/orgs/{id}", { params: { path: { id } } })),
  });
}

export function useOrgMembers(id: string) {
  return useQuery({
    queryKey: pk.orgMembers(id),
    queryFn: () =>
      unwrap(client.GET("/v1/platform/orgs/{id}/members", { params: { path: { id } } })),
  });
}

export function useOrgWorkspaces(id: string) {
  return useQuery({
    queryKey: pk.orgWorkspaces(id),
    queryFn: () =>
      unwrap(client.GET("/v1/platform/orgs/{id}/workspaces", { params: { path: { id } } })),
  });
}

export function useInventory(f: InventoryFilter) {
  return useQuery({
    queryKey: pk.inventory(f),
    queryFn: () =>
      all(
        (cursor) =>
          client.GET("/v1/inventory/devices", { params: { query: { cursor, limit: PAGE, ...f } } }),
        20,
      ),
    placeholderData: keepPreviousData,
  });
}

export function useUnit(id: string) {
  return useQuery({
    queryKey: pk.unit(id),
    queryFn: () => unwrap(client.GET("/v1/inventory/devices/{id}", { params: { path: { id } } })),
  });
}

export function useStaff() {
  return useQuery({ queryKey: pk.staff, queryFn: () => unwrap(client.GET("/v1/platform/staff")) });
}

export function useStaffInvites() {
  return useQuery({
    queryKey: pk.staffInvites,
    queryFn: () => unwrap(client.GET("/v1/platform/staff/invites")),
  });
}

export function useSupportSessions(active: boolean, orgId?: string) {
  return useQuery({
    queryKey: pk.support(active, orgId),
    queryFn: () =>
      unwrap(
        client.GET("/v1/platform/support-sessions", {
          params: { query: { active, org_id: orgId } },
        }),
      ),
  });
}

/** Fetches audit pages on demand: the first page, then "load more". */
export async function fetchAuditPage(f: AuditFilter, cursor?: string) {
  return unwrap(
    client.GET("/v1/platform/audit", {
      params: {
        query: {
          cursor,
          limit: 100,
          action: f.action || undefined,
          actor_id: f.actor_id || undefined,
          org_id: f.org_id || undefined,
          from: f.from || undefined,
          to: f.to || undefined,
        },
      },
    }),
  );
}

export function useReleases() {
  return useQuery({
    queryKey: pk.releases,
    queryFn: () => unwrap(client.GET("/v1/platform/os-releases")),
    // A bundle being verified turns ready on its own.
    refetchInterval: (q) => (q.state.data?.some((r) => r.status === "verifying") ? 3000 : false),
  });
}

export function useRollouts() {
  return useQuery({
    queryKey: pk.rollouts,
    queryFn: () => unwrap(client.GET("/v1/platform/rollouts")),
    refetchInterval: 15_000,
  });
}

/** Whether OS updates are frozen fleet-wide. */
export function useOTAFreeze() {
  return useQuery({
    queryKey: pk.otaFreeze,
    queryFn: () => unwrap(client.GET("/v1/platform/ota-freeze")),
    refetchInterval: 15_000,
  });
}
