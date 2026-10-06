import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import {
  Ban,
  ExternalLink,
  LifeBuoy,
  Link2,
  MoreHorizontal,
  Pencil,
  RotateCcw,
  ShieldCheck,
  Trash2,
} from "lucide-react";
import { useMemo, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { ApiError, client, unwrap, type Schemas } from "@/api/client";
import { AuditLog } from "@/components/audit-log";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { NotFound } from "@/components/errors";
import { PageHeader } from "@/components/page-header";
import { StatCard, StatGroup } from "@/components/stat-card";
import { OnlineBadge, StatusBadge } from "@/components/status-badge";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { toast } from "@/components/ui/toast";
import { formatDate, formatDateTime, formatRelative, formatShare } from "@/lib/format";
import { isPlatformAdmin, ROLE_LABELS, type OrgRole } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { OrgBilling } from "./billing";
import { SlugField, useSlugCheck } from "./orgs";
import {
  fetchAuditPage,
  pk,
  useInventory,
  useOrg,
  useOrgMembers,
  useOrgWorkspaces,
  usePlanOptions,
  useSupportSessions,
} from "./queries";

type PlatformOrg = Schemas["PlatformOrg"];
type Dialogs =
  "rename" | "slug" | "suspend" | "reactivate" | "delete" | "restore" | "support" | null;

const DAY = 24 * 60 * 60 * 1000;

/** Whole days left of the 30-day grace period after deletedAt. */
function daysUntilPurge(deletedAt: string): number {
  return Math.max(0, Math.ceil((new Date(deletedAt).getTime() + 30 * DAY - Date.now()) / DAY));
}

function useOrgMutation<V>(
  id: string,
  fn: (v: V) => Promise<unknown>,
  success: string,
  done?: () => void,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    meta: { success },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.org(id) });
      void qc.invalidateQueries({ queryKey: pk.orgsAll });
      done?.();
    },
  });
}

export function SupportDialog({
  org,
  open,
  onOpenChange,
}: {
  org: { id: string; name: string };
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const qc = useQueryClient();
  const [reason, setReason] = useState("");
  const [minutes, setMinutes] = useState("30");
  const start = useMutation({
    mutationFn: () =>
      unwrap(
        client.POST("/v1/platform/orgs/{id}/support-sessions", {
          params: { path: { id: org.id } },
          body: { reason: reason.trim(), minutes: Number(minutes) },
        }),
      ),
    onSuccess: ({ url }) => {
      onOpenChange(false);
      setReason("");
      void qc.invalidateQueries({ queryKey: ["platform", "support"] });
      window.open(url, "_blank", "noopener");
    },
  });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            start.mutate();
          }}
        >
          <DialogHeader>
            <DialogTitle>Enter {org.name}</DialogTitle>
            <DialogDescription>
              A time-boxed support session opens their console in a new tab. Everything you do is
              recorded, and their owners can see it in their audit trail.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="support-reason">Reason</Label>
            <Textarea
              id="support-reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              placeholder="Ticket number and what you're looking into"
              minLength={3}
              maxLength={500}
              required
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="support-minutes">For</Label>
            <Select value={minutes} onValueChange={setMinutes}>
              <SelectTrigger id="support-minutes" className="w-40">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="15">15 minutes</SelectItem>
                <SelectItem value="30">30 minutes</SelectItem>
                <SelectItem value="60">60 minutes</SelectItem>
              </SelectContent>
            </Select>
          </div>
          <DialogFooter>
            <Button type="submit" disabled={start.isPending || reason.trim().length < 3}>
              <LifeBuoy /> Start support session
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// Labs features: built in the open, off on every plan, turned on per
// organization for pilots.
const LABS = [
  {
    id: "walls",
    label: "Video walls",
    hint: "Several screens showing one picture. Setup only until frame-synchronised playback ships.",
  },
  { id: "mesh", label: "Mesh", hint: "On-site servers that relay content to venues." },
];

function LabsCard({ org, admin }: { org: PlatformOrg; admin: boolean }) {
  const qc = useQueryClient();
  const setFeatures = useMutation({
    mutationFn: (features: string[]) =>
      unwrap(
        client.PATCH("/v1/platform/orgs/{id}", {
          params: { path: { id: org.id } },
          body: { features },
        }),
      ),
    meta: { success: "Saved" },
    onSuccess: () => qc.invalidateQueries({ queryKey: pk.org(org.id) }),
  });
  const toggle = (id: string, on: boolean) =>
    setFeatures.mutate(on ? [...org.features, id] : org.features.filter((f) => f !== id));
  return (
    <Card>
      <CardHeader>
        <CardTitle>Labs features</CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4 text-sm">
        {LABS.map((f) => {
          const fromPlan = org.features_in_effect.includes(f.id) && !org.features.includes(f.id);
          return (
            <div key={f.id} className="flex items-center justify-between gap-4">
              <div>
                <Label htmlFor={`labs-${f.id}`} className="font-medium">
                  {f.label}
                </Label>
                <div className="text-muted-foreground">
                  {fromPlan ? "Included in its plan." : f.hint}
                </div>
              </div>
              <Switch
                id={`labs-${f.id}`}
                checked={org.features_in_effect.includes(f.id)}
                disabled={!admin || fromPlan || setFeatures.isPending}
                onCheckedChange={(v) => toggle(f.id, v)}
              />
            </div>
          );
        })}
      </CardContent>
    </Card>
  );
}

function Overview({ org }: { org: PlatformOrg }) {
  const usage = org.usage;
  const planOptions = usePlanOptions(org.plan);
  const sessions = useSupportSessions(false, org.id);
  const admin = isPlatformAdmin(useMe().data);
  const qc = useQueryClient();
  const setMFA = useMutation({
    mutationFn: (v: boolean) =>
      unwrap(
        client.PATCH("/v1/platform/orgs/{id}", {
          params: { path: { id: org.id } },
          body: { mfa_required: v },
        }),
      ),
    meta: { success: "Saved" },
    onSuccess: () => qc.invalidateQueries({ queryKey: pk.org(org.id) }),
  });
  const setPlan = useMutation({
    mutationFn: (plan: string) =>
      unwrap(
        client.PATCH("/v1/platform/orgs/{id}", {
          params: { path: { id: org.id } },
          body: { plan },
        }),
      ),
    meta: { success: "Plan changed" },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: pk.org(org.id) });
      void qc.invalidateQueries({ queryKey: pk.orgBilling(org.id) });
    },
  });
  return (
    <div className="grid gap-6">
      <StatGroup className="sm:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Members" value={usage?.members ?? "—"} />
        <StatCard label="Workspaces" value={usage?.workspaces ?? "—"} />
        <StatCard label="Screens" value={usage?.devices ?? "—"} />
        <StatCard
          label="Online"
          value={usage ? formatShare(usage.online_devices, usage.devices) : "—"}
          hint={usage && `${usage.online_devices} of ${usage.devices}`}
        />
      </StatGroup>
      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>Settings</CardTitle>
          </CardHeader>
          <CardContent className="grid gap-4 text-sm">
            <div className="flex items-center justify-between gap-4">
              <div>
                <div className="font-medium">Plan</div>
                <div className="text-muted-foreground">
                  Gives its limits; details on the Billing tab.
                </div>
              </div>
              <Select
                value={org.plan}
                onValueChange={(v) => setPlan.mutate(v)}
                disabled={!admin || setPlan.isPending}
              >
                <SelectTrigger className="w-44" aria-label="Plan">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {[
                    ...planOptions,
                    ...(planOptions.some((p) => p.value === org.plan)
                      ? []
                      : [{ value: org.plan, label: org.plan }]),
                  ].map((p) => (
                    <SelectItem key={p.value} value={p.value}>
                      {p.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="flex items-center justify-between gap-4">
              <div>
                <Label htmlFor="org-mfa" className="font-medium">
                  Require two-step sign-in
                </Label>
                <div className="text-muted-foreground">For every member, not only owners.</div>
              </div>
              <Switch
                id="org-mfa"
                checked={org.mfa_required}
                disabled={!admin || setMFA.isPending}
                onCheckedChange={(v) => setMFA.mutate(v)}
              />
            </div>
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 border-t pt-4">
              <dt className="text-muted-foreground">Id</dt>
              <dd className="font-mono text-xs">{org.id}</dd>
              <dt className="text-muted-foreground">Created</dt>
              <dd>{formatDateTime(org.created_at)}</dd>
            </dl>
          </CardContent>
        </Card>
        <LabsCard org={org} admin={admin} />
        <Card>
          <CardHeader>
            <CardTitle>Support sessions</CardTitle>
          </CardHeader>
          <CardContent>
            {sessions.isPending ? (
              <Skeleton className="h-24" />
            ) : !sessions.data?.length ? (
              <p className="text-sm text-muted-foreground">
                No staff member has entered this organization.
              </p>
            ) : (
              <ul className="space-y-3 text-sm">
                {sessions.data.slice(0, 6).map((s) => (
                  <li key={s.id} className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <div className="truncate font-medium">{s.staff_email}</div>
                      <div className="truncate text-muted-foreground">{s.reason}</div>
                    </div>
                    <div className="shrink-0 text-right text-xs text-muted-foreground">
                      {s.active ? (
                        <Badge variant="warning">Active</Badge>
                      ) : (
                        formatRelative(s.started_at)
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

function Members({ orgId }: { orgId: string }) {
  const members = useOrgMembers(orgId);
  const columns = useMemo<ColumnDef<Schemas["Member"], unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ row }) => (
          <div className="grid">
            <span className="font-medium">{row.original.name || "—"}</span>
            <span className="text-xs text-muted-foreground">{row.original.email}</span>
          </div>
        ),
      },
      { accessorKey: "email", header: "Email" },
      {
        accessorKey: "role",
        header: "Role",
        filterFn: "equalsString",
        cell: ({ getValue }) => ROLE_LABELS[getValue<OrgRole>()] ?? getValue<string>(),
      },
      {
        accessorKey: "mfa_enabled",
        header: "Two-step",
        cell: ({ getValue }) =>
          getValue<boolean>() ? (
            <Badge variant="success">On</Badge>
          ) : (
            <Badge variant="secondary">Off</Badge>
          ),
      },
      {
        accessorKey: "status",
        header: "Status",
        cell: ({ getValue }) => <StatusBadge status={getValue<string>()} />,
      },
      {
        accessorKey: "last_login_at",
        header: "Last sign-in",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground">{formatRelative(getValue<string>())}</span>
        ),
      },
    ],
    [],
  );
  return (
    <DataTable
      aria-label="Members"
      columns={columns}
      data={members.data}
      loading={members.isPending}
      searchPlaceholder="Search members"
      exportName="members"
      initialVisibility={{ email: false }}
      facets={[
        {
          column: "role",
          label: "Roles",
          options: Object.entries(ROLE_LABELS).map(([value, label]) => ({ value, label })),
        },
      ]}
    />
  );
}

function Screens({ orgId }: { orgId: string }) {
  const units = useInventory({ org_id: orgId });
  const navigate = useNavigate();
  const columns = useMemo<ColumnDef<Schemas["InventoryDevice"], unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ row }) => (
          <span className="font-medium">{row.original.name || row.original.id}</span>
        ),
      },
      {
        accessorKey: "serial",
        header: "Serial",
        cell: ({ getValue }) => (
          <span className="font-mono text-xs">{getValue<string>() || "—"}</span>
        ),
      },
      { accessorKey: "model", header: "Model" },
      {
        accessorKey: "status",
        header: "Status",
        cell: ({ getValue }) => <StatusBadge status={getValue<string>()} />,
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
    ],
    [],
  );
  return (
    <DataTable
      aria-label="Screens"
      columns={columns}
      data={units.data}
      loading={units.isPending}
      searchPlaceholder="Search screens"
      exportName="screens"
      onRowClick={(u) => navigate(`/inventory/${u.id}`)}
    />
  );
}

function Workspaces({ orgId }: { orgId: string }) {
  const ws = useOrgWorkspaces(orgId);
  if (ws.isPending) return <Skeleton className="h-32" />;
  if (!ws.data?.length)
    return (
      <EmptyState
        title="No workspaces"
        description="Members create workspaces from their console."
      />
    );
  return (
    <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      {ws.data.map((w) => (
        <li key={w.id}>
          <Card className="gap-1 px-5 py-4">
            <div className="font-medium">{w.name}</div>
            <div className="text-xs text-muted-foreground">Created {formatDate(w.created_at)}</div>
          </Card>
        </li>
      ))}
    </ul>
  );
}

export function OrgDetailPage() {
  const { id = "" } = useParams();
  const navigate = useNavigate();
  const org = useOrg(id);
  const admin = isPlatformAdmin(useMe().data);
  const [dialog, setDialog] = useState<Dialogs>(null);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [reason, setReason] = useState("");
  const close = () => setDialog(null);
  const slugCheck = useSlugCheck(slug);

  const rename = useOrgMutation(
    id,
    () =>
      unwrap(
        client.PATCH("/v1/platform/orgs/{id}", {
          params: { path: { id } },
          body: { name: name.trim() },
        }),
      ),
    "Renamed",
    close,
  );
  const changeSlug = useOrgMutation(
    id,
    () =>
      unwrap(
        client.POST("/v1/platform/orgs/{id}/slug", { params: { path: { id } }, body: { slug } }),
      ),
    "Address changed; the old one redirects",
    close,
  );
  const suspend = useOrgMutation(
    id,
    () =>
      unwrap(
        client.POST("/v1/platform/orgs/{id}/suspend", {
          params: { path: { id } },
          body: { reason: reason.trim() },
        }),
      ),
    "Suspended",
    close,
  );
  const reactivate = useOrgMutation(
    id,
    () => unwrap(client.POST("/v1/platform/orgs/{id}/reactivate", { params: { path: { id } } })),
    "Reactivated",
    close,
  );
  const restore = useOrgMutation(
    id,
    () => unwrap(client.POST("/v1/platform/orgs/{id}/restore", { params: { path: { id } } })),
    "Restored",
    close,
  );
  const remove = useOrgMutation(
    id,
    () => unwrap(client.DELETE("/v1/platform/orgs/{id}", { params: { path: { id } } })),
    "Deleted; it can be restored for 30 days",
    () => {
      close();
      navigate("/orgs");
    },
  );

  if (org.isPending) {
    return (
      <div className="space-y-4">
        <Skeleton className="h-10 w-64" />
        <Skeleton className="h-64" />
      </div>
    );
  }
  if (org.error instanceof ApiError && org.error.status === 404) return <NotFound />;
  if (!org.data) return null;
  const o = org.data;
  const deleted = !!o.deleted_at;
  const purgeIn = deleted ? daysUntilPurge(o.deleted_at!) : 0;

  return (
    <>
      <PageHeader
        title={
          <span className="flex flex-wrap items-center gap-3">
            {o.name}
            <StatusBadge status={deleted ? "deleted" : o.status} />
          </span>
        }
        description={
          <span className="flex flex-wrap items-center gap-3">
            <span className="font-mono">{o.slug}</span>
            {o.url && !deleted && (
              <a
                href={o.url}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 text-primary hover:underline"
              >
                Open console <ExternalLink className="size-3" />
              </a>
            )}
            <span>Created {formatDate(o.created_at)}</span>
          </span>
        }
        actions={
          <>
            {!deleted && o.status === "active" && (
              <Button variant="outline" onClick={() => setDialog("support")}>
                <LifeBuoy /> Support session
              </Button>
            )}
            {admin && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline" size="icon" aria-label="More actions">
                    <MoreHorizontal />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  {deleted ? (
                    <DropdownMenuItem onSelect={() => setDialog("restore")}>
                      <RotateCcw /> Restore
                    </DropdownMenuItem>
                  ) : (
                    <>
                      <DropdownMenuItem
                        onSelect={() => {
                          setName(o.name);
                          setDialog("rename");
                        }}
                      >
                        <Pencil /> Rename
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        onSelect={() => {
                          setSlug(o.slug);
                          setDialog("slug");
                        }}
                      >
                        <Link2 /> Change address
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      {o.status === "suspended" ? (
                        <DropdownMenuItem onSelect={() => setDialog("reactivate")}>
                          <ShieldCheck /> Reactivate
                        </DropdownMenuItem>
                      ) : (
                        <DropdownMenuItem
                          onSelect={() => {
                            setReason("");
                            setDialog("suspend");
                          }}
                        >
                          <Ban /> Suspend
                        </DropdownMenuItem>
                      )}
                      <DropdownMenuItem variant="destructive" onSelect={() => setDialog("delete")}>
                        <Trash2 /> Delete
                      </DropdownMenuItem>
                    </>
                  )}
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </>
        }
      />

      {deleted && (
        <Alert variant="destructive">
          <Trash2 />
          <AlertTitle>Deleted</AlertTitle>
          <AlertDescription>
            Deleted on {formatDateTime(o.deleted_at)}. It is purged for good in {purgeIn}{" "}
            {purgeIn === 1 ? "day" : "days"} unless restored.
          </AlertDescription>
        </Alert>
      )}
      {!deleted && o.status === "suspended" && (
        <Alert variant="warning">
          <Ban />
          <AlertTitle>Suspended</AlertTitle>
          <AlertDescription>
            {o.suspension_reason || "No reason recorded."} Members can't sign in; screens keep
            playing.
          </AlertDescription>
        </Alert>
      )}

      <Tabs defaultValue="overview">
        <TabsList>
          <TabsTrigger value="overview">Overview</TabsTrigger>
          <TabsTrigger value="members">Members</TabsTrigger>
          <TabsTrigger value="screens">Screens</TabsTrigger>
          <TabsTrigger value="workspaces">Workspaces</TabsTrigger>
          <TabsTrigger value="audit">Audit</TabsTrigger>
          <TabsTrigger value="billing">Billing</TabsTrigger>
        </TabsList>
        <TabsContent value="overview">
          <Overview org={o} />
        </TabsContent>
        <TabsContent value="members">
          <Members orgId={o.id} />
        </TabsContent>
        <TabsContent value="screens">
          <Screens orgId={o.id} />
        </TabsContent>
        <TabsContent value="workspaces">
          <Workspaces orgId={o.id} />
        </TabsContent>
        <TabsContent value="audit">
          <AuditLog
            queryKey={["platform", "audit", "org", o.id]}
            fetchPage={(q, cursor) => fetchAuditPage({ ...q, org_id: o.id }, cursor)}
            exportName={`audit-${o.slug}`}
          />
        </TabsContent>
        <TabsContent value="billing">
          <OrgBilling orgId={o.id} />
        </TabsContent>
      </Tabs>

      <Dialog open={dialog === "rename"} onOpenChange={(v) => !v && close()}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              rename.mutate(undefined);
            }}
          >
            <DialogHeader>
              <DialogTitle>Rename organization</DialogTitle>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="rename-org">Name</Label>
              <Input
                id="rename-org"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={120}
                required
              />
            </div>
            <DialogFooter>
              <Button type="submit" disabled={rename.isPending || !name.trim()}>
                Save
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <Dialog open={dialog === "slug"} onOpenChange={(v) => !v && close()}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              changeSlug.mutate(undefined);
            }}
          >
            <DialogHeader>
              <DialogTitle>Change address</DialogTitle>
              <DialogDescription>
                Members are signed out and use the new address from now on. The old one redirects,
                and is never given to anyone else.
              </DialogDescription>
            </DialogHeader>
            <SlugField id="new-slug" value={slug} onChange={setSlug} />
            <DialogFooter>
              <Button
                type="submit"
                disabled={
                  changeSlug.isPending || slug === o.slug || slugCheck.data?.available !== true
                }
              >
                Change address
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>

      <ConfirmDialog
        open={dialog === "suspend"}
        onOpenChange={(v) => !v && close()}
        title={`Suspend ${o.name}?`}
        description="Members can't sign in or act until it is reactivated. Screens keep playing what they have."
        confirmLabel="Suspend"
        destructive
        pending={suspend.isPending}
        onConfirm={() => (reason.trim() ? suspend.mutate(undefined) : toast.error("Give a reason"))}
      >
        <div className="grid gap-2">
          <Label htmlFor="suspend-reason">Reason (shown to members)</Label>
          <Textarea
            id="suspend-reason"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            maxLength={500}
          />
        </div>
      </ConfirmDialog>
      <ConfirmDialog
        open={dialog === "reactivate"}
        onOpenChange={(v) => !v && close()}
        title={`Reactivate ${o.name}?`}
        description="Members can sign in and act again."
        confirmLabel="Reactivate"
        pending={reactivate.isPending}
        onConfirm={() => reactivate.mutate(undefined)}
      />
      <ConfirmDialog
        open={dialog === "delete"}
        onOpenChange={(v) => !v && close()}
        title={`Delete ${o.name}?`}
        description="Everyone is signed out at once. It can be restored for 30 days, then it and all its content are purged."
        confirmLabel="Delete organization"
        destructive
        confirmText={o.slug}
        pending={remove.isPending}
        onConfirm={() => remove.mutate(undefined)}
      />
      <ConfirmDialog
        open={dialog === "restore"}
        onOpenChange={(v) => !v && close()}
        title={`Restore ${o.name}?`}
        description="It comes back as it was, at the same address."
        confirmLabel="Restore"
        pending={restore.isPending}
        onConfirm={() => restore.mutate(undefined)}
      />
      <SupportDialog org={o} open={dialog === "support"} onOpenChange={(v) => !v && close()} />
    </>
  );
}
