import { Fragment, useState } from "react";
import {
  Button,
  ContentUnavailableView,
  Divider,
  HStack,
  Image,
  Picker,
  RoundedRectangle,
  Text,
  VStack,
  ZStack,
} from "@expo/ui/swift-ui";
import {
  buttonStyle,
  controlSize,
  disabled as disabledModifier,
  font,
  foregroundStyle,
  frame,
  lineLimit,
  padding,
  pickerStyle,
  tag,
} from "@expo/ui/swift-ui/modifiers";
import type { SFSymbol } from "sf-symbols-typescript";
import type { Approval } from "@/lib/api";
import { M3PromptDialog, M3Skeleton } from "@/components/m3";
import { formatWhen, resourceLabel, type ApprovalsTab, type ApprovalsViewProps } from "../approvals-view-types";
import { Card, CardCaption, CardPage, CardRow, CardTitle, Spacer } from "./surfaces";
import { ButtonSpinner, FILL } from "./shared";

/** Decisions keep fixed system colours, never the accent: see AGENTS.md. */
const APPROVED = "#34c759";
const REJECTED = "#ff3b30";

/**
 * Approvals for iOS, in the NEXIQ card language. A segmented control keeps
 * the two jobs apart, the way Mail separates an inbox from its archive:
 *
 * - **Pending** — each request is a card with what it is, who asked, how long
 *   it has waited, their note, and full-width Reject / Approve. Oldest first,
 *   so the longest wait is reviewed first.
 * - **History** — one grouped card of decisions, newest first, each with who
 *   decided and their note.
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
}: ApprovalsViewProps) {
  const [rejecting, setRejecting] = useState<Approval | null>(null);
  const oldest = pending[0];

  return (
    <CardPage
      title="Approvals"
      subtitle={
        pending.length
          ? `${pending.length} waiting · oldest ${formatWhen(oldest.created_at).toLowerCase()}`
          : "All caught up"
      }
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}
    >
      <M3PromptDialog
        visible={!!rejecting}
        title="Reject Request?"
        message={
          rejecting
            ? `“${rejecting.resource_name || rejecting.resource_id}” won't be published. You can tell ${rejecting.requester} why.`
            : undefined
        }
        confirmLabel="Reject"
        optional
        onConfirm={(note) => {
          const target = rejecting;
          setRejecting(null);
          if (target) onReject(target.id, note);
        }}
        onDismiss={() => setRejecting(null)}
      />

      <Picker
        selection={tab}
        onSelectionChange={(value) => onTabChange(value as ApprovalsTab)}
        modifiers={[pickerStyle("segmented"), frame({ maxWidth: FILL }), padding({ bottom: 4 })]}
      >
        <Text modifiers={[tag("pending")]}>{pending.length ? `Pending (${pending.length})` : "Pending"}</Text>
        <Text modifiers={[tag("history")]}>History</Text>
      </Picker>

      {loading ? (
        <M3Skeleton variant="rows" />
      ) : tab === "pending" ? (
        pending.length === 0 ? (
          <ContentUnavailableView
            title="All Caught Up"
            systemImage="checkmark.seal"
            description="New publish requests from your team will appear here."
          />
        ) : (
          pending.map((approval) => (
            <RequestCard
              key={approval.id}
              approval={approval}
              busy={busyId === approval.id}
              locked={busyId !== null}
              onApprove={() => onApprove(approval.id)}
              onReject={() => setRejecting(approval)}
            />
          ))
        )
      ) : decided.length === 0 ? (
        <ContentUnavailableView
          title="No Decisions Yet"
          systemImage="clock.arrow.circlepath"
          description="Requests you approve or reject are kept here."
        />
      ) : (
        <Card spacing={0}>
          {decided.map((approval, index) => (
            <Fragment key={approval.id}>
              {index > 0 ? <Divider modifiers={[padding({ vertical: 12 })]} /> : null}
              <DecisionRow approval={approval} />
            </Fragment>
          ))}
        </Card>
      )}
    </CardPage>
  );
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
  return (
    <Card spacing={14}>
      <CardRow>
        <SymbolTile type={approval.resource_type} />
        <VStack alignment="leading" spacing={2}>
          <CardTitle>{approval.resource_name || approval.resource_id}</CardTitle>
          <CardCaption>{`${resourceLabel(approval.resource_type)} · from ${approval.requester}`}</CardCaption>
        </VStack>
        <Spacer />
        <Text
          modifiers={[
            font({ textStyle: "caption", weight: "medium" }),
            foregroundStyle({ type: "hierarchical", style: "secondary" }),
            lineLimit(1),
          ]}
        >
          {formatWhen(approval.created_at)}
        </Text>
      </CardRow>

      {approval.note ? <Quote>{approval.note}</Quote> : null}

      <HStack spacing={10} modifiers={[frame({ maxWidth: FILL })]}>
        <Button
          onPress={onReject}
          modifiers={[buttonStyle("glass"), controlSize("large"), disabledModifier(locked), frame({ maxWidth: FILL })]}
        >
          <Text modifiers={[font({ weight: "semibold" }), frame({ maxWidth: FILL })]}>Reject</Text>
        </Button>
        <Button
          onPress={onApprove}
          modifiers={[buttonStyle("glassProminent"), controlSize("large"), disabledModifier(locked), frame({ maxWidth: FILL })]}
        >
          {busy ? (
            <ButtonSpinner />
          ) : (
            <Text modifiers={[font({ weight: "semibold" }), frame({ maxWidth: FILL })]}>Approve</Text>
          )}
        </Button>
      </HStack>
    </Card>
  );
}

function DecisionRow({ approval }: { approval: Approval }) {
  const approved = approval.status === "approved";
  return (
    <VStack alignment="leading" spacing={6} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
      <HStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
        <Image
          systemName={approved ? "checkmark.circle.fill" : "xmark.circle.fill"}
          modifiers={[font({ size: 24 }), foregroundStyle(approved ? APPROVED : REJECTED)]}
        />
        <VStack alignment="leading" spacing={2}>
          <Text modifiers={[font({ textStyle: "subheadline", weight: "semibold" }), lineLimit(1)]}>
            {approval.resource_name || approval.resource_id}
          </Text>
          <CardCaption>
            {[
              approved ? "Approved" : "Rejected",
              approval.reviewer ? `by ${approval.reviewer}` : null,
              formatWhen(approval.decided_at ?? approval.updated_at ?? approval.created_at),
            ]
              .filter(Boolean)
              .join(" · ")}
          </CardCaption>
        </VStack>
        <Spacer />
      </HStack>
      {approval.review_note ? (
        <VStack modifiers={[padding({ leading: 36 })]}>
          <Quote>{approval.review_note}</Quote>
        </VStack>
      ) : null}
    </VStack>
  );
}

/** A note, set apart the way Messages sets off a quoted reply. */
function Quote({ children }: { children: string }) {
  return (
    <HStack spacing={8} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
      <Image
        systemName="quote.opening"
        modifiers={[font({ textStyle: "caption", weight: "bold" }), foregroundStyle({ type: "hierarchical", style: "tertiary" })]}
      />
      <Text modifiers={[font({ textStyle: "callout" }), foregroundStyle({ type: "hierarchical", style: "secondary" })]}>
        {children}
      </Text>
      <Spacer />
    </HStack>
  );
}

function SymbolTile({ type }: { type: string }) {
  return (
    <ZStack modifiers={[frame({ width: 36, height: 36 })]}>
      <RoundedRectangle cornerRadius={8} modifiers={[foregroundStyle(colorFor(type))]} />
      <Image systemName={symbolFor(type)} modifiers={[font({ size: 16, weight: "semibold" }), foregroundStyle("#ffffff")]} />
    </ZStack>
  );
}

function colorFor(type: string): string {
  if (type === "playlist") return "#ff2d55";
  if (type === "layout") return "#5856d6";
  if (type === "media") return "#32ade6";
  if (type === "schedule") return "#ff9500";
  return "#8e8e93";
}

function symbolFor(type: string): SFSymbol {
  if (type === "playlist") return "play.rectangle.on.rectangle";
  if (type === "layout") return "rectangle.split.2x1";
  if (type === "media") return "photo";
  if (type === "schedule") return "calendar";
  return "doc.text";
}
