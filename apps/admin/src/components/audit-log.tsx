import { useInfiniteQuery } from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { ScrollText } from "lucide-react";
import { useMemo, useState } from "react";
import type { Schemas } from "@/api/client";
import { DataTable } from "@/components/data-table";
import { EmptyState } from "@/components/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { formatDateTime } from "@/lib/format";

type AuditEvent = Schemas["AuditEvent"];

export interface AuditQuery {
  action?: string;
  from?: string;
  to?: string;
}

const ACTIONS = [
  { value: "auth.", label: "Sign-in and security" },
  { value: "member.", label: "Members" },
  { value: "invite.", label: "Invitations" },
  { value: "org.", label: "Organization" },
  { value: "workspace.", label: "Workspaces" },
  { value: "support.", label: "Support sessions" },
  { value: "device.", label: "Screens" },
  { value: "inventory.", label: "Inventory" },
  { value: "staff.", label: "Staff" },
];

const ANY = "__any__";

function describe(e: AuditEvent): string {
  const d = e.details ?? {};
  const bits = Object.entries(d)
    .filter(([, v]) => v !== null && v !== "" && typeof v !== "object")
    .map(([k, v]) => `${k.replaceAll("_", " ")}: ${String(v)}`);
  return bits.join(" · ");
}

/**
 * The audit trail as a table: filter by kind of action and date, load older
 * entries on demand, export what is loaded.
 */
export function AuditLog({
  queryKey,
  fetchPage,
  showOrg,
  exportName = "audit",
}: {
  queryKey: readonly unknown[];
  fetchPage: (
    q: AuditQuery,
    cursor?: string,
  ) => Promise<{ items: AuditEvent[]; next_cursor?: string }>;
  showOrg?: boolean;
  exportName?: string;
}) {
  const [action, setAction] = useState(ANY);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const q: AuditQuery = {
    action: action === ANY ? undefined : action,
    from: from ? new Date(from + "T00:00:00").toISOString() : undefined,
    to: to ? new Date(to + "T23:59:59.999").toISOString() : undefined,
  };

  const pages = useInfiniteQuery({
    queryKey: [...queryKey, q],
    queryFn: ({ pageParam }) => fetchPage(q, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const rows = useMemo(() => pages.data?.pages.flatMap((p) => p.items), [pages.data]);

  const columns = useMemo<ColumnDef<AuditEvent, unknown>[]>(
    () => [
      {
        accessorKey: "at",
        header: "When",
        cell: ({ getValue }) => (
          <span className="text-muted-foreground tabular-nums">
            {formatDateTime(getValue<string>())}
          </span>
        ),
      },
      {
        accessorKey: "action",
        header: "Action",
        cell: ({ getValue }) => (
          <Badge variant="secondary" className="font-mono">
            {getValue<string>()}
          </Badge>
        ),
      },
      {
        id: "actor",
        header: "Who",
        accessorFn: (e) => e.actor_email || e.actor_type,
        cell: ({ row }) => (
          <span className="flex items-center gap-2">
            {row.original.actor_email || (
              <span className="text-muted-foreground">{row.original.actor_type}</span>
            )}
            {row.original.actor_type === "staff" && <Badge variant="info">staff</Badge>}
            {row.original.support_session_id && <Badge variant="warning">support</Badge>}
          </span>
        ),
      },
      ...(showOrg
        ? [
            {
              accessorKey: "org_id",
              header: "Organization",
              cell: ({ getValue }) => (
                <span className="font-mono text-xs">{getValue<string>() || "—"}</span>
              ),
            } as ColumnDef<AuditEvent, unknown>,
          ]
        : []),
      {
        id: "target",
        header: "Target",
        accessorFn: (e) => (e.target_type ? `${e.target_type} ${e.target_id ?? ""}` : ""),
        cell: ({ getValue }) => (
          <span className="font-mono text-xs text-muted-foreground">
            {getValue<string>() || "—"}
          </span>
        ),
      },
      {
        id: "details",
        header: "Details",
        accessorFn: describe,
        cell: ({ getValue }) => (
          <span
            className="block max-w-80 truncate text-muted-foreground"
            title={getValue<string>()}
          >
            {getValue<string>()}
          </span>
        ),
      },
      {
        accessorKey: "ip",
        header: "Address",
        cell: ({ getValue }) => (
          <span className="font-mono text-xs">{getValue<string>() || "—"}</span>
        ),
      },
    ],
    [showOrg],
  );

  return (
    <DataTable
      aria-label="Audit trail"
      columns={columns}
      data={rows}
      loading={pages.isPending}
      exportName={exportName}
      pageSize={50}
      initialVisibility={{ ip: false }}
      empty={
        <EmptyState
          icon={ScrollText}
          title="No entries"
          description="Nothing recorded matches these filters."
        />
      }
      toolbar={
        <div className="flex flex-wrap items-end gap-2">
          <Select value={action} onValueChange={setAction}>
            <SelectTrigger size="sm" className="h-9" aria-label="Kind of action">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ANY}>Every action</SelectItem>
              {ACTIONS.map((a) => (
                <SelectItem key={a.value} value={a.value}>
                  {a.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <div className="flex items-center gap-1">
            <Label htmlFor="audit-from" className="sr-only">
              From
            </Label>
            <Input
              id="audit-from"
              type="date"
              value={from}
              onChange={(e) => setFrom(e.target.value)}
              className="h-9 w-40"
            />
            <span className="text-muted-foreground">–</span>
            <Label htmlFor="audit-to" className="sr-only">
              To
            </Label>
            <Input
              id="audit-to"
              type="date"
              value={to}
              onChange={(e) => setTo(e.target.value)}
              className="h-9 w-40"
            />
          </div>
        </div>
      }
      footer={
        pages.hasNextPage && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => void pages.fetchNextPage()}
            disabled={pages.isFetchingNextPage}
          >
            Load older
          </Button>
        )
      }
    />
  );
}
