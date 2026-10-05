import { CreditCard, LifeBuoy, ListVideo, Monitor, Plus, Upload, UserPlus } from "lucide-react";
import { useEffect, type ReactNode } from "react";
import { Link, useNavigate } from "react-router-dom";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { can } from "@/lib/permissions";
import { useMe } from "@/lib/session";
import { useWorkspaces } from "./queries";
import { useWorkspace } from "./workspace";

const ALL = "__all__";

/** Narrows the console to one workspace, or shows all of them. */
export function WorkspaceSwitcher() {
  const workspaces = useWorkspaces();
  const { workspaceId, setWorkspaceId } = useWorkspace();
  const list = workspaces.data ?? [];
  // A workspace that was deleted, or isn't this member's, is forgotten.
  useEffect(() => {
    if (workspaceId && workspaces.data && !workspaces.data.some((w) => w.id === workspaceId))
      setWorkspaceId(null);
  }, [workspaceId, workspaces.data, setWorkspaceId]);
  if (list.length === 0) return null;
  return (
    <div className="px-1 group-data-[state=collapsed]:hidden">
      <Select
        value={workspaceId ?? ALL}
        onValueChange={(v) => setWorkspaceId(v === ALL ? null : v)}
      >
        <SelectTrigger size="sm" className="w-full" aria-label="Workspace">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={ALL}>All workspaces</SelectItem>
          {list.map((w) => (
            <SelectItem key={w.id} value={w.id}>
              {w.name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

/** The sidebar's Quick create: the things people start most often. */
export function QuickCreate() {
  const { data: me } = useMe();
  const navigate = useNavigate();
  if (!can(me, "editor")) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          className="w-full group-data-[state=collapsed]:size-9 group-data-[state=collapsed]:p-0"
          aria-label="Quick create"
        >
          <Plus />
          <span className="group-data-[state=collapsed]:hidden">Quick create</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-56">
        <DropdownMenuItem onSelect={() => navigate("/playlists?new=1")}>
          <ListVideo /> Playlist
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => navigate("/content?add=1")}>
          <Upload /> Media
        </DropdownMenuItem>
        {can(me, "admin") && (
          <>
            <DropdownMenuItem onSelect={() => navigate("/?claim=1")}>
              <Monitor /> Screen
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => navigate("/team?invite=1")}>
              <UserPlus /> Invitation
            </DropdownMenuItem>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** Across the top while NEXIQ staff act in the organization. */
export function SupportBanner(): ReactNode {
  const { data: me } = useMe();
  if (!me?.support) return null;
  return (
    <div
      role="status"
      className="flex items-center justify-center gap-2 bg-warning px-4 py-2 text-center text-sm font-medium text-warning-foreground"
    >
      <LifeBuoy className="size-4 shrink-0" aria-hidden="true" />
      Support session: you are in {me.org?.name} as NEXIQ staff until{" "}
      {new Date(me.support.expires_at).toLocaleTimeString([], {
        hour: "2-digit",
        minute: "2-digit",
      })}
      . Everything you do is recorded.
    </div>
  );
}

const DAY = 24 * 60 * 60 * 1000;

/** What the billing banner says, if anything: dunning, or a trial about to end. */
function billingNotice(
  billing:
    { dunning: string; status: string; trial_ends_at?: string; locks_at?: string } | undefined,
  now = Date.now(),
): { tone: "warning" | "destructive"; text: string } | null {
  if (!billing) return null;
  const day = (iso?: string) =>
    iso ? new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" }) : "";
  switch (billing.dunning) {
    case "overdue":
      return {
        tone: "warning",
        text: `Payment is overdue. Editing pauses on ${day(billing.locks_at)}; screens keep playing.`,
      };
    case "locked":
      return {
        tone: "destructive",
        text: "Payment is late, so editing is paused. Screens keep playing.",
      };
    case "frozen":
      return {
        tone: "destructive",
        text: "Payment is late, so changes are paused. Screens keep playing.",
      };
  }
  if (billing.status === "pending") {
    return { tone: "warning", text: "Add a card to start your free trial and add screens." };
  }
  if (billing.status === "trialing" && billing.trial_ends_at) {
    const left = Math.ceil((new Date(billing.trial_ends_at).getTime() - now) / DAY);
    if (left <= 3)
      return {
        tone: "warning",
        text:
          left <= 0
            ? "The trial has ended."
            : `The trial ends in ${left} day${left === 1 ? "" : "s"}.`,
      };
  }
  return null;
}

/** Across the top while a card is needed, payment is late or the trial is ending. */
export function BillingBanner(): ReactNode {
  const { data: me } = useMe();
  const notice = billingNotice(me?.org?.billing);
  if (!notice || me?.support) return null;
  const tone =
    notice.tone === "destructive"
      ? "bg-destructive text-white"
      : "bg-warning text-warning-foreground";
  return (
    <div
      role="status"
      className={`flex flex-wrap items-center justify-center gap-2 px-4 py-2 text-center text-sm font-medium ${tone}`}
    >
      <CreditCard className="size-4 shrink-0" aria-hidden="true" />
      {notice.text}
      {can(me, "admin") ? (
        <Link to="/billing" className="underline underline-offset-2">
          Go to billing
        </Link>
      ) : (
        <span>Ask an owner to settle it.</span>
      )}
    </div>
  );
}
