import { useCallback, useEffect, useState } from "react";
import { useLocalSearchParams, useRouter } from "expo-router";
import { listDeviceUpdates, type UpdateAttempt } from "@/lib/api";
import { outcome } from "@/lib/update-steps";
import { M3Empty, M3Loading, M3Row, M3Screen } from "@/components/m3";
import { useRefresh } from "@/components/m3/use-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

const RUNNING: Record<string, string> = {
  offered: "Offered",
  deferred: "Waiting for its install window",
  downloading: "Downloading",
  verifying: "Checking the download",
  installing: "Installing",
  reboot_pending: "Restarting",
  confirming: "Checking it works",
};

/** A screen's updates, newest first: each version, when, and how it ended, with why when it failed. */
export default function DeviceUpdatesScreen() {
  const { id = "" } = useLocalSearchParams<{ id: string }>();
  const router = useRouter();
  const [attempts, setAttempts] = useCached<UpdateAttempt[]>(`device-updates:${id}`, []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached(`device-updates:${id}`));
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!id) return;
    setError("");
    try {
      setAttempts(await listDeviceUpdates(id));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't load the history");
    } finally {
      setLoading(false);
    }
  }, [id, setAttempts]);

  const { refreshing, onRefresh } = useRefresh(load);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <M3Screen
      title="Update History"
      onBack={router.back}
      refreshing={refreshing}
      onRefresh={onRefresh}
      snackbar={{ message: error, actionLabel: "Retry", onAction: load, onDismiss: () => setError("") }}
    >
      {loading ? (
        <M3Loading label="Loading the history…" />
      ) : attempts.length === 0 ? (
        <M3Empty
          icon={require("@/assets/icons/history.xml")}
          title="No updates yet"
          body="Updates sent to this screen show here, with how each one went."
        />
      ) : (
        attempts.map((a, index) => {
          const end = outcome(a);
          const when = new Date(a.finished_at || a.offered_at).toLocaleString();
          const from = a.from_version ? `from ${a.from_version} · ` : "";
          return (
            <M3Row
              key={a.offer_id}
              index={index}
              count={attempts.length}
              title={end?.title ?? `Updating to ${a.version}`}
              meta={`${from}${when}`}
              caption={end ? [end.body, end.detail].filter(Boolean).join("\n") || undefined : RUNNING[a.phase] ?? a.phase}
              leadingIcon={
                end?.tone === "positive"
                  ? require("@/assets/icons/check_circle.xml")
                  : end?.tone === "error"
                    ? require("@/assets/icons/error.xml")
                    : require("@/assets/icons/system_update.xml")
              }
              badge={
                end
                  ? {
                      label: end.tone === "positive" ? "Updated" : end.tone === "error" ? "Failed" : "Cancelled",
                      tone: end.tone === "positive" ? "positive" : end.tone === "error" ? "warning" : "neutral",
                    }
                  : { label: "Running", tone: "neutral" }
              }
            />
          );
        })
      )}
    </M3Screen>
  );
}
