import {
  closestCenter,
  DndContext,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  arrayMove,
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import type { ColumnDef } from "@tanstack/react-table";
import {
  CheckCheck,
  Film,
  GripVertical,
  Image as ImageIcon,
  ListVideo,
  Plus,
  Send,
  Trash2,
  Type,
  Upload,
} from "lucide-react";
import { useMemo, useRef, useState, type FormEvent } from "react";
import { useNavigate, useParams, useBlocker } from "react-router-dom";
import { ApiError, client, unwrap } from "@/api/client";
import { useConflict } from "@/api/conflict";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { NotFound } from "@/components/errors";
import { MediaThumb } from "@/components/media-thumb";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { formatRelative } from "@/lib/format";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useQueryFlag } from "@/lib/use-query-flag";
import { cn } from "@/lib/utils";
import { PublishState } from "./publish-state";
import { ShowOnScreens } from "./show-on-screens";
import {
  byVersion,
  publishable,
  ok,
  useMedia,
  usePlaylist,
  usePlaylists,
  useWrite,
  type MediaAsset,
  type Playlist,
  type PlaylistItem,
} from "./queries";

function totalSeconds(items: PlaylistItem[]): number {
  return items.reduce((s, i) => s + (i.duration_sec ?? 10), 0);
}

function formatDuration(sec: number): string {
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return s ? `${m}m ${s}s` : `${m}m`;
}

function NewPlaylistDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const create = useWrite(
    () => unwrap(client.POST("/v1/playlists", { body: { name: name.trim() } })),
    [ok.playlists],
    "Playlist created",
  );
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate(undefined, { onSuccess: (p) => navigate(`/playlists/${p.id}`) });
          }}
        >
          <DialogHeader>
            <DialogTitle>New playlist</DialogTitle>
            <DialogDescription>A sequence of images, videos and text slides.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="playlist-name">Name</Label>
            <Input
              id="playlist-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Breakfast menu"
              maxLength={200}
              required
            />
          </div>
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

export function PlaylistsPage() {
  const { data: me } = useMe();
  const navigate = useNavigate();
  const playlists = usePlaylists();
  const [creating, setCreating] = useQueryFlag("new");
  const columns = useMemo<ColumnDef<Playlist, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ getValue }) => <span className="font-medium">{getValue<string>()}</span>,
      },
      {
        accessorKey: "status",
        header: "Status",
        filterFn: "equalsString",
        cell: ({ getValue }) => <StatusBadge status={getValue<string>()} />,
      },
      { id: "items", header: "Items", accessorFn: (p) => p.items.length },
      {
        id: "length",
        header: "Length",
        accessorFn: (p) => totalSeconds(p.items),
        cell: ({ getValue }) => formatDuration(getValue<number>()),
      },
      {
        accessorKey: "updated_at",
        header: "Updated",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground">{formatRelative(getValue<string>())}</span>
        ),
      },
    ],
    [],
  );
  return (
    <>
      <PageHeader
        title="Playlists"
        description="What plays, in what order, for how long."
        actions={
          can(me, "editor") && (
            <Button onClick={() => setCreating(true)}>
              <Plus /> New playlist
            </Button>
          )
        }
      />
      <DataTable
        aria-label="Playlists"
        columns={columns}
        data={playlists.data}
        loading={playlists.isPending}
        searchPlaceholder="Search playlists"
        facets={[
          {
            column: "status",
            label: "Statuses",
            options: [
              { value: "draft", label: "Draft" },
              { value: "published", label: "Published" },
            ],
          },
        ]}
        onRowClick={(p) => navigate(`/playlists/${p.id}`)}
        getRowId={(p) => p.id}
        empty={
          <EmptyState
            icon={ListVideo}
            title="No playlists yet"
            description="Create one, fill it from your library, and put it on a screen."
          />
        }
      />
      <NewPlaylistDialog open={creating} onOpenChange={setCreating} />
    </>
  );
}

let seq = 0;
const newId = () => `it_${Date.now().toString(36)}${(seq++).toString(36)}`;

function SortableItem({
  item,
  index,
  media,
  editable,
  onChange,
  onRemove,
}: {
  item: PlaylistItem & { id: string };
  index: number;
  media?: MediaAsset;
  editable: boolean;
  onChange: (patch: Partial<PlaylistItem>) => void;
  onRemove: () => void;
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    setActivatorNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({
    id: item.id,
    disabled: !editable,
    // Neighbours make room, and the item settles, on the default spring.
    transition: { duration: 514, easing: "var(--ease-spring)" },
  });
  const isText = item.kind === "layout" || !item.kind;
  const layout = (item.layout ?? {}) as { title?: string; subtitle?: string };
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cn(
        "flex items-start gap-3 rounded-2xl border bg-card p-3 transition-[scale,box-shadow] duration-(--spring-snappy) ease-spring",
        // Lifted while held: a little larger, with a deeper shadow.
        isDragging && "z-10 scale-[1.02] shadow-xl ring-2 ring-primary/40",
      )}
    >
      {editable && (
        <button
          type="button"
          ref={setActivatorNodeRef}
          {...attributes}
          {...listeners}
          aria-label={`Move item ${index + 1}`}
          className="mt-2 cursor-grab rounded-md p-1 text-muted-foreground hover:bg-muted active:cursor-grabbing"
        >
          <GripVertical className="size-4" />
        </button>
      )}
      <div className="flex size-16 shrink-0 items-center justify-center overflow-hidden rounded-xl bg-muted">
        {isText ? (
          <Type className="size-6 text-muted-foreground" />
        ) : media ? (
          <MediaThumb item={media} iconClassName="size-6" />
        ) : item.kind === "video" ? (
          <Film className="size-6 text-muted-foreground" />
        ) : (
          <ImageIcon className="size-6 text-muted-foreground" />
        )}
      </div>
      <div className="grid min-w-0 flex-1 gap-2">
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          <span className="font-mono tabular-nums">#{index + 1}</span>
          <Badge variant="secondary">{isText ? "Text slide" : item.kind}</Badge>
          {!isText && <span className="truncate">{media?.name ?? "Missing media"}</span>}
        </div>
        {isText && (
          <div className="grid gap-2 sm:grid-cols-2">
            <Input
              aria-label="Title"
              value={layout.title ?? ""}
              placeholder="Title"
              disabled={!editable}
              onChange={(e) => onChange({ layout: { ...layout, title: e.target.value } })}
            />
            <Input
              aria-label="Subtitle"
              value={layout.subtitle ?? ""}
              placeholder="Subtitle"
              disabled={!editable}
              onChange={(e) => onChange({ layout: { ...layout, subtitle: e.target.value } })}
            />
          </div>
        )}
      </div>
      <div className="grid w-24 shrink-0 gap-1">
        <Label htmlFor={`dur-${item.id}`} className="text-xs text-muted-foreground">
          Seconds
        </Label>
        <Input
          id={`dur-${item.id}`}
          type="number"
          min={1}
          max={86400}
          value={item.duration_sec ?? 10}
          disabled={!editable}
          onChange={(e) => onChange({ duration_sec: Math.max(1, Number(e.target.value) || 1) })}
        />
      </div>
      {editable && (
        <Button
          variant="ghost"
          size="icon-sm"
          className="mt-1"
          aria-label={`Remove item ${index + 1}`}
          onClick={onRemove}
        >
          <Trash2 />
        </Button>
      )}
    </li>
  );
}

function MediaPicker({
  open,
  onOpenChange,
  onPick,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  onPick: (m: MediaAsset[]) => void;
}) {
  const media = useMedia();
  const [chosen, setChosen] = useState<string[]>([]);
  const toggle = (id: string) =>
    setChosen((c) => (c.includes(id) ? c.filter((x) => x !== id) : [...c, id]));
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) setChosen([]);
        onOpenChange(o);
      }}
    >
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Add from the library</DialogTitle>
          <DialogDescription>Pick in the order they should play.</DialogDescription>
        </DialogHeader>
        {media.isPending ? (
          <Skeleton className="h-48" />
        ) : !media.data?.length ? (
          <EmptyState
            icon={Upload}
            title="Your library is empty"
            description="Add images and videos under Content first."
          />
        ) : (
          <ul className="grid max-h-[50vh] grid-cols-3 gap-3 overflow-y-auto sm:grid-cols-4">
            {media.data.map((m) => {
              const n = chosen.indexOf(m.id);
              return (
                <li key={m.id}>
                  <button
                    type="button"
                    onClick={() => toggle(m.id)}
                    aria-pressed={n >= 0}
                    className={cn(
                      "relative w-full overflow-hidden rounded-xl border text-left transition-shadow",
                      n >= 0 && "ring-2 ring-primary",
                    )}
                  >
                    <div className="flex aspect-[4/3] items-center justify-center bg-muted">
                      <MediaThumb item={m} iconClassName="size-6" />
                    </div>
                    <div className="truncate p-2 text-xs">{m.name}</div>
                    {n >= 0 && (
                      <span className="absolute top-2 right-2 flex size-6 items-center justify-center rounded-full bg-primary text-xs font-semibold text-primary-foreground">
                        {n + 1}
                      </span>
                    )}
                  </button>
                </li>
              );
            })}
          </ul>
        )}
        <DialogFooter>
          <Button
            disabled={!chosen.length}
            onClick={() => {
              const byIdMap = new Map(media.data?.map((m) => [m.id, m]));
              onPick(chosen.map((id) => byIdMap.get(id)!).filter(Boolean));
              setChosen([]);
              onOpenChange(false);
            }}
          >
            Add {chosen.length || ""}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Editor({ playlist }: { playlist: Playlist }) {
  const { data: me } = useMe();
  const editable = can(me, "editor");
  const publisher = can(me, "publisher");
  const media = useMedia();
  const mediaById = useMemo(() => new Map(media.data?.map((m) => [m.id, m])), [media.data]);
  const [name, setName] = useState(playlist.name);
  const [items, setItems] = useState<(PlaylistItem & { id: string })[]>(() =>
    playlist.items.map((i) => ({ ...i, id: i.id || newId() })),
  );
  const [picking, setPicking] = useState(false);
  const [requesting, setRequesting] = useState(false);
  const [note, setNote] = useState("");
  const [dirty, setDirty] = useState(false);
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const blocker = useBlocker(
    ({ currentLocation, nextLocation }) =>
      dirty && currentLocation.pathname !== nextLocation.pathname,
  );

  const change = (fn: (cur: typeof items) => typeof items) => {
    setItems(fn);
    setDirty(true);
  };
  const body = () => ({ name: name.trim(), items });
  const invalidate = [ok.playlists, ok.playlist(playlist.id)];
  // The version these edits build on: the one loaded, then each of ours. A
  // change someone else made since is refused (the conflict dialog).
  const version = useRef(playlist.version);
  const current = () => byVersion({ id: playlist.id, version: version.current });
  const persist = async () => {
    const saved = await unwrap(client.PATCH("/v1/playlists/{id}", { ...current(), body: body() }));
    version.current = saved.version;
    return saved;
  };
  const save = useWrite(persist, invalidate, "Saved");
  const publish = useWrite(
    async () => {
      if (dirty) await persist();
      return unwrap(client.POST("/v1/playlists/{id}/publish", current()));
    },
    invalidate,
    "Published; screens showing it update now",
  );
  const request = useWrite(
    async () => {
      if (dirty) await persist();
      return unwrap(
        client.POST("/v1/approvals", {
          body: {
            resource_type: "playlist",
            resource_id: playlist.id,
            note: note.trim() || undefined,
          },
        }),
      );
    },
    [...invalidate, ok.approvals],
    "Sent for approval",
  );
  const done = { onSuccess: () => setDirty(false) };

  const onDragEnd = (e: DragEndEvent) => {
    const { active, over } = e;
    if (!over || active.id === over.id) return;
    change((cur) =>
      arrayMove(
        cur,
        cur.findIndex((i) => i.id === active.id),
        cur.findIndex((i) => i.id === over.id),
      ),
    );
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate(undefined, done);
  };

  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-3">
            {playlist.name}
            <PublishState item={playlist} dirty={dirty} />
          </span>
        }
        description={`${items.length} ${items.length === 1 ? "item" : "items"} · ${formatDuration(totalSeconds(items))} a loop`}
        actions={
          editable && (
            <>
              <Button
                variant="outline"
                onClick={() => save.mutate(undefined, done)}
                disabled={save.isPending || !dirty}
              >
                Save
              </Button>
              {publisher && (
                <ShowOnScreens
                  kind="playlist"
                  id={playlist.id}
                  name={playlist.name}
                  disabled={publishable(playlist, dirty)}
                />
              )}
              {publisher ? (
                <Button
                  onClick={() => publish.mutate(undefined, done)}
                  disabled={publish.isPending || !items.length || !publishable(playlist, dirty)}
                >
                  <CheckCheck /> Publish
                </Button>
              ) : (
                <Button
                  onClick={() => setRequesting(true)}
                  disabled={!items.length || !publishable(playlist, dirty)}
                >
                  <Send /> Ask to publish
                </Button>
              )}
            </>
          )
        }
      />
      <div className="grid gap-6 lg:grid-cols-[1fr_18rem]">
        <Card>
          <CardHeader>
            <CardTitle>Items</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-3">
            {items.length === 0 ? (
              <EmptyState
                icon={ListVideo}
                title="Empty playlist"
                description="Add media from your library, or a text slide."
              />
            ) : (
              <DndContext
                sensors={sensors}
                collisionDetection={closestCenter}
                onDragEnd={onDragEnd}
              >
                <SortableContext
                  items={items.map((i) => i.id)}
                  strategy={verticalListSortingStrategy}
                >
                  <ol className="grid gap-2" aria-label="Playlist items">
                    {items.map((item, index) => (
                      <SortableItem
                        key={item.id}
                        item={item}
                        index={index}
                        media={item.asset_id ? mediaById.get(item.asset_id) : undefined}
                        editable={editable}
                        onChange={(patch) =>
                          change((cur) =>
                            cur.map((it) => (it.id === item.id ? { ...it, ...patch } : it)),
                          )
                        }
                        onRemove={() => change((cur) => cur.filter((it) => it.id !== item.id))}
                      />
                    ))}
                  </ol>
                </SortableContext>
              </DndContext>
            )}
            {editable && (
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" onClick={() => setPicking(true)}>
                  <ImageIcon /> Add media
                </Button>
                <Button
                  variant="outline"
                  onClick={() =>
                    change((cur) => [
                      ...cur,
                      {
                        id: newId(),
                        kind: "layout",
                        duration_sec: 10,
                        layout: { title: "New slide", subtitle: "" },
                      },
                    ])
                  }
                >
                  <Type /> Add text slide
                </Button>
              </div>
            )}
          </CardContent>
        </Card>
        <Card className="h-fit">
          <CardHeader>
            <CardTitle>Details</CardTitle>
          </CardHeader>
          <CardContent>
            <form className="grid gap-4" onSubmit={submit}>
              <div className="grid gap-2">
                <Label htmlFor="pl-name">Name</Label>
                <Input
                  id="pl-name"
                  value={name}
                  disabled={!editable}
                  onChange={(e) => {
                    setName(e.target.value);
                    setDirty(true);
                  }}
                  maxLength={200}
                  required
                />
              </div>
              <p className="text-sm text-muted-foreground">
                {publisher
                  ? "Publishing sends it to every screen showing it."
                  : "Editors ask a publisher to publish; you'll see the answer under Approvals."}
              </p>
            </form>
          </CardContent>
        </Card>
      </div>
      <MediaPicker
        open={picking}
        onOpenChange={setPicking}
        onPick={(ms) =>
          change((cur) => [
            ...cur,
            ...ms.map((m) => ({
              id: newId(),
              kind: m.kind === "video" ? ("video" as const) : ("image" as const),
              asset_id: m.id,
              duration_sec: m.kind === "video" ? 30 : 10,
            })),
          ])
        }
      />
      <Dialog open={requesting} onOpenChange={setRequesting}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              request.mutate(undefined, {
                onSuccess: () => {
                  setDirty(false);
                  setRequesting(false);
                  setNote("");
                },
              });
            }}
          >
            <DialogHeader>
              <DialogTitle>Ask to publish</DialogTitle>
              <DialogDescription>
                A publisher reviews it; it goes live when they approve.
              </DialogDescription>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="approval-note">Note (optional)</Label>
              <Textarea
                id="approval-note"
                value={note}
                onChange={(e) => setNote(e.target.value)}
                maxLength={500}
                placeholder="What changed and when it should go live"
              />
            </div>
            <DialogFooter>
              <Button type="submit" disabled={request.isPending}>
                <Send /> Send
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={blocker.state === "blocked"}
        onOpenChange={(o) => !o && blocker.reset?.()}
        title="Leave without saving?"
        description="Your changes to this playlist will be lost."
        confirmLabel="Leave"
        destructive
        onConfirm={() => blocker.proceed?.()}
      />
    </>
  );
}

export function PlaylistEditorPage() {
  const { id = "" } = useParams();
  const { generation } = useConflict();
  const playlist = usePlaylist(id);
  if (playlist.isPending) return <Skeleton className="h-96" />;
  if (playlist.error instanceof ApiError && playlist.error.status === 404) return <NotFound />;
  if (!playlist.data) return null;
  return <Editor key={`${playlist.data.id}:${generation}`} playlist={playlist.data} />;
}
