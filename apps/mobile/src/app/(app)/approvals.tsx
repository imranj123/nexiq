import { performWithFeedback } from "@/lib/haptics";
import { usePaletteRevision } from "@/theme/palette-revision";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useRouter } from "expo-router";
import { approveApproval, listApprovals, rejectApproval, type Approval } from "@/lib/api";
import { ApprovalsView } from "@/components/approvals-view";
import type { ApprovalsTab } from "@/components/approvals-view-types";
import { useRefresh } from "@/components/m3/use-refresh";
import { isCached, useCached } from "@/lib/screen-cache";

export default function ApprovalsScreen() {
  usePaletteRevision();
  const router = useRouter();
  const [approvals, setApprovals] = useCached<Approval[]>("approvals", []);
  // Opens on what it last showed, and refreshes behind it.
  const [loading, setLoading] = useState(() => !isCached("approvals"));
  const [error, setError] = useState("");
  const [busyId, setBusyId] = useState<string | null>(null);
  const [tab, setTab] = useState<ApprovalsTab>("pending");

  const load = useCallback(async () => {
    setError("");
    try {
      setApprovals(await listApprovals());
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to load approvals");
    } finally {
      setLoading(false);
    }
  }, [setApprovals]);

  const { refreshing, onRefresh } = useRefresh(load);

  useEffect(() => {
    void load();
  }, [load]);

  const pending = useMemo(
    () => approvals.filter((a) => a.status === "pending").sort((a, b) => time(a.created_at) - time(b.created_at)),
    [approvals],
  );
  const decided = useMemo(
    () =>
      approvals
        .filter((a) => a.status !== "pending")
        .sort((a, b) => time(b.decided_at ?? b.updated_at) - time(a.decided_at ?? a.updated_at)),
    [approvals],
  );

  async function act(id: string, fallback: string, action: () => Promise<unknown>) {
    setBusyId(id);
    setError("");
    try {
      await performWithFeedback(action);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : fallback);
    } finally {
      setBusyId(null);
    }
  }

  // Each platform draws its own; on iOS Metro resolves this to
  // `components/ios/approvals-view.tsx`.
  return (
    <ApprovalsView
      loading={loading}
      pending={pending}
      decided={decided}
      tab={tab}
      onTabChange={setTab}
      busyId={busyId}
      onApprove={(id) => void act(id, "Approve failed", () => approveApproval(id))}
      onReject={(id, note) => void act(id, "Reject failed", () => rejectApproval(id, note?.trim() || undefined))}
      error={error}
      onRetry={load}
      onDismissError={() => setError("")}
      refreshing={refreshing}
      onRefresh={onRefresh}
      onBack={router.back}
    />
  );
}

function time(iso?: string): number {
  const value = Date.parse(iso ?? "");
  return Number.isNaN(value) ? 0 : value;
}
