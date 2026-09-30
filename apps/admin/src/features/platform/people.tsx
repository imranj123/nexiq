import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { LifeBuoy, MailPlus, MoreHorizontal, UserCog } from "lucide-react";
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { client, unwrap, type Schemas } from "@/api/client";
import { AuditLog } from "@/components/audit-log";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Avatar, AvatarFallback, initials } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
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
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { formatDateTime, formatRelative } from "@/lib/format";
import { isPlatformAdmin } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import {
  fetchAuditPage,
  pk,
  useOrgs,
  useStaff,
  useStaffInvites,
  useSupportSessions,
} from "./queries";

type Staff = Schemas["StaffMember"];

const STAFF_ROLES = {
  platform_admin: {
    label: "Platform admin",
    hint: "Everything, including creating organizations and managing staff",
  },
  platform_support: { label: "Support", hint: "Reads everything; enters organizations read-only" },
} as const;

type StaffRole = keyof typeof STAFF_ROLES;

function InviteStaffDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const qc = useQueryClient();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<StaffRole>("platform_support");
  const invite = useMutation({
    mutationFn: () =>
      unwrap(client.POST("/v1/platform/staff/invites", { body: { email: email.trim(), role } })),
    meta: { success: "Invitation sent" },
    onSuccess: () => {
      setEmail("");
      onOpenChange(false);
      void qc.invalidateQueries({ queryKey: pk.staffInvites });
    },
  });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            invite.mutate();
          }}
        >
          <DialogHeader>
            <DialogTitle>Invite a staff member</DialogTitle>
            <DialogDescription>
              Staff accounts are separate from customer accounts, and always use two-step sign-in.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="staff-email">Email</Label>
            <Input
              id="staff-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
            />
          </div>
          <RadioGroup value={role} onValueChange={(v) => setRole(v as StaffRole)} aria-label="Role">
            {(Object.keys(STAFF_ROLES) as StaffRole[]).map((r) => (
              <Label
                key={r}
                htmlFor={`role-${r}`}
                className="flex cursor-pointer items-start gap-3 rounded-xl border p-3 font-normal has-[[data-state=checked]]:border-primary"
              >
                <RadioGroupItem id={`role-${r}`} value={r} className="mt-0.5" />
                <span className="grid gap-1">
                  <span className="font-medium">{STAFF_ROLES[r].label}</span>
                  <span className="text-sm text-muted-foreground">{STAFF_ROLES[r].hint}</span>
                </span>
              </Label>
            ))}
          </RadioGroup>
          <DialogFooter>
            <Button type="submit" disabled={invite.isPending}>
              <MailPlus /> Send invitation
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function StaffPage() {
  const { data: me } = useMe();
  const admin = isPlatformAdmin(me);
  const qc = useQueryClient();
  const staff = useStaff();
  const invites = useStaffInvites();
  const [inviting, setInviting] = useState(false);
  const [disabling, setDisabling] = useState<Staff | null>(null);

  const update = useMutation({
    mutationFn: (v: { id: string; role?: StaffRole; status?: "active" | "disabled" }) =>
      unwrap(
        client.PATCH("/v1/platform/staff/{id}", {
          params: { path: { id: v.id } },
          body: { role: v.role, status: v.status },
        }),
      ),
    meta: { success: "Saved" },
    onSuccess: () => {
      setDisabling(null);
      void qc.invalidateQueries({ queryKey: pk.staff });
    },
  });
  const revoke = useMutation({
    mutationFn: (id: string) =>
      unwrap(client.DELETE("/v1/platform/staff/invites/{id}", { params: { path: { id } } })),
    meta: { success: "Invitation withdrawn" },
    onSuccess: () => qc.invalidateQueries({ queryKey: pk.staffInvites }),
  });

  const columns = useMemo<ColumnDef<Staff, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Name",
        cell: ({ row }) => (
          <div className="flex items-center gap-3">
            <Avatar>
              <AvatarFallback>{initials(row.original.name || row.original.email)}</AvatarFallback>
            </Avatar>
            <div className="grid">
              <span className="font-medium">
                {row.original.name || "—"}{" "}
                {row.original.id === me?.id && <Badge variant="secondary">You</Badge>}
              </span>
              <span className="text-xs text-muted-foreground">{row.original.email}</span>
            </div>
          </div>
        ),
      },
      {
        accessorKey: "role",
        header: "Role",
        cell: ({ getValue }) => STAFF_ROLES[getValue<StaffRole>()]?.label ?? getValue<string>(),
      },
      {
        accessorKey: "mfa_enabled",
        header: "Two-step",
        cell: ({ getValue }) =>
          getValue<boolean>() ? (
            <Badge variant="success">On</Badge>
          ) : (
            <Badge variant="warning">Not set up</Badge>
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
      ...(admin
        ? [
            {
              id: "actions",
              header: "",
              enableSorting: false,
              cell: ({ row }) =>
                row.original.id !== me?.id && (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={`Actions for ${row.original.email}`}
                      >
                        <MoreHorizontal />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      {(Object.keys(STAFF_ROLES) as StaffRole[])
                        .filter((r) => r !== row.original.role)
                        .map((r) => (
                          <DropdownMenuItem
                            key={r}
                            onSelect={() => update.mutate({ id: row.original.id, role: r })}
                          >
                            <UserCog /> Make {STAFF_ROLES[r].label.toLowerCase()}
                          </DropdownMenuItem>
                        ))}
                      <DropdownMenuSeparator />
                      {row.original.status === "disabled" ? (
                        <DropdownMenuItem
                          onSelect={() => update.mutate({ id: row.original.id, status: "active" })}
                        >
                          Enable
                        </DropdownMenuItem>
                      ) : (
                        <DropdownMenuItem
                          variant="destructive"
                          onSelect={() => setDisabling(row.original)}
                        >
                          Disable
                        </DropdownMenuItem>
                      )}
                    </DropdownMenuContent>
                  </DropdownMenu>
                ),
            } as ColumnDef<Staff, unknown>,
          ]
        : []),
    ],
    [admin, me?.id, update],
  );

  const open = invites.data?.filter((i) => !i.expired) ?? [];
  return (
    <>
      <PageHeader
        title="Staff"
        description="NEXIQ people with access to the platform console."
        actions={
          admin && (
            <Button onClick={() => setInviting(true)}>
              <MailPlus /> Invite
            </Button>
          )
        }
      />
      <DataTable
        aria-label="Staff"
        columns={columns}
        data={staff.data}
        loading={staff.isPending}
        searchPlaceholder="Search staff"
      />
      {open.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle>Pending invitations</CardTitle>
            <CardDescription>They expire after 7 days.</CardDescription>
          </CardHeader>
          <CardContent>
            <ul className="divide-y">
              {open.map((i) => (
                <li key={i.id} className="flex items-center justify-between gap-3 py-2 text-sm">
                  <span>
                    <span className="font-medium">{i.email}</span>{" "}
                    <span className="text-muted-foreground">
                      · {STAFF_ROLES[i.platform_role as StaffRole]?.label} · expires{" "}
                      {formatRelative(i.expires_at).replace(" ago", "")}
                    </span>
                  </span>
                  {admin && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => revoke.mutate(i.id)}
                      disabled={revoke.isPending}
                    >
                      Withdraw
                    </Button>
                  )}
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
      )}
      <InviteStaffDialog open={inviting} onOpenChange={setInviting} />
      <ConfirmDialog
        open={!!disabling}
        onOpenChange={(o) => !o && setDisabling(null)}
        title={`Disable ${disabling?.email}?`}
        description="They are signed out everywhere and can't sign in until enabled again."
        confirmLabel="Disable"
        destructive
        pending={update.isPending}
        onConfirm={() => disabling && update.mutate({ id: disabling.id, status: "disabled" })}
      />
    </>
  );
}

export function AuditPage() {
  const orgs = useOrgs();
  const [orgId, setOrgId] = useState("");
  return (
    <>
      <PageHeader
        title="Audit"
        description="Everything anyone did, on the platform and in every organization."
      />
      <div className="flex flex-wrap items-center gap-2">
        <Label htmlFor="audit-org" className="text-sm text-muted-foreground">
          Organization
        </Label>
        <select
          id="audit-org"
          value={orgId}
          onChange={(e) => setOrgId(e.target.value)}
          className="h-9 rounded-lg border border-input bg-transparent px-3 text-sm dark:bg-input/20"
        >
          <option value="">All</option>
          {orgs.data?.map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
      </div>
      <AuditLog
        queryKey={["platform", "audit", "all", orgId]}
        fetchPage={(q, cursor) => fetchAuditPage({ ...q, org_id: orgId || undefined }, cursor)}
        showOrg={!orgId}
      />
    </>
  );
}

export function SupportPage() {
  const qc = useQueryClient();
  const [active, setActive] = useState(true);
  const sessions = useSupportSessions(active);
  const orgs = useOrgs();
  const orgName = useMemo(() => new Map(orgs.data?.map((o) => [o.id, o.name])), [orgs.data]);
  const end = useMutation({
    mutationFn: (id: string) =>
      unwrap(client.POST("/v1/platform/support-sessions/{id}/end", { params: { path: { id } } })),
    meta: { success: "Support session ended" },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["platform", "support"] }),
  });
  const columns = useMemo<ColumnDef<Schemas["SupportSessionView"], unknown>[]>(
    () => [
      {
        id: "org",
        header: "Organization",
        accessorFn: (s) => orgName.get(s.org_id) ?? s.org_id,
        cell: ({ row, getValue }) => (
          <Link to={`/orgs/${row.original.org_id}`} className="font-medium hover:underline">
            {getValue<string>()}
          </Link>
        ),
      },
      { accessorKey: "staff_email", header: "Staff" },
      {
        accessorKey: "reason",
        header: "Reason",
        cell: ({ getValue }) => (
          <span className="block max-w-72 truncate">{getValue<string>()}</span>
        ),
      },
      {
        accessorKey: "access",
        header: "Access",
        cell: ({ getValue }) => (
          <Badge variant="secondary" className="capitalize">
            {getValue<string>()}
          </Badge>
        ),
      },
      {
        accessorKey: "started_at",
        header: "Started",
        cell: ({ getValue }) => formatDateTime(getValue<string>()),
      },
      {
        id: "state",
        header: "State",
        accessorFn: (s) => (s.active ? "active" : s.ended_at ? "ended" : "expired"),
        cell: ({ row }) =>
          row.original.active ? (
            <Badge variant="warning">
              Until {new Date(row.original.expires_at).toLocaleTimeString()}
            </Badge>
          ) : (
            <span className="text-muted-foreground">
              {row.original.ended_at ? `Ended ${formatRelative(row.original.ended_at)}` : "Expired"}
            </span>
          ),
      },
      {
        id: "actions",
        header: "",
        enableSorting: false,
        cell: ({ row }) =>
          row.original.active && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => end.mutate(row.original.id)}
              disabled={end.isPending}
            >
              End now
            </Button>
          ),
      },
    ],
    [orgName, end],
  );
  return (
    <>
      <PageHeader
        title="Support sessions"
        description="Every time staff entered an organization, and why."
      />
      <DataTable
        aria-label="Support sessions"
        columns={columns}
        data={sessions.data}
        loading={sessions.isPending}
        searchPlaceholder="Search"
        exportName="support-sessions"
        toolbar={
          <ToggleGroup
            type="single"
            value={active ? "active" : "all"}
            onValueChange={(v) => v && setActive(v === "active")}
            aria-label="Which sessions"
          >
            <ToggleGroupItem value="active">Active</ToggleGroupItem>
            <ToggleGroupItem value="all">All</ToggleGroupItem>
          </ToggleGroup>
        }
        empty={
          <EmptyState
            icon={LifeBuoy}
            title={active ? "Nobody is in a customer's console" : "No support sessions yet"}
            description="Start one from an organization's page."
          />
        }
      />
    </>
  );
}
