import { useMutation, useQuery, useQueryClient, type QueryKey } from "@tanstack/react-query";
import { all, client, PAGE, unwrap, type Schemas } from "@/api/client";
import { ifMatch } from "@/api/conflict";
import { mediaBusy } from "@/lib/media";

// Reads of an organization's console, and one mutation helper that
// invalidates what a write changes.

export type Device = Schemas["Device"];
export type Playlist = Schemas["Playlist"];
export type PlaylistItem = Schemas["PlaylistItem"];
export type MediaAsset = Schemas["MediaAsset"];
export type Folder = Schemas["Folder"];
export type Layout = Schemas["Layout"];
export type Zone = Schemas["Zone"];
export type Widget = Schemas["Widget"];
export type Product = Schemas["Product"];
export type Menu = Schemas["Menu"];
export type ShopifyConnection = Schemas["ShopifyConnection"];
export type Approval = Schemas["Approval"];
export type Wall = Schemas["Wall"];
export type MeshServer = Schemas["MeshServer"];
export type Schedule = Schemas["Schedule"];
export type Group = Schemas["Group"];
export type Workspace = Schemas["Workspace"];
export type Member = Schemas["Member"];

export const ok = {
  devices: (ws?: string | null) => ["org", "devices", ws ?? ""] as const,
  devicesAll: ["org", "devices"] as const,
  device: (id: string) => ["org", "device", id] as const,
  playlists: ["org", "playlists"] as const,
  playlist: (id: string) => ["org", "playlist", id] as const,
  media: ["org", "media"] as const,
  folders: ["org", "folders"] as const,
  layouts: ["org", "layouts"] as const,
  layout: (id: string) => ["org", "layout", id] as const,
  widgets: ["org", "widgets"] as const,
  products: ["org", "products"] as const,
  menus: ["org", "menus"] as const,
  menu: (id: string) => ["org", "menu", id] as const,
  shopify: ["org", "shopify"] as const,
  approvals: ["org", "approvals"] as const,
  walls: ["org", "walls"] as const,
  mesh: ["org", "mesh"] as const,
  schedules: ["org", "schedules"] as const,
  groups: ["org", "groups"] as const,
  workspaces: ["org", "workspaces"] as const,
  activity: ["org", "activity"] as const,
  fleet: (days: number) => ["org", "fleet", days] as const,
  plays: ["org", "reports", "plays"] as const,
  commands: (id: string) => ["org", "device", id, "commands"] as const,
  uptime: ["org", "reports", "uptime"] as const,
  org: ["org", "self"] as const,
  members: ["org", "members"] as const,
  invites: ["org", "invites"] as const,
  billing: ["org", "billing"] as const,
  invoices: ["org", "billing", "invoices"] as const,
};

const byId = (id: string) => ({ params: { path: { id } } });

/**
 * The path and If-Match for a change to a versioned resource: the server
 * refuses it (412, the conflict dialog) if someone changed it since.
 */
export type Versioned = { id: string; version: number };

const byVersion = ({ id, version }: Versioned) => ({
  params: { path: { id }, header: ifMatch(version) },
});

export function useDevices(workspaceId?: string | null) {
  return useQuery({
    queryKey: ok.devices(workspaceId),
    queryFn: () =>
      all((cursor) =>
        client.GET("/v1/devices", {
          params: { query: { cursor, limit: PAGE, workspace_id: workspaceId || undefined } },
        }),
      ),
    refetchInterval: 30_000,
  });
}

export function useDevice(id: string) {
  return useQuery({
    queryKey: ok.device(id),
    queryFn: () => unwrap(client.GET("/v1/devices/{id}", byId(id))),
    refetchInterval: 15_000,
  });
}

function listQuery<T>(key: QueryKey, fetch: (cursor?: string) => ReturnType<typeof client.GET>) {
  return { queryKey: key, queryFn: () => all<T>(fetch as never) };
}

export const usePlaylists = () =>
  useQuery(
    listQuery<Playlist>(ok.playlists, (cursor) =>
      client.GET("/v1/playlists", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const usePlaylist = (id: string) =>
  useQuery({
    queryKey: ok.playlist(id),
    queryFn: () => unwrap(client.GET("/v1/playlists/{id}", byId(id))),
  });
/** The library; while anything in it is on its way, it is read again every few seconds. */
export const useMedia = () =>
  useQuery({
    ...listQuery<MediaAsset>(ok.media, (cursor) =>
      client.GET("/v1/media", { params: { query: { cursor, limit: PAGE } } }),
    ),
    refetchInterval: (q) => (q.state.data?.some(mediaBusy) ? 3000 : false),
  });
export const useFolders = () =>
  useQuery(
    listQuery<Folder>(ok.folders, (cursor) =>
      client.GET("/v1/folders", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useLayouts = () =>
  useQuery(
    listQuery<Layout>(ok.layouts, (cursor) =>
      client.GET("/v1/layouts", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useLayout = (id: string) =>
  useQuery({
    queryKey: ok.layout(id),
    queryFn: () => unwrap(client.GET("/v1/layouts/{id}", byId(id))),
  });
export const useProducts = () =>
  useQuery({
    ...listQuery<Product>(ok.products, (cursor) =>
      client.GET("/v1/products", { params: { query: { cursor, limit: PAGE } } }),
    ),
    refetchInterval: 5_000,
  });
export const useMenus = () =>
  useQuery({
    ...listQuery<Menu>(ok.menus, (cursor) =>
      client.GET("/v1/menus", { params: { query: { cursor, limit: PAGE } } }),
    ),
    refetchInterval: 5_000,
  });
export const useMenu = (id: string) =>
  useQuery({
    queryKey: ok.menu(id),
    queryFn: () => unwrap(client.GET("/v1/menus/{id}", byId(id))),
  });
export const useShopify = () =>
  useQuery({
    queryKey: ok.shopify,
    queryFn: () => unwrap(client.GET("/v1/catalog/shopify")),
  });
export const useWidgets = () =>
  useQuery(
    listQuery<Widget>(ok.widgets, (cursor) =>
      client.GET("/v1/widgets", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useApprovals = () =>
  useQuery(
    listQuery<Approval>(ok.approvals, (cursor) =>
      client.GET("/v1/approvals", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useWalls = () =>
  useQuery(
    listQuery<Wall>(ok.walls, (cursor) =>
      client.GET("/v1/walls", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useMeshServers = () =>
  useQuery(
    listQuery<MeshServer>(ok.mesh, (cursor) =>
      client.GET("/v1/mesh/servers", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useSchedules = () =>
  useQuery(
    listQuery<Schedule>(ok.schedules, (cursor) =>
      client.GET("/v1/schedules", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useGroups = () =>
  useQuery(
    listQuery<Group>(ok.groups, (cursor) =>
      client.GET("/v1/groups", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useWorkspaces = () =>
  useQuery(
    listQuery<Workspace>(ok.workspaces, (cursor) =>
      client.GET("/v1/workspaces", { params: { query: { cursor, limit: PAGE } } }),
    ),
  );
export const useActivity = () =>
  useQuery(
    listQuery<Schemas["ActivityEvent"]>(ok.activity, (cursor) =>
      client.GET("/v1/activity", { params: { query: { cursor, limit: 200 } } }),
    ),
  );

export const useFleetReport = (days = 7) =>
  useQuery({
    queryKey: ok.fleet(days),
    queryFn: () => unwrap(client.GET("/v1/reports/fleet", { params: { query: { days } } })),
    refetchInterval: 60_000,
  });
/** Plays over the last `days` days (the report's default is 7). */
export const usePlaysReport = (days = 7) =>
  useQuery({
    queryKey: [...ok.plays, days],
    queryFn: () =>
      unwrap(
        client.GET("/v1/reports/plays", {
          params: { query: { from: new Date(Date.now() - days * 86_400_000).toISOString() } },
        }),
      ),
  });

/** The commands sent to a screen, newest first. */
export const useDeviceCommands = (id: string) =>
  useQuery({
    queryKey: ok.commands(id),
    queryFn: () => unwrap(client.GET("/v1/devices/{id}/commands", byId(id))),
    refetchInterval: 10_000,
  });
export const useUptimeReport = () =>
  useQuery({ queryKey: ok.uptime, queryFn: () => unwrap(client.GET("/v1/reports/uptime")) });

export const useOrgSelf = () =>
  useQuery({ queryKey: ok.org, queryFn: () => unwrap(client.GET("/v1/org")) });
export const useMembers = (enabled = true) =>
  useQuery({ queryKey: ok.members, queryFn: () => unwrap(client.GET("/v1/org/members")), enabled });
export const useInvites = (enabled = true) =>
  useQuery({ queryKey: ok.invites, queryFn: () => unwrap(client.GET("/v1/org/invites")), enabled });

/**
 * A write that refreshes the collections it changes. success is the toast;
 * errors toast by default.
 */
export function useWrite<V, R>(fn: (v: V) => Promise<R>, invalidate: QueryKey[], success?: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    meta: success ? { success } : undefined,
    onSuccess: () => {
      for (const key of invalidate) void qc.invalidateQueries({ queryKey: key });
    },
  });
}

/** Whether publishing would change what screens show. */
export function publishable(
  item: { status: "draft" | "published"; has_unpublished_changes: boolean },
  dirty: boolean,
): boolean {
  return dirty || item.status === "draft" || item.has_unpublished_changes;
}

export type Billing = Schemas["BillingView"];

/** The organization's plan, limits, usage and subscription (admins). */
export function useBilling(refetchInterval?: number) {
  return useQuery({
    queryKey: ok.billing,
    queryFn: () => unwrap(client.GET("/v1/billing")),
    refetchInterval,
  });
}

/** The organization's invoices from the payment provider (admins). */
export function useInvoices(enabled: boolean) {
  return useQuery({
    queryKey: ok.invoices,
    queryFn: () => unwrap(client.GET("/v1/billing/invoices")),
    enabled,
  });
}

export { byId, byVersion };
