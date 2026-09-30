import { Palette, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router-dom";
import { client, unwrap, type Schemas } from "@/api/client";
import { ConfirmDialog } from "@/components/confirm-dialog";
import { EmptyState } from "@/components/empty-state";
import { PageHeader } from "@/components/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { formatDate } from "@/lib/format";
import { can } from "@/lib/permissions";
import { meKey, useMe } from "@/lib/session";
import { ok, useOrgSelf, useWorkspaces, useWrite } from "./queries";
import { UpdatesCard } from "./updates";

function OrgCard() {
  const { data: me } = useMe();
  const owner = can(me, "owner");
  const org = useOrgSelf();
  const [name, setName] = useState<string>();
  const save = useWrite(
    (body: Schemas["OrgSettings"]) => unwrap(client.PATCH("/v1/org", { body })),
    [ok.org, meKey],
    "Saved",
  );
  if (org.isPending) return <Skeleton className="h-48" />;
  const o = org.data;
  if (!o) return null;
  const value = name ?? o.name;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Organization</CardTitle>
        <CardDescription>
          {owner ? "Owners change these settings." : "Only owners change these settings."}
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-6">
        <form
          className="grid gap-2 sm:max-w-md"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate({ name: value.trim() });
          }}
        >
          <Label htmlFor="org-name">Name</Label>
          <div className="flex gap-2">
            <Input
              id="org-name"
              value={value}
              onChange={(e) => setName(e.target.value)}
              disabled={!owner}
              maxLength={120}
              required
            />
            {owner && (
              <Button type="submit" disabled={save.isPending || !value.trim() || value === o.name}>
                Save
              </Button>
            )}
          </div>
          <p className="text-xs text-muted-foreground">
            Its address is <span className="font-mono">{o.slug}</span>. NEXIQ support can change it
            on request.
          </p>
        </form>
        <div className="flex items-start justify-between gap-4 rounded-xl border p-4">
          <div>
            <Label htmlFor="org-mfa" className="font-medium">
              Require two-step sign-in for everyone
            </Label>
            <p className="text-sm text-muted-foreground">
              Owners always need it. With this on, members without it set it up at their next
              sign-in.
            </p>
          </div>
          <Switch
            id="org-mfa"
            checked={o.mfa_required}
            disabled={!owner || save.isPending}
            onCheckedChange={(v) => save.mutate({ mfa_required: v })}
          />
        </div>
      </CardContent>
    </Card>
  );
}

function WorkspacesCard() {
  const { data: me } = useMe();
  const admin = can(me, "admin");
  const workspaces = useWorkspaces();
  const [editing, setEditing] = useState<{ id?: string; name: string } | null>(null);
  const [deleting, setDeleting] = useState<Schemas["Workspace"] | null>(null);
  const save = useWrite(
    (v: { id?: string; name: string }) =>
      v.id
        ? unwrap(
            client.PATCH("/v1/workspaces/{id}", {
              params: { path: { id: v.id } },
              body: { name: v.name },
            }),
          )
        : unwrap(client.POST("/v1/workspaces", { body: { name: v.name } })),
    [ok.workspaces, meKey],
    "Saved",
  );
  const remove = useWrite(
    (id: string) => unwrap(client.DELETE("/v1/workspaces/{id}", { params: { path: { id } } })),
    [ok.workspaces, meKey],
    "Workspace deleted",
  );
  return (
    <Card>
      <CardHeader className="flex flex-row items-start justify-between gap-4">
        <div className="grid gap-1">
          <CardTitle>Workspaces</CardTitle>
          <CardDescription>
            Group screens by venue or brand; members can be limited to some of them.
          </CardDescription>
        </div>
        {admin && (
          <Button variant="outline" onClick={() => setEditing({ name: "" })}>
            <Plus /> New workspace
          </Button>
        )}
      </CardHeader>
      <CardContent>
        {workspaces.isPending ? (
          <Skeleton className="h-24" />
        ) : !workspaces.data?.length ? (
          <EmptyState
            title="No workspaces"
            description="Everything is in one place until you add some."
          />
        ) : (
          <ul className="divide-y rounded-2xl border">
            {workspaces.data.map((w) => (
              <li key={w.id} className="flex items-center gap-3 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <div className="truncate font-medium">{w.name}</div>
                  <div className="text-xs text-muted-foreground">
                    Created {formatDate(w.created_at)}
                  </div>
                </div>
                {admin && (
                  <>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Rename ${w.name}`}
                      onClick={() => setEditing({ id: w.id, name: w.name })}
                    >
                      <Pencil />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Delete ${w.name}`}
                      onClick={() => setDeleting(w)}
                    >
                      <Trash2 />
                    </Button>
                  </>
                )}
              </li>
            ))}
          </ul>
        )}
      </CardContent>
      <Dialog open={!!editing} onOpenChange={(o) => !o && setEditing(null)}>
        <DialogContent>
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (editing)
                save.mutate(
                  { id: editing.id, name: editing.name.trim() },
                  { onSuccess: () => setEditing(null) },
                );
            }}
          >
            <DialogHeader>
              <DialogTitle>{editing?.id ? "Rename workspace" : "New workspace"}</DialogTitle>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="ws-name">Name</Label>
              <Input
                id="ws-name"
                value={editing?.name ?? ""}
                onChange={(e) => setEditing((cur) => cur && { ...cur, name: e.target.value })}
                maxLength={120}
                required
              />
            </div>
            <DialogFooter>
              <Button type="submit" disabled={save.isPending || !editing?.name.trim()}>
                Save
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={!!deleting}
        onOpenChange={(o) => !o && setDeleting(null)}
        title={`Delete ${deleting?.name}?`}
        description="Only an empty workspace can be deleted: move its screens elsewhere first. Members limited to it keep their other workspaces."
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={() =>
          deleting && remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })
        }
      />
    </Card>
  );
}

export function SettingsPage() {
  return (
    <>
      <PageHeader
        title="Settings"
        description={
          <>
            The organization. Your own account is under{" "}
            <Link to="/security" className="text-primary underline underline-offset-4">
              Security
            </Link>
            .
          </>
        }
      />
      <div className="grid gap-6">
        <OrgCard />
        <UpdatesCard />
        <WorkspacesCard />
        <Card>
          <CardHeader>
            <CardTitle>Branding</CardTitle>
          </CardHeader>
          <CardContent>
            <EmptyState
              icon={Palette}
              title="Logos and colours are coming"
              description="Your logo on the pairing screen and in the console arrives with media uploads."
            />
          </CardContent>
        </Card>
      </div>
    </>
  );
}
