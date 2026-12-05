import { M3Empty, M3Loading, M3Row, M3Screen } from "@/components/m3";
import { outcome } from "@/lib/update-steps";
import type { UpdateHistoryViewProps } from "./update-history-view-types";

const RUNNING: Record<string, string> = {
  offered: "Offered",
  deferred: "Waiting for its install window",
  downloading: "Downloading",
  verifying: "Checking the download",
  installing: "Installing",
  reboot_pending: "Restarting",
  confirming: "Checking it works",
};

export function UpdateHistoryView({ loading, attempts, error, refreshing, onRefresh, onBack, onRetry, onDismissError }: UpdateHistoryViewProps) {
  return (
    <M3Screen title="Update History" onBack={onBack} refreshing={refreshing} onRefresh={onRefresh} snackbar={{ message: error, actionLabel: "Retry", onAction: onRetry, onDismiss: onDismissError }}>
      {loading ? <M3Loading label="Loading the history…" /> : attempts.length === 0 ? (
        <M3Empty icon={require("@/assets/icons/history.xml")} title="No updates yet" body="Updates sent to this screen show here, with how each one went." />
      ) : attempts.map((attempt, index) => {
        const end = outcome(attempt);
        const when = new Date(attempt.finished_at || attempt.offered_at).toLocaleString();
        const from = attempt.from_version ? `from ${attempt.from_version} · ` : "";
        return (
          <M3Row
            key={attempt.offer_id}
            index={index}
            count={attempts.length}
            title={end?.title ?? `Updating to ${attempt.version}`}
            meta={`${from}${when}`}
            caption={end ? [end.body, end.detail].filter(Boolean).join("\n") || undefined : RUNNING[attempt.phase] ?? attempt.phase}
            leadingIcon={end?.tone === "positive" ? require("@/assets/icons/check_circle.xml") : end?.tone === "error" ? require("@/assets/icons/error.xml") : require("@/assets/icons/system_update.xml")}
            badge={end ? { label: end.tone === "positive" ? "Updated" : end.tone === "error" ? "Failed" : "Cancelled", tone: end.tone === "positive" ? "positive" : end.tone === "error" ? "warning" : "neutral" } : { label: "Running", tone: "neutral" }}
          />
        );
      })}
    </M3Screen>
  );
}
