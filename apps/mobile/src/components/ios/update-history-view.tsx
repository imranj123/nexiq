import { ContentUnavailableView, Divider, HStack, Image, ProgressView, Spacer, Text, VStack } from "@expo/ui/swift-ui";
import { font, foregroundStyle, frame, padding } from "@expo/ui/swift-ui/modifiers";
import { outcome } from "@/lib/update-steps";
import type { UpdateHistoryViewProps } from "../update-history-view-types";
import { Card, CardCaption, CardPage, CardTitle } from "./surfaces";
import { FILL } from "./shared";

const RUNNING: Record<string, string> = {
  offered: "Offered",
  deferred: "Waiting for its install window",
  downloading: "Downloading",
  verifying: "Checking the download",
  installing: "Installing",
  reboot_pending: "Restarting",
  confirming: "Checking it works",
};

const TONE = { positive: "#34c759", error: "#ff3b30", neutral: "#8e8e93" };

export function UpdateHistoryView({ loading, attempts, error, refreshing, onRefresh, onRetry, onDismissError }: UpdateHistoryViewProps) {
  return (
    <CardPage title="Update History" refreshing={refreshing} onRefresh={onRefresh} snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}>
      {loading ? (
        <VStack spacing={12} modifiers={[frame({ maxWidth: FILL }), padding({ top: 80 })]}>
          <ProgressView />
          <CardCaption>Loading the history…</CardCaption>
        </VStack>
      ) : attempts.length === 0 ? (
        <ContentUnavailableView title="No Updates Yet" systemImage="clock.arrow.circlepath" description="Updates sent to this screen show here, with how each one went." />
      ) : (
        <Card spacing={0} inset={16}>
          {attempts.map((attempt, index) => {
            const end = outcome(attempt);
            const when = new Date(attempt.finished_at || attempt.offered_at).toLocaleString();
            const from = attempt.from_version ? `from ${attempt.from_version} · ` : "";
            const label = end ? (end.tone === "positive" ? "Updated" : end.tone === "error" ? "Failed" : "Cancelled") : "Running";
            const symbol = end?.tone === "positive" ? "checkmark.circle.fill" : end?.tone === "error" ? "xmark.circle.fill" : "arrow.down.circle";
            const color = TONE[end?.tone ?? "neutral"];
            return (
              <VStack key={attempt.offer_id} spacing={0}>
                {index > 0 ? <Divider modifiers={[padding({ vertical: 10 })]} /> : null}
                <HStack spacing={12} modifiers={[frame({ maxWidth: FILL })]}>
                  <Image systemName={symbol} modifiers={[font({ size: 22 }), foregroundStyle(color)]} />
                  <VStack alignment="leading" spacing={2} modifiers={[frame({ maxWidth: FILL, alignment: "leading" })]}>
                    <CardTitle>{end?.title ?? `Updating to ${attempt.version}`}</CardTitle>
                    <CardCaption>{`${from}${when}`}</CardCaption>
                    <Text modifiers={[font({ textStyle: "footnote", weight: "semibold" }), foregroundStyle(color)]}>{label}</Text>
                    {end?.body ? <CardCaption>{[end.body, end.detail].filter(Boolean).join(" ")}</CardCaption> : !end ? <CardCaption>{RUNNING[attempt.phase] ?? attempt.phase}</CardCaption> : null}
                  </VStack>
                  <Spacer />
                </HStack>
              </VStack>
            );
          })}
        </Card>
      )}
    </CardPage>
  );
}
