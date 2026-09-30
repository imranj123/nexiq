import { useState } from "react";
import {
  M3Button,
  M3Chip,
  M3ChipRow,
  M3Empty,
  M3Loading,
  M3PromptDialog,
  M3Row,
  M3Screen,
} from "@/components/m3";
import { formatWhen, resourceLabel, type ApprovalsViewProps } from "./approvals-view-types";

/**
 * Approvals for Android (and web): chips switch between what's waiting and
 * what's been decided, so the two never share one list. iOS draws its own, in
 * `ios/approvals-view.tsx`.
 */
export function ApprovalsView({
  loading,
  pending,
  decided,
  tab,
  onTabChange,
  busyId,
  onApprove,
  onReject,
  error,
  onRetry,
  onDismissError,
  refreshing,
  onRefresh,
  onBack,
}: ApprovalsViewProps) {
  const [rejecting, setRejecting] = useState<string | null>(null);

  return (
    <M3Screen
      title="Approvals"
      subtitle={pending.length ? `${pending.length} waiting for review` : "Nothing waiting for review"}
      onBack={onBack}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      dialog={
        <M3PromptDialog
          visible={!!rejecting}
          title="Reject request?"
          message="Optionally, tell the requester why."
          label="Note (optional)"
          confirmLabel="Reject"
          optional
          onConfirm={(note) => {
            const id = rejecting;
            setRejecting(null);
            if (id) onReject(id, note);
          }}
          onDismiss={() => setRejecting(null)}
        />
      }
    >
      <M3ChipRow>
        <M3Chip label={`Pending · ${pending.length}`} selected={tab === "pending"} onPress={() => onTabChange("pending")} />
        <M3Chip label={`History · ${decided.length}`} selected={tab === "history"} onPress={() => onTabChange("history")} />
      </M3ChipRow>

      {loading ? (
        <M3Loading label="Loading approvals…" />
      ) : tab === "pending" ? (
        pending.length === 0 ? (
          <M3Empty
            title="All caught up"
            icon={require("@/assets/icons/check_circle.xml")}
            body="New publish requests from your team will appear here."
          />
        ) : (
          pending.map((approval, index) => (
            <M3Row
              key={approval.id}
              index={index}
              count={pending.length}
              leadingIcon={require("@/assets/icons/pending.xml")}
              title={approval.resource_name || approval.resource_id}
              meta={`${resourceLabel(approval.resource_type)} · from ${approval.requester}`}
              caption={[formatWhen(approval.created_at), approval.note ? `“${approval.note}”` : null]
                .filter(Boolean)
                .join(" · ")}
              actions={
                <>
                  <M3Button
                    title="Approve"
                    layout="inline"
                    onPress={() => onApprove(approval.id)}
                    loading={busyId === approval.id}
                    disabled={busyId !== null}
                  />
                  <M3Button
                    title="Reject"
                    variant="error"
                    layout="inline"
                    onPress={() => setRejecting(approval.id)}
                    disabled={busyId !== null}
                  />
                </>
              }
            />
          ))
        )
      ) : decided.length === 0 ? (
        <M3Empty
          title="No decisions yet"
          icon={require("@/assets/icons/history.xml")}
          body="Approved and rejected requests will show here."
        />
      ) : (
        decided.map((approval, index) => (
          <M3Row
            key={approval.id}
            index={index}
            count={decided.length}
            leadingIcon={
              approval.status === "approved"
                ? require("@/assets/icons/check_circle.xml")
                : require("@/assets/icons/cancel.xml")
            }
            title={approval.resource_name || approval.resource_id}
            meta={[
              approval.status === "approved" ? "Approved" : "Rejected",
              approval.reviewer ? `by ${approval.reviewer}` : null,
              formatWhen(approval.decided_at ?? approval.updated_at ?? approval.created_at),
            ]
              .filter(Boolean)
              .join(" · ")}
            caption={approval.review_note ? `“${approval.review_note}”` : undefined}
            badge={{
              label: approval.status === "approved" ? "Approved" : "Rejected",
              tone: approval.status === "approved" ? "positive" : "warning",
            }}
          />
        ))
      )}
    </M3Screen>
  );
}
