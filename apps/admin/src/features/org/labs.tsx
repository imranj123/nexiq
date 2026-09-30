import type { ColumnDef } from "@tanstack/react-table";
import { FlaskConical, Grid3x3, MoreHorizontal, Network, Plus, Trash2 } from "lucide-react";
import { useMemo, useRef, useState } from "react";
import { client, unwrap, type Schemas } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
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
import { Switch } from "@/components/ui/switch";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useConflict } from "@/api/conflict";
import {
  byId,
  ok,
  useDevices,
  useMeshServers,
  useWalls,
  useWrite,
  type Wall,
  byVersion,
  type Versioned,
} from "./queries";

function Preview() {
  return (
    <Alert variant="info">
      <FlaskConical />
      <AlertDescription>
        Preview: this is set up here now, but screens act on it once frame-synchronised playback
        ships.
      </AlertDescription>
    </Alert>
  );
}

const NONE = "__none__";

function panelsOf(w: Wall): Schemas["WallPanel"][] {
  const at = new Map(w.panels.map((p) => [`${p.row}:${p.col}`, p]));
  const out: Schemas["WallPanel"][] = [];
  for (let r = 0; r < w.rows; r++)
    for (let c = 0; c < w.cols; c++)
      out.push(at.get(`${r}:${c}`) ?? { row: r, col: c, device_id: null });
  return out;
}

function WallEditor({ wall, editable }: { wall: Wall; editable: boolean }) {
  const devices = useDevices();
  const [panels, setPanels] = useState(() => panelsOf(wall));
  const [bezel, setBezel] = useState(String(wall.bezel_mm));
  // The version these edits build on: the one loaded, then each of ours.
  const version = useRef(wall.version);
  const save = useWrite(
    async () => {
      const saved = await unwrap(
        client.PATCH("/v1/walls/{id}", {
          ...byVersion({ id: wall.id, version: version.current }),
          body: { panels, bezel_mm: Number(bezel) || 0 },
        }),
      );
      version.current = saved.version;
      return saved;
    },
    [ok.walls],
    "Wall saved",
  );
  const set = (i: number, device: string) =>
    setPanels((cur) => cur.map((p, j) => (j === i ? { ...p, device_id: device || null } : p)));
  return (
    <div className="grid gap-4">
      <div
        className="grid gap-2"
        style={{ gridTemplateColumns: `repeat(${wall.cols}, minmax(0, 1fr))` }}
      >
        {panels.map((p, i) => (
          <div
            key={`${p.row}:${p.col}`}
            className="grid aspect-video content-center gap-1 rounded-xl border bg-muted/40 p-2"
          >
            <span className="text-center text-xs text-muted-foreground">
              Row {p.row + 1}, column {p.col + 1}
            </span>
            <Select
              value={p.device_id || NONE}
              disabled={!editable}
              onValueChange={(v) => set(i, v === NONE ? "" : v)}
            >
              <SelectTrigger
                size="sm"
                className="w-full"
                aria-label={`Screen at row ${p.row + 1}, column ${p.col + 1}`}
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={NONE}>Empty</SelectItem>
                {devices.data?.map((d) => (
                  <SelectItem key={d.id} value={d.id}>
                    {d.name || d.id}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        ))}
      </div>
      {editable && (
        <div className="flex flex-wrap items-end gap-3">
          <div className="grid gap-2">
            <Label htmlFor={`bezel-${wall.id}`}>Bezel (mm)</Label>
            <Input
              id={`bezel-${wall.id}`}
              type="number"
              min={0}
              step={0.1}
              value={bezel}
              onChange={(e) => setBezel(e.target.value)}
              className="w-28"
            />
          </div>
          <Button onClick={() => save.mutate(undefined)} disabled={save.isPending}>
            Save wall
          </Button>
        </div>
      )}
    </div>
  );
}

/** Shown in place of a Labs page the organization hasn't had turned on. */
function LabsOff({ title }: { title: string }) {
  return (
    <>
      <PageHeader title={title} />
      <EmptyState
        icon={FlaskConical}
        title="Not turned on"
        description="This Labs feature is in preview. Ask NEXIQ support to turn it on for your organization."
      />
    </>
  );
}

export function WallsPage() {
  const { data: me } = useMe();
  if (me && !me.features.includes("walls")) return <LabsOff title="Video walls" />;
  return <Walls />;
}

function Walls() {
  const { data: me } = useMe();
  const { generation } = useConflict();
  const edit = can(me, "editor");
  const walls = useWalls();
  const [creating, setCreating] = useState(false);
  const [name, setName] = useState("");
  const [rows, setRows] = useState("2");
  const [cols, setCols] = useState("2");
  const [deleting, setDeleting] = useState<Wall | null>(null);
  const create = useWrite(
    () =>
      unwrap(
        client.POST("/v1/walls", {
          body: { name: name.trim(), rows: Number(rows), cols: Number(cols) },
        }),
      ),
    [ok.walls],
    "Wall created",
  );
  const remove = useWrite(
    (v: Versioned) => unwrap(client.DELETE("/v1/walls/{id}", byVersion(v))),
    [ok.walls],
    "Deleted",
  );
  return (
    <>
      <PageHeader
        title="Video walls"
        description="Several screens acting as one."
        actions={
          edit && (
            <Button onClick={() => setCreating(true)}>
              <Plus /> New wall
            </Button>
          )
        }
      />
      <Preview />
      {walls.isPending ? (
        <Skeleton className="h-64" />
      ) : !walls.data?.length ? (
        <EmptyState icon={Grid3x3} title="No video walls" />
      ) : (
        walls.data.map((w) => (
          <Card key={w.id}>
            <CardHeader className="flex flex-row items-center justify-between">
              <CardTitle className="flex items-center gap-2">
                {w.name}{" "}
                <Badge variant="secondary">
                  {w.rows} × {w.cols}
                </Badge>
              </CardTitle>
              {edit && (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${w.name}`}>
                      <MoreHorizontal />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem variant="destructive" onSelect={() => setDeleting(w)}>
                      <Trash2 /> Delete
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </CardHeader>
            <CardContent>
              <WallEditor key={`${w.id}:${generation}`} wall={w} editable={edit} />
            </CardContent>
          </Card>
        ))
      )}
      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              create.mutate(undefined, {
                onSuccess: () => {
                  setCreating(false);
                  setName("");
                },
              });
            }}
          >
            <DialogHeader>
              <DialogTitle>New video wall</DialogTitle>
              <DialogDescription>
                Choose its grid; assign screens to panels after.
              </DialogDescription>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="wall-name">Name</Label>
              <Input
                id="wall-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={200}
                required
              />
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div className="grid gap-2">
                <Label htmlFor="wall-rows">Rows</Label>
                <Input
                  id="wall-rows"
                  type="number"
                  min={1}
                  max={10}
                  value={rows}
                  onChange={(e) => setRows(e.target.value)}
                />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="wall-cols">Columns</Label>
                <Input
                  id="wall-cols"
                  type="number"
                  min={1}
                  max={10}
                  value={cols}
                  onChange={(e) => setCols(e.target.value)}
                />
              </div>
            </div>
            <DialogFooter>
              <Button type="submit" disabled={create.isPending || !name.trim()}>
                Create
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => {
          if (o) return;
          setDeleting(null);
          remove.reset();
        }}
        error={remove.error}
        title={`Delete ${deleting?.name}?`}
        description="Its screens go back to playing on their own."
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

export function MeshPage() {
  const { data: me } = useMe();
  if (me && !me.features.includes("mesh")) return <LabsOff title="Mesh" />;
  return <Mesh />;
}

function Mesh() {
  const { data: me } = useMe();
  const admin = can(me, "admin");
  const servers = useMeshServers();
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState("");
  const [role, setRole] = useState<"hub" | "site">("site");
  const [url, setUrl] = useState("");
  const [deleting, setDeleting] = useState<Schemas["MeshServer"] | null>(null);
  const add = useWrite(
    () =>
      unwrap(
        client.POST("/v1/mesh/servers", {
          body: { name: name.trim(), role, url: url.trim() || undefined },
        }),
      ),
    [ok.mesh],
    "Server added",
  );
  const consent = useWrite(
    (v: { id: string; grant: boolean }) =>
      unwrap(
        client.POST("/v1/mesh/servers/{id}/consent", { ...byId(v.id), body: { grant: v.grant } }),
      ),
    [ok.mesh],
    "Saved",
  );
  const remove = useWrite(
    (v: Versioned) => unwrap(client.DELETE("/v1/mesh/servers/{id}", byVersion(v))),
    [ok.mesh],
    "Removed",
  );
  const columns = useMemo<ColumnDef<Schemas["MeshServer"], unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ getValue }) => <span className="font-medium">{getValue<string>()}</span>,
      },
      {
        accessorKey: "role",
        header: "Role",
        cell: ({ getValue }) => (
          <Badge variant="secondary" className="capitalize">
            {getValue<string>()}
          </Badge>
        ),
      },
      {
        accessorKey: "url",
        header: "Address",
        cell: ({ getValue }) => (
          <span className="font-mono text-xs">{getValue<string>() || "—"}</span>
        ),
      },
      {
        accessorKey: "status",
        header: "Status",
        cell: ({ getValue }) => (
          <StatusBadge status={getValue<string>() === "pending" ? "pending" : getValue<string>()} />
        ),
      },
      {
        accessorKey: "consent",
        header: "Consent",
        cell: ({ row }) => (
          <Switch
            checked={row.original.consent}
            disabled={!admin || consent.isPending}
            aria-label={`Consent for ${row.original.name}`}
            onCheckedChange={(v) => consent.mutate({ id: row.original.id, grant: v })}
          />
        ),
      },
      ...(admin
        ? [
            {
              id: "actions",
              header: "",
              enableSorting: false,
              cell: ({ row }) => (
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`Remove ${row.original.name}`}
                  onClick={() => setDeleting(row.original)}
                >
                  <Trash2 />
                </Button>
              ),
            } as ColumnDef<Schemas["MeshServer"], unknown>,
          ]
        : []),
    ],
    [admin, consent],
  );
  return (
    <>
      <PageHeader
        title="Mesh"
        description="On-site servers that cache content for venues with poor connections."
        actions={
          admin && (
            <Button onClick={() => setAdding(true)}>
              <Plus /> Add server
            </Button>
          )
        }
      />
      <Preview />
      <DataTable
        aria-label="Mesh servers"
        columns={columns}
        data={servers.data}
        loading={servers.isPending}
        empty={<EmptyState icon={Network} title="No mesh servers" />}
      />
      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              add.mutate(undefined, {
                onSuccess: () => {
                  setAdding(false);
                  setName("");
                  setUrl("");
                },
              });
            }}
          >
            <DialogHeader>
              <DialogTitle>Add a mesh server</DialogTitle>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="mesh-name">Name</Label>
              <Input
                id="mesh-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={200}
                required
              />
            </div>
            <div className="grid gap-2">
              <Label htmlFor="mesh-role">Role</Label>
              <Select value={role} onValueChange={(v) => setRole(v as "hub" | "site")}>
                <SelectTrigger id="mesh-role" className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="site">Site: serves one venue</SelectItem>
                  <SelectItem value="hub">Hub: serves sites</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="mesh-url">Address (optional)</Label>
              <Input
                id="mesh-url"
                type="url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://"
              />
            </div>
            <DialogFooter>
              <Button type="submit" disabled={add.isPending || !name.trim()}>
                Add
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => {
          if (o) return;
          setDeleting(null);
          remove.reset();
        }}
        error={remove.error}
        title={`Remove ${deleting?.name}?`}
        confirmLabel="Remove"
        destructive
        pending={remove.isPending}
        onConfirm={() =>
          deleting && remove.mutate(deleting, { onSuccess: () => setDeleting(null) })
        }
      />
    </>
  );
}
