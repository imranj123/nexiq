import { useState } from "react";
import { Column, Icon, Row, SegmentedButton, SingleChoiceSegmentedButtonRow, Text } from "@expo/ui/jetpack-compose";
import { fillMaxWidth, padding } from "@expo/ui/jetpack-compose/modifiers";
import type { Approval } from "@/lib/api";
import { typeScale } from "@/constants/m3";
import { usePalette } from "@/theme/use-palette";
import { M3Button, M3Empty, M3PromptDialog, M3Screen, M3Skeleton } from "@/components/m3";
import {
  Card,
  CardCaption,
  CardRow,
  CardTitle,
  Gap,
  Grow,
  IconBlob,
  stateColors,
  type BlobShape,
} from "@/components/m3/cards.android";
import { formatWhen, resourceLabel, type ApprovalsViewProps } from "./approvals-view-types";

/**
 * Approvals for Android, in the card language drawn in Material 3 Expressive.
 * A segmented button keeps the two jobs apart:
 *
 * - **Pending**: each request is a card with what it is, who asked, how long
 *   it has waited, their note, and Reject / Approve side by side. Oldest
 *   first, so the longest wait is reviewed first.
 * - **History**: decisions as cards, newest first, each with who decided and
 *   their note.
 *
 * iOS draws the same layout in Liquid Glass (`ios/approvals-view.tsx`).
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
  const palette = usePalette();
  const [rejecting, setRejecting] = useState<Approval | null>(null);
  const oldest = pending[0];

  return (
    <M3Screen
      title="Approvals"
      subtitle={pending.length ? `${pending.length} waiting · oldest ${formatWhen(oldest.created_at).toLowerCase()}` : "All caught up"}
      onBack={onBack}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
      dialog={
        <M3PromptDialog
          visible={!!rejecting}
          title="Reject request?"
          message={
            rejecting
              ? `“${rejecting.resource_name || rejecting.resource_id}” won't be published. You can tell ${rejecting.requester} why.`
              : undefined
          }
          label="Note (optional)"
          confirmLabel="Reject"
          optional
          onConfirm={(note) => {
            const target = rejecting;
            setRejecting(null);
            if (target) onReject(target.id, note);
          }}
          onDismiss={() => setRejecting(null)}
        />
      }
    >
      <SingleChoiceSegmentedButtonRow modifiers={[fillMaxWidth(), padding(0, 0, 0, 12)]}>
        <SegmentedButton selected={tab === "pending"} onClick={() => onTabChange("pending")} colors={segmentColors(palette)}>
          <SegmentedButton.Label>
            <Text style={typeScale.labelLarge}>{pending.length ? `Pending (${pending.length})` : "Pending"}</Text>
          </SegmentedButton.Label>
        </SegmentedButton>
        <SegmentedButton selected={tab === "history"} onClick={() => onTabChange("history")} colors={segmentColors(palette)}>
          <SegmentedButton.Label>
            <Text style={typeScale.labelLarge}>History</Text>
          </SegmentedButton.Label>
        </SegmentedButton>
      </SingleChoiceSegmentedButtonRow>

      {loading ? (
        <M3Skeleton variant="rows" />
      ) : tab === "pending" ? (
        pending.length === 0 ? (
          <M3Empty
            title="All caught up"
            icon={require("@/assets/icons/verified.xml")}
            body="New publish requests from your team will appear here."
          />
        ) : (
          pending.map((approval, index) => (
            <Column key={approval.id}>
              {index > 0 ? <Gap /> : null}
              <RequestCard
                approval={approval}
                busy={busyId === approval.id}
                locked={busyId !== null}
                onApprove={() => onApprove(approval.id)}
                onReject={() => setRejecting(approval)}
              />
            </Column>
          ))
        )
      ) : decided.length === 0 ? (
        <M3Empty
          title="No decisions yet"
          icon={require("@/assets/icons/history.xml")}
          body="Requests you approve or reject are kept here."
        />
      ) : (
        decided.map((approval, index) => (
          <Column key={approval.id}>
            {index > 0 ? <Gap size={8} /> : null}
            <DecisionCard approval={approval} />
          </Column>
        ))
      )}
    </M3Screen>
  );
}

function segmentColors(palette: typeof import("@/theme/material").palette) {
  return {
    activeContainerColor: palette.secondaryContainer,
    activeContentColor: palette.onSecondaryContainer,
    inactiveContainerColor: palette.surfaceContainerLow,
    inactiveContentColor: palette.onSurfaceVariant,
    activeBorderColor: palette.outline,
    inactiveBorderColor: palette.outline,
  };
}

function RequestCard({
  approval,
  busy,
  locked,
  onApprove,
  onReject,
}: {
  approval: Approval;
  busy: boolean;
  locked: boolean;
  onApprove: () => void;
  onReject: () => void;
}) {
  const palette = usePalette();
  const kind = resourceKind(approval.resource_type);
  return (
    <Card spacing={14}>
      <CardRow>
        <IconBlob icon={kind.icon} shape={kind.shape} emphasis size={48} />
        <Grow>
          <CardTitle>{approval.resource_name || approval.resource_id}</CardTitle>
          <CardCaption lines={1}>{`${resourceLabel(approval.resource_type)} · from ${approval.requester}`}</CardCaption>
        </Grow>
        <Text style={typeScale.labelMedium} color={palette.onSurfaceVariant}>
          {formatWhen(approval.created_at)}
        </Text>
      </CardRow>
      {approval.note ? <Quote>{approval.note}</Quote> : null}
      <Row modifiers={[fillMaxWidth()]} horizontalArrangement={{ spacedBy: 10 }}>
        <M3Button title="Reject" variant="outlined" layout="inline" disabled={locked} onPress={onReject} />
        <M3Button title="Approve" layout="inline" loading={busy} disabled={locked && !busy} onPress={onApprove} />
      </Row>
    </Card>
  );
}

function DecisionCard({ approval }: { approval: Approval }) {
  const palette = usePalette();
  const approved = approval.status === "approved";
  return (
    <Card spacing={10}>
      <CardRow>
        <Icon
          source={approved ? require("@/assets/icons/check_circle.xml") : require("@/assets/icons/cancel.xml")}
          size={28}
          tint={approved ? stateColors(palette).online : palette.error}
        />
        <Grow>
          <CardTitle>{approval.resource_name || approval.resource_id}</CardTitle>
          <CardCaption lines={1}>
            {[
              approved ? "Approved" : "Rejected",
              approval.reviewer ? `by ${approval.reviewer}` : null,
              formatWhen(approval.decided_at ?? approval.updated_at ?? approval.created_at),
            ]
              .filter(Boolean)
              .join(" · ")}
          </CardCaption>
        </Grow>
      </CardRow>
      {approval.review_note ? <Quote>{approval.review_note}</Quote> : null}
    </Card>
  );
}

/** A note, set apart the way a quoted reply is. */
function Quote({ children }: { children: string }) {
  const palette = usePalette();
  return (
    <Row modifiers={[fillMaxWidth(), padding(4, 0, 0, 0)]} horizontalArrangement={{ spacedBy: 10 }}>
      <Text style={typeScale.titleLarge} color={palette.primary}>
        “
      </Text>
      <Text style={typeScale.bodyMedium} color={palette.onSurfaceVariant}>
        {children}
      </Text>
    </Row>
  );
}

function resourceKind(type: string): { icon: number; shape: BlobShape } {
  if (type === "playlist") return { icon: require("@/assets/icons/playlist_add.xml"), shape: "clover" };
  if (type === "layout") return { icon: require("@/assets/icons/dashboard.xml"), shape: "cookie" };
  if (type === "media") return { icon: require("@/assets/icons/image.xml"), shape: "sunny" };
  if (type === "schedule") return { icon: require("@/assets/icons/schedule.xml"), shape: "puffy" };
  return { icon: require("@/assets/icons/inbox.xml"), shape: "cookie" };
}
