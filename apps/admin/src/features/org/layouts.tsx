import { CheckCheck, Copy, LayoutTemplate, MoreHorizontal, Plus, Send, Trash2 } from "lucide-react";
import { useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { Link, useBlocker, useNavigate, useParams } from "react-router-dom";
import { ApiError, client, unwrap, type Schemas } from "@/api/client";
import { useConflict } from "@/api/conflict";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { EmptyState } from "@/components/empty-state";
import { NotFound } from "@/components/errors";
import { PageHeader } from "@/components/page-header";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { formatRelative } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { cn } from "@/lib/utils";
import { PublishState } from "./publish-state";
import { ShowOnScreens } from "./show-on-screens";
import {
  inferZoneContentKind,
  mediaForPromo,
  mediaForVideosAndGraphics,
  menuWidgets,
  patchForContentKind,
  zoneContentLabel,
  type ZoneContentKind,
} from "./layout-zone-content";
import {
  byId,
  ok,
  useLayout,
  useLayouts,
  useMedia,
  usePlaylists,
  useWidgets,
  useWrite,
  type Layout,
  type Zone,
  byVersion,
  publishable,
  type Versioned,
} from "./queries";

type Template = NonNullable<Schemas["LayoutCreate"]["template"]>;

const TEMPLATES: { value: Template; label: string }[] = [
  { value: "fullscreen", label: "Fullscreen" },
  { value: "split", label: "Split" },
  { value: "lbar", label: "L-bar" },
  { value: "pip", label: "Picture in picture" },
  { value: "grid", label: "Grid" },
];

const zid = () => `zn_${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;

function zone(z: Partial<Zone> & Pick<Zone, "name" | "x" | "y" | "w" | "h">): Zone {
  return {
    id: zid(),
    zone_type: "content",
    fit_mode: "contain",
    playlist_id: null,
    media_id: null,
    widget_id: null,
    ...z,
  };
}

function defaultZones(t: Template): Zone[] {
  switch (t) {
    case "split":
      return [
        zone({ name: "Left", x: 0, y: 0, w: 50, h: 100 }),
        zone({ name: "Right", x: 50, y: 0, w: 50, h: 100 }),
      ];
    case "lbar":
      return [
        zone({ name: "Sidebar", x: 0, y: 0, w: 25, h: 100 }),
        zone({ name: "Main", x: 25, y: 0, w: 75, h: 100 }),
      ];
    case "pip":
      return [
        zone({ name: "Main", x: 0, y: 0, w: 100, h: 100, fit_mode: "cover" }),
        zone({ name: "Inset", x: 70, y: 70, w: 28, h: 26, z_index: 1 }),
      ];
    case "grid":
      return [
        zone({ name: "Top left", x: 0, y: 0, w: 50, h: 50 }),
        zone({ name: "Top right", x: 50, y: 0, w: 50, h: 50 }),
        zone({ name: "Bottom left", x: 0, y: 50, w: 50, h: 50 }),
        zone({ name: "Bottom right", x: 50, y: 50, w: 50, h: 50 }),
      ];
    default:
      return [zone({ name: "Main", x: 0, y: 0, w: 100, h: 100 })];
  }
}

/** A scale drawing of a layout's zones. */
export function ZonePreview({ zones, className }: { zones: Zone[]; className?: string }) {
  return (
    <div
      className={cn(
        "relative aspect-video overflow-hidden rounded-xl border bg-muted/60",
        className,
      )}
      aria-hidden="true"
    >
      {zones.map((z) => (
        <div
          key={z.id}
          className="absolute rounded-md border border-primary/40 bg-primary/10"
          style={{
            left: `${z.x}%`,
            top: `${z.y}%`,
            width: `${z.w}%`,
            height: `${z.h}%`,
            zIndex: z.z_index ?? 0,
          }}
        />
      ))}
    </div>
  );
}

function NewLayoutDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [template, setTemplate] = useState<Template>("fullscreen");
  const create = useWrite(
    () =>
      unwrap(
        client.POST("/v1/layouts", {
          body: { name: name.trim(), template, zones: defaultZones(template) },
        }),
      ),
    [ok.layouts],
    "Layout created",
  );
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-xl">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate(undefined, { onSuccess: (l) => navigate(`/layouts/${l.id}`) });
          }}
        >
          <DialogHeader>
            <DialogTitle>New layout</DialogTitle>
            <DialogDescription>
              Split a screen into zones, each with its own playlist, media or widget.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="layout-name">Name</Label>
            <Input
              id="layout-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={200}
              required
            />
          </div>
          <fieldset className="grid gap-2">
            <legend className="mb-2 text-sm font-medium">Start from</legend>
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
              {TEMPLATES.map((t) => (
                <button
                  key={t.value}
                  type="button"
                  aria-pressed={template === t.value}
                  onClick={() => setTemplate(t.value)}
                  className={cn(
                    "grid gap-2 rounded-xl border p-2 text-left text-sm transition-shadow",
                    template === t.value && "ring-2 ring-primary",
                  )}
                >
                  <ZonePreview zones={defaultZones(t.value)} />
                  {t.label}
                </button>
              ))}
            </div>
          </fieldset>
          <DialogFooter>
            <Button type="submit" disabled={create.isPending || !name.trim()}>
              Create
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function LayoutsPage() {
  const { data: me } = useMe();
  const edit = can(me, "editor");
  const navigate = useNavigate();
  const layouts = useLayouts();
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<Layout | null>(null);
  const duplicate = useWrite(
    (id: string) => unwrap(client.POST("/v1/layouts/{id}/duplicate", byId(id))),
    [ok.layouts],
    "Copied",
  );
  const remove = useWrite(
    (v: Versioned) => unwrap(client.DELETE("/v1/layouts/{id}", byVersion(v))),
    [ok.layouts],
    "Deleted",
  );
  const list = layouts.data ?? [];
  const templates = list.filter((l) => l.is_template);
  const custom = list.filter((l) => !l.is_template);

  const tile = (l: Layout) => (
    <li key={l.id} className="group grid gap-3 rounded-2xl border bg-card p-3">
      <Link
        to={`/layouts/${l.id}`}
        className="grid gap-3 rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <ZonePreview zones={l.zones} />
      </Link>
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <div className="truncate font-medium">{l.name}</div>
          <div className="text-xs text-muted-foreground">
            {l.zones.length} {l.zones.length === 1 ? "zone" : "zones"}
            {!l.is_template && ` · ${formatRelative(l.updated_at)}`}
          </div>
        </div>
        {edit &&
          (l.is_template ? (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                duplicate.mutate(l.id, { onSuccess: (c) => navigate(`/layouts/${c.id}`) })
              }
            >
              <Copy /> Use
            </Button>
          ) : (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${l.name}`}>
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => duplicate.mutate(l.id)}>
                  <Copy /> Duplicate
                </DropdownMenuItem>
                <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(l)}>
                  <Trash2 /> Delete
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          ))}
      </div>
    </li>
  );

  return (
    <>
      <PageHeader
        title="Layouts"
        description="Screens split into zones: menus beside promotions, a ticker under video."
        actions={
          edit && (
            <Button onClick={() => setCreating(true)}>
              <Plus /> New layout
            </Button>
          )
        }
      />
      {layouts.isPending ? (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-48 rounded-2xl" />
          ))}
        </div>
      ) : (
        <>
          <section className="grid gap-3">
            <h2 className="text-sm font-medium text-muted-foreground">Your layouts</h2>
            {custom.length ? (
              <ul className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-4">
                {custom.map(tile)}
              </ul>
            ) : (
              <EmptyState
                icon={LayoutTemplate}
                title="No layouts yet"
                description="Start from a template below, or from scratch."
              />
            )}
          </section>
          <section className="grid gap-3">
            <h2 className="text-sm font-medium text-muted-foreground">Templates</h2>
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-4">
              {templates.map(tile)}
            </ul>
          </section>
        </>
      )}
      <NewLayoutDialog open={creating} onOpenChange={setCreating} />
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => {
          if (o) return;
          setDeleting(null);
          remove.reset();
        }}
        error={remove.error}
        title={`Delete ${deleting?.name}?`}
        description="A layout that screens show can't be deleted: give them another one first."
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={() =>
          deleting && remove.mutate(deleting, { onSuccess: () => setDeleting(null) })
        }
      />
    </>
  );
}

type DragMode = "move" | "resize";
const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n));
const NONE = "__none__";

function Editor({ layout }: { layout: Layout }) {
  const { data: me } = useMe();
  const navigate = useNavigate();
  const editable = can(me, "editor") && !layout.is_template;
  const publisher = can(me, "publisher");
  const playlists = usePlaylists();
  const media = useMedia();
  const widgets = useWidgets();
  const canvas = useRef<HTMLDivElement>(null);
  const drag = useRef<{ id: string; mode: DragMode; x: number; y: number; orig: Zone } | null>(
    null,
  );
  const [name, setName] = useState(layout.name);
  const [zones, setZones] = useState<Zone[]>(layout.zones);
  const [selectedId, setSelectedId] = useState<string | null>(layout.zones[0]?.id ?? null);
  const [dirty, setDirty] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const selected = zones.find((z) => z.id === selectedId) ?? null;
  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      dirty && currentLocation.pathname !== nextLocation.pathname,
  );

  const update = (id: string, patch: Partial<Zone>) => {
    setZones((cur) => cur.map((z) => (z.id === id ? { ...z, ...patch } : z)));
    setDirty(true);
  };
  const invalidate = [ok.layouts, ok.layout(layout.id)];
  const body = () => ({ name: name.trim(), zones });
  // The version these edits build on: the one loaded, then each of ours. A
  // change someone else made since is refused (the conflict dialog).
  const version = useRef(layout.version);
  const current = () => byVersion({ id: layout.id, version: version.current });
  const persist = async () => {
    const saved = await unwrap(client.PATCH("/v1/layouts/{id}", { ...current(), body: body() }));
    version.current = saved.version;
    return saved;
  };
  const save = useWrite(
    persist,
    invalidate,
    "Saved layout draft (screens unchanged until Publish)",
  );
  const publish = useWrite(
    async () => {
      if (dirty) await persist();
      return unwrap(client.POST("/v1/layouts/{id}/publish", current()));
    },
    invalidate,
    "Published; screens showing it update now",
  );
  const request = useWrite(
    async () => {
      if (dirty) await persist();
      return unwrap(
        client.POST("/v1/approvals", { body: { resource_type: "layout", resource_id: layout.id } }),
      );
    },
    [...invalidate, ok.approvals],
    "Sent for approval",
  );
  const remove = useWrite(
    () => unwrap(client.DELETE("/v1/layouts/{id}", current())),
    [ok.layouts],
    "Deleted",
  );
  const done = { onSuccess: () => setDirty(false) };

  const down = (e: ReactPointerEvent, z: Zone, mode: DragMode) => {
    if (!editable) return;
    e.preventDefault();
    e.stopPropagation();
    setSelectedId(z.id);
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    drag.current = { id: z.id, mode, x: e.clientX, y: e.clientY, orig: { ...z } };
  };
  const move = (e: ReactPointerEvent) => {
    const d = drag.current;
    const rect = canvas.current?.getBoundingClientRect();
    if (!d || !rect) return;
    const dx = ((e.clientX - d.x) / rect.width) * 100;
    const dy = ((e.clientY - d.y) / rect.height) * 100;
    // Snap to half-percent steps so zones line up.
    const snap = (n: number) => Math.round(n * 2) / 2;
    if (d.mode === "move") {
      update(d.id, {
        x: snap(clamp(d.orig.x + dx, 0, 100 - d.orig.w)),
        y: snap(clamp(d.orig.y + dy, 0, 100 - d.orig.h)),
      });
    } else {
      update(d.id, {
        w: snap(clamp(d.orig.w + dx, 5, 100 - d.orig.x)),
        h: snap(clamp(d.orig.h + dy, 5, 100 - d.orig.y)),
      });
    }
  };
  const up = (e: ReactPointerEvent) => {
    try {
      (e.currentTarget as HTMLElement).releasePointerCapture(e.pointerId);
    } catch {
      // Already released.
    }
    drag.current = null;
  };
  // Arrow keys nudge the selected zone; Shift moves further.
  const key = (e: React.KeyboardEvent, z: Zone) => {
    if (!editable) return;
    const step = e.shiftKey ? 5 : 1;
    const moves: Record<string, [number, number]> = {
      ArrowLeft: [-step, 0],
      ArrowRight: [step, 0],
      ArrowUp: [0, -step],
      ArrowDown: [0, step],
    };
    const m = moves[e.key];
    if (!m) return;
    e.preventDefault();
    update(z.id, { x: clamp(z.x + m[0], 0, 100 - z.w), y: clamp(z.y + m[1], 0, 100 - z.h) });
  };

  const label = (z: Zone) =>
    zoneContentLabel(z, widgets.data ?? [], playlists.data ?? [], media.data ?? []);

  const selectedKind = selected
    ? inferZoneContentKind(selected, widgets.data ?? [], media.data ?? [])
    : null;
  const menuWidgetList = menuWidgets(widgets.data ?? []);
  const videoGraphicsMedia = mediaForVideosAndGraphics(media.data ?? []);
  const promoMedia = mediaForPromo(media.data ?? []);
  const playlistOptions = (playlists.data ?? []).map((p) => ({ value: p.id, label: p.name }));

  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-3">
            {layout.name}
            {layout.is_template ? (
              <Badge variant="secondary">Template</Badge>
            ) : (
              <PublishState item={layout} dirty={dirty} />
            )}
          </span>
        }
        description={
          editable
            ? "Drag zones to move them, their corner to resize. Arrow keys nudge."
            : "Templates are read-only: use one to make your own."
        }
        actions={
          editable && (
            <>
              <Button
                variant="outline"
                size="icon"
                aria-label="Delete layout"
                onClick={() => setDeleting(true)}
              >
                <Trash2 />
              </Button>
              <Button
                variant="outline"
                onClick={() => save.mutate(undefined, done)}
                disabled={save.isPending || !dirty}
              >
                Save
              </Button>
              {publisher && (
                <ShowOnScreens
                  kind="layout"
                  id={layout.id}
                  name={layout.name}
                  disabled={publishable(layout, dirty)}
                />
              )}
              {publisher ? (
                <Button
                  onClick={() => publish.mutate(undefined, done)}
                  disabled={publish.isPending || !publishable(layout, dirty)}
                >
                  <CheckCheck /> Publish
                </Button>
              ) : (
                <Button
                  onClick={() => request.mutate(undefined, done)}
                  disabled={request.isPending || !publishable(layout, dirty)}
                >
                  <Send /> Ask to publish
                </Button>
              )}
            </>
          )
        }
      />
      <div className="grid gap-6 xl:grid-cols-[1fr_20rem]">
        <Card>
          <CardHeader className="flex flex-row items-center justify-between">
            <CardTitle>Screen</CardTitle>
            {editable && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  const z = zone({ name: `Zone ${zones.length + 1}`, x: 10, y: 10, w: 40, h: 40 });
                  setZones((cur) => [...cur, z]);
                  setSelectedId(z.id);
                  setDirty(true);
                }}
              >
                <Plus /> Add zone
              </Button>
            )}
          </CardHeader>
          <CardContent>
            <div
              ref={canvas}
              className="relative aspect-video touch-none overflow-hidden rounded-xl border bg-[repeating-linear-gradient(45deg,var(--muted),var(--muted)_10px,transparent_10px,transparent_20px)]"
            >
              {zones.map((z) => (
                <div
                  key={z.id}
                  role="button"
                  tabIndex={0}
                  aria-label={`Zone ${z.name}`}
                  aria-pressed={selectedId === z.id}
                  className={cn(
                    "absolute flex cursor-move flex-col justify-between overflow-hidden rounded-lg border-2 bg-card/90 p-2 text-xs backdrop-blur transition-shadow select-none focus-visible:outline-none",
                    selectedId === z.id ? "border-primary shadow-lg" : "border-border",
                    !editable && "cursor-default",
                  )}
                  style={{
                    left: `${z.x}%`,
                    top: `${z.y}%`,
                    width: `${z.w}%`,
                    height: `${z.h}%`,
                    zIndex: (z.z_index ?? 0) + (selectedId === z.id ? 10 : 0),
                  }}
                  onPointerDown={(e) => down(e, z, "move")}
                  onPointerMove={move}
                  onPointerUp={up}
                  onFocus={() => setSelectedId(z.id)}
                  onKeyDown={(e) => key(e, z)}
                >
                  <span className="truncate font-medium">{z.name}</span>
                  <span className="truncate text-muted-foreground">{label(z)}</span>
                  {editable && (
                    <span
                      aria-hidden="true"
                      className="absolute right-0 bottom-0 size-4 cursor-nwse-resize rounded-tl-md bg-primary"
                      onPointerDown={(e) => down(e, z, "resize")}
                      onPointerMove={move}
                      onPointerUp={up}
                    />
                  )}
                </div>
              ))}
            </div>
          </CardContent>
        </Card>
        <div className="grid content-start gap-6">
          <Card>
            <CardHeader>
              <CardTitle>Layout</CardTitle>
            </CardHeader>
            <CardContent>
              <div className="grid gap-2">
                <Label htmlFor="layout-name-edit">Name</Label>
                <Input
                  id="layout-name-edit"
                  value={name}
                  disabled={!editable}
                  onChange={(e) => {
                    setName(e.target.value);
                    setDirty(true);
                  }}
                  maxLength={200}
                />
              </div>
            </CardContent>
          </Card>
          {selected ? (
            <Card>
              <CardHeader className="flex flex-row items-center justify-between">
                <CardTitle>Zone</CardTitle>
                {editable && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Remove zone"
                    onClick={() => {
                      setZones((cur) => cur.filter((z) => z.id !== selected.id));
                      setSelectedId(null);
                      setDirty(true);
                    }}
                  >
                    <Trash2 />
                  </Button>
                )}
              </CardHeader>
              <CardContent className="grid gap-4">
                <div className="grid gap-2">
                  <Label htmlFor="zone-name">Name</Label>
                  <Input
                    id="zone-name"
                    value={selected.name}
                    disabled={!editable}
                    onChange={(e) => update(selected.id, { name: e.target.value })}
                  />
                </div>
                <div className="grid gap-2">
                  <Label>Content type</Label>
                  <p className="text-xs text-muted-foreground">
                    Choose what this zone shows on screen. Save keeps drafts; Publish sends updates
                    to connected screens.
                  </p>
                  <ToggleGroup
                    type="single"
                    value={selectedKind ?? "media"}
                    disabled={!editable}
                    onValueChange={(v) => {
                      if (!v || !selected) return;
                      update(
                        selected.id,
                        patchForContentKind(v as ZoneContentKind, widgets.data ?? []),
                      );
                    }}
                    aria-label="Zone content type"
                    className="flex flex-wrap justify-start"
                  >
                    <ToggleGroupItem value="menu">Menu</ToggleGroupItem>
                    <ToggleGroupItem value="media">Videos &amp; graphics</ToggleGroupItem>
                    <ToggleGroupItem value="promo">Promotional graphics</ToggleGroupItem>
                  </ToggleGroup>
                </div>
                {selectedKind === "menu" ? (
                  menuWidgetList.length ? (
                    <ZoneSelect
                      id="zone-menu-widget"
                      label="Menu on screen"
                      value={selected.widget_id ?? ""}
                      disabled={!editable}
                      options={menuWidgetList.map((w) => {
                        const menuId = (w.config as Record<string, unknown> | undefined)?.menu_id;
                        return {
                          value: w.id,
                          label: menuId ? `${w.name}` : w.name,
                        };
                      })}
                      onChange={(v) =>
                        update(selected.id, {
                          zone_type: "widget",
                          widget_id: v || null,
                          playlist_id: null,
                          media_id: null,
                        })
                      }
                    />
                  ) : (
                    <p className="text-sm text-muted-foreground">
                      No menu widgets yet. Publish a menu and use Go Live, or add a menu widget from
                      the menu editor.
                    </p>
                  )
                ) : selectedKind === "promo" ? (
                  <>
                    <ZoneSelect
                      id="zone-promo-playlist"
                      label="Promotional playlist"
                      value={selected.playlist_id ?? ""}
                      disabled={!editable}
                      options={playlistOptions}
                      onChange={(v) =>
                        update(selected.id, {
                          zone_type: "content",
                          widget_id: null,
                          playlist_id: v || null,
                          media_id: v ? null : selected.media_id,
                        })
                      }
                    />
                    <ZoneSelect
                      id="zone-promo-media"
                      label="Or one promotional image"
                      value={selected.media_id ?? ""}
                      disabled={!editable}
                      options={promoMedia.map((m) => ({ value: m.id, label: m.name }))}
                      onChange={(v) =>
                        update(selected.id, {
                          zone_type: "content",
                          widget_id: null,
                          media_id: v || null,
                          playlist_id: v ? null : selected.playlist_id,
                        })
                      }
                    />
                    {!promoMedia.length && !playlistOptions.length ? (
                      <p className="text-sm text-muted-foreground">
                        Upload promotional images in Media, or build a playlist of stills.
                      </p>
                    ) : null}
                  </>
                ) : (
                  <>
                    <ZoneSelect
                      id="zone-media-playlist"
                      label="Videos &amp; graphics playlist"
                      value={selected.playlist_id ?? ""}
                      disabled={!editable}
                      options={playlistOptions}
                      onChange={(v) =>
                        update(selected.id, {
                          zone_type: "content",
                          widget_id: null,
                          playlist_id: v || null,
                          media_id: v ? null : selected.media_id,
                        })
                      }
                    />
                    <ZoneSelect
                      id="zone-media-single"
                      label="Or one video or image"
                      value={selected.media_id ?? ""}
                      disabled={!editable}
                      options={videoGraphicsMedia.map((m) => ({
                        value: m.id,
                        label: `${m.name} (${m.kind})`,
                      }))}
                      onChange={(v) =>
                        update(selected.id, {
                          zone_type: "content",
                          widget_id: null,
                          media_id: v || null,
                          playlist_id: v ? null : selected.playlist_id,
                        })
                      }
                    />
                    {!videoGraphicsMedia.length && !playlistOptions.length ? (
                      <p className="text-sm text-muted-foreground">
                        Upload videos or images in Media, or create a playlist first.
                      </p>
                    ) : null}
                  </>
                )}
                {selectedKind !== "menu" ? (
                  <div className="grid gap-2">
                    <Label htmlFor="zone-fit">Fit</Label>
                    <Select
                      value={selected.fit_mode ?? "contain"}
                      disabled={!editable}
                      onValueChange={(v) =>
                        update(selected.id, { fit_mode: v as Zone["fit_mode"] })
                      }
                    >
                      <SelectTrigger id="zone-fit" className="w-full">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="contain">Fit inside</SelectItem>
                        <SelectItem value="cover">Fill and crop</SelectItem>
                        <SelectItem value="fill">Stretch</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                ) : null}
                <div className="grid grid-cols-2 gap-2">
                  {(["x", "y", "w", "h"] as const).map((k) => (
                    <div key={k} className="grid gap-1">
                      <Label
                        htmlFor={`zone-${k}`}
                        className="text-xs text-muted-foreground uppercase"
                      >
                        {k} %
                      </Label>
                      <Input
                        id={`zone-${k}`}
                        type="number"
                        min={0}
                        max={100}
                        step={0.5}
                        value={selected[k]}
                        disabled={!editable}
                        onChange={(e) =>
                          update(selected.id, { [k]: clamp(Number(e.target.value) || 0, 0, 100) })
                        }
                      />
                    </div>
                  ))}
                </div>
              </CardContent>
            </Card>
          ) : (
            <p className="text-sm text-muted-foreground">Select a zone to choose what it shows.</p>
          )}
        </div>
      </div>
      <ConfirmDialog
        open={deleting}
        onOpenChange={(o) => {
          setDeleting(o);
          if (!o) remove.reset();
        }}
        error={remove.error}
        title={`Delete ${layout.name}?`}
        description="A layout that screens show can't be deleted: give them another one first."
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={() => {
          setDirty(false);
          remove.mutate(undefined, { onSuccess: () => navigate("/layouts") });
        }}
      />
      <ConfirmDialog
        open={blocker.state === "blocked"}
        onOpenChange={(o) => !o && blocker.reset?.()}
        title="Leave without saving?"
        description="Your changes to this layout will be lost."
        confirmLabel="Leave"
        destructive
        onConfirm={() => blocker.proceed?.()}
      />
    </>
  );
}

function ZoneSelect({
  id,
  label,
  value,
  options,
  onChange,
  disabled,
}: {
  id: string;
  label: string;
  value: string;
  options: { value: string; label: string }[];
  onChange: (v: string) => void;
  disabled?: boolean;
}) {
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{label}</Label>
      <Select
        value={value || NONE}
        disabled={disabled}
        onValueChange={(v) => onChange(v === NONE ? "" : v)}
      >
        <SelectTrigger id={id} className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={NONE}>Nothing</SelectItem>
          {options.map((o) => (
            <SelectItem key={o.value} value={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

export function LayoutEditorPage() {
  const { id = "" } = useParams();
  const { generation } = useConflict();
  const layout = useLayout(id);
  if (layout.isPending) return <Skeleton className="h-96" />;
  if (layout.error instanceof ApiError && layout.error.status === 404) return <NotFound />;
  if (!layout.data) return null;
  return <Editor key={`${layout.data.id}:${generation}`} layout={layout.data} />;
}
