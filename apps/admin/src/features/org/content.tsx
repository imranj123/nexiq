import {
  Folder as FolderIcon,
  FolderInput,
  FolderPlus,
  Image as ImageIcon,
  Inbox,
  Library,
  MoreHorizontal,
  Pencil,
  Plus,
  Search,
  Trash2,
} from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";
import { client, unwrap } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { EmptyState } from "@/components/empty-state";
import { MediaThumb } from "@/components/media-thumb";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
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
  DropdownMenuLabel,
  DropdownMenuSeparator,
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { formatBytes, formatDate, formatDuration } from "@/lib/format";
import { mediaProblem } from "@/lib/media";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useQueryFlag } from "@/lib/use-query-flag";
import { cn } from "@/lib/utils";
import { DropZone, UploadTray } from "./media-uploads";
import { useUploads } from "./upload-store";
import {
  byVersion,
  ok,
  useFolders,
  useMedia,
  useWrite,
  type Folder,
  type MediaAsset,
} from "./queries";

const ALL = "__all__";
const UNFILED = "__unfiled__";

function FolderSelect({
  id,
  folders,
  value,
  onChange,
}: {
  id: string;
  folders: Folder[];
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <Select value={value || UNFILED} onValueChange={(v) => onChange(v === UNFILED ? "" : v)}>
      <SelectTrigger id={id} className="w-full">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={UNFILED}>No folder</SelectItem>
        {folders.map((f) => (
          <SelectItem key={f.id} value={f.id}>
            {f.name}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function AddMediaDialog({
  open,
  onOpenChange,
  folders,
  folderId,
  onFiles,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  folders: Folder[];
  folderId?: string;
  onFiles: (files: File[], folderId?: string) => void;
}) {
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [kind, setKind] = useState<"image" | "video">("image");
  const [folder, setFolder] = useState(folderId ?? "");
  const add = useWrite(
    () =>
      unwrap(
        client.POST("/v1/media", {
          body: { name: name.trim(), url: url.trim(), kind, folder_id: folder || undefined },
        }),
      ),
    [ok.media],
    "Importing it into your library",
  );
  const reset = () => {
    setName("");
    setUrl("");
    setKind("image");
    add.reset();
  };
  const close = () => {
    reset();
    onOpenChange(false);
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate(undefined, { onSuccess: close });
  };
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) reset();
        else setFolder(folderId ?? "");
        onOpenChange(o);
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Add media</DialogTitle>
          <DialogDescription>
            Upload images and videos, or import one from the web. Screens get a copy made for them
            once it is processed.
          </DialogDescription>
        </DialogHeader>
        <Tabs defaultValue="upload" className="grid gap-4">
          <TabsList>
            <TabsTrigger value="upload">Upload</TabsTrigger>
            <TabsTrigger value="link">From a link</TabsTrigger>
          </TabsList>
          <TabsContent value="upload" className="grid gap-4">
            <DropZone
              onFiles={(files) => {
                onFiles(files, folder || undefined);
                close();
              }}
            />
            <div className="grid gap-2">
              <Label htmlFor="upload-folder">Folder</Label>
              <FolderSelect
                id="upload-folder"
                folders={folders}
                value={folder}
                onChange={setFolder}
              />
            </div>
            <p className="text-xs text-muted-foreground">
              Up to 4 GB each. Uploads carry on while you use the rest of the console.
            </p>
          </TabsContent>
          <TabsContent value="link">
            <form className="grid gap-4" onSubmit={submit}>
              <div className="grid gap-2">
                <Label htmlFor="media-url">Link</Label>
                <Input
                  id="media-url"
                  type="url"
                  value={url}
                  onChange={(e) => setUrl(e.target.value)}
                  placeholder="https://"
                  required
                />
                <p className="text-xs text-muted-foreground">
                  It is copied into your library once; later changes at the link don't reach
                  screens.
                </p>
              </div>
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor="media-name">Name</Label>
                  <Input
                    id="media-name"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    maxLength={200}
                    required
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="media-kind">Kind</Label>
                  <Select value={kind} onValueChange={(v) => setKind(v as "image" | "video")}>
                    <SelectTrigger id="media-kind" className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="image">Image</SelectItem>
                      <SelectItem value="video">Video</SelectItem>
                    </SelectContent>
                  </Select>
                </div>
              </div>
              <div className="grid gap-2">
                <Label htmlFor="media-folder">Folder</Label>
                <FolderSelect
                  id="media-folder"
                  folders={folders}
                  value={folder}
                  onChange={setFolder}
                />
              </div>
              {add.error && (
                <Alert variant="destructive">
                  <AlertDescription>{add.error.message}</AlertDescription>
                </Alert>
              )}
              <DialogFooter>
                <Button type="submit" disabled={!url || add.isPending}>
                  Import
                </Button>
              </DialogFooter>
            </form>
          </TabsContent>
        </Tabs>
      </DialogContent>
    </Dialog>
  );
}

function PreviewDialog({ item, onClose }: { item: MediaAsset | null; onClose: () => void }) {
  const facts = item
    ? [
        item.width && item.height ? `${item.width} × ${item.height}` : null,
        item.kind === "video" && item.duration_ms ? formatDuration(item.duration_ms) : null,
        item.size ? formatBytes(item.size) : null,
      ].filter(Boolean)
    : [];
  const sent = item?.renditions.filter((r) => r.profile !== "original") ?? [];
  return (
    <Dialog open={!!item} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{item?.name}</DialogTitle>
          <DialogDescription>{facts.join(" · ")}</DialogDescription>
        </DialogHeader>
        {item && (
          <div className="overflow-hidden rounded-xl bg-black">
            {item.kind === "video" ? (
              // Customers' videos come without caption files; this is a preview.
              // eslint-disable-next-line jsx-a11y/media-has-caption
              <video
                src={item.url}
                poster={item.thumbnail_url}
                controls
                preload="metadata"
                className="max-h-[60vh] w-full"
                aria-label={`Preview of ${item.name}`}
              />
            ) : (
              <img src={item.url} alt={item.name} className="max-h-[60vh] w-full object-contain" />
            )}
          </div>
        )}
        {sent.length > 0 && (
          <p className="text-xs text-muted-foreground">
            Screens get:{" "}
            {sent
              .map(
                (r) =>
                  `${r.profile === "h264" ? "H.264 (Pi 3, Zero 2 W, Pi 4)" : r.profile === "hevc" ? "HEVC (Pi 5)" : "the picture"}${r.width && r.height ? ` ${r.width}×${r.height}` : ""}, ${formatBytes(r.size)}`,
              )
              .join("; ")}
          </p>
        )}
      </DialogContent>
    </Dialog>
  );
}

function NameDialog({
  open,
  title,
  initial,
  onClose,
  onSave,
  pending,
}: {
  open: boolean;
  title: string;
  initial: string;
  onClose: () => void;
  onSave: (name: string) => void;
  pending: boolean;
}) {
  const [name, setName] = useState(initial);
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            onSave(name.trim());
          }}
        >
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="item-name">Name</Label>
            <Input
              id="item-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              maxLength={200}
              required
            />
          </div>
          <DialogFooter>
            <Button type="submit" disabled={pending || !name.trim()}>
              Save
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function ContentPage() {
  const { data: me } = useMe();
  const edit = can(me, "editor");
  const media = useMedia();
  const folders = useFolders();
  const [where, setWhere] = useState(ALL);
  const [kind, setKind] = useState("all");
  const [q, setQ] = useState("");
  const [adding, setAdding] = useQueryFlag("add");
  const uploads = useUploads();
  const [previewing, setPreviewing] = useState<MediaAsset | null>(null);
  const here = where !== ALL && where !== UNFILED ? where : undefined;
  const [naming, setNaming] = useState<
    | { kind: "new-folder" }
    | { kind: "folder"; folder: Folder }
    | { kind: "media"; item: MediaAsset }
    | null
  >(null);
  const [deleting, setDeleting] = useState<
    { kind: "folder"; folder: Folder } | { kind: "media"; item: MediaAsset } | null
  >(null);

  const createFolder = useWrite(
    (name: string) => unwrap(client.POST("/v1/folders", { body: { name } })),
    [ok.folders],
    "Folder created",
  );
  const renameFolder = useWrite(
    (v: { id: string; version: number; name: string }) =>
      unwrap(client.PATCH("/v1/folders/{id}", { ...byVersion(v), body: { name: v.name } })),
    [ok.folders],
    "Renamed",
  );
  const deleteFolder = useWrite(
    (f: Folder) => unwrap(client.DELETE("/v1/folders/{id}", byVersion(f))),
    [ok.folders, ok.media],
    "Folder deleted; its media moved to the top level",
  );
  const patchMedia = useWrite(
    (v: { id: string; version: number; name?: string; folder_id?: string | null }) =>
      unwrap(
        client.PATCH("/v1/media/{id}", {
          ...byVersion(v),
          body: { name: v.name, folder_id: v.folder_id },
        }),
      ),
    [ok.media],
    "Saved",
  );
  const deleteMedia = useWrite(
    (m: MediaAsset) => unwrap(client.DELETE("/v1/media/{id}", byVersion(m))),
    [ok.media],
    "Deleted",
  );

  const list = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return (media.data ?? []).filter(
      (m) =>
        (where === ALL || (where === UNFILED ? !m.folder_id : m.folder_id === where)) &&
        (kind === "all" || m.kind === kind) &&
        (!needle ||
          m.name.toLowerCase().includes(needle) ||
          m.tags.some((t) => t.toLowerCase().includes(needle))),
    );
  }, [media.data, where, kind, q]);
  const count = (id: string) =>
    (media.data ?? []).filter((m) => (id === UNFILED ? !m.folder_id : m.folder_id === id)).length;
  const folderList = folders.data ?? [];

  const place = (
    id: string,
    label: string,
    icon: typeof FolderIcon,
    n?: number,
    folder?: Folder,
  ) => {
    const Icon = icon;
    return (
      <li key={id} className="group flex items-center gap-1">
        <button
          type="button"
          onClick={() => setWhere(id)}
          aria-current={where === id ? "true" : undefined}
          className={cn(
            "flex min-w-0 flex-1 items-center gap-2 rounded-full px-3 py-2 text-left text-sm transition-colors hover:bg-muted",
            where === id && "bg-primary/15 font-medium text-primary",
          )}
        >
          <Icon className="size-4 shrink-0" />
          <span className="truncate">{label}</span>
          {n !== undefined && (
            <span className="ml-auto text-xs text-muted-foreground tabular-nums">{n}</span>
          )}
        </button>
        {folder && edit && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Folder ${folder.name}`}
                className="opacity-60 group-hover:opacity-100"
              >
                <MoreHorizontal />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem onSelect={() => setNaming({ kind: "folder", folder })}>
                <Pencil /> Rename
              </DropdownMenuItem>
              <DropdownMenuItem
                variant="destructive"
                onSelect={() => setDeleting({ kind: "folder", folder })}
              >
                <Trash2 /> Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </li>
    );
  };

  return (
    <>
      <PageHeader
        title="Content"
        description="Images and videos for your playlists and layouts."
        actions={
          edit && (
            <>
              <Button variant="outline" onClick={() => setNaming({ kind: "new-folder" })}>
                <FolderPlus /> New folder
              </Button>
              <Button onClick={() => setAdding(true)}>
                <Plus /> Add media
              </Button>
            </>
          )
        }
      />
      <div className="grid gap-6 lg:grid-cols-[14rem_1fr]">
        <nav aria-label="Folders">
          <ul className="grid gap-0.5">
            {place(ALL, "All media", Library, media.data?.length)}
            {place(UNFILED, "Not in a folder", Inbox, count(UNFILED))}
            {folderList.map((f) => place(f.id, f.name, FolderIcon, count(f.id), f))}
          </ul>
        </nav>
        <div className="grid content-start gap-4">
          <UploadTray uploads={uploads} />
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative w-full sm:w-64">
              <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                value={q}
                onChange={(e) => setQ(e.target.value)}
                placeholder="Search by name or tag"
                aria-label="Search media"
                className="pl-9"
              />
            </div>
            <ToggleGroup
              type="single"
              value={kind}
              onValueChange={(v) => v && setKind(v)}
              aria-label="Kind"
            >
              <ToggleGroupItem value="all">All</ToggleGroupItem>
              <ToggleGroupItem value="image">Images</ToggleGroupItem>
              <ToggleGroupItem value="video">Videos</ToggleGroupItem>
            </ToggleGroup>
          </div>
          {media.isPending ? (
            <div className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-4">
              {Array.from({ length: 8 }, (_, i) => (
                <Skeleton key={i} className="aspect-[4/3] rounded-2xl" />
              ))}
            </div>
          ) : list.length === 0 ? (
            <EmptyState
              icon={ImageIcon}
              title={media.data?.length ? "Nothing matches" : "Your library is empty"}
              description={
                media.data?.length ? undefined : "Add the images and videos your screens will show."
              }
              action={
                edit &&
                !media.data?.length && (
                  <Button onClick={() => setAdding(true)}>
                    <Plus /> Add media
                  </Button>
                )
              }
            />
          ) : (
            <ul
              className="grid grid-cols-[repeat(auto-fill,minmax(16rem,1fr))] gap-4"
              aria-label="Media"
            >
              {list.map((m) => (
                <li key={m.id} className="group overflow-hidden rounded-2xl border bg-card">
                  <button
                    type="button"
                    className="relative block aspect-[4/3] w-full overflow-hidden bg-muted disabled:cursor-default"
                    onClick={() => setPreviewing(m)}
                    disabled={m.status !== "ready"}
                    aria-label={`Preview ${m.name}`}
                  >
                    <MediaThumb item={m} />
                    <Badge
                      variant="secondary"
                      className="absolute top-2 left-2 capitalize backdrop-blur"
                    >
                      {m.kind}
                    </Badge>
                    {m.status !== "ready" && (
                      <span className="absolute right-2 bottom-2">
                        <StatusBadge status={m.status} />
                      </span>
                    )}
                    {m.kind === "video" && m.duration_ms ? (
                      <span className="absolute right-2 bottom-2 rounded-full bg-black/70 px-2 py-0.5 text-xs text-white tabular-nums">
                        {formatDuration(m.duration_ms)}
                      </span>
                    ) : null}
                  </button>
                  <div className="flex items-start gap-2 p-3">
                    <div className="min-w-0 flex-1">
                      <div className="truncate text-sm font-medium" title={m.name}>
                        {m.name}
                      </div>
                      {m.status === "failed" ? (
                        <div className="text-xs text-destructive">{mediaProblem(m.error)}</div>
                      ) : (
                        <div className="text-xs text-muted-foreground">
                          {formatDate(m.created_at)}
                          {m.size ? ` · ${formatBytes(m.size)}` : ""}
                        </div>
                      )}
                    </div>
                    {edit && (
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={`Actions for ${m.name}`}
                          >
                            <MoreHorizontal />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                          <DropdownMenuItem onSelect={() => setNaming({ kind: "media", item: m })}>
                            <Pencil /> Rename
                          </DropdownMenuItem>
                          <DropdownMenuSeparator />
                          <DropdownMenuLabel>Move to</DropdownMenuLabel>
                          {m.folder_id && (
                            <DropdownMenuItem
                              onSelect={() =>
                                patchMedia.mutate({ id: m.id, version: m.version, folder_id: null })
                              }
                            >
                              <Inbox /> No folder
                            </DropdownMenuItem>
                          )}
                          {folderList
                            .filter((f) => f.id !== m.folder_id)
                            .map((f) => (
                              <DropdownMenuItem
                                key={f.id}
                                onSelect={() =>
                                  patchMedia.mutate({
                                    id: m.id,
                                    version: m.version,
                                    folder_id: f.id,
                                  })
                                }
                              >
                                <FolderInput /> {f.name}
                              </DropdownMenuItem>
                            ))}
                          <DropdownMenuSeparator />
                          <DropdownMenuItem
                            variant="destructive"
                            onSelect={() => setDeleting({ kind: "media", item: m })}
                          >
                            <Trash2 /> Delete
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      </div>

      <AddMediaDialog
        open={adding}
        onOpenChange={setAdding}
        folders={folderList}
        folderId={here}
        onFiles={uploads.start}
      />
      <PreviewDialog item={previewing} onClose={() => setPreviewing(null)} />
      {naming && (
        <NameDialog
          open
          title={naming.kind === "new-folder" ? "New folder" : "Rename"}
          initial={
            naming.kind === "folder"
              ? naming.folder.name
              : naming.kind === "media"
                ? naming.item.name
                : ""
          }
          onClose={() => setNaming(null)}
          pending={createFolder.isPending || renameFolder.isPending || patchMedia.isPending}
          onSave={(name) => {
            const done = { onSuccess: () => setNaming(null) };
            if (naming.kind === "new-folder") createFolder.mutate(name, done);
            else if (naming.kind === "folder")
              renameFolder.mutate(
                { id: naming.folder.id, version: naming.folder.version, name },
                done,
              );
            else
              patchMedia.mutate({ id: naming.item.id, version: naming.item.version, name }, done);
          }}
        />
      )}
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => {
          if (o) return;
          setDeleting(null);
          deleteFolder.reset();
          deleteMedia.reset();
        }}
        error={deleteFolder.error ?? deleteMedia.error}
        title={
          deleting?.kind === "folder"
            ? `Delete folder ${deleting.folder.name}?`
            : `Delete ${deleting?.kind === "media" ? deleting.item.name : ""}?`
        }
        description={
          deleting?.kind === "folder"
            ? "Its media isn't deleted: it moves to the top level."
            : "Media that a playlist or layout uses can't be deleted: take it out of them first."
        }
        confirmLabel="Delete"
        destructive
        pending={deleteFolder.isPending || deleteMedia.isPending}
        onConfirm={() => {
          const done = { onSuccess: () => setDeleting(null) };
          if (deleting?.kind === "folder") {
            if (where === deleting.folder.id) setWhere(ALL);
            deleteFolder.mutate(deleting.folder, done);
          } else if (deleting?.kind === "media") deleteMedia.mutate(deleting.item, done);
        }}
      />
    </>
  );
}
