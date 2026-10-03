import { ImageOff, Monitor } from "lucide-react";
import { useMemo } from "react";
import { MenuLivePreview } from "./menu-live-preview";
import { screenDeliveryStatus } from "./device-delivery-status";
import { inferZoneContentKind } from "./layout-zone-content";
import { cn } from "@/lib/utils";
import {
  useLayout,
  useMedia,
  useMenus,
  usePlaylists,
  useProducts,
  useWidgets,
  type Device,
  type MediaAsset,
  type Menu,
  type Playlist,
  type Widget,
  type Zone,
} from "./queries";

function PreviewShell({
  label,
  busy,
  inset,
}: {
  label: string;
  busy?: boolean;
  inset?: boolean;
}) {
  return (
    <div
      className={cn(
        "flex aspect-video w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border/80 bg-muted/30 text-center",
        inset && "absolute inset-0 aspect-auto rounded-none border-0",
        busy && "animate-pulse",
      )}
    >
      <Monitor className="size-8 text-muted-foreground/70" aria-hidden />
      <p className="max-w-[90%] px-2 text-xs text-muted-foreground">{label}</p>
    </div>
  );
}

function mediaThumb(media: MediaAsset[], id?: string | null) {
  if (!id) return undefined;
  return media.find((m) => m.id === id)?.thumbnail_url;
}

function playlistThumb(pl: Playlist | undefined, media: MediaAsset[]) {
  const first = pl?.items?.[0];
  return mediaThumb(media, first?.asset_id);
}

function ZoneLayer({
  zone,
  widgets,
  media,
  playlists,
  menusById,
  products,
}: {
  zone: Zone;
  widgets: Widget[];
  media: MediaAsset[];
  playlists: Map<string, Playlist>;
  menusById: Map<string, Menu>;
  products: ReturnType<typeof useProducts>["data"];
}) {
  const kind = inferZoneContentKind(zone, widgets, media);
  const style = {
    left: `${zone.x}%`,
    top: `${zone.y}%`,
    width: `${zone.w}%`,
    height: `${zone.h}%`,
    zIndex: zone.z_index ?? 0,
  };

  if (kind === "menu" && zone.widget_id) {
    const widget = widgets.find((w) => w.id === zone.widget_id);
    const menuId = (widget?.config as { menu_id?: string } | undefined)?.menu_id;
    const menu = menuId ? menusById.get(menuId) : undefined;
    if (menu?.status === "published") {
      return (
        <div className="absolute overflow-hidden bg-black" style={style}>
          <div className="pointer-events-none h-[285%] w-[285%] origin-top-left scale-[0.35]">
            <MenuLivePreview
              compact
              menuName={menu.name}
              sections={menu.sections.map((s) => ({
                name: s.name,
                items: s.items.map((it) => ({ product_id: it.product_id })),
              }))}
              products={products ?? []}
              style={menu.style ?? {}}
            />
          </div>
        </div>
      );
    }
  }

  const thumb =
    mediaThumb(media, zone.media_id) ??
    playlistThumb(zone.playlist_id ? playlists.get(zone.playlist_id) : undefined, media);

  return (
    <div
      className="absolute overflow-hidden border border-white/10 bg-black/50"
      style={style}
    >
      {thumb ? (
        <img src={thumb} alt="" className="size-full object-cover" loading="lazy" />
      ) : (
        <div className="flex size-full items-center justify-center bg-gradient-to-br from-primary/20 to-primary/5 text-[10px] font-semibold tracking-wide text-white/60 uppercase">
          {kind === "menu" ? "Menu" : kind === "promo" ? "Promo" : "Media"}
        </div>
      )}
    </div>
  );
}

function PublishedLayoutPreview({
  layoutId,
  manifestVersion,
}: {
  layoutId: string;
  manifestVersion: number;
}) {
  const layout = useLayout(layoutId);
  const widgets = useWidgets();
  const media = useMedia();
  const products = useProducts();
  const playlistsQ = usePlaylists();
  const menusQ = useMenus();

  const playlists = useMemo(
    () => new Map((playlistsQ.data ?? []).map((p) => [p.id, p])),
    [playlistsQ.data],
  );
  const menusById = useMemo(
    () => new Map((menusQ.data ?? []).map((m) => [m.id, m])),
    [menusQ.data],
  );

  if (layout.isPending || widgets.isPending) {
    return <PreviewShell busy label="Loading live layout…" />;
  }
  if (layout.isError || !layout.data) {
    return <PreviewShell label="Preview unavailable" />;
  }
  const l = layout.data;
  if (l.status !== "published") {
    return <PreviewShell label="Unpublished layout — not on screens" />;
  }

  const zones = l.zones ?? [];
  if (zones.length === 0) {
    return <PreviewShell label="Empty layout" />;
  }

  return (
    <div
      className="relative aspect-video w-full overflow-hidden rounded-xl border bg-[oklch(0.16_0.01_50)] shadow-inner"
      aria-label={`Live preview of ${l.name}`}
      data-manifest-version={manifestVersion}
    >
      {zones.map((z) => (
        <ZoneLayer
          key={z.id}
          zone={z}
          widgets={widgets.data ?? []}
          media={media.data ?? []}
          playlists={playlists}
          menusById={menusById}
          products={products.data}
        />
      ))}
    </div>
  );
}

function PublishedPlaylistPreview({ playlistId }: { playlistId: string }) {
  const playlists = usePlaylists();
  const media = useMedia();
  const pl = playlists.data?.find((p) => p.id === playlistId);

  if (playlists.isPending) {
    return <PreviewShell busy label="Loading playlist…" />;
  }
  if (!pl) {
    return <PreviewShell label="Preview unavailable" />;
  }
  if (pl.status !== "published") {
    return <PreviewShell label="Unpublished playlist — not on screens" />;
  }
  const thumb = playlistThumb(pl, media.data ?? []);

  return (
    <div
      className="relative aspect-video w-full overflow-hidden rounded-xl border bg-[oklch(0.16_0.01_50)] shadow-inner"
      aria-label={`Live preview of ${pl.name}`}
    >
      {thumb ? (
        <img src={thumb} alt="" className="size-full object-cover" loading="lazy" />
      ) : (
        <PreviewShell inset label={pl.name || "Playlist"} />
      )}
    </div>
  );
}

/** Published content a synced screen is showing — not draft edits. */
export function DeviceScreenPreview({ device }: { device: Device }) {
  const delivery = screenDeliveryStatus(device);

  if (!device.online) {
    return <PreviewShell label="Screen offline — preview when it reconnects" />;
  }

  if (!device.layout_id && !device.playlist_id) {
    return <PreviewShell label="Nothing assigned yet" />;
  }

  if (delivery.status === "pending") {
    return <PreviewShell busy label="Syncing live content…" />;
  }

  if (delivery.status === "failed" || delivery.status === "partial") {
    return (
      <div className="relative aspect-video w-full overflow-hidden rounded-xl border bg-muted/40">
        <PreviewShell inset label={delivery.label} />
        <ImageOff
          className="absolute top-3 right-3 size-4 text-muted-foreground"
          aria-hidden
        />
      </div>
    );
  }

  if (device.layout_id) {
    return (
      <PublishedLayoutPreview
        layoutId={device.layout_id}
        manifestVersion={device.applied_manifest_version}
      />
    );
  }

  if (device.playlist_id) {
    return <PublishedPlaylistPreview playlistId={device.playlist_id} />;
  }

  return <PreviewShell label="Preview unavailable" />;
}
