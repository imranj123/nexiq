import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowRight, Building2, Loader2, LogOut } from "lucide-react";
import { useNavigate } from "react-router-dom";
import { client, unwrap } from "@/api/client";
import { ConnectedList, ConnectedRow } from "@/components/connected-list";
import { EmptyState } from "@/components/empty-state";
import { StatusBadge } from "@/components/status-badge";
import { Avatar, AvatarFallback, initials } from "@/components/ui/avatar";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { AuthLayout } from "@/features/auth/auth-layout";
import { withNext } from "@/lib/next";
import { ROLE_LABELS, type OrgRole } from "@/lib/permissions";
import { useMe, useSignOut } from "@/lib/session";

/**
 * app.<domain> after sign-in: pick the organization to open. With `next` (a
 * path in the organization's console), it opens there: a screen's claim
 * link arrives on app. and continues in the organization that adds it.
 */
export function OrgPicker({ next, title }: { next?: string; title?: string } = {}) {
  const { data: me } = useMe();
  const navigate = useNavigate();
  const signOut = useSignOut();
  const orgs = useQuery({
    queryKey: ["account", "orgs"],
    queryFn: () => unwrap(client.GET("/v1/account/orgs")),
  });
  const open = useMutation({
    mutationFn: (slug: string) =>
      unwrap(client.POST("/v1/account/handoff", { body: { org_slug: slug } })),
    onSuccess: ({ url }) => window.location.assign(next ? withNext(url, next) : url),
  });

  return (
    <AuthLayout
      title={title ?? "Choose an organization"}
      description={me?.email}
      footer={
        <Button
          variant="ghost"
          size="sm"
          onClick={() =>
            signOut.mutate(undefined, { onSettled: () => navigate("/login", { replace: true }) })
          }
        >
          <LogOut /> Sign out
        </Button>
      }
    >
      {orgs.isPending && (
        <div className="grid gap-2">
          <Skeleton className="h-14" />
          <Skeleton className="h-14" />
        </div>
      )}
      {orgs.data?.length === 0 && (
        <EmptyState
          icon={Building2}
          title="No organizations yet"
          description="This account doesn't belong to one. Ask an owner to invite you."
        />
      )}
      {orgs.data && orgs.data.length > 0 && (
        <ConnectedList aria-label="Your organizations">
          {orgs.data.map(({ org, role }) => (
            <ConnectedRow
              key={org.id}
              onClick={open.isPending ? undefined : () => open.mutate(org.slug)}
              leading={
                <Avatar className="size-9 rounded-xl">
                  <AvatarFallback className="rounded-xl">{initials(org.name)}</AvatarFallback>
                </Avatar>
              }
              title={org.name}
              description={`${org.slug} · ${ROLE_LABELS[role as OrgRole] ?? role}`}
              trailing={
                <>
                  {org.status === "suspended" && <StatusBadge status="suspended" />}
                  {open.isPending && open.variables === org.slug ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <ArrowRight className="size-4 text-muted-foreground" />
                  )}
                </>
              }
            />
          ))}
        </ConnectedList>
      )}
    </AuthLayout>
  );
}

/** app.<domain>/claim?c=…: the claim link in a screen's QR code. */
export function ClaimLinkPicker() {
  const token = new URLSearchParams(window.location.search).get("c") ?? "";
  return <OrgPicker title="Add the screen to…" next={`/claim?c=${encodeURIComponent(token)}`} />;
}
