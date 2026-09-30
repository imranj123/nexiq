import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import {
  Boxes,
  FileUp,
  MoreHorizontal,
  PackageCheck,
  Plus,
  Truck,
  Undo2,
  XCircle,
} from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiError, client, unwrap, type Schemas } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { NotFound } from "@/components/errors";
import { PageHeader } from "@/components/page-header";
import { OnlineBadge, StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription } from "@/components/ui/alert";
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
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { toast } from "@/components/ui/toast";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import {
  formatDateTime,
  formatRelative,
  formatStorage,
  formatUptime,
  formatWifi,
} from "@/lib/format";
import { isPlatformAdmin } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { pk, useInventory, useOrgs, useUnit, type InventoryFilter } from "./queries";

type Unit = Schemas["InventoryDevice"];
type Action = { kind: "assign" | "unassign" | "retire"; unit: Unit } | null;

function useUnitMutations(done: () => void) {
  const qc = useQueryClient();
  const refresh = (id?: string) => {
    void qc.invalidateQueries({ queryKey: pk.inventoryAll });
    void qc.invalidateQueries({ queryKey: pk.stats });
    if (id) void qc.invalidateQueries({ queryKey: pk.unit(id) });
    done();
  };
  const path = (id: string) => ({ params: { path: { id } } });
  return {
    assign: useMutation({
      mutationFn: (v: { id: string; org_id: string; ship: boolean }) =>
        unwrap(
          client.POST("/v1/inventory/devices/{id}/assign", {
            ...path(v.id),
            body: { org_id: v.org_id, ship: v.ship },
          }),
        ),
      meta: { success: "Assigned" },
      onSuccess: (u) => refresh(u.id),
    }),
    unassign: useMutation({
      mutationFn: (id: string) =>
        unwrap(client.POST("/v1/inventory/devices/{id}/unassign", path(id))),
      meta: { success: "Back in stock" },
      onSuccess: (u) => refresh(u.id),
    }),
    retire: useMutation({
      mutationFn: (id: string) =>
        unwrap(client.POST("/v1/inventory/devices/{id}/retire", path(id))),
      meta: { success: "Retired" },
      onSuccess: (u) => refresh(u.id),
    }),
  };
}

function AssignDialog({
  unit,
  onClose,
  assign,
}: {
  unit: Unit | null;
  onClose: () => void;
  assign: ReturnType<typeof useUnitMutations>["assign"];
}) {
  const orgs = useOrgs();
  const [orgId, setOrgId] = useState("");
  const [ship, setShip] = useState(true);
  return (
    <Dialog open={!!unit} onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            if (unit) assign.mutate({ id: unit.id, org_id: orgId, ship });
          }}
        >
          <DialogHeader>
            <DialogTitle>Assign {unit?.serial || unit?.id}</DialogTitle>
            <DialogDescription>Only this organization can claim the unit.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="assign-org">Organization</Label>
            <Select value={orgId} onValueChange={setOrgId}>
              <SelectTrigger id="assign-org" className="w-full">
                <SelectValue placeholder="Choose an organization" />
              </SelectTrigger>
              <SelectContent>
                {orgs.data
                  ?.filter((o) => !o.deleted_at)
                  .map((o) => (
                    <SelectItem key={o.id} value={o.id}>
                      {o.name} ({o.slug})
                    </SelectItem>
                  ))}
              </SelectContent>
            </Select>
          </div>
          <div className="flex items-start justify-between gap-4 rounded-xl border p-3">
            <div>
              <Label htmlFor="assign-ship">Ship it</Label>
              <p className="text-sm text-muted-foreground">
                On: it waits for the customer to pair it on site. Off: it is in service straight
                away.
              </p>
            </div>
            <Switch id="assign-ship" checked={ship} onCheckedChange={setShip} />
          </div>
          <DialogFooter>
            <Button type="submit" disabled={!orgId || assign.isPending}>
              Assign
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function UnitActions({
  unit,
  onAction,
}: {
  unit: Unit;
  onAction: (a: NonNullable<Action>) => void;
}) {
  if (unit.status === "retired") return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${unit.serial || unit.id}`}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {!unit.org_id ? (
          <DropdownMenuItem onSelect={() => onAction({ kind: "assign", unit })}>
            <Truck /> Assign to an organization
          </DropdownMenuItem>
        ) : (
          <DropdownMenuItem onSelect={() => onAction({ kind: "unassign", unit })}>
            <Undo2 /> Take back into stock
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" onSelect={() => onAction({ kind: "retire", unit })}>
          <XCircle /> Retire
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function ActionDialogs({ action, onClose }: { action: Action; onClose: () => void }) {
  const m = useUnitMutations(onClose);
  const unit = action?.unit;
  const label = unit?.serial || unit?.id || "";
  return (
    <>
      <AssignDialog
        unit={action?.kind === "assign" ? action.unit : null}
        onClose={onClose}
        assign={m.assign}
      />
      <ConfirmDialog
        open={action?.kind === "unassign"}
        onOpenChange={(o) => !o && onClose()}
        title={`Take ${label} back into stock?`}
        description="The organization loses it at once: its credentials are revoked and it disconnects. It can be assigned again."
        confirmLabel="Take back"
        destructive
        pending={m.unassign.isPending}
        onConfirm={() => unit && m.unassign.mutate(unit.id)}
      />
      <ConfirmDialog
        open={action?.kind === "retire"}
        onOpenChange={(o) => !o && onClose()}
        title={`Retire ${label}?`}
        description="It can never connect or be claimed again. Use this for broken or lost hardware."
        confirmLabel="Retire unit"
        destructive
        confirmText={unit?.serial || unit?.id}
        pending={m.retire.isPending}
        onConfirm={() => unit && m.retire.mutate(unit.id)}
      />
    </>
  );
}

function RegisterDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const qc = useQueryClient();
  const [serial, setSerial] = useState("");
  const [model, setModel] = useState("raspberry-pi-4");
  const [publicKey, setPublicKey] = useState("");
  const register = useMutation({
    mutationFn: () =>
      unwrap(
        client.POST("/v1/inventory/devices", {
          body: {
            serial: serial.trim(),
            model: model.trim(),
            public_key: publicKey.replace(/\s+/g, "") || undefined,
          },
        }),
      ),
    meta: { success: "Registered" },
    onSuccess: () => {
      setSerial("");
      setPublicKey("");
      onOpenChange(false);
      void qc.invalidateQueries({ queryKey: pk.inventoryAll });
    },
  });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            register.mutate();
          }}
        >
          <DialogHeader>
            <DialogTitle>Register a unit</DialogTitle>
            <DialogDescription>Add one piece of hardware to stock.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="reg-serial">Serial number</Label>
            <Input
              id="reg-serial"
              value={serial}
              onChange={(e) => setSerial(e.target.value)}
              maxLength={128}
              required
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="reg-model">Model</Label>
            <Input
              id="reg-model"
              value={model}
              onChange={(e) => setModel(e.target.value)}
              maxLength={64}
              required
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="reg-key">Public key (optional)</Label>
            <Textarea
              id="reg-key"
              value={publicKey}
              onChange={(e) => setPublicKey(e.target.value)}
              className="font-mono text-xs"
              rows={3}
              spellCheck={false}
              placeholder="MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…"
            />
            <p className="text-xs text-muted-foreground">
              From <code className="font-mono">nexiqd identity --json</code> on the unit. With it,
              the unit is known by its key; without it, it registers itself when it first connects.
            </p>
          </div>
          <DialogFooter>
            <Button type="submit" disabled={register.isPending}>
              Register
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function ImportDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const qc = useQueryClient();
  const [csv, setCSV] = useState("");
  const [result, setResult] = useState<Schemas["InventoryImportResult"] | null>(null);
  const rows = csv.split(/\r?\n/).filter((l) => l.trim() && !/^serial\s*,/i.test(l)).length;
  const run = useMutation({
    mutationFn: () => unwrap(client.POST("/v1/inventory/devices/import", { body: { csv } })),
    onSuccess: (r) => {
      setResult(r);
      if (r.created) toast.success(`Imported ${r.created} ${r.created === 1 ? "unit" : "units"}`);
      void qc.invalidateQueries({ queryKey: pk.inventoryAll });
    },
  });
  const reset = () => {
    setCSV("");
    setResult(null);
  };
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) reset();
        onOpenChange(o);
      }}
    >
      <DialogContent className="sm:max-w-xl">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            run.mutate();
          }}
        >
          <DialogHeader>
            <DialogTitle>Import units</DialogTitle>
            <DialogDescription>
              One unit per line: <code className="font-mono">serial,model[,org_slug]</code>. With an
              organization, the unit is shipped to it. A header row is skipped.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="import-file">CSV file</Label>
            <Input
              id="import-file"
              type="file"
              accept=".csv,text/csv,text/plain"
              onChange={(e) => {
                const f = e.target.files?.[0];
                if (f)
                  void f.text().then((t) => {
                    setCSV(t);
                    setResult(null);
                  });
              }}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="import-csv">Or paste it</Label>
            <Textarea
              id="import-csv"
              value={csv}
              onChange={(e) => {
                setCSV(e.target.value);
                setResult(null);
              }}
              className="min-h-40 font-mono text-xs"
              placeholder={"serial,model,org_slug\nNX-000123,raspberry-pi-5,acme"}
            />
            <p className="text-xs text-muted-foreground">
              {rows} {rows === 1 ? "unit" : "units"}
            </p>
          </div>
          {result && result.errors.length > 0 && (
            <Alert variant="warning">
              <AlertDescription>
                <p className="font-medium">
                  {result.created} imported, {result.errors.length} skipped:
                </p>
                <ul className="max-h-32 overflow-auto font-mono text-xs">
                  {result.errors.map((e) => (
                    <li key={e.line}>
                      line {e.line}: {e.error}
                    </li>
                  ))}
                </ul>
              </AlertDescription>
            </Alert>
          )}
          <DialogFooter>
            <Button type="submit" disabled={!rows || run.isPending}>
              <FileUp /> Import {rows || ""}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function InventoryPage() {
  const admin = isPlatformAdmin(useMe().data);
  const navigate = useNavigate();
  const [status, setStatus] = useState<InventoryFilter["status"] | "">("");
  const [orgId, setOrgId] = useState("");
  const [action, setAction] = useState<Action>(null);
  const [registering, setRegistering] = useState(false);
  const [importing, setImporting] = useState(false);
  const units = useInventory({ status: status || undefined, org_id: orgId || undefined });
  const orgs = useOrgs();
  const orgName = useMemo(() => new Map(orgs.data?.map((o) => [o.id, o.name])), [orgs.data]);

  const columns = useMemo<ColumnDef<Unit, unknown>[]>(
    () => [
      {
        accessorKey: "serial",
        header: "Serial",
        cell: ({ row }) => <span className="font-mono text-xs">{row.original.serial || "—"}</span>,
      },
      { accessorKey: "model", header: "Model" },
      {
        accessorKey: "status",
        header: "Status",
        cell: ({ getValue }) => <StatusBadge status={getValue<string>()} />,
      },
      {
        id: "org",
        header: "Organization",
        accessorFn: (u) => (u.org_id ? (orgName.get(u.org_id) ?? u.org_id) : ""),
        cell: ({ row, getValue }) =>
          row.original.org_id ? (
            <Link to={`/orgs/${row.original.org_id}`} className="hover:underline">
              {getValue<string>()}
            </Link>
          ) : (
            <span className="text-muted-foreground">In stock</span>
          ),
      },
      {
        accessorKey: "name",
        header: "Screen name",
        cell: ({ getValue }) =>
          getValue<string>() || <span className="text-muted-foreground">—</span>,
      },
      {
        accessorKey: "online",
        header: "Connection",
        cell: ({ getValue }) => <OnlineBadge online={getValue<boolean>()} />,
      },
      {
        accessorKey: "last_seen",
        header: "Last seen",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground">{formatRelative(getValue<string | null>())}</span>
        ),
      },
      ...(admin
        ? [
            {
              id: "actions",
              header: "",
              enableSorting: false,
              cell: ({ row }) => <UnitActions unit={row.original} onAction={setAction} />,
            } as ColumnDef<Unit, unknown>,
          ]
        : []),
    ],
    [admin, orgName],
  );

  return (
    <>
      <PageHeader
        title="Inventory"
        description="Every unit NEXIQ has built, wherever it is."
        actions={
          admin && (
            <>
              <Button variant="outline" onClick={() => setImporting(true)}>
                <FileUp /> Import CSV
              </Button>
              <Button onClick={() => setRegistering(true)}>
                <Plus /> Register unit
              </Button>
            </>
          )
        }
      />
      <DataTable
        aria-label="Inventory"
        columns={columns}
        data={units.data}
        loading={units.isPending}
        searchPlaceholder="Search serial, model, name"
        exportName="inventory"
        initialVisibility={{ name: false }}
        onRowClick={(u) => navigate(`/inventory/${u.id}`)}
        getRowId={(u) => u.id}
        toolbar={
          <>
            <ToggleGroup
              type="single"
              value={status || "all"}
              onValueChange={(v) =>
                v && setStatus(v === "all" ? "" : (v as InventoryFilter["status"]))
              }
              aria-label="Status"
            >
              <ToggleGroupItem value="all">All</ToggleGroupItem>
              <ToggleGroupItem value="unassigned">In stock</ToggleGroupItem>
              <ToggleGroupItem value="shipped">Shipped</ToggleGroupItem>
              <ToggleGroupItem value="active">Active</ToggleGroupItem>
              <ToggleGroupItem value="retired">Retired</ToggleGroupItem>
            </ToggleGroup>
            <Select
              value={orgId || "__all__"}
              onValueChange={(v) => setOrgId(v === "__all__" ? "" : v)}
            >
              <SelectTrigger size="sm" className="h-9 w-48" aria-label="Organization">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="__all__">Every organization</SelectItem>
                {orgs.data?.map((o) => (
                  <SelectItem key={o.id} value={o.id}>
                    {o.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </>
        }
        empty={
          <EmptyState
            icon={Boxes}
            title="No units here"
            description={admin ? "Register units one at a time or import a CSV." : undefined}
          />
        }
      />
      <ActionDialogs action={action} onClose={() => setAction(null)} />
      <RegisterDialog open={registering} onOpenChange={setRegistering} />
      <ImportDialog open={importing} onOpenChange={setImporting} />
    </>
  );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid gap-1">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="text-sm font-medium">{children}</dd>
    </div>
  );
}

export function UnitDetailPage() {
  const { id = "" } = useParams();
  const unit = useUnit(id);
  const admin = isPlatformAdmin(useMe().data);
  const [action, setAction] = useState<Action>(null);
  if (unit.isPending) return <Skeleton className="h-72" />;
  if (unit.error instanceof ApiError && unit.error.status === 404) return <NotFound />;
  const u = unit.data;
  if (!u) return null;
  const t = (u.telemetry ?? {}) as Record<string, unknown>;
  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-3">
            <span className="font-mono">{u.serial || u.id}</span>
            <StatusBadge status={u.status} />
            {u.org_id && <OnlineBadge online={u.online} />}
          </span>
        }
        description={`${u.model}${u.name ? ` · ${u.name}` : ""}`}
        actions={
          admin &&
          u.status !== "retired" && (
            <>
              {u.org_id ? (
                <Button variant="outline" onClick={() => setAction({ kind: "unassign", unit: u })}>
                  <Undo2 /> Take back
                </Button>
              ) : (
                <Button onClick={() => setAction({ kind: "assign", unit: u })}>
                  <PackageCheck /> Assign
                </Button>
              )}
              <Button variant="outline" onClick={() => setAction({ kind: "retire", unit: u })}>
                <XCircle /> Retire
              </Button>
            </>
          )
        }
      />
      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Unit</CardTitle>
          </CardHeader>
          <CardContent>
            <dl className="grid grid-cols-2 gap-4">
              <Fact label="Id">
                <span className="font-mono text-xs">{u.id}</span>
              </Fact>
              <Fact label="Organization">
                {u.org_id ? (
                  <Link to={`/orgs/${u.org_id}`} className="text-primary hover:underline">
                    Open
                  </Link>
                ) : (
                  "In stock"
                )}
              </Fact>
              <Fact label="Registered">{formatDateTime(u.created_at)}</Fact>
              <Fact label="Registered by">{u.registered_by || "—"}</Fact>
              <Fact label="Last seen">{formatRelative(u.last_seen)}</Fact>
              <Fact label="Capabilities">{u.capabilities.join(", ") || "—"}</Fact>
            </dl>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle>Latest telemetry</CardTitle>
          </CardHeader>
          <CardContent>
            {Object.keys(t).length === 0 ? (
              <p className="text-sm text-muted-foreground">Nothing reported yet.</p>
            ) : (
              <dl className="grid grid-cols-2 gap-4">
                <Fact label="Uptime">{formatUptime(t.uptime_sec as number | undefined)}</Fact>
                <Fact label="Storage">
                  {formatStorage(t.storage_free_mb as number | undefined)}
                </Fact>
                <Fact label="Wi-Fi">{formatWifi(t.wifi_rssi as number | undefined)}</Fact>
                <Fact label="Address">{String(t.lan_ip ?? "—")}</Fact>
                <Fact label="Daemon">{String(t.daemon_version ?? "—")}</Fact>
              </dl>
            )}
          </CardContent>
        </Card>
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>Software updates</CardTitle>
          </CardHeader>
          <CardContent>
            <p className="text-sm text-muted-foreground">
              OS versions, rollouts and update history appear here once over-the-air updates ship.
            </p>
          </CardContent>
        </Card>
      </div>
      <ActionDialogs action={action} onClose={() => setAction(null)} />
    </>
  );
}
