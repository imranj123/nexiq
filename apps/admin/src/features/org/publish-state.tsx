import { StatusBadge } from "@/components/status-badge";
import { Badge } from "@/components/ui/badge";

/**
 * Where a playlist or layout stands. Screens show only what was published:
 * a draft shows nothing, and saved edits to a published one wait for the
 * next publish.
 */
export function PublishState({
  item,
  dirty,
}: {
  item: { status: "draft" | "published"; has_unpublished_changes: boolean };
  dirty: boolean;
}) {
  return (
    <>
      <StatusBadge status={item.status} />
      {item.status === "published" && item.has_unpublished_changes && (
        <Badge
          variant="info"
          title="Screens show the published version until it is published again"
        >
          Unpublished changes
        </Badge>
      )}
      {dirty && <Badge variant="warning">Unsaved</Badge>}
    </>
  );
}
