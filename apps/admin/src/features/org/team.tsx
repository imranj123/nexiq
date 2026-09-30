import type { ColumnDef } from "@tanstack/react-table";
import { MailPlus, MoreHorizontal, RefreshCw, Trash2, UserCog, Users } from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";
import { client, unwrap } from "@/api/client";
import { AuditLog } from "@/components/audit-log";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { Forbidden } from "@/components/errors";
import { PageHeader } from "@/components/page-header";
import { StatusBadge } from "@/components/status-badge";
import { Avatar, AvatarFallback, initials } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { formatRelative } from "@/lib/format";
import { atLeast, can, ROLE_HINTS, ROLE_LABELS, type OrgRole } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useQueryFlag } from "@/lib/use-query-flag";
import { ok, useInvites, useMembers, useWorkspaces, useWrite, type Member } from "./queries";

const ROLES: OrgRole[] = ["owner", "admin", "publisher", "editor", "viewer"];

/** Role choices the signed-in member may grant: only owners make owners. */
function grantable(myRole: string | undefined): OrgRole[] {
  return ROLES.filter((r) => r !== "owner" || atLeast(myRole, "owner"));
}

function RolePicker({
  value,
  onChange,
  roles,
}: {
  value: OrgRole;
  onChange: (r: OrgRole) => void;
  roles: OrgRole[];
}) {
  return (
    <RadioGroup
      value={value}
      onValueChange={(v) => onChange(v as OrgRole)}
      aria-label="Role"
      className="gap-2"
    >
      {roles.map((r) => (
        <Label
          key={r}
          htmlFor={`role-${r}`}
          className="flex cursor-pointer items-start gap-3 rounded-xl border p-3 font-normal has-[[data-state=checked]]:border-primary"
        >
          <RadioGroupItem id={`role-${r}`} value={r} className="mt-0.5" />
          <span className="grid gap-0.5">
            <span className="font-medium">{ROLE_LABELS[r]}</span>
            <span className="text-sm text-muted-foreground">{ROLE_HINTS[r]}</span>
          </span>
        </Label>
      ))}
    </RadioGroup>
  );
}

function ScopePicker({ value, onChange }: { value: string[]; onChange: (ids: string[]) => void }) {
  const workspaces = useWorkspaces();
  const list = workspaces.data ?? [];
  if (!list.length) return null;
  return (
    <fieldset className="grid gap-2">
      <legend className="text-sm font-medium">Workspaces</legend>
      <p className="text-xs text-muted-foreground">None ticked: every workspace.</p>
      <ul className="grid max-h-36 gap-1 overflow-y-auto rounded-xl border p-2">
        {list.map((w) => (
          <li key={w.id}>
            <Label className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 font-normal hover:bg-muted">
              <Checkbox
                checked={value.includes(w.id)}
                onCheckedChange={(v) =>
                  onChange(v ? [...value, w.id] : value.filter((x) => x !== w.id))
                }
              />
              {w.name}
            </Label>
          </li>
        ))}
      </ul>
    </fieldset>
  );
}

function InviteDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
}) {
  const { data: me } = useMe();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<OrgRole>("editor");
  const [scope, setScope] = useState<string[]>([]);
  const invite = useWrite(
    () =>
      unwrap(
        client.POST("/v1/org/invites", {
          body: { email: email.trim(), role, workspace_ids: scope.length ? scope : undefined },
        }),
      ),
    [ok.invites],
    "Invitation sent",
  );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    invite.mutate(undefined, {
      onSuccess: () => {
        onOpenChange(false);
        setEmail("");
        setScope([]);
      },
    });
  };
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <form className="grid gap-4" onSubmit={submit}>
          <DialogHeader>
            <DialogTitle>Invite someone</DialogTitle>
            <DialogDescription>
              They get an email with a link that works for 7 days.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="invite-email">Email</Label>
            <Input
              id="invite-email"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              required
            />
          </div>
          <RolePicker value={role} onChange={setRole} roles={grantable(me?.role)} />
          <ScopePicker value={scope} onChange={setScope} />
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

function EditMemberDialog({ member, onClose }: { member: Member; onClose: () => void }) {
  const { data: me } = useMe();
  const [role, setRole] = useState<OrgRole>(member.role as OrgRole);
  const [scope, setScope] = useState<string[]>(member.workspace_ids ?? []);
  const save = useWrite(
    () =>
      unwrap(
        client.PATCH("/v1/org/members/{user_id}", {
          params: { path: { user_id: member.user_id } },
          body: { role, workspace_ids: scope },
        }),
      ),
    [ok.members],
    "Saved",
  );
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate(undefined, { onSuccess: onClose });
          }}
        >
          <DialogHeader>
            <DialogTitle>{member.name || member.email}</DialogTitle>
            <DialogDescription>{member.email}</DialogDescription>
          </DialogHeader>
          <RolePicker value={role} onChange={setRole} roles={grantable(me?.role)} />
          <ScopePicker value={scope} onChange={setScope} />
          <DialogFooter>
            <Button type="submit" disabled={save.isPending}>
              Save
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function TeamPage() {
  const { data: me } = useMe();
  const admin = can(me, "admin");
  const members = useMembers(admin);
  const invites = useInvites(admin);
  const [inviting, setInviting] = useQueryFlag("invite");
  const [editing, setEditing] = useState<Member | null>(null);
  const [removing, setRemoving] = useState<Member | null>(null);
  const remove = useWrite(
    (id: string) =>
      unwrap(client.DELETE("/v1/org/members/{user_id}", { params: { path: { user_id: id } } })),
    [ok.members],
    "Removed from the organization",
  );
  const revoke = useWrite(
    (id: string) => unwrap(client.DELETE("/v1/org/invites/{id}", { params: { path: { id } } })),
    [ok.invites],
    "Invitation withdrawn",
  );
  const resend = useWrite(
    (id: string) =>
      unwrap(client.POST("/v1/org/invites/{id}/resend", { params: { path: { id } } })),
    [ok.invites],
    "Sent again",
  );
  const owner = can(me, "owner");

  const columns = useMemo<ColumnDef<Member, unknown>[]>(
    () => [
      {
        accessorKey: "name",
        header: "Member",
        cell: ({ row }) => (
          <div className="flex items-center gap-3">
            <Avatar>
              <AvatarFallback>{initials(row.original.name || row.original.email)}</AvatarFallback>
            </Avatar>
            <div className="grid">
              <span className="font-medium">
                {row.original.name || "—"}{" "}
                {row.original.user_id === me?.id && <Badge variant="secondary">You</Badge>}
              </span>
              <span className="text-xs text-muted-foreground">{row.original.email}</span>
            </div>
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
        id: "scope",
        header: "Workspaces",
        accessorFn: (m) => (m.workspace_ids?.length ? m.workspace_ids.length : 0),
        cell: ({ row }) =>
          row.original.workspace_ids?.length ? (
            `${row.original.workspace_ids.length} chosen`
          ) : (
            <span className="text-muted-foreground">All</span>
          ),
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
      {
        id: "actions",
        header: "",
        enableSorting: false,
        cell: ({ row }) => {
          const m = row.original;
          const touchable = m.user_id !== me?.id && (m.role !== "owner" || owner);
          if (!touchable) return null;
          return (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon-sm" aria-label={`Actions for ${m.email}`}>
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onSelect={() => setEditing(m)}>
                  <UserCog /> Role and workspaces
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" onSelect={() => setRemoving(m)}>
                  <Trash2 /> Remove
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          );
        },
      },
    ],
    [me?.id, owner],
  );

  if (!admin) return <Forbidden message="Only admins and owners manage the team." />;
  const open = invites.data?.filter((i) => !i.expired) ?? [];
  return (
    <>
      <PageHeader
        title="Team"
        description="Who can work in this organization, and what they can do."
        actions={
          <Button onClick={() => setInviting(true)}>
            <MailPlus /> Invite
          </Button>
        }
      />
      <Tabs defaultValue="members">
        <TabsList>
          <TabsTrigger value="members">
            Members <Badge variant="secondary">{members.data?.length ?? 0}</Badge>
          </TabsTrigger>
          <TabsTrigger value="invites">
            Invitations <Badge variant="secondary">{open.length}</Badge>
          </TabsTrigger>
          <TabsTrigger value="audit">Audit trail</TabsTrigger>
        </TabsList>
        <TabsContent value="members">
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
                options: ROLES.map((r) => ({ value: r, label: ROLE_LABELS[r] })),
              },
            ]}
          />
        </TabsContent>
        <TabsContent value="invites">
          {open.length === 0 ? (
            <EmptyState
              icon={Users}
              title="No open invitations"
              action={
                <Button onClick={() => setInviting(true)}>
                  <MailPlus /> Invite
                </Button>
              }
            />
          ) : (
            <ul className="divide-y rounded-2xl border bg-card">
              {open.map((i) => (
                <li
                  key={i.id}
                  className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm"
                >
                  <div className="grid">
                    <span className="font-medium">{i.email}</span>
                    <span className="text-muted-foreground">
                      {ROLE_LABELS[i.role as OrgRole]} · sent {formatRelative(i.created_at)}
                    </span>
                  </div>
                  <div className="flex gap-2">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => resend.mutate(i.id)}
                      disabled={resend.isPending}
                    >
                      <RefreshCw /> Resend
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => revoke.mutate(i.id)}
                      disabled={revoke.isPending}
                    >
                      Withdraw
                    </Button>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </TabsContent>
        <TabsContent value="audit">
          <AuditLog
            queryKey={["org", "audit"]}
            fetchPage={(q, cursor) =>
              unwrap(
                client.GET("/v1/org/audit", {
                  params: {
                    query: { cursor, limit: 100, action: q.action, from: q.from, to: q.to },
                  },
                }),
              )
            }
            exportName="audit"
          />
        </TabsContent>
      </Tabs>
      <InviteDialog open={inviting} onOpenChange={setInviting} />
      {editing && <EditMemberDialog member={editing} onClose={() => setEditing(null)} />}
      <ConfirmDialog
        open={!!removing}
        onOpenChange={(o) => !o && setRemoving(null)}
        title={`Remove ${removing?.name || removing?.email}?`}
        description="They are signed out of this organization at once. Their account and other organizations are unaffected."
        confirmLabel="Remove"
        destructive
        pending={remove.isPending}
        onConfirm={() =>
          removing && remove.mutate(removing.user_id, { onSuccess: () => setRemoving(null) })
        }
      />
    </>
  );
}
