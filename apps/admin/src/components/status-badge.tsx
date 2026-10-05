import { Badge } from "@/components/ui/badge";

type Tone = "success" | "warning" | "destructive" | "secondary" | "info" | "default";

// One place maps each status the API returns to a tone and a label.
const statuses: Record<string, { tone: Tone; label: string }> = {
  online: { tone: "success", label: "Online" },
  offline: { tone: "secondary", label: "Offline" },
  active: { tone: "success", label: "Active" },
  suspended: { tone: "warning", label: "Suspended" },
  deleted: { tone: "destructive", label: "Deleted" },
  disabled: { tone: "secondary", label: "Disabled" },
  unassigned: { tone: "secondary", label: "In stock" },
  shipped: { tone: "info", label: "Shipped" },
  pairing: { tone: "warning", label: "Pairing" },
  retired: { tone: "destructive", label: "Retired" },
  draft: { tone: "secondary", label: "Draft" },
  published: { tone: "success", label: "Published" },
  pending: { tone: "warning", label: "Pending" },
  approved: { tone: "success", label: "Approved" },
  rejected: { tone: "destructive", label: "Rejected" },
  expired: { tone: "secondary", label: "Expired" },
  // Commands and manifests.
  queued: { tone: "secondary", label: "Queued" },
  sent: { tone: "info", label: "Sent" },
  succeeded: { tone: "success", label: "Done" },
  failed: { tone: "destructive", label: "Failed" },
  unsupported: { tone: "warning", label: "Not supported" },
  applied: { tone: "success", label: "Up to date" },
  partial: { tone: "warning", label: "Some media missing" },
  // Media.
  uploading: { tone: "info", label: "Uploading" },
  importing: { tone: "info", label: "Importing" },
  processing: { tone: "info", label: "Processing" },
  ready: { tone: "success", label: "Ready" },
  // Billing.
  trialing: { tone: "info", label: "Trial" },
  past_due: { tone: "warning", label: "Past due" },
  canceled: { tone: "destructive", label: "Canceled" },
  none: { tone: "secondary", label: "Not billed" },
  // Invoices.
  paid: { tone: "success", label: "Paid" },
  open: { tone: "warning", label: "Due" },
  void: { tone: "secondary", label: "Void" },
  uncollectible: { tone: "destructive", label: "Unpaid" },
};

export function StatusBadge({ status, label }: { status: string; label?: string }) {
  const s = statuses[status] ?? { tone: "secondary" as Tone, label: status };
  return (
    <Badge variant={s.tone}>
      {(status === "online" || status === "active") && (
        <span className="size-1.5 rounded-full bg-current" aria-hidden="true" />
      )}
      {label ?? s.label}
    </Badge>
  );
}

export function OnlineBadge({ online }: { online: boolean }) {
  return <StatusBadge status={online ? "online" : "offline"} />;
}
